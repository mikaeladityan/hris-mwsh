package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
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

// SR-AC4: 60.001 s after the rotation the grace is over, whatever the host clock says. The rotation host clock is d-2 s,
// so the host at the retry is d+57 s: a gap of 59 s, which a host-clock check would answer with 200.
func TestSRAC4_ReuseJustAfterTheGraceWindow(t *testing.T) {
	e, fam, t1, _, d := srRotated(t)
	decision := d.Add(60*time.Second + time.Millisecond)
	host := d.Add(57 * time.Second)

	rec := e.refreshAt(t1, attemptX, decision, host)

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

// SR-AC5: the fixture sets created_at and last_seen_at to `base`, and expires_at to `base + 7 days`. The refresh at
// `base + 6 days` is inside the 7-day idle limit, although the host clock is 25 hours ahead for this one refresh.
func TestSRAC5_IdleEndUsesTheDecisionTimeNotTheHostClock(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	fam := e.familyOf(t1)
	seedBrokenLimit(t, e, "auth.session_idle_days", "7")
	// The fixture sets created_at and last_seen_at to `base`, and expires_at to `base + 7 days` (CODE r1 L, CODE r2 L).
	mustExec(t, e.pool, `UPDATE refresh_tokens SET created_at = $2, expires_at = $3 WHERE jti = $1`, e.jtiOf(t1), base, base.Add(7*24*time.Hour))
	mustExec(t, e.pool, `UPDATE auth_sessions SET last_seen_at = $2 WHERE family_id = $1`, fam, base)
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

// mountProduction replaces the handler of the env with the auth routes mounted through auth.Register, the production
// wiring: the decision clock is the Postgres read, and Deps.Now is `host`. The test hooks of the env do not apply.
func (e *env) mountProduction(host func() time.Time) {
	e.t.Helper()
	d := e.d
	d.Now = host
	mux := httpx.NewRouter()
	auth.Register(mux, d)
	e.h = dbtest.ValidateResponses(e.t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
}

// SR-BR2 (CODE r1 F): the production wiring takes the Postgres clock once and rounds it to the millisecond. Deps.Now is 48 h
// away from the database clock, and every stored time follows the database clock.
func TestSRBR2_ProductionWiringReadsTheDatabaseClockRoundedToTheMillisecond(t *testing.T) {
	e := newEnv(t)
	t1 := str(t, e.liveSession("acc", time.Now()), "refreshToken")
	fam := e.familyOf(t1)
	e.mountProduction(func() time.Time { return time.Now().Add(-48 * time.Hour) })
	dbMS := func() int64 {
		return scanOne[int64](t, e.pool, `SELECT floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint`)
	}
	before := dbMS()

	rec := e.refresh(t1, attemptX)

	after := dbMS()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	t2 := str(t, dataOf(t, rec), "refreshToken")
	inWindow := func(what string, got time.Time) {
		t.Helper()
		if ms := got.UnixMilli(); ms < before || ms > after+1 {
			t.Fatalf("%s = %d ms, want between the database clock reads %d and %d", what, ms, before, after+1)
		}
	}
	// The stored times come first: they name the clock that the service used.
	inWindow("last_seen_at", e.session(fam).LastSeen)
	inWindow("T1 revoked_at", e.revokedAt(t1))
	created, _ := e.rowTimes(t2)
	inWindow("T2 created_at", created)
	iat := e.issuedAtOf(rec)
	if iat.Nanosecond()%int(time.Millisecond) != 0 {
		t.Fatalf("iat %s is not rounded to the millisecond", iat.Format(time.RFC3339Nano))
	}
	inWindow("iat", iat)
	if got := e.session(fam).LastSeen.UnixMilli(); got != iat.UnixMilli() {
		t.Fatalf("last_seen_at = %d ms, want the decision time %d", got, iat.UnixMilli())
	}
}

// reads runs one refresh and returns the answer and the number of decision clock reads that it made.
func (e *env) reads(refreshToken, attemptID string, decision time.Time) (*httptest.ResponseRecorder, int64) {
	e.t.Helper()
	before := e.decides.Load()
	rec := e.refreshAt(refreshToken, attemptID, decision, decision)
	return rec, e.decides.Load() - before
}

// SR-BR2 (CODE r1 E): one refresh reads the decision clock exactly once: for a rotation, a grace retry, and each end.
func TestSRBR2_OneDecisionClockReadPerRefresh(t *testing.T) {
	cases := []struct {
		name string
		// run makes one refresh after its own setup and returns the answer and the reads of that refresh.
		run  func(t *testing.T, e *env, base time.Time, t1 string) (*httptest.ResponseRecorder, int64)
		want int
	}{
		{"rotation", func(t *testing.T, e *env, base time.Time, t1 string) (*httptest.ResponseRecorder, int64) {
			return e.reads(t1, attemptX, base.Add(time.Hour))
		}, http.StatusOK},
		{"grace retry", func(t *testing.T, e *env, base time.Time, t1 string) (*httptest.ResponseRecorder, int64) {
			d := base.Add(time.Hour)
			e.rotateAtDecision(t1, attemptX, d, d)
			return e.reads(t1, attemptX, d.Add(30*time.Second))
		}, http.StatusOK},
		{"reuse end", func(t *testing.T, e *env, base time.Time, t1 string) (*httptest.ResponseRecorder, int64) {
			d := base.Add(time.Hour)
			e.rotateAtDecision(t1, attemptX, d, d)
			return e.reads(t1, attemptX, d.Add(60*time.Second+time.Millisecond))
		}, http.StatusUnauthorized},
		{"idle end", func(t *testing.T, e *env, base time.Time, t1 string) (*httptest.ResponseRecorder, int64) {
			return e.reads(t1, attemptX, base.Add(7*24*time.Hour+time.Millisecond))
		}, http.StatusUnauthorized},
		{"absolute end", func(t *testing.T, e *env, base time.Time, t1 string) (*httptest.ResponseRecorder, int64) {
			abs := base.Add(2 * time.Hour)
			fam := e.familyOf(t1)
			e.setSessionTimes(fam, abs.Add(-90*24*time.Hour), abs)
			e.extendLiveRows(fam, abs.Add(24*time.Hour))
			return e.reads(t1, attemptX, abs.Add(time.Millisecond))
		}, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			base := srBase()
			t1 := str(t, e.liveSession("acc", base), "refreshToken")

			rec, reads := c.run(t, e, base, t1)

			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.want, rec.Body.String())
			}
			if reads != 1 {
				t.Fatalf("decision clock reads = %d, want exactly 1", reads)
			}
		})
	}
}

// SR-BR2 (CODE r1 E): the decision clock is read under the account lock. The test holds the lock, starts a refresh,
// waits until a backend waits for the lock, and shows no read before the release.
func TestSRBR2_DecisionClockIsReadAfterTheAccountLock(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	d := base.Add(time.Hour)
	e.dec.set(d)
	e.clk.set(d)
	ctx := t.Context()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reqCtx, cancelReq := context.WithCancel(ctx)
	done := make(chan *httptest.ResponseRecorder, 1)
	started := false
	// Every exit path releases the lock, cancels the request, and waits for the goroutine before the fixture cleanup.
	defer func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback of the lock transaction: %v", err)
		}
		cancelReq()
		if started {
			<-done
		}
	}()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7302001, hashtext('acc'))`); err != nil {
		t.Fatal(err)
	}
	before := e.decides.Load()
	started = true
	go func() {
		done <- e.refresh(t1, attemptX, func(r *http.Request) { *r = *r.WithContext(reqCtx) })
	}()

	deadline := time.Now().Add(10 * time.Second)
	for scanOne[int](t, e.pool, `SELECT count(*)::int FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
		AND objsubid = 2 AND classid = 7302001 AND objid = hashtext('acc')::oid
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the refresh never waited for the account lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := e.decides.Load() - before; got != 0 {
		t.Fatalf("decision clock reads while the lock was held = %d, want 0", got)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	rec := <-done
	started = false
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := e.decides.Load() - before; got != 1 {
		t.Fatalf("decision clock reads after the release = %d, want exactly 1", got)
	}
}

// SR-BR2 and SP-BR3 (CODE r1 G): the absolute end is decided by the decision time, not the host clock. A live token
// refreshes when the decision is 1 ms before the end and the host is after it; it ends when the decision is after the
// end and the host is before it.
func TestSRBR2_AbsoluteEndFollowsTheDecisionTimeNotTheHostClock(t *testing.T) {
	cases := []struct {
		name           string
		decision, host func(abs time.Time) time.Time
		want           int
	}{
		{"decision before the end, host after it",
			func(abs time.Time) time.Time { return abs.Add(-time.Millisecond) },
			func(abs time.Time) time.Time { return abs.Add(time.Hour) }, http.StatusOK},
		{"decision after the end, host before it",
			func(abs time.Time) time.Time { return abs.Add(time.Millisecond) },
			func(abs time.Time) time.Time { return abs.Add(-time.Hour) }, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			base := srBase()
			t1 := str(t, e.liveSession("acc", base), "refreshToken")
			fam := e.familyOf(t1)
			abs := base.Add(2 * time.Hour)
			e.setSessionTimes(fam, abs.Add(-90*24*time.Hour), abs)
			e.extendLiveRows(fam, abs.Add(24*time.Hour))

			rec := e.refreshAt(t1, attemptX, c.decision(abs), c.host(abs))

			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.want, rec.Body.String())
			}
			if c.want == http.StatusUnauthorized {
				wantError(t, rec, 401, "UnauthorizedError", "SESSION_ABSOLUTE_EXPIRED", "")
				wantSessionEnded(t, e, fam, "ABSOLUTE")
			}
		})
	}
}

// SR-BR3: an end that cannot write its activity entry does not commit. The account of an ended session is gone: no
// refresh route reaches this (refresh_tokens.account_id cascades), so the test runs `recordEnd` in a transaction.
func TestSRBR3_RecordEndFailsWhenTheAccountIsGoneAndWritesNoActivity(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = auth.RecordEndInTx(ctx, e.d, tx, "no-such-account", devicesession.ReasonIdle, srBase())

	if err == nil {
		t.Fatal("recordEnd returned nil for an account that is gone")
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM logging_activities`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("activity rows = %d, want 0", n)
	}
}

// SR-BR2, the 401 side of SR-AC5: the idle limit is 7 days and last_seen_at is `base + 10 days 12:00`. The decision
// time is 1 ms past the idle end, so the session is idle. The host clock is 25 hours behind, so the host clock alone
// would call the session live.
func TestSRAC5_IdleEndUsesTheDecisionTimeWhenTheHostClockIsBehind(t *testing.T) {
	e := newEnv(t)
	base := srBase()
	t1 := str(t, e.liveSession("acc", base), "refreshToken")
	fam := e.familyOf(t1)
	seedBrokenLimit(t, e, "auth.session_idle_days", "7")
	seen := base.Add(10 * 24 * time.Hour)
	mustExec(t, e.pool, `UPDATE refresh_tokens SET created_at = $2, expires_at = $3 WHERE jti = $1`, e.jtiOf(t1), seen, seen.Add(7*24*time.Hour))
	mustExec(t, e.pool, `UPDATE auth_sessions SET last_seen_at = $2, absolute_expires_at = $3 WHERE family_id = $1`, fam, seen, base.Add(90*24*time.Hour))
	decision := seen.Add(7*24*time.Hour + time.Millisecond)

	rec := e.refreshAt(t1, attemptX, decision, decision.Add(-25*time.Hour))

	wantError(t, rec, 401, "UnauthorizedError", "SESSION_IDLE_EXPIRED", "")
}
