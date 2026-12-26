package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
)

// Decision time of a refresh (plan 2026-12-26-session-persistence-retro-defects T8; docs/modules/auth/README.md SR-BR2,
// SR-AC3 to SR-AC5). A refresh reads the Postgres clock once under the account lock. The tests replace that read with a
// time that is unlike the host clock and unlike the database clock: every instant lives about one hour ahead of now.

// srBase is the login instant of an SR test. It is ms-aligned and ahead of the real clock, so an access token that a
// refresh issues at a decision time after it is still unexpired for the real clock.
func srBase() time.Time { return nowMS().Add(time.Hour) }

// refreshAt sets the decision time and the host clock of the next refresh and sends it.
func (e *env) refreshAt(refreshToken, attemptID string, decision, host time.Time) *httptest.ResponseRecorder {
	e.t.Helper()
	e.dec.set(decision)
	e.clk.set(host)
	return e.refresh(refreshToken, attemptID)
}

func (e *env) rotateAtDecision(refreshToken, attemptID string, decision, host time.Time) string {
	e.t.Helper()
	rec := e.refreshAt(refreshToken, attemptID, decision, host)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("rotate at decision %v: %d %s", decision, rec.Code, rec.Body.String())
	}
	return str(e.t, dataOf(e.t, rec), "refreshToken")
}

func (e *env) revokedAt(refreshToken string) time.Time {
	e.t.Helper()
	return scanOne[time.Time](e.t, e.pool, `SELECT revoked_at FROM refresh_tokens WHERE jti = $1`, e.jtiOf(refreshToken)).UTC()
}

func (e *env) rowTimes(refreshToken string) (created, expires time.Time) {
	e.t.Helper()
	jti := e.jtiOf(refreshToken)
	created = scanOne[time.Time](e.t, e.pool, `SELECT created_at FROM refresh_tokens WHERE jti = $1`, jti).UTC()
	expires = scanOne[time.Time](e.t, e.pool, `SELECT expires_at FROM refresh_tokens WHERE jti = $1`, jti).UTC()
	return created, expires
}

func (e *env) issuedAtOf(rec *httptest.ResponseRecorder) time.Time {
	e.t.Helper()
	claims, err := e.tokens.DecryptAccess(str(e.t, dataOf(e.t, rec), "accessToken"))
	if err != nil || claims.IssuedAt == nil {
		e.t.Fatalf("access token: %v, iat = %v", err, claims.IssuedAt)
	}
	return claims.IssuedAt.UTC()
}

func wantTime(t *testing.T, what string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) {
		t.Fatalf("%s = %s, want %s", what, got.UTC().Format(time.RFC3339Nano), want.UTC().Format(time.RFC3339Nano))
	}
}

// srRotated logs in at base and rotates T1 to T2 with attempt X at decision time D, on a host clock that is 2 s behind.
func srRotated(t *testing.T) (e *env, fam, t1, t2 string, d time.Time) {
	t.Helper()
	e = newEnv(t)
	base := srBase()
	t1 = str(t, e.liveSession("acc", base), "refreshToken")
	fam = e.familyOf(t1)
	d = base.Add(time.Hour)
	t2 = e.rotateAtDecision(t1, attemptX, d, d.Add(-2*time.Second))
	return e, fam, t1, t2, d
}

// SR-AC3: the host clock was 2 s behind Postgres at the rotation. The grace compares decision times, so 59.5 s after the
// rotation is inside the window even on a host with the correct clock.
func TestSRAC3_GraceComparesDecisionTimesNotTheHostClock(t *testing.T) {
	e, _, t1, t2, d := srRotated(t)
	at := d.Add(59*time.Second + 500*time.Millisecond)

	rec := e.refreshAt(t1, attemptX, at, at)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if e.jtiOf(str(t, dataOf(t, rec), "refreshToken")) != e.jtiOf(t2) {
		t.Fatal("the grace answer is not the replacement T2")
	}
}

// SR-AC4: 60.001 s after the rotation the grace is over, whatever the host clock says.
func TestSRAC4_ReuseJustAfterTheGraceWindow(t *testing.T) {
	e, fam, t1, _, d := srRotated(t)
	at := d.Add(60*time.Second + time.Millisecond)

	rec := e.refreshAt(t1, attemptX, at, at)

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "")
	wantSessionEnded(t, e, fam, "REUSE")
}

// SR-AC4a: the boundary at stored precision. Clock 12:00:00.0004 rotates at decision 12:00:00.000. At 12:01:00.0004 the
// decision is 12:01:00.000: the gap is 60.000 s and the grace holds. At 12:01:00.0006 the decision is 12:01:00.001 and it ends.
func TestSRAC4a_GraceBoundaryAtStoredPrecision(t *testing.T) {
	cases := []struct {
		name     string
		host     time.Duration // the host clock after the rotation clock, relative to the minute
		decision time.Duration // the rounded decision time after the rotation
		want     int
	}{
		{"clock .0004 decides .000: 60.000 s is inside", 60*time.Second + 400*time.Microsecond, 60 * time.Second, http.StatusOK},
		{"clock .0006 decides .001: 60.001 s is reuse", 60*time.Second + 600*time.Microsecond, 60*time.Second + time.Millisecond, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			base := srBase()
			t1 := str(t, e.liveSession("acc", base), "refreshToken")
			d := base.Add(time.Hour)
			e.rotateAtDecision(t1, attemptX, d, d.Add(400*time.Microsecond))

			rec := e.refreshAt(t1, attemptX, d.Add(c.decision), d.Add(c.host))

			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.want, rec.Body.String())
			}
			if c.want != http.StatusOK {
				wantError(t, rec, 401, "UnauthorizedError", "SESSION_REUSE", "")
			}
		})
	}
}

// SR-AC5: the row and last_seen_at came from the database clock at day 10. The refresh at database day 16 is inside the
// 7-day idle limit, although the host clock is 25 hours ahead for this one refresh.
func TestSRAC5_IdleEndUsesTheDecisionTimeNotTheHostClock(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	seedBrokenLimit(t, e, "auth.session_idle_days", "7")
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = $2 WHERE jti = $1`, e.jtiOf(t1), base.Add(7*24*time.Hour))
	at := base.Add(6 * 24 * time.Hour)

	rec := e.refreshAt(t1, attemptX, at, at.Add(25*time.Hour))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
}

// SR-BR2: every time of a rotation equals the decision time (or is derived from it), not the host clock and not the
// database clock.
func TestSRBR2_RotationWritesEveryTimeFromTheDecisionTime(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	fam := e.familyOf(t1)
	seedBrokenLimit(t, e, "auth.session_idle_days", "7")
	d := base.Add(time.Hour)

	rec := e.refreshAt(t1, attemptX, d, d.Add(7*time.Second))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	t2 := str(t, dataOf(t, rec), "refreshToken")
	s := e.session(fam)
	wantTime(t, "T1 revoked_at", e.revokedAt(t1), d)
	wantTime(t, "last_seen_at", s.LastSeen, d)
	created, expires := e.rowTimes(t2)
	wantTime(t, "T2 created_at", created, d)
	wantTime(t, "T2 expires_at", expires, devicesession.EarlierOf(d.Add(7*24*time.Hour), s.Absolute))
	wantTime(t, "rotation iat", e.issuedAtOf(rec), d)
}

// SR-BR2: the `iat` of a rotation and of a grace answer is max(decision time, stamp + 1 ms), with no second clock read.
func TestSRBR2_IatIsTheLaterOfTheDecisionTimeAndTheStampPlusOneMillisecond(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	d := base.Add(time.Hour)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = $1 WHERE id = 'acc'`, d.Add(-10*time.Second))

	rot := e.refreshAt(t1, attemptX, d, d)

	if rot.Code != http.StatusOK {
		t.Fatalf("rotation: %d %s", rot.Code, rot.Body.String())
	}
	wantTime(t, "rotation iat with an earlier stamp", e.issuedAtOf(rot), d)

	g := d.Add(30 * time.Second)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = $1 WHERE id = 'acc'`, g.Add(-10*time.Second))
	grace := e.refreshAt(t1, attemptX, g, g)
	if grace.Code != http.StatusOK {
		t.Fatalf("grace: %d %s", grace.Code, grace.Body.String())
	}
	wantTime(t, "grace iat with an earlier stamp", e.issuedAtOf(grace), g)

	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = $1 WHERE id = 'acc'`, g.Add(2*time.Millisecond))
	grace = e.refreshAt(t1, attemptX, g, g)
	if grace.Code != http.StatusOK {
		t.Fatalf("grace after the stamp: %d %s", grace.Code, grace.Body.String())
	}
	wantTime(t, "grace iat with a stamp 2 ms after the decision", e.issuedAtOf(grace), g.Add(3*time.Millisecond))
}

// SR-BR2: a stamp after the decision moves the rotation `iat` to stamp + 1 ms.
func TestSRBR2_RotationIatFollowsALaterStamp(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	d := base.Add(time.Hour)
	mustExec(t, e.pool, `UPDATE accounts SET sessions_revoked_at = $1 WHERE id = 'acc'`, d.Add(5*time.Millisecond))

	rec := e.refreshAt(t1, attemptX, d, d)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	wantTime(t, "rotation iat", e.issuedAtOf(rec), d.Add(6*time.Millisecond))
}

// SR-BR2: the production read takes the Postgres clock once and rounds it to the millisecond.
func TestSRBR2_ProductionReadIsRoundedToTheMillisecond(t *testing.T) {
	e := newEnv(t)
	t1 := str(t, e.liveSession("acc", time.Now()), "refreshToken")
	fam := e.familyOf(t1)
	e.clk.set(time.Now().Add(-48 * time.Hour)) // a host clock far from the database clock must not matter
	e.prodRead.Store(true)
	dbMS := func() int64 {
		return scanOne[int64](t, e.pool, `SELECT floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint`)
	}
	before := dbMS()

	rec := e.refresh(t1, attemptX)

	after := dbMS()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	iat := e.issuedAtOf(rec)
	if iat.Nanosecond()%int(time.Millisecond) != 0 {
		t.Fatalf("iat %s is not rounded to the millisecond", iat.Format(time.RFC3339Nano))
	}
	if got := iat.UnixMilli(); got < before || got > after+1 {
		t.Fatalf("iat = %d ms, want between the database clock reads %d and %d", got, before, after+1)
	}
	if got := e.session(fam).LastSeen.UnixMilli(); got != iat.UnixMilli() {
		t.Fatalf("last_seen_at = %d ms, want the decision time %d", got, iat.UnixMilli())
	}
}
