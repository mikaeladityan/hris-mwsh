package auth_test

import (
	"strings"
	"testing"
	"time"
)

// R1 s5-F1, s39-F1, SP-BR6: the grace path serves only a live session. Inside the 60 s window, with the right
// attemptId, a session that a remote end, a logout, or a reset ended answers its end reason and no refresh token.
// The `keepRows` cases end the session row only and leave the replacement refresh row live: the session check, not the
// state of the refresh rows, must refuse the grace (R2 r2-01-F1).
func TestS39_GraceNeverServesAnEndedSession(t *testing.T) {
	cases := []struct {
		name, reason, code string
		keepRows           bool
	}{
		{"remote end", "REMOTE", "SESSION_REMOTE_ENDED", false},
		{"logout", "LOGOUT", "SESSION_ENDED", false},
		{"admin reset", "ADMIN_RESET", "SESSION_ENDED", false},
		{"remote end, replacement row still live", "REMOTE", "SESSION_REMOTE_ENDED", true},
		{"logout, replacement row still live", "LOGOUT", "SESSION_ENDED", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRotated(t)
			e := r.e
			mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = $2, end_reason = $3 WHERE family_id = $1`, r.fam, r.at.Add(10*time.Second), c.reason)
			if !c.keepRows {
				mustExec(t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = $1 AND revoked_at IS NULL`, r.fam)
			}
			e.clk.set(r.at.Add(30 * time.Second))

			rec := e.refresh(r.t1, attemptX)

			wantError(t, rec, 401, "UnauthorizedError", c.code, "")
			if cookie := cookieOf(rec, "REFRESH-TOKEN"); cookie != nil && cookie.Value != "" {
				t.Fatalf("the answer sets a refresh cookie: %q", cookie.Value)
			}
			if strings.Contains(rec.Body.String(), "refreshToken") {
				t.Fatalf("the answer carries a refresh token: %s", rec.Body.String())
			}
			if c.keepRows {
				if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, r.fam); n != 1 {
					t.Fatalf("live rows = %d, want 1: the refusal must not change the rows", n)
				}
			}
		})
	}
}

// R1 s39-F1, SP-AB18: the accepted replay risk. A caller that holds the old token and the attemptId gets the same
// replacement token on each retry inside the window. It opens no row and gains no new lifetime. After 60 s a
// replay is reuse and ends the session.
func TestS39_GraceReplayGivesTheSameReplacementAndOpensNoRow(t *testing.T) {
	r := newRotated(t)
	e := r.e
	rows := countTokens(t, e.pool, `family_id = $1`, r.fam)

	for _, after := range []time.Duration{10 * time.Second, 30 * time.Second, 59 * time.Second} {
		e.clk.set(r.at.Add(after))
		rec := e.refresh(r.t1, attemptX)
		if rec.Code != 200 {
			t.Fatalf("replay at %v: %d %s", after, rec.Code, rec.Body.String())
		}
		if e.jtiOf(str(t, dataOf(t, rec), "refreshToken")) != e.jtiOf(r.t2) {
			t.Fatalf("replay at %v: the answer is not the replacement T2", after)
		}
	}
	if n := countTokens(t, e.pool, `family_id = $1`, r.fam); n != rows {
		t.Fatalf("refresh rows = %d, want %d: a replay opened a row", n, rows)
	}

	e.clk.set(r.at.Add(61 * time.Second))
	rec := e.refresh(r.t1, attemptX)
	wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "")
	wantSessionEnded(t, e, r.fam, "REUSE")
	// R1 s42-F1: the request that triggers reuse gets no replacement token and no cookie.
	if c := cookieOf(rec, "REFRESH-TOKEN"); c != nil && c.Value != "" {
		t.Fatalf("the reuse answer sets a refresh cookie: %q", c.Value)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, r.fam); n != 0 {
		t.Fatalf("live rows = %d after reuse, want 0", n)
	}
}
