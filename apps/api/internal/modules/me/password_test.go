package me

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// Ported from me.route.test.ts and me.service.test.ts (changePassword), and from the password cases of
// src/test/auth/auth.access-revocation.test.ts (AC6, AC20) and auth.revocation-time.test.ts (BR3).

const passwordPath = "/api/app/me/password"

func hashOf(e *env, id string) string {
	e.t.Helper()
	return scanOne[string](e.t, e.pool, `SELECT password FROM accounts WHERE id = $1`, id)
}

func revokedAt(e *env, id string) *time.Time {
	e.t.Helper()
	return scanOne[*time.Time](e.t, e.pool, `SELECT sessions_revoked_at FROM accounts WHERE id = $1`, id)
}

func TestChangePasswordUpdatesTheHashAndRevokesTheOldRefreshTokens(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	dbtest.SeedRefreshToken(t, e.pool, "rt1", "a1", "fam1", time.Hour, false)
	dbtest.SeedRefreshToken(t, e.pool, "rt2", "a1", "fam2", time.Hour, false)
	rec := e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"})

	wantStatus(t, rec, 200)
	// SP-BR10: the answer is the new session of this device (AuthSession), not `{ok: true}`.
	got := objectOf(t, rec)
	for _, key := range []string{"accessToken", "refreshToken", "accessTokenExpiresIn", "refreshTokenExpiresIn", "sessionExpiresIn", "user"} {
		if _, has := got[key]; !has {
			t.Fatalf("data = %v, want AuthSession key %q", got, key)
		}
	}
	if ok, err := platformauth.VerifyPassword(hashOf(e, "a1"), "NewPassword2@"); err != nil || !ok {
		t.Fatalf("the new password does not verify: %v", err)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'a1' AND revoked_at IS NULL AND family_id IN ('fam1', 'fam2')`); n != 0 {
		t.Fatalf("%d old refresh tokens of the account are still live", n)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Changed account password")
}

// seedSession makes one live device session of the account: a live refresh row and its auth_sessions row.
func (e *env) seedSession(account, family string) {
	e.t.Helper()
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, account, family, time.Hour, false)
	mustExec(e.t, e.pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label)
		VALUES (gen_random_uuid()::text, $1, $2, now(), now(), now() + interval '90 days', 'Perangkat uji')`, account, family)
}

// SP-AC10, SP-BR10, review dq2-F1: with sessions A, B, and C, the change on A ends all three with PASSWORD_CHANGED,
// revokes every old refresh row, and opens one new session for A. The account then has exactly one live session. The
// old path `RevokeAccountRefreshTokens` alone would leave the caller with no session at all.
func TestChangePasswordKeepsCurrentDevice(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	e.account("b1")
	for _, family := range []string{"famA", "famB", "famC"} {
		e.seedSession("a1", family)
	}
	e.seedSession("b1", "famOther")
	old := e.token("a1")

	rec := e.do(http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"},
		withBearer(old), withHeader("X-Client-User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1"))

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	fresh, err := e.tokens.DecryptRefresh(data["refreshToken"].(string))
	if err != nil {
		t.Fatalf("the new refresh token: %v", err)
	}
	// Exactly one live session for A: the new one, with a new family.
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'a1' AND ended_at IS NULL`); n != 1 {
		t.Fatalf("live sessions of the account = %d, want exactly 1", n)
	}
	if live := scanOne[string](t, e.pool, `SELECT family_id FROM auth_sessions WHERE account_id = 'a1' AND ended_at IS NULL`); live != fresh.FID {
		t.Fatalf("the live session is family %s, want the new family %s", live, fresh.FID)
	}
	for _, family := range []string{"famA", "famB", "famC"} {
		reason := scanOne[*string](t, e.pool, `SELECT end_reason FROM auth_sessions WHERE family_id = $1`, family)
		if reason == nil || *reason != "PASSWORD_CHANGED" {
			t.Fatalf("session %s end_reason = %v, want PASSWORD_CHANGED", family, reason)
		}
		if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE family_id = $1 AND revoked_at IS NULL`, family); n != 0 {
			t.Fatalf("the old refresh token of %s still answers (%d live rows)", family, n)
		}
	}
	// One live refresh row of the account: the new device. SP-AC10: the caller's old refresh token is dead.
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'a1' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("live refresh rows = %d, want 1", n)
	}
	// The new session counts as a reauthentication: its absolute end starts now, and the label follows the user agent.
	var started, absolute time.Time
	var label string
	if err := e.pool.QueryRow(t.Context(), `SELECT started_at, absolute_expires_at, device_label FROM auth_sessions WHERE family_id = $1`, fresh.FID).
		Scan(&started, &absolute, &label); err != nil {
		t.Fatal(err)
	}
	if d := absolute.Sub(started); d != 90*24*time.Hour {
		t.Fatalf("absolute end is %v after the start, want 90 days", d)
	}
	if time.Since(started) > time.Minute || label != "Safari di iPhone" {
		t.Fatalf("started %v ago, label %q", time.Since(started), label)
	}
	if data["sessionExpiresIn"].(float64) < 90*24*3600-60 || data["refreshTokenExpiresIn"] != float64(7*24*3600) {
		t.Fatalf("sessionExpiresIn = %v, refreshTokenExpiresIn = %v", data["sessionExpiresIn"], data["refreshTokenExpiresIn"])
	}
	// The access token of the old device ends; the new one works at once.
	wantError(t, e.as(old, http.MethodGet, "/api/app/me", nil), 401, "UnauthorizedError", "")
	wantStatus(t, e.as(data["accessToken"].(string), http.MethodGet, "/api/app/me", nil), 200)
	// Another account is untouched.
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'b1' AND ended_at IS NULL`); n != 1 {
		t.Fatalf("the session of another account changed: %d live", n)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'b1' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("the refresh row of another account changed: %d live", n)
	}
}

func TestChangePasswordLeavesOtherAccountsTokensAlone(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.account("b1")
	e.setPassword("a1")
	dbtest.SeedRefreshToken(t, e.pool, "rt3", "b1", "fam3", time.Hour, false)

	wantStatus(t, e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)

	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'b1' AND revoked_at IS NULL`); n != 1 {
		t.Fatalf("the refresh token of another account changed")
	}
	if revokedAt(e, "b1") != nil {
		t.Fatal("the revocation time of another account changed")
	}
}

// AC6, AC20: the password change ends every access token issued before it; a later one works.
func TestChangePasswordEndsTheEarlierAccessTokens(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	old := e.token("a1")
	wantStatus(t, e.as(old, http.MethodGet, "/api/app/me", nil), 200)

	wantStatus(t, e.as(old, http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)

	wantError(t, e.as(old, http.MethodGet, "/api/app/me", nil), 401, "UnauthorizedError", "")
	time.Sleep(10 * time.Millisecond)
	wantStatus(t, e.as(e.token("a1"), http.MethodGet, "/api/app/me", nil), 200)
}

// BR3: the revocation time is written in the transaction of the change, from the Postgres clock.
func TestChangePasswordStampsTheRevocationTime(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	if revokedAt(e, "a1") != nil {
		t.Fatal("setup: the revocation time is set")
	}

	wantStatus(t, e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)

	at := revokedAt(e, "a1")
	if at == nil || time.Since(*at) > time.Minute || time.Until(*at) > time.Minute {
		t.Fatalf("sessions_revoked_at = %v, want a time of now", at)
	}
}

func TestChangePasswordWithAWrongCurrentPasswordChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	before := hashOf(e, "a1")
	dbtest.SeedRefreshToken(t, e.pool, "rt1", "a1", "fam1", time.Hour, false)

	rec := e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": "WrongPass1!", "new_password": "NewPassword2@"})

	wantError(t, rec, 401, "UnauthorizedError", "")
	if decode(t, rec)["message"] != "Current password is incorrect" {
		t.Fatalf("message = %v", decode(t, rec)["message"])
	}
	if hashOf(e, "a1") != before {
		t.Fatal("the hash changed")
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'a1' AND revoked_at IS NULL`); n != 1 {
		t.Fatal("a refresh token was revoked")
	}
	if revokedAt(e, "a1") != nil {
		t.Fatal("the revocation time was written")
	}
	if len(e.activities()) != 0 {
		t.Fatal("a refused change wrote an activity entry")
	}
}

// SR-AC10: a wrong current password answers 401 PASSWORD_INCORRECT, and the same token answers a later call. The token
// names a real family (an empty family always counts as live, CODE r1 H), and the family keeps its session and its live
// refresh row.
func TestSRAC10_ChangePasswordWithAWrongCurrentPasswordAnswersPasswordIncorrect(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	e.seedSession("a1", "famA")
	tok := e.sessionToken("a1", "famA")
	wantStatus(t, e.as(tok, http.MethodGet, "/api/app/me", nil), 200)

	rec := e.as(tok, http.MethodPatch, passwordPath, map[string]any{"current_password": "WrongPass1!", "new_password": "NewPassword2@"})

	wantError(t, rec, 401, "UnauthorizedError", "PASSWORD_INCORRECT")
	if reason, ended := e.sessionEnded("famA"); ended || e.liveRows("famA") != 1 {
		t.Fatalf("the family ended (%q) or lost its live refresh row (%d)", reason, e.liveRows("famA"))
	}
	// CODE r2 H: the only live row is the seeded row, still usable for a refresh (the auth tests prove that such a row refreshes).
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE family_id = 'famA' AND revoked_at IS NULL
		AND jti = 'rt-famA' AND expires_at > (now() AT TIME ZONE 'UTC')`); n != 1 {
		t.Fatalf("live unexpired rows of famA with the seeded JTI = %d, want 1", n)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE family_id = 'famA' AND ended_at IS NULL`); n != 1 {
		t.Fatalf("open session rows of famA = %d, want 1", n)
	}
	wantStatus(t, e.as(tok, http.MethodGet, "/api/app/me", nil), 200)
}

// SR-AC11: a token issued before the account stamp answers UNAUTHORIZED on the password change.
func TestSRAC11_ChangePasswordWithAStaleTokenAnswersUnauthorized(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	// A live token (one minute old, inside the 900 s TTL): only the stamp can refuse it (CODE r1 D).
	stale := e.token("a1", time.Now().Add(-time.Minute))
	wantStatus(t, e.as(stale, http.MethodGet, "/api/app/me", nil), 200)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = now() WHERE id = 'a1'`)

	rec := e.as(stale, http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"})

	wantError(t, rec, 401, "UnauthorizedError", "UNAUTHORIZED")
}

func TestChangePasswordRefusesABadBodyWith422(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	tok := e.token("a1")

	for _, body := range []map[string]any{
		{"current_password": "AnyPass1!", "new_password": "short"},
		{"current_password": "AnyPass1!"},
		{"new_password": "NewPassword2@"},
	} {
		wantError(t, e.as(tok, http.MethodPatch, passwordPath, body), 422, "ValidationError", "VALIDATION_ERROR")
	}
}

// ── BR23: the first-login change of the default password ─────────────────────

const defaultPassword = "Default-Pass-2026!"

// flaggedEnv is an env whose config holds the default password, with one flagged account "f1" that signs in with
// `password` (its stored hash), and a free account "p1".
func flaggedEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.d.Config.NewAccountDefaultPassword = defaultPassword
	mux := httpx.NewRouter()
	Register(mux, e.d)
	e.h = dbtest.ValidateResponses(t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
	e.account("f1")
	e.setPassword("f1")
	mustExec(t, e.pool, `UPDATE accounts SET must_change_password = true WHERE id = 'f1'`)
	e.account("p1")
	e.setPassword("p1")
	return e
}

func flagOf(e *env, id string) bool {
	e.t.Helper()
	return scanOne[bool](e.t, e.pool, `SELECT must_change_password FROM accounts WHERE id = $1`, id)
}

// E-AC36: an account with the flag is refused with 403 PASSWORD_CHANGE_REQUIRED outside the allowlist, and may
// call the allowlist routes: change password and read the own profile (which shows the flag).
func TestE_AC36_FlaggedAccountReachesOnlyTheAllowlist(t *testing.T) {
	e := flaggedEnv(t)
	tok := e.token("f1")

	// PATCH /api/app/me stands for every route outside the list: its operation documents the 403 that the
	// response validator of the test accepts (GET /api/app/me/addresses documents none).
	wantError(t, e.as(tok, http.MethodPatch, "/api/app/me", map[string]any{"first_name": "Changed"}), 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED")
	profile := objectOf(t, e.as(tok, http.MethodGet, "/api/app/me", nil))
	if got := profile["account"].(map[string]any)["must_change_password"]; got != true {
		t.Fatalf("GET /api/app/me must_change_password = %v, want true", got)
	}
	wantStatus(t, e.as(tok, http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)

	free := objectOf(t, e.as(e.token("p1"), http.MethodGet, "/api/app/me", nil))
	if got := free["account"].(map[string]any)["must_change_password"]; got != false {
		t.Fatalf("free account must_change_password = %v, want false", got)
	}
}

// E-AC41: a flagged account is refused on a mutation route, and nothing changes.
func TestE_AC41_FlaggedAccountCannotMutateAndNothingChanges(t *testing.T) {
	e := flaggedEnv(t)
	tok := e.token("f1")

	rec := e.as(tok, http.MethodPatch, "/api/app/me", map[string]any{"first_name": "Changed"})
	wantError(t, rec, 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED")
	if got := scanOne[string](t, e.pool, `SELECT first_name FROM users WHERE account_id = 'f1'`); got != "First f1" {
		t.Fatalf("first_name = %q, the refused call changed it", got)
	}
	wantError(t, e.as(tok, http.MethodPost, "/api/app/me/addresses", map[string]any{"label": "Home", "line1": "Jl. A", "city": "Jakarta"}), 403, "ForbiddenError", "PASSWORD_CHANGE_REQUIRED")
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM addresses`); n != 0 {
		t.Fatalf("%d addresses, the refused call wrote one", n)
	}
}

// E-AC37: the change clears the flag, ends the sessions, writes one log line, and the next login reaches the
// routes that were refused.
func TestE_AC37_FirstLoginChangeClearsTheFlag(t *testing.T) {
	e := flaggedEnv(t)
	dbtest.SeedRefreshToken(t, e.pool, "rt-f1", "f1", "fam-f1", time.Hour, false)
	tok := e.token("f1")

	wantStatus(t, e.as(tok, http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)

	if flagOf(e, "f1") {
		t.Fatal("the flag stays true")
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'f1' AND revoked_at IS NULL AND family_id = 'fam-f1'`); n != 0 {
		t.Fatalf("%d old refresh tokens stay live", n)
	}
	e.wantActivity("f1@example.test", "UPDATE", "password changed at first login")
	time.Sleep(10 * time.Millisecond)
	wantStatus(t, e.as(e.token("f1"), http.MethodPatch, "/api/app/me", map[string]any{"first_name": "Changed"}), 200)
}

// E-AC38: a new password that equals the default, or that breaks the policy, answers 422. The flag stays, the
// hash stays, and nothing is logged.
func TestE_AC38_RefusedNewPasswordKeepsTheFlag(t *testing.T) {
	e := flaggedEnv(t)
	before := hashOf(e, "f1")
	tok := e.token("f1")

	for name, next := range map[string]string{
		"the default password":    defaultPassword,
		"no upper case or symbol": "alllowercase1",
		"no digit":                "Password!!",
	} {
		rec := e.as(tok, http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": next})
		wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR")
		if !flagOf(e, "f1") {
			t.Fatalf("%s: the flag was cleared", name)
		}
	}
	if hashOf(e, "f1") != before {
		t.Fatal("the hash changed")
	}
	if len(e.activities()) != 0 {
		t.Fatalf("a refused change wrote %v", e.activities())
	}
}

// BR11: the policy is the same function for every account, not only a flagged one.
func TestChangePasswordAppliesThePolicyToEveryAccount(t *testing.T) {
	e := flaggedEnv(t)
	before := hashOf(e, "p1")
	rec := e.as(e.token("p1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "alllowercase1"})
	wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR")
	if hashOf(e, "p1") != before {
		t.Fatal("the hash changed")
	}
	// A free account that changes the password keeps the plain log line.
	wantStatus(t, e.as(e.token("p1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)
	e.wantActivity("p1@example.test", "UPDATE", "Changed account password")
}

// L381: a password change waits on the account session lock. The held lock stands for a refresh or a logout that
// runs at the same time; the change starts after it commits, so the revocation covers every token it made.
func TestChangePasswordWaitsOnTheAccountSessionLock(t *testing.T) {
	e := flaggedEnv(t)
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(7302001, hashtext('f1'))`); err != nil {
		t.Fatal(err)
	}

	done := make(chan int, 1)
	go func() {
		done <- e.as(e.token("f1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}).Code
	}()
	select {
	case code := <-done:
		t.Fatalf("the change finished (%d) while another transaction held the session lock", code)
	case <-time.After(300 * time.Millisecond):
	}
	if !flagOf(e, "f1") {
		t.Fatal("the flag cleared before the lock was free")
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 200 {
			t.Fatalf("status = %d after the lock was free", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the change never finished after the lock was free")
	}
	if flagOf(e, "f1") {
		t.Fatal("the flag stays true")
	}
}

// AC77 password part (BR37): the first-login change ends the password period together with the flag, so the
// deadline job does not lock the account later. A refused change keeps the period.
func TestAC77_PasswordChangeEndsThePasswordPeriod(t *testing.T) {
	e := flaggedEnv(t)
	mustExec(t, e.pool, `UPDATE accounts SET default_password_since = now() - interval '5 days' WHERE id = 'f1'`)
	periodSet := func() bool {
		return scanOne[bool](t, e.pool, `SELECT default_password_since IS NOT NULL FROM accounts WHERE id = 'f1'`)
	}

	wantStatus(t, e.as(e.token("f1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": defaultPassword}), 422)
	if !periodSet() || !flagOf(e, "f1") {
		t.Fatal("a refused change ended the period or cleared the flag")
	}

	wantStatus(t, e.as(e.token("f1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 200)
	if periodSet() || flagOf(e, "f1") {
		t.Fatalf("after the change: period set = %v, flag = %v; want neither", periodSet(), flagOf(e, "f1"))
	}
	locked, err := accountadmin.LockForDeadline(t.Context(), e.pool, "f1", time.Now().AddDate(0, 0, 1))
	if err != nil || locked {
		t.Fatalf("LockForDeadline after the change = %v, %v; want false", locked, err)
	}
}

func TestChangePasswordNeedsAToken(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.do(http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 401, "UnauthorizedError", "")
}
