package me

import (
	"net/http"
	"testing"
	"time"

	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// Device session routes (plan 2026-12-23-session-persistence T8; README SP-AC13 to SP-AC18, SP-AB4, SP-AB6, SP-AB9, SP-AB11).
// The 429 case (SP-AC16) is a QA black-box case: the limiter is off in test (L190).

const (
	sessionsPath = "/api/app/me/sessions"
	reauthPath   = "/api/app/me/reauth"
)

// sessionToken makes an access token of the account that names the family: the token of that device.
func (e *env) sessionToken(account, family string) string {
	e.t.Helper()
	tok, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: account, Role: "staffrole", Email: account + "@example.test", Fid: family,
	}, platformauth.IssueOptions{})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func (e *env) sessionID(family string) string {
	e.t.Helper()
	return scanOne[string](e.t, e.pool, `SELECT id FROM auth_sessions WHERE family_id = $1`, family)
}

// stepUp sets the step-up time of the session of the family, as a correct password entry at that clock instant does.
func (e *env) stepUp(family string, at time.Time) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE auth_sessions SET reauth_at = $2 WHERE family_id = $1`, family, at)
}

func (e *env) sessionEnded(family string) (reason string, ended bool) {
	e.t.Helper()
	r := scanOne[*string](e.t, e.pool, `SELECT end_reason FROM auth_sessions WHERE family_id = $1`, family)
	if r == nil {
		return "", false
	}
	return *r, true
}

func (e *env) liveRows(family string) int {
	e.t.Helper()
	return scanOne[int](e.t, e.pool, `SELECT count(*)::int FROM refresh_tokens WHERE family_id = $1 AND revoked_at IS NULL`, family)
}

// sessionsEnv has account a1 with the sessions A (current), B, and C, and account b1 with one session.
func sessionsEnv(t *testing.T) (e *env, tokenA string) {
	t.Helper()
	e = newEnv(t)
	e.account("a1")
	e.setPassword("a1")
	e.account("b1")
	for _, family := range []string{"famA", "famB", "famC"} {
		e.seedSession("a1", family)
	}
	e.seedSession("b1", "famY")
	return e, e.sessionToken("a1", "famA")
}

// ── 401 on every route ────────────────────────────────────────────────────────

func TestSessionRoutesNeedAToken(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, sessionsPath, nil},
		{http.MethodDelete, sessionsPath, nil},
		{http.MethodDelete, sessionsPath + "/00000000-0000-4000-8000-000000000001", nil},
		{http.MethodPost, reauthPath, map[string]any{"password": password}},
	} {
		wantError(t, e.do(c.method, c.path, c.body), 401, "UnauthorizedError", "")
	}
}

// ── list: SP-AC13, SP-BR8 ─────────────────────────────────────────────────────

// SP-AC13: with 3 live sessions and 1 ended for X, and 1 live session for Y, X gets 3 rows, exactly one current, and no row of Y.
func TestSPAC13_ListShowsOnlyOwnLiveSessionsWithOneCurrent(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	e.seedSession("a1", "famEnded")
	mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = now(), end_reason = 'REMOTE' WHERE family_id = 'famEnded'`)
	mustExec(t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = 'famEnded'`)
	// An absolute end in the past, and a session whose refresh rows are all gone, are not live either.
	e.seedSession("a1", "famAbsolute")
	mustExec(t, e.pool, `UPDATE auth_sessions SET started_at = now() - interval '91 days', absolute_expires_at = now() - interval '1 day' WHERE family_id = 'famAbsolute'`)
	e.seedSession("a1", "famIdle")
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = (now() AT TIME ZONE 'UTC') - interval '1 minute' WHERE family_id = 'famIdle'`)
	mustExec(t, e.pool, `UPDATE auth_sessions SET last_seen_at = now() - interval '2 hours', ip = '203.0.113.9', last_ip = '203.0.113.77' WHERE family_id = 'famB'`)
	mustExec(t, e.pool, `UPDATE auth_sessions SET last_seen_at = now() - interval '1 hour', ip = '2001:db8:85a3::8a2e:370:7334', last_ip = NULL WHERE family_id = 'famC'`)

	rec := e.as(tokenA, http.MethodGet, sessionsPath, nil)

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	items := data["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("rows = %d, want 3: %v", len(items), items)
	}
	current, ids := 0, map[string]bool{}
	for _, raw := range items {
		item := raw.(map[string]any)
		ids[item["id"].(string)] = true
		if item["current"] == true {
			current++
			if item["id"] != e.sessionID("famA") {
				t.Fatalf("the current row is %v, want famA", item["id"])
			}
		}
	}
	if current != 1 {
		t.Fatalf("current rows = %d, want exactly 1", current)
	}
	if ids[e.sessionID("famY")] {
		t.Fatal("the list holds a session of another account")
	}
	for _, family := range []string{"famEnded", "famAbsolute", "famIdle"} {
		if ids[e.sessionID(family)] {
			t.Fatalf("the list holds the session %s that is not live", family)
		}
	}
	// Sorted by last_seen_at, newest first: famA (now), famC (1 h), famB (2 h).
	want := []string{e.sessionID("famA"), e.sessionID("famC"), e.sessionID("famB")}
	for i, raw := range items {
		if raw.(map[string]any)["id"] != want[i] {
			t.Fatalf("row %d = %v, want %s", i, raw.(map[string]any)["id"], want[i])
		}
	}
	if data["step_up_valid_until"] != nil {
		t.Fatalf("step_up_valid_until = %v, want null before any password entry", data["step_up_valid_until"])
	}
}

// SP-BR8, data.md: the API shortens the IP. An IPv4 address loses its last two blocks, an IPv6 address keeps its first two groups.
func TestListShortensTheIPAddresses(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	mustExec(t, e.pool, `UPDATE auth_sessions SET ip = '203.0.113.9', last_ip = '198.51.100.4' WHERE family_id = 'famB'`)
	mustExec(t, e.pool, `UPDATE auth_sessions SET ip = '2001:db8:85a3::8a2e:370:7334', last_ip = NULL WHERE family_id = 'famC'`)

	items := objectOf(t, e.as(tokenA, http.MethodGet, sessionsPath, nil))["items"].([]any)

	byID := map[string]map[string]any{}
	for _, raw := range items {
		item := raw.(map[string]any)
		byID[item["id"].(string)] = item
	}
	b, c := byID[e.sessionID("famB")], byID[e.sessionID("famC")]
	if b["ip"] != "203.0.x.x" || b["last_ip"] != "198.51.x.x" {
		t.Fatalf("IPv4 = %v / %v, want 203.0.x.x / 198.51.x.x", b["ip"], b["last_ip"])
	}
	if c["ip"] != "2001:db8:x:x" || c["last_ip"] != nil {
		t.Fatalf("IPv6 = %v / %v, want 2001:db8:x:x / null", c["ip"], c["last_ip"])
	}
}

// The list shows when the password field is needed: after a step-up it names the end of the window.
func TestListNamesTheEndOfTheStepUpWindow(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	at := time.Now().UTC().Truncate(time.Millisecond)
	e.clk.set(at.Add(time.Minute))
	e.stepUp("famA", at)

	got := objectOf(t, e.as(tokenA, http.MethodGet, sessionsPath, nil))["step_up_valid_until"]

	if got == nil {
		t.Fatal("step_up_valid_until is null inside the window")
	}
	until, err := time.Parse(time.RFC3339Nano, got.(string))
	if err != nil || !until.Equal(at.Add(5*time.Minute)) {
		t.Fatalf("step_up_valid_until = %v (%v), want %v", got, err, at.Add(5*time.Minute))
	}
	// Past the window it is null again.
	e.clk.set(at.Add(5*time.Minute + time.Millisecond))
	if got := objectOf(t, e.as(tokenA, http.MethodGet, sessionsPath, nil))["step_up_valid_until"]; got != nil {
		t.Fatalf("step_up_valid_until = %v after the window, want null", got)
	}
}

// ── reauth: SP-BR13 ───────────────────────────────────────────────────────────

func TestReauthWithTheRightPasswordOpensTheWindow(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	// The refresh rows live one hour, so the clock stays inside it: the session is still live (SetSessionReauth).
	at := time.Now().UTC().Truncate(time.Millisecond).Add(30 * time.Minute)
	e.clk.set(at)

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": password})

	wantStatus(t, rec, 200)
	until, err := time.Parse(time.RFC3339Nano, objectOf(t, rec)["valid_until"].(string))
	if err != nil || !until.Equal(at.Add(5*time.Minute)) {
		t.Fatalf("valid_until = %v (%v), want %v", until, err, at.Add(5*time.Minute))
	}
	stored := scanOne[time.Time](t, e.pool, `SELECT reauth_at FROM auth_sessions WHERE family_id = 'famA'`)
	if !stored.Equal(at) {
		t.Fatalf("reauth_at = %v, want %v", stored, at)
	}
	if other := scanOne[*time.Time](t, e.pool, `SELECT reauth_at FROM auth_sessions WHERE family_id = 'famB'`); other != nil {
		t.Fatalf("the step-up leaked to another session: %v", other)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Step-up password check passed")
}

// SP-BR13, SP-AB8: a wrong password answers 401, sets nothing, keeps the session, and writes the failure to the log.
func TestReauthWithAWrongPasswordIs401AndKeepsTheSession(t *testing.T) {
	e, tokenA := sessionsEnv(t)

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": "WrongPass1!"})

	wantError(t, rec, 401, "UnauthorizedError", "")
	if v := scanOne[*time.Time](t, e.pool, `SELECT reauth_at FROM auth_sessions WHERE family_id = 'famA'`); v != nil {
		t.Fatalf("reauth_at = %v after a wrong password", v)
	}
	if reason, ended := e.sessionEnded("famA"); ended || e.liveRows("famA") != 1 {
		t.Fatalf("the session ended (%s) or lost its refresh row", reason)
	}
	e.wantActivity("a1@example.test", "UPDATE", "Step-up password check failed")
	// The same token still works.
	wantStatus(t, e.as(tokenA, http.MethodGet, sessionsPath, nil), 200)
}

// SR-AC10: a wrong password on the reauth answers 401 PASSWORD_INCORRECT, and the same session answers a later call.
func TestSRAC10_ReauthWithAWrongPasswordAnswersPasswordIncorrect(t *testing.T) {
	e, tokenA := sessionsEnv(t)

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": "WrongPass1!"})

	wantError(t, rec, 401, "UnauthorizedError", "PASSWORD_INCORRECT")
	wantStatus(t, e.as(tokenA, http.MethodGet, sessionsPath, nil), 200)
}

// SR-AC11: a token issued before the account stamp answers UNAUTHORIZED, not PASSWORD_INCORRECT, with the right password.
func TestSRAC11_ReauthWithAStaleTokenAnswersUnauthorized(t *testing.T) {
	e, _ := sessionsEnv(t)
	// A live token (one minute old, inside the 900 s TTL) of a live family: only the stamp can refuse it (CODE r1 D).
	stale, err := e.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: "a1", Role: "staffrole", Email: "a1@example.test", Fid: "famA",
	}, platformauth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.as(stale, http.MethodGet, sessionsPath, nil), 200)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = now() WHERE id = 'a1'`)

	wantError(t, e.as(stale, http.MethodPost, reauthPath, map[string]any{"password": password}), 401, "UnauthorizedError", "UNAUTHORIZED")
}

// SR-BR5: a session whose row is gone while the token still passes the guard keeps SESSION_ENDED (the race of the reauth).
func TestSRAC11_ReauthOfASessionWhoseRowIsGoneKeepsSessionEnded(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	mustExec(t, e.pool, `DELETE FROM auth_sessions WHERE family_id = 'famA'`)

	rec := e.as(tokenA, http.MethodPost, reauthPath, map[string]any{"password": password})

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_ENDED")
}

func TestReauthValidatesTheBody(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	for _, body := range []map[string]any{{}, {"password": ""}, {"password": string(make([]byte, 129))}} {
		wantError(t, e.as(tokenA, http.MethodPost, reauthPath, body), 422, "ValidationError", "VALIDATION_ERROR")
	}
}

// A token with no family cannot hold a step-up: the call fails closed.
func TestReauthOfATokenWithoutAFamilyFailsClosed(t *testing.T) {
	e, _ := sessionsEnv(t)

	rec := e.as(e.token("a1"), http.MethodPost, reauthPath, map[string]any{"password": password})

	wantError(t, rec, 403, "ForbiddenError", "REAUTH_REQUIRED")
}

// ── step-up on the end routes: SP-AC15, SP-AB4, SP-AB11 ──────────────────────

// SP-AC15: with no step-up the end routes answer 403 REAUTH_REQUIRED and change nothing.
func TestSPAC15_EndRoutesNeedAStepUpAndHaveNoSideEffect(t *testing.T) {
	e, tokenA := sessionsEnv(t)

	wantError(t, e.as(tokenA, http.MethodDelete, sessionsPath+"/"+e.sessionID("famB"), nil), 403, "ForbiddenError", "REAUTH_REQUIRED")
	wantError(t, e.as(tokenA, http.MethodDelete, sessionsPath, nil), 403, "ForbiddenError", "REAUTH_REQUIRED")

	for _, family := range []string{"famA", "famB", "famC"} {
		if _, ended := e.sessionEnded(family); ended || e.liveRows(family) != 1 {
			t.Fatalf("session %s changed without a step-up", family)
		}
	}
	if len(e.activities()) != 0 {
		t.Fatalf("a refused call wrote %v", e.activities())
	}
}

// SP-AC15 (boundary): after a correct entry at 10:00:00 the end works at 10:05:00 and fails at 10:05:01.
func TestSPAC15_TheStepUpWindowIsFiveMinutesInclusive(t *testing.T) {
	cases := []struct {
		name  string
		after time.Duration
		want  int
	}{
		{"at 10:04:59", 4*time.Minute + 59*time.Second, 200},
		{"at exactly 10:05:00", 5 * time.Minute, 200},
		{"at 10:05:00.001", 5*time.Minute + time.Millisecond, 403},
		{"at 10:05:01", 5*time.Minute + time.Second, 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, tokenA := sessionsEnv(t)
			// The refresh rows live one hour, so the clock stays inside it: the sessions are still live at the end.
			start := time.Now().UTC().Truncate(time.Millisecond)
			e.stepUp("famA", start)
			e.clk.set(start.Add(c.after))

			rec := e.as(tokenA, http.MethodDelete, sessionsPath+"/"+e.sessionID("famB"), nil)

			wantStatus(t, rec, c.want)
			if c.want == 403 {
				wantError(t, rec, 403, "ForbiddenError", "REAUTH_REQUIRED")
				if _, ended := e.sessionEnded("famB"); ended {
					t.Fatal("the session ended on a refused call")
				}
			}
		})
	}
}

// The step-up belongs to the session of the token: the step-up of another device of the same account does not count.
func TestTheStepUpOfAnotherDeviceDoesNotCount(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	e.stepUp("famB", time.Now().UTC())

	wantError(t, e.as(tokenA, http.MethodDelete, sessionsPath+"/"+e.sessionID("famC"), nil), 403, "ForbiddenError", "REAUTH_REQUIRED")
}

// ── end one: SP-AC14, SP-AB6 ──────────────────────────────────────────────────

func TestEndOneSessionEndsItWithRemote(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	tokenB := e.sessionToken("a1", "famB")
	e.stepUp("famA", time.Now().UTC().Add(time.Second))
	wantStatus(t, e.as(tokenB, http.MethodGet, "/api/app/me", nil), 200)

	rec := e.as(tokenA, http.MethodDelete, sessionsPath+"/"+e.sessionID("famB"), nil)

	wantStatus(t, rec, 200)
	if got := objectOf(t, rec); got["ok"] != true {
		t.Fatalf("data = %v, want ok true", got)
	}
	if reason, ended := e.sessionEnded("famB"); !ended || reason != "REMOTE" {
		t.Fatalf("famB end_reason = %q, ended = %v, want REMOTE", reason, ended)
	}
	if e.liveRows("famB") != 0 {
		t.Fatal("the refresh rows of the ended session stay live")
	}
	// The ended device loses its access token at once, and the other sessions stay.
	wantError(t, e.as(tokenB, http.MethodGet, "/api/app/me", nil), 401, "UnauthorizedError", "")
	for _, family := range []string{"famA", "famC", "famY"} {
		if _, ended := e.sessionEnded(family); ended || e.liveRows(family) != 1 {
			t.Fatalf("session %s changed", family)
		}
	}
	e.wantActivity("a1@example.test", "LOGOUT", "Session ended from another device: Perangkat uji")
	// A second call for the same id is 404: it has ended.
	wantError(t, e.as(tokenA, http.MethodDelete, sessionsPath+"/"+e.sessionID("famB"), nil), 404, "NotFoundError", "")
}

// SP-AC14, SP-AB6: the id of a session of another account answers 404, and the session stays live. So do an unknown id, an
// ended session, and the current session (it ends through logout). The answer is the same, so the id is no oracle.
func TestSPAC14_EndingASessionThatIsNotAnOtherOwnLiveSessionIs404(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	e.seedSession("a1", "famEnded")
	mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = now(), end_reason = 'REMOTE' WHERE family_id = 'famEnded'`)
	mustExec(t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = 'famEnded'`)
	e.stepUp("famA", time.Now().UTC().Add(time.Second))

	for name, id := range map[string]string{
		"a session of another account": e.sessionID("famY"),
		"an unknown id":                "00000000-0000-4000-8000-0000000000ff",
		"an ended session":             e.sessionID("famEnded"),
		"the current session":          e.sessionID("famA"),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.as(tokenA, http.MethodDelete, sessionsPath+"/"+id, nil), 404, "NotFoundError", "")
		})
	}
	if _, ended := e.sessionEnded("famY"); ended || e.liveRows("famY") != 1 {
		t.Fatal("the session of another account ended")
	}
	if _, ended := e.sessionEnded("famA"); ended || e.liveRows("famA") != 1 {
		t.Fatal("the current session ended")
	}
	wantError(t, e.as(tokenA, http.MethodDelete, sessionsPath+"/not-a-guid", nil), 422, "ValidationError", "VALIDATION_ERROR")
}

// ── end all others ────────────────────────────────────────────────────────────

func TestEndOtherSessionsKeepsTheCurrentOne(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	e.seedSession("a1", "famEnded")
	mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = now(), end_reason = 'LOGOUT' WHERE family_id = 'famEnded'`)
	mustExec(t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = 'famEnded'`)
	e.stepUp("famA", time.Now().UTC().Add(time.Second))

	rec := e.as(tokenA, http.MethodDelete, sessionsPath, nil)

	wantStatus(t, rec, 200)
	if got := objectOf(t, rec)["ended"]; got != float64(2) {
		t.Fatalf("ended = %v, want 2 (famB and famC; famEnded had ended)", got)
	}
	for _, family := range []string{"famB", "famC"} {
		if reason, ended := e.sessionEnded(family); !ended || reason != "REMOTE" || e.liveRows(family) != 0 {
			t.Fatalf("session %s: end_reason = %q, ended = %v, live rows = %d", family, reason, ended, e.liveRows(family))
		}
	}
	if reason, _ := e.sessionEnded("famEnded"); reason != "LOGOUT" {
		t.Fatalf("an old end reason was overwritten: %q", reason)
	}
	if _, ended := e.sessionEnded("famA"); ended || e.liveRows("famA") != 1 {
		t.Fatal("the current session ended")
	}
	if _, ended := e.sessionEnded("famY"); ended || e.liveRows("famY") != 1 {
		t.Fatal("the session of another account ended")
	}
	e.wantActivity("a1@example.test", "LOGOUT", "Ended all other sessions: 2")
	// Nothing is left to end: the answer is 200 with 0.
	if got := objectOf(t, e.as(tokenA, http.MethodDelete, sessionsPath, nil))["ended"]; got != float64(0) {
		t.Fatalf("second call ended = %v, want 0", got)
	}
}

// ── SP-AC17: self-service routes never need a step-up ────────────────────────

func TestSPAC17_OtherRoutesNeedNoStepUp(t *testing.T) {
	e, tokenA := sessionsEnv(t)
	e.clk.set(time.Now().UTC().Add(24 * time.Hour)) // far from any step-up: the session is "old"

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/app/me"},
		{http.MethodGet, sessionsPath},
		{http.MethodGet, "/api/app/me/notifications"},
		{http.MethodGet, "/api/app/me/addresses"},
		{http.MethodGet, "/api/app/me/schedule"},
	} {
		rec := e.as(tokenA, c.method, c.path, nil)
		if rec.Code == http.StatusForbidden {
			t.Fatalf("%s %s = 403: %s", c.method, c.path, rec.Body.String())
		}
	}
}

// ── act-as start needs a step-up too (SP-BR13, Q4) ───────────────────────────

func TestSPBR13_ActAsStartNeedsAStepUp(t *testing.T) {
	e := newEnv(t)
	actAsFixture(e)
	budi := aid("budi")
	e.seedSession(budi, "famBudi")
	token := e.sessionToken(budi, "famBudi")
	body := map[string]any{"target_account_id": aid("sari")}

	rec := e.as(token, http.MethodPost, actAsPath+"/session", body)

	wantError(t, rec, 403, "ForbiddenError", "REAUTH_REQUIRED")
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities`); n != 0 {
		t.Fatalf("a refused start wrote %d activity entries", n)
	}
	e.stepUp("famBudi", time.Now().UTC().Add(time.Second))
	wantStatus(t, e.as(token, http.MethodPost, actAsPath+"/session", body), 201)
}
