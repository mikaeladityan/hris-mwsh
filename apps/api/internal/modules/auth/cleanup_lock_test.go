package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
)

// R2 r2-00-F1: the count of ended sessions holds only what committed. A deferred trigger fails the commit of one account
// after its update ran. That transaction rolls back, so the result must equal the sessions that are ended in the table.
func TestS3_CleanupCountsOnlyCommittedEnds(t *testing.T) {
	e := newEnv(t)
	run := runTime()
	for _, id := range []string{"acc-a", "acc-b"} {
		rt := str(t, e.liveSession(id, run), "refreshToken")
		mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = $2 WHERE family_id = $1`, e.familyOf(rt), run.Add(-day))
	}
	mustExec(t, e.pool, `CREATE OR REPLACE FUNCTION fail_commit_of_acc_b() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'commit refused for the test'; END $$`)
	mustExec(t, e.pool, `CREATE CONSTRAINT TRIGGER fail_commit_of_acc_b AFTER UPDATE ON auth_sessions DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW WHEN (NEW.account_id = 'acc-b') EXECUTE FUNCTION fail_commit_of_acc_b()`)
	t.Cleanup(func() {
		mustExec(t, e.pool, `DROP TRIGGER IF EXISTS fail_commit_of_acc_b ON auth_sessions`)
		mustExec(t, e.pool, `DROP FUNCTION IF EXISTS fail_commit_of_acc_b()`)
	})

	res, err := auth.Cleanup(context.Background(), e.pool, run, retention)

	if err == nil {
		t.Fatal("the cleanup succeeded, want the commit error of acc-b")
	}
	stored := scanOne[int](t, e.pool, `SELECT count(*)::int FROM auth_sessions WHERE ended_at IS NOT NULL`)
	if res.SessionsEnded != stored {
		t.Fatalf("SessionsEnded = %d, but %d sessions are ended in the table", res.SessionsEnded, stored)
	}
}

// R1 s0-F1, s3-F1, D14: the cleanup marks an expired session ended only under the account lock that refresh takes. A
// refresh that holds the lock and renews the refresh row decides first: the cleanup waits, reads the renewed row, and
// ends nothing. Without the lock the cleanup read a stale state and ended a session that was live again.
func TestS3_CleanupWaitsForARefreshThatHoldsTheAccountLock(t *testing.T) {
	e := newEnv(t)
	run := runTime()
	rt := str(t, e.liveSession("acc-race", run), "refreshToken")
	fam := e.familyOf(rt)
	// The refresh row expired before the run: the session looks idle-expired to a reader with a stale snapshot.
	mustExec(t, e.pool, `UPDATE refresh_tokens SET expires_at = $2 WHERE family_id = $1`, fam, run.Add(-day))
	accountID := scanOne[string](t, e.pool, `SELECT account_id FROM auth_sessions WHERE family_id = $1`, fam)

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7302001, hashtext($1::text))`, accountID); err != nil {
		t.Fatal(err)
	}
	// The refresh renews the row under the lock and has not committed yet.
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET expires_at = $2 WHERE family_id = $1`, fam, run.Add(7*day)); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	var res auth.CleanupResult
	go func() {
		var err error
		res, err = auth.Cleanup(ctx, e.pool, run, retention)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the cleanup finished (%v) while a refresh held the account lock: it must wait", err)
	case <-time.After(700 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if res.SessionsEnded != 0 {
		t.Fatalf("sessions ended = %d, want 0: the refresh renewed the session", res.SessionsEnded)
	}
	if s := e.session(fam); s.Ended != nil {
		t.Fatalf("the renewed session was marked ended: %v", s.Reason)
	}
}
