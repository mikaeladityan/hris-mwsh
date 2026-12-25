package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Device sessions (plan 2026-12-23-session-persistence T7; docs/modules/auth/README.md SP-AC and SP-AB rows). The tests
// drive the clock of the service, so every limit is checked at its exact millisecond.

const (
	// The BFF makes a random attemptId (32 lower-case hexadecimal characters) for each refresh attempt.
	attemptX = "00112233445566778899aabbccddeeff"
	attemptY = "ffeeddccbbaa99887766554433221100"
	attemptZ = "0f1e2d3c4b5a69788796a5b4c3d2e1f0"
)

// sessionRow is one row of auth_sessions.
type sessionRow struct {
	Started, LastSeen, Absolute time.Time
	Ended                       *time.Time
	Reason                      *string
	Label                       string
	UserAgent, IP, LastIP       *string
}

func (e *env) session(family string) sessionRow {
	e.t.Helper()
	var s sessionRow
	err := e.pool.QueryRow(e.t.Context(),
		`SELECT started_at, last_seen_at, absolute_expires_at, ended_at, end_reason, device_label, user_agent, ip, last_ip
		   FROM auth_sessions WHERE family_id = $1`, family).
		Scan(&s.Started, &s.LastSeen, &s.Absolute, &s.Ended, &s.Reason, &s.Label, &s.UserAgent, &s.IP, &s.LastIP)
	if err != nil {
		e.t.Fatalf("session of family %s: %v", family, err)
	}
	return s
}

func (e *env) familyOf(refreshToken string) string {
	e.t.Helper()
	claims, err := e.tokens.DecryptRefresh(refreshToken)
	if err != nil {
		e.t.Fatalf("refresh token: %v", err)
	}
	return claims.FID
}

func (e *env) jtiOf(refreshToken string) string {
	e.t.Helper()
	claims, err := e.tokens.ReadRefresh(refreshToken)
	if err != nil {
		e.t.Fatalf("refresh token: %v", err)
	}
	return claims.JTI
}

func (e *env) refresh(refreshToken, attemptID string, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	body := map[string]string{"refreshToken": refreshToken}
	if attemptID != "" {
		body["attemptId"] = attemptID
	}
	return e.post("/api/auth/refresh", body, opts...)
}

// rotate refreshes at the clock instant `at` and returns the new refresh token. It fails the test unless the answer is 200.
func (e *env) rotate(refreshToken, attemptID string, at time.Time) string {
	e.t.Helper()
	e.clk.set(at)
	rec := e.refresh(refreshToken, attemptID)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("rotate at %v: %d %s", at, rec.Code, rec.Body.String())
	}
	return str(e.t, dataOf(e.t, rec), "refreshToken")
}

// liveSession signs in at the clock instant `at` and returns the login answer.
func (e *env) liveSession(id string, at time.Time) map[string]any {
	e.t.Helper()
	email := e.account(id)
	e.clk.set(at)
	return e.login(email)
}

func (e *env) setSessionTimes(family string, started, absolute time.Time) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE auth_sessions SET started_at = $2, absolute_expires_at = $3 WHERE family_id = $1`, family, started, absolute)
}

// extendLiveRows makes the live refresh rows of the family expire at `to`: it stands for a person who used the app on
// every day up to now, so the idle limit has not passed (the idle limit is the expiry of the live row).
func (e *env) extendLiveRows(family string, to time.Time) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE refresh_tokens SET expires_at = $2 WHERE family_id = $1 AND revoked_at IS NULL`, family, to.UTC())
}

func (e *env) liveRowExpiry(family string) time.Time {
	e.t.Helper()
	return scanOne[time.Time](e.t, e.pool, `SELECT expires_at FROM refresh_tokens WHERE family_id = $1 AND revoked_at IS NULL`, family)
}

func ms(t time.Time) time.Time { return t.UTC().Truncate(time.Millisecond) }

func nowMS() time.Time { return ms(time.Now()) }

func sameInstant(a, b time.Time) bool {
	return a.UTC().Truncate(time.Millisecond).Equal(b.UTC().Truncate(time.Millisecond))
}

func wantSessionEnded(t *testing.T, e *env, family, reason string) {
	t.Helper()
	s := e.session(family)
	if s.Ended == nil || s.Reason == nil || *s.Reason != reason {
		t.Fatalf("session of %s: ended_at = %v, end_reason = %v, want %s", family, s.Ended, s.Reason, reason)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, family); n != 0 {
		t.Fatalf("%d live refresh rows remain after the session ended with %s", n, reason)
	}
}

// SP-BR7: a password sign-in writes one device session row with the absolute end, the label, and the caller.
func TestSPBR7_LoginOpensOneDeviceSession(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	base := nowMS()
	e.clk.set(base)
	ua := "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36"

	s := e.login(email, withHeader("X-Client-User-Agent", ua), withIP("203.0.113.9"))

	fam := e.familyOf(str(t, s, "refreshToken"))
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'acc'`); n != 1 {
		t.Fatalf("session rows = %d, want 1", n)
	}
	row := e.session(fam)
	if !sameInstant(row.Started, base) || !sameInstant(row.LastSeen, base) || !sameInstant(row.Absolute, base.Add(90*24*time.Hour)) {
		t.Fatalf("times = %v %v %v, want %v and +90d", row.Started, row.LastSeen, row.Absolute, base)
	}
	if row.Label != "Chrome di Android" || row.UserAgent == nil || *row.UserAgent != ua || row.IP == nil || *row.IP != "203.0.113.9" || row.LastIP == nil || *row.LastIP != "203.0.113.9" {
		t.Fatalf("label = %q, ua = %v, ip = %v, last_ip = %v", row.Label, row.UserAgent, row.IP, row.LastIP)
	}
	if row.Ended != nil || row.Reason != nil {
		t.Fatalf("a new session is ended: %v %v", row.Ended, row.Reason)
	}
	// Default limits with no Settings value: the refresh token lives 7 days, the session 90 days (SP-AC4, SP-BR2).
	if s["refreshTokenExpiresIn"] != float64(7*24*3600) || s["sessionExpiresIn"] != float64(90*24*3600) || s["accessTokenExpiresIn"] != float64(900) {
		t.Fatalf("expires = %v / %v / %v", s["refreshTokenExpiresIn"], s["sessionExpiresIn"], s["accessTokenExpiresIn"])
	}
	if !sameInstant(e.liveRowExpiry(fam), base.Add(7*24*time.Hour)) {
		t.Fatalf("refresh row expires at %v, want base+7d", e.liveRowExpiry(fam))
	}
}

// SP-BR7: a request without the forwarded user agent stores the header User-Agent of the HTTP client.
func TestSPBR7_LoginFallsBackToTheUserAgentHeader(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	s := e.login(email)
	row := e.session(e.familyOf(str(t, s, "refreshToken")))
	if row.UserAgent == nil || *row.UserAgent != userAgent || row.Label != "Perangkat tidak dikenal" {
		t.Fatalf("ua = %v, label = %q", row.UserAgent, row.Label)
	}
}

// SP-AC1: a refresh near the absolute end issues a refresh token that expires at the absolute end, not at now + 7 days.
func TestSPAC1_RefreshTokenExpiryIsTheEarlierOfIdleAndAbsolute(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	s := e.liveSession("acc", base)
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)
	abs := base.Add(5 * 24 * time.Hour)
	e.setSessionTimes(fam, base.Add(-85*24*time.Hour), abs)
	e.extendLiveRows(fam, base.Add(24*time.Hour))

	rec := e.refresh(rt, attemptX)

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	if got := e.liveRowExpiry(fam); !sameInstant(got, abs) {
		t.Fatalf("new refresh row expires at %v, want the absolute end %v", got, abs)
	}
	if data["refreshTokenExpiresIn"] != float64(5*24*3600) || data["sessionExpiresIn"] != float64(5*24*3600) || data["accessTokenExpiresIn"] != float64(900) {
		t.Fatalf("expires = %v / %v / %v", data["refreshTokenExpiresIn"], data["sessionExpiresIn"], data["accessTokenExpiresIn"])
	}
	claims, err := e.tokens.DecryptRefresh(str(t, data, "refreshToken"))
	if err != nil || !sameInstant(claims.ExpiresAt, abs) {
		t.Fatalf("the exp inside the refresh token = %v (%v), want %v", claims.ExpiresAt, err, abs)
	}
	if !sameInstant(e.session(fam).LastSeen, base) {
		t.Fatalf("last_seen_at = %v, want the refresh time %v", e.session(fam).LastSeen, base)
	}
}

// SP-AC2, SP-AB10: an access token never outlives the absolute end.
func TestSPAC2_AccessTokenNeverOutlivesTheAbsoluteEnd(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	s := e.liveSession("acc", base)
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)
	abs := base.Add(10 * time.Minute)
	e.setSessionTimes(fam, abs.Add(-90*24*time.Hour), abs)
	e.extendLiveRows(fam, base.Add(time.Hour))

	rec := e.refresh(rt, attemptX)

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	access, err := e.tokens.DecryptAccess(str(t, data, "accessToken"))
	if err != nil || access.ExpiresAt == nil || !sameInstant(*access.ExpiresAt, abs) {
		t.Fatalf("access exp = %v (%v), want the absolute end %v, not issue time + 15 min", access.ExpiresAt, err, abs)
	}
	if n, ok := data["accessTokenExpiresIn"].(float64); !ok || n > 600 || n < 590 {
		t.Fatalf("accessTokenExpiresIn = %v, want about 600", data["accessTokenExpiresIn"])
	}
}

// SP-AC3: a refresh after the absolute end answers 401 SESSION_ABSOLUTE_EXPIRED, ends the session, and opens no row.
func TestSPAC3_RefreshAfterTheAbsoluteEndIsRefused(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	s := e.liveSession("acc", base)
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)
	abs := base.Add(2 * time.Hour)
	e.setSessionTimes(fam, abs.Add(-90*24*time.Hour), abs)
	e.extendLiveRows(fam, abs.Add(24*time.Hour))
	rows := countTokens(t, e.pool, `family_id = $1`, fam)
	e.clk.set(abs.Add(time.Millisecond))

	rec := e.refresh(rt, attemptX)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_ABSOLUTE_EXPIRED", "")
	wantSessionEnded(t, e, fam, "ABSOLUTE")
	if n := countTokens(t, e.pool, `family_id = $1`, fam); n != rows {
		t.Fatalf("refresh rows = %d, want %d: the refusal opened a row", n, rows)
	}
	// The end holds for every later token of the session: nothing is forgiven after an end.
	wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", "SESSION_ABSOLUTE_EXPIRED", "")
}

// SP-AC3 (boundary): one millisecond before the absolute end the refresh still works.
func TestSPAC3_RefreshOneMillisecondBeforeTheAbsoluteEndWorks(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	s := e.liveSession("acc", base)
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)
	abs := base.Add(2 * time.Hour)
	e.setSessionTimes(fam, abs.Add(-90*24*time.Hour), abs)
	e.extendLiveRows(fam, abs.Add(24*time.Hour))
	e.clk.set(abs.Add(-time.Millisecond))

	if rec := e.refresh(rt, attemptX); rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
}

// SP-AC4, SP-BR1: a person who does not refresh for 7 days is signed out; the reply names the reason.
func TestSPAC4_RefreshAfterTheIdleLimitIsRefused(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	s := e.liveSession("acc", base)
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)
	idleEnd := base.Add(7 * 24 * time.Hour)
	e.clk.set(idleEnd.Add(time.Millisecond))

	rec := e.refresh(rt, attemptX)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_IDLE_EXPIRED", "Refresh token expired")
	wantSessionEnded(t, e, fam, "IDLE")
}

// SP-AC4: at day 6 the refresh works and the new refresh token lives 7 more days (the idle window slides).
func TestSPAC4_RefreshInsideTheIdleLimitSlidesTheWindow(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	s := e.liveSession("acc", base)
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)
	at := base.Add(6 * 24 * time.Hour)
	e.clk.set(at)

	rec := e.refresh(rt, attemptX)

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := e.liveRowExpiry(fam); !sameInstant(got, at.Add(7*24*time.Hour)) {
		t.Fatalf("new refresh row expires at %v, want %v", got, at.Add(7*24*time.Hour))
	}
	if data := dataOf(t, rec); data["refreshTokenExpiresIn"] != float64(7*24*3600) {
		t.Fatalf("refreshTokenExpiresIn = %v", data["refreshTokenExpiresIn"])
	}
}

// Retro s5-F1, SP-BR3: a lowered idle limit applies at the next refresh. The session signed in under 7 days (row expiry
// day 7), then the limit fell to 1 day. At day 2 the session is idle: 401 SESSION_IDLE_EXPIRED, end reason IDLE.
func TestRefreshEndsIdleSessionAfterIdleLimitLowered(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	rt := str(t, e.liveSession("acc", base), "refreshToken")
	fam := e.familyOf(rt)
	seedBrokenLimit(t, e, "auth.session_idle_days", "1")
	at := base.Add(2 * 24 * time.Hour)
	e.clk.set(at)
	rows := countTokens(t, e.pool, `family_id = $1`, fam)

	rec := e.refresh(rt, attemptX)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_IDLE_EXPIRED", "")
	wantSessionEnded(t, e, fam, "IDLE")
	if n := countTokens(t, e.pool, `family_id = $1`, fam); n != rows {
		t.Fatalf("refresh rows = %d, want %d: the refusal opened a row", n, rows)
	}
}

// The same lowered limit does not end a session that was used inside it.
func TestRefreshKeepsSessionUsedInsideTheLoweredIdleLimit(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	rt := str(t, e.liveSession("acc", base), "refreshToken")
	seedBrokenLimit(t, e, "auth.session_idle_days", "1")
	e.clk.set(base.Add(23 * time.Hour))

	if rec := e.refresh(rt, attemptX); rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
}

// Retro sp-r1-r1-s0-F1, SP-BR3: an old API rotates without a write to auth_sessions, so last_seen_at stays at day 0. The
// live row of the day-6 rotation (created_at day 6, the old 30-day expiry) is the last trusted use: a refresh on day 8 is
// 6 + 2 days after the sign-in but only 2 days after the last use, inside the 7-day idle limit.
func TestRefreshUsesTheLiveRowTimeWhenLastSeenIsStale(t *testing.T) {
	e := newEnv(t)
	base := nowMS()
	rt := str(t, e.liveSession("acc", base), "refreshToken")
	fam := e.familyOf(rt)
	day := 24 * time.Hour
	mustExec(t, e.pool, `UPDATE refresh_tokens SET created_at = $2, expires_at = $3 WHERE family_id = $1 AND revoked_at IS NULL`,
		fam, base.Add(6*day).UTC(), base.Add(36*day).UTC())
	if got := e.session(fam).LastSeen; !sameInstant(got, base) {
		t.Fatalf("last_seen_at = %v, want the sign-in time %v (stale)", got, base)
	}
	e.clk.set(base.Add(8 * day))

	rec := e.refresh(rt, attemptX)

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if s := e.session(fam); s.Ended != nil {
		t.Fatalf("the session ended with %v", s.Reason)
	}
}

// rotated is a session whose token T1 was rotated to T2 at `at` by the attempt X.
type rotated struct {
	e      *env
	fam    string
	t1, t2 string
	at     time.Time
}

func newRotated(t *testing.T) rotated {
	t.Helper()
	e := newEnv(t)
	base := nowMS()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	at := base.Add(time.Hour)
	t2 := e.rotate(t1, attemptX, at)
	return rotated{e: e, fam: e.familyOf(t1), t1: t1, t2: t2, at: at}
}

// SP-AC6, grace table row 1: T1 with the matching attemptId at 59 s answers 200 with the same replacement and opens no row.
func TestSPAC6_GraceAnswersTheSameReplacementWithoutANewRow(t *testing.T) {
	r := newRotated(t)
	e := r.e
	rows := countTokens(t, e.pool, `family_id = $1`, r.fam)
	e.clk.set(r.at.Add(59 * time.Second))

	rec := e.refresh(r.t1, attemptX)

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	if e.jtiOf(str(t, data, "refreshToken")) != e.jtiOf(r.t2) {
		t.Fatalf("the grace answer is not the replacement T2")
	}
	if n := countTokens(t, e.pool, `family_id = $1`, r.fam); n != rows {
		t.Fatalf("refresh rows = %d, want %d: the grace opened a row", n, rows)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, r.fam); n != 1 {
		t.Fatalf("live rows = %d, want 1", n)
	}
	if s := e.session(r.fam); s.Ended != nil {
		t.Fatalf("the session ended on a grace answer: %v", s.Reason)
	}
	// The answer carries a working access token and the expiry of T2 inside the refresh token.
	if _, err := e.tokens.DecryptAccess(str(t, data, "accessToken")); err != nil {
		t.Fatalf("access token: %v", err)
	}
	// The grace answer is the first retry, not the last: the replacement then refreshes normally.
	e.clk.set(r.at.Add(61 * time.Second))
	if rec := e.refresh(str(t, data, "refreshToken"), attemptZ); rec.Code != 200 {
		t.Fatalf("the replacement does not refresh: %d %s", rec.Code, rec.Body.String())
	}
}

// SP-AC7a: the grace is inclusive at exactly 60.000 s.
func TestSPAC7a_GraceIsInclusiveAtExactlySixtySeconds(t *testing.T) {
	r := newRotated(t)
	r.e.clk.set(r.at.Add(60 * time.Second))

	rec := r.e.refresh(r.t1, attemptX)

	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if r.e.jtiOf(str(t, dataOf(t, rec), "refreshToken")) != r.e.jtiOf(r.t2) {
		t.Fatal("the answer is not T2")
	}
}

// SP-AC7, grace table row 2: at 60.001 s the matching attemptId no longer helps. The session ends with REUSE, one
// activity entry and one notification exist.
func TestSPAC7_ReuseAfterTheGraceEndsTheSession(t *testing.T) {
	r := newRotated(t)
	e := r.e
	r.e.clk.set(r.at.Add(60*time.Second + time.Millisecond))

	rec := e.refresh(r.t1, attemptX)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "Refresh token reuse detected")
	wantSessionEnded(t, e, r.fam, "REUSE")
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'acc@example.test' AND activity = 'LOGOUT' AND description = 'Session ended by reuse detection'`); n != 1 {
		t.Fatalf("activity entries = %d, want 1", n)
	}
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != 1 {
		t.Fatalf("notifications = %d, want 1", n)
	}
	// The live token T2 of the revoked session no longer works either.
	wantError(t, e.refresh(r.t2, attemptZ), 401, "UnauthorizedError", "SESSION_REUSE", "")
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = 'acc'`); n != 1 {
		t.Fatalf("notifications = %d after the second refusal, want 1", n)
	}
}

// SP-AC26, SP-AB2, grace table row 3: T1 without an attemptId, or with another one, gets no grace at 10 s.
func TestSPAC26_GraceNeedsTheMatchingAttemptID(t *testing.T) {
	cases := map[string]string{"no attemptId": "", "another attemptId": attemptY}
	for name, attempt := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRotated(t)
			r.e.clk.set(r.at.Add(10 * time.Second))

			wantError(t, r.e.refresh(r.t1, attempt), 401, "UnauthorizedError", "SESSION_REUSE", "")

			wantSessionEnded(t, r.e, r.fam, "REUSE")
		})
	}
}

// SP-AC8, grace table row 4: T1 after T2 was rotated to T3 is the second-to-last token. It is reuse even at 10 s.
func TestSPAC8_TheSecondToLastTokenIsReuse(t *testing.T) {
	r := newRotated(t)
	e := r.e
	t3 := e.rotate(r.t2, attemptZ, r.at.Add(5*time.Second))
	e.clk.set(r.at.Add(10 * time.Second))

	wantError(t, e.refresh(r.t1, attemptX), 401, "UnauthorizedError", "SESSION_REUSE", "")

	wantSessionEnded(t, e, r.fam, "REUSE")
	// T3 was live; the revoke of the family ends it as well.
	wantError(t, e.refresh(t3, attemptY), 401, "UnauthorizedError", "", "")
}

// SP-AC24: the BFF lost the answer and retries with the same token at 4 s: 200. A second device that presents the
// same token 90 s later is reuse and the session ends.
func TestSPAC24_RetryAtFourSecondsWorksAndALateReplayEndsTheSession(t *testing.T) {
	r := newRotated(t)
	e := r.e
	e.clk.set(r.at.Add(4 * time.Second))
	if rec := e.refresh(r.t1, attemptX); rec.Code != 200 {
		t.Fatalf("retry at 4 s: %d %s", rec.Code, rec.Body.String())
	}
	if e.session(r.fam).Ended != nil {
		t.Fatal("the session ended after the retry")
	}

	e.clk.set(r.at.Add(90 * time.Second))
	wantError(t, e.refresh(r.t1, ""), 401, "UnauthorizedError", "SESSION_REUSE", "")
	wantSessionEnded(t, e, r.fam, "REUSE")
}

// Grace table row 5: any token of an ended session answers 401 with the end reason. The code follows the reason.
func TestGraceRow5_AnEndedSessionAnswersItsReason(t *testing.T) {
	cases := []struct{ reason, code string }{
		{"LOGOUT", "SESSION_ENDED"},
		{"IDLE", "SESSION_IDLE_EXPIRED"},
		{"ABSOLUTE", "SESSION_ABSOLUTE_EXPIRED"},
		{"REUSE", "SESSION_REUSE"},
		{"REMOTE", "SESSION_REMOTE_ENDED"},
		{"PASSWORD_CHANGED", "SESSION_PASSWORD_CHANGED"},
		{"ACCOUNT_INACTIVE", "SESSION_ENDED"},
		{"ADMIN_RESET", "SESSION_ENDED"},
	}
	for _, c := range cases {
		t.Run(c.reason, func(t *testing.T) {
			e := newEnv(t)
			rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
			fam := e.familyOf(rt)
			mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = now(), end_reason = $2 WHERE family_id = $1`, fam, c.reason)

			wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", c.code, "")
		})
	}
}

// A token whose session has no auth_sessions row (a family that the backfill skipped) is refused with SESSION_ENDED.
func TestARefreshWithoutASessionRowIsRefused(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	mustExec(t, e.pool, `DELETE FROM auth_sessions`)

	wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", "SESSION_ENDED", "")
}

// SP-AB12, grace table row 6: two parallel refreshes with T1 and the same attemptId give one rotation and the same
// replacement.
func TestSPAB12_ParallelRefreshWithTheSameAttemptGivesOneRotation(t *testing.T) {
	e := newEnv(t)
	t1 := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(t1)
	e.clk.set(nowMS().Add(time.Minute))

	recs := parallelRefresh(e, [2]string{t1, t1}, [2]string{attemptX, attemptX})

	jtis := map[string]bool{}
	for i, rec := range recs {
		if rec.Code != 200 {
			t.Fatalf("call %d: %d %s", i, rec.Code, rec.Body.String())
		}
		jtis[e.jtiOf(str(t, dataOf(t, rec), "refreshToken"))] = true
	}
	if len(jtis) != 1 {
		t.Fatalf("the two calls answered %d different replacements, want 1", len(jtis))
	}
	if n := countTokens(t, e.pool, `family_id = $1`, fam); n != 2 {
		t.Fatalf("refresh rows = %d, want 2 (one rotation)", n)
	}
	if e.session(fam).Ended != nil {
		t.Fatal("the session ended")
	}
}

// SP-AB12, grace table row 6: two parallel refreshes with T1 and different attemptId values give one rotation and a
// revoked session: only one of them is the attempt that the first call made.
func TestSPAB12_ParallelRefreshWithDifferentAttemptsRevokesTheSession(t *testing.T) {
	e := newEnv(t)
	t1 := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(t1)
	e.clk.set(nowMS().Add(time.Minute))

	recs := parallelRefresh(e, [2]string{t1, t1}, [2]string{attemptX, attemptY})

	ok, refused := 0, 0
	for _, rec := range recs {
		switch rec.Code {
		case 200:
			ok++
		case 401:
			refused++
			wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "")
		default:
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("answers: %d x 200, %d x 401, want one of each", ok, refused)
	}
	if n := countTokens(t, e.pool, `family_id = $1`, fam); n != 2 {
		t.Fatalf("refresh rows = %d, want 2 (one rotation)", n)
	}
	wantSessionEnded(t, e, fam, "REUSE")
}

func parallelRefresh(e *env, tokens, attempts [2]string) [2]*httptest.ResponseRecorder {
	var recs [2]*httptest.ResponseRecorder
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			recs[i] = e.refresh(tokens[i], attempts[i])
		}()
	}
	close(start)
	wg.Wait()
	return recs
}

// SP-BR11, SP-AC11: a suspended account ends the session on its next refresh with ACCOUNT_INACTIVE.
func TestSPBR11_RefreshOfASuspendedAccountEndsTheSession(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(rt)
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'acc'`)

	wantError(t, e.refresh(rt, attemptX), 401, "UnauthorizedError", "", "Invalid credentials")

	wantSessionEnded(t, e, fam, "ACCOUNT_INACTIVE")
}

// SP-BR20: logout ends the session row with LOGOUT in the same transaction as the revoke.
func TestSPBR20_LogoutEndsTheSessionWithLogout(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	fam := e.familyOf(rt)

	e.post("/api/auth/logout", map[string]string{"refreshToken": rt})

	wantSessionEnded(t, e, fam, "LOGOUT")
}

// A refresh that names its own family only: the session of another family of the same account stays live (SP-BR7).
func TestSPBR7_TwoSignInsMakeTwoSessions(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	a := e.login(email)
	b := e.login(email)

	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'acc' AND ended_at IS NULL`); n != 2 {
		t.Fatalf("live sessions = %d, want 2", n)
	}
	e.post("/api/auth/logout", map[string]string{"refreshToken": str(t, a, "refreshToken")})
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE account_id = 'acc' AND ended_at IS NULL`); n != 1 {
		t.Fatalf("live sessions after one logout = %d, want 1", n)
	}
	if rec := e.refresh(str(t, b, "refreshToken"), attemptX); rec.Code != 200 {
		t.Fatalf("the other session no longer refreshes: %d", rec.Code)
	}
}

// OI3: the BFF forwards the browser user agent; a refresh does not overwrite the label, and it stores the last IP.
func TestRefreshStoresTheLastIPAndKeepsTheLabel(t *testing.T) {
	e := newEnv(t)
	email := e.account("acc")
	ua := "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1"
	s := e.login(email, withHeader("X-Client-User-Agent", ua), withIP("203.0.113.9"))
	rt := str(t, s, "refreshToken")
	fam := e.familyOf(rt)

	e.refresh(rt, attemptX, withIP("198.51.100.4"), withHeader("X-Client-User-Agent", "Mozilla/5.0 (Windows NT 10.0) Chrome/126.0 Safari/537.36"))

	row := e.session(fam)
	if row.Label != "Safari di iPhone" || row.IP == nil || *row.IP != "203.0.113.9" || row.LastIP == nil || *row.LastIP != "198.51.100.4" {
		t.Fatalf("label = %q, ip = %v, last_ip = %v", row.Label, row.IP, row.LastIP)
	}
}

// The request validator refuses an attemptId that is not 32 lower-case hexadecimal characters.
func TestRefreshRefusesABadAttemptID(t *testing.T) {
	e := newEnv(t)
	rt := str(t, e.liveSession("acc", nowMS()), "refreshToken")
	for _, bad := range []string{"short", strings.Repeat("G", 32), strings.ToUpper(attemptX)} {
		wantError(t, e.refresh(rt, bad), 422, "ValidationError", "", "")
	}
}
