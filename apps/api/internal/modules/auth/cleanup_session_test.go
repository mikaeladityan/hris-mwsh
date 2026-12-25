package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth/store"
)

// SP-AC22, SP-BR21, D11: the daily job deletes an ended session row 30 days after it ended. The boundary is exact:
// a row that ended exactly 30 days before the run stays, one that ended 30 days and 1 s before is gone, and a live
// session never qualifies, however old.
func TestSPAC22_CleanupDeletesAnEndedSessionThirtyDaysAfterItEnds(t *testing.T) {
	e := newEnv(t)
	run := runTime()
	families := map[string]time.Time{}
	for name, age := range map[string]time.Duration{
		"older":   30*day + time.Second,
		"exact":   30 * day,
		"younger": 29 * day,
	} {
		rt := str(t, e.liveSession("acc-"+name, run), "refreshToken")
		fam := e.familyOf(rt)
		families[fam] = run.Add(-age)
		mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = $2, end_reason = 'LOGOUT' WHERE family_id = $1`, fam, run.Add(-age))
		mustExec(t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = $1`, fam)
	}
	liveRT := str(t, e.liveSession("acc-live", run), "refreshToken")
	liveFam := e.familyOf(liveRT)
	mustExec(t, e.pool, `UPDATE auth_sessions SET started_at = $2, absolute_expires_at = $3 WHERE family_id = $1`, liveFam, run.Add(-400*day), run.Add(day))

	res := cleanup(t, e, run)

	if res.SessionsDeleted != 1 {
		t.Fatalf("sessions deleted = %d, want 1", res.SessionsDeleted)
	}
	for fam, endedAt := range families {
		want := run.Sub(endedAt) <= 30*day
		got := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE family_id = $1`, fam) == 1
		if got != want {
			t.Fatalf("session ended %v before the run: present = %v, want %v", run.Sub(endedAt), got, want)
		}
	}
	if scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE family_id = $1`, liveFam) != 1 {
		t.Fatal("a live session was deleted")
	}
}

// SP-BR21: a session that nobody refreshed again is marked ended (IDLE or ABSOLUTE) so the list never shows it. The mark
// runs before the delete of old refresh rows, so a family whose rows are past the retention is still read as idle.
func TestSPBR21_CleanupMarksSessionsNobodyRefreshedAgain(t *testing.T) {
	e := newEnv(t)
	run := runTime()

	idleRT := str(t, e.liveSession("acc-idle", run), "refreshToken")
	idleFam := e.familyOf(idleRT)
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = $2 WHERE family_id = $1`, idleFam, run.Add(-40*day))

	absRT := str(t, e.liveSession("acc-abs", run), "refreshToken")
	absFam := e.familyOf(absRT)
	mustExec(t, e.pool, `UPDATE auth_sessions SET started_at = $2, absolute_expires_at = $3 WHERE family_id = $1`, absFam, run.Add(-91*day), run.Add(-day))

	liveRT := str(t, e.liveSession("acc-live", run), "refreshToken")
	liveFam := e.familyOf(liveRT)

	res := cleanup(t, e, run)

	if res.SessionsEnded != 2 {
		t.Fatalf("sessions ended = %d, want 2", res.SessionsEnded)
	}
	wantSessionEnded(t, e, idleFam, "IDLE")
	wantSessionEnded(t, e, absFam, "ABSOLUTE")
	if s := e.session(liveFam); s.Ended != nil {
		t.Fatalf("the live session was marked: %v", s.Reason)
	}
	if n := countTokens(t, e.pool, `family_id = $1 AND revoked_at IS NULL`, liveFam); n != 1 {
		t.Fatalf("the live session has %d live rows, want 1", n)
	}
	// The refresh row of the idle session is past the retention: the job deleted it after it read it.
	if n := countTokens(t, e.pool, `family_id = $1`, idleFam); n != 0 {
		t.Fatalf("the idle family still has %d refresh rows", n)
	}
}

// Retro s0-F1, s3-F3, SP-BR21: the session retention is 30 days and does not follow the token retention. With a token
// retention of 7 days, a session that ended 8 days ago stays and one that ended 31 days ago goes.
func TestSessionRetentionIgnoresTheTokenRetention(t *testing.T) {
	e := newEnv(t)
	run := runTime()
	fams := map[string]time.Duration{}
	for name, age := range map[string]time.Duration{"eight": 8 * day, "thirtyone": 31 * day} {
		fam := e.familyOf(str(t, e.liveSession("acc-"+name, run), "refreshToken"))
		fams[fam] = age
		mustExec(t, e.pool, `UPDATE auth_sessions SET ended_at = $2, end_reason = 'LOGOUT' WHERE family_id = $1`, fam, run.Add(-age))
		mustExec(t, e.pool, `UPDATE refresh_tokens SET revoked_at = (now() AT TIME ZONE 'UTC') WHERE family_id = $1`, fam)
	}

	if _, err := auth.Cleanup(context.Background(), e.pool, run, 7); err != nil {
		t.Fatal(err)
	}

	for fam, age := range fams {
		present := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE family_id = $1`, fam) == 1
		if want := age <= 30*day; present != want {
			t.Fatalf("session ended %v ago: present = %v, want %v", age, present, want)
		}
	}
}

// Retro s3-F6, BR6: 2,500 eligible session rows go in batches of at most 1,000, and the count is the total.
func TestCleanupDeletesEndedSessionsInBatches(t *testing.T) {
	e := cleanupEnv(t)
	run := runTime()
	mustExec(t, e.pool, `INSERT INTO auth_sessions (id, account_id, family_id, started_at, last_seen_at, absolute_expires_at, device_label, ended_at, end_reason)
		SELECT 'bs' || i, 'acc', 'bf' || i, $1::timestamptz - interval '60 days', $1::timestamptz - interval '40 days',
		       $1::timestamptz + interval '30 days', 'Perangkat uji', $1::timestamptz - interval '31 days' - i * interval '1 second', 'LOGOUT'
		FROM generate_series(0, 2499) AS i`, run)

	// Retro sp-r1-r1-s0-F2: one call of the batch query stops at the batch size. A single DELETE without LIMIT
	// would remove all 2,500 rows here.
	cutoff := pgtype.Timestamptz{Time: run.Add(-auth.SessionRetentionDays * day), Valid: true}
	n, err := store.New(e.pool).DeleteEndedAuthSessions(context.Background(), store.DeleteEndedAuthSessionsParams{Cutoff: cutoff, BatchSize: auth.CleanupBatch})
	if err != nil {
		t.Fatal(err)
	}
	if n != auth.CleanupBatch {
		t.Fatalf("one batch deleted %d rows, want %d", n, auth.CleanupBatch)
	}
	if left := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE id LIKE 'bs%'`); left != 1500 {
		t.Fatalf("%d eligible sessions stay after one batch, want 1500", left)
	}

	// The job loops until no full batch remains, and its count is the total of the rest.
	res := cleanup(t, e, run)

	if res.SessionsDeleted != 1500 {
		t.Fatalf("sessions deleted by the job = %d, want the 1500 that remained", res.SessionsDeleted)
	}
	if left := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE id LIKE 'bs%'`); left != 0 {
		t.Fatalf("%d eligible sessions stay", left)
	}
}
