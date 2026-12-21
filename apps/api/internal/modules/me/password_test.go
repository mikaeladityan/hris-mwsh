package me

import (
	"net/http"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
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

func TestChangePasswordUpdatesTheHashAndRevokesTheRefreshTokens(t *testing.T) {
	e := newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	dbtest.SeedRefreshToken(t, e.pool, "rt1", "a1", "fam1", time.Hour, false)
	dbtest.SeedRefreshToken(t, e.pool, "rt2", "a1", "fam2", time.Hour, false)
	rec := e.as(e.token("a1"), http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"})

	wantStatus(t, rec, 200)
	if got := objectOf(t, rec); got["ok"] != true {
		t.Fatalf("data = %v, want ok true", got)
	}
	if ok, err := platformauth.VerifyPassword(hashOf(e, "a1"), "NewPassword2@"); err != nil || !ok {
		t.Fatalf("the new password does not verify: %v", err)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE account_id = 'a1' AND revoked_at IS NULL`); n != 0 {
		t.Fatalf("%d refresh tokens of the account are still live", n)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Changed account password")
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

func TestChangePasswordNeedsAToken(t *testing.T) {
	e := newEnv(t)
	e.account("a1")

	wantError(t, e.do(http.MethodPatch, passwordPath, map[string]any{"current_password": password, "new_password": "NewPassword2@"}), 401, "UnauthorizedError", "")
}
