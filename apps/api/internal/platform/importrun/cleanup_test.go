package importrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

func countRuns(t *testing.T) int {
	t.Helper()
	var n int
	if err := dbtest.Pool(t).QueryRow(context.Background(), `SELECT count(*) FROM import_runs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func exists(t *testing.T, id string) bool {
	t.Helper()
	var ok bool
	if err := dbtest.Pool(t).QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM import_runs WHERE id = $1::uuid)`, id).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// AC14: a previewed run older than 30 minutes goes; a finished run goes after 7 days.
func TestCleanup(t *testing.T) {
	seedOwners(t)
	s, c := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)

	oldPreview := createRun(t, s, scopeA, 2, 1)
	c.now = c.now.Add(10 * time.Minute)
	freshPreview := createRun(t, s, scopeA, 2, 1)

	doneOld := doneRun(t, s, 2, 1)
	if err := s.Complete(ctx, doneOld.ID, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	failedOld := activeRun(t, s, 2, 1)
	if err := s.Fail(ctx, failedOld.ID, importrun.FailedInternal); err != nil {
		t.Fatal(err)
	}
	runningOld := activeRun(t, s, 2, 2) // active runs are never deleted by age
	queuedOld := createRun(t, s, scopeA, 2, 1)
	if _, err := s.Enqueue(ctx, pool, scopeA, queuedOld.ID, ""); err != nil {
		t.Fatal(err)
	}

	// 6 days later: the finished runs stay. The first preview passed its expiry long ago.
	c.now = c.now.Add(6 * 24 * time.Hour)
	previews, finished, err := s.Cleanup(ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	if previews != 2 || finished != 0 {
		t.Fatalf("after 6 days: previews %d, finished %d", previews, finished)
	}
	if exists(t, oldPreview.ID) || exists(t, freshPreview.ID) {
		t.Fatal("both previews are past 30 minutes and must go")
	}
	if !exists(t, doneOld.ID) || !exists(t, failedOld.ID) {
		t.Fatal("finished runs younger than 7 days must stay")
	}

	// 7 days and a minute after they finished.
	c.now = c.now.Add(24*time.Hour + time.Minute)
	previews, finished, err = s.Cleanup(ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	if previews != 0 || finished != 2 {
		t.Fatalf("after 7 days: previews %d, finished %d", previews, finished)
	}
	if exists(t, doneOld.ID) || exists(t, failedOld.ID) {
		t.Fatal("finished runs older than 7 days must go")
	}
	if !exists(t, runningOld.ID) || !exists(t, queuedOld.ID) {
		t.Fatal("queued and active runs must stay")
	}

	// A rerun finds nothing.
	if previews, finished, err = s.Cleanup(ctx, 500); err != nil || previews != 0 || finished != 0 {
		t.Fatalf("rerun: %d %d %v", previews, finished, err)
	}
}

func TestCleanupBatches(t *testing.T) {
	seedOwners(t)
	s, c := newStore(t)
	for i := 0; i < 5; i++ {
		createRun(t, s, scopeA, 2, 1)
	}
	c.now = c.now.Add(importrun.PreviewTTL + time.Minute)
	previews, _, err := s.Cleanup(context.Background(), 2)
	if err != nil || previews != 5 {
		t.Fatalf("previews = %d, err = %v", previews, err)
	}
	if n := countRuns(t); n != 0 {
		t.Fatalf("runs left = %d", n)
	}
}

func TestCleanupJustBeforeTheLimits(t *testing.T) {
	seedOwners(t)
	s, c := newStore(t)
	run := createRun(t, s, scopeA, 2, 1)
	c.now = c.now.Add(importrun.PreviewTTL - time.Second)
	if previews, _, err := s.Cleanup(context.Background(), 500); err != nil || previews != 0 || !exists(t, run.ID) {
		t.Fatalf("a preview inside 30 minutes must stay: %d %v", previews, err)
	}
}

// s7-F1 (D03, BR16): an Enqueue transaction moves a run to queued before the expiry and commits after it. The
// cleanup selected the run as previewed; it waits on the row lock and must not delete the queued run.
func TestCleanupSkipsRunQueuedByOpenEnqueue(t *testing.T) {
	seedOwners(t)
	s, c := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := s.Enqueue(ctx, tx, scopeA, run.ID, ""); err != nil {
		t.Fatal(err)
	}

	late := importrun.NewStore(pool).WithClock(func() time.Time { return c.now.Add(importrun.PreviewTTL + time.Minute) })
	type result struct {
		n   int64
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := late.DeleteExpiredPreviews(ctx, 10)
		done <- result{n, err}
	}()
	// The delete reads the committed previewed row and waits on the row lock of the open transaction. Commit only when
	// an observer connection sees that block: a fixed sleep would pass when the delete starts after the commit.
	var enqueuePID int
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&enqueuePID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var blocked bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)))`,
			enqueuePID).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-done:
			t.Fatalf("the delete ended before the enqueue transaction committed: deleted = %d, err = %v", early.n, early.err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the delete never waited on the enqueue transaction")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil || got.n != 0 {
		t.Fatalf("deleted = %d, err = %v; a queued run must stay", got.n, got.err)
	}
	if after, err := s.Get(ctx, pool, scopeA, run.ID); err != nil || after.State != importrun.StateQueued {
		t.Fatalf("run = %+v, err = %v, want queued", after, err)
	}
}

// dropBeforeExec deletes the run right before the first write of a transaction, as a cleanup that ran between the
// read and the UPDATE of Enqueue.
type dropBeforeExec struct {
	store.DBTX
	drop func()
}

func (d dropBeforeExec) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.drop()
	return d.DBTX.Exec(ctx, sql, args...)
}

// s9-F2 (BR10): a preview that cleanup deleted between the read and the UPDATE is unknown (404), not "not previewed" (409).
func TestEnqueueAfterPreviewDeletedIsNotFound(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	wrapped := dropBeforeExec{DBTX: pool, drop: func() {
		if _, err := pool.Exec(ctx, `DELETE FROM import_runs WHERE id = $1::uuid`, run.ID); err != nil {
			t.Error(err)
		}
	}}
	if _, err := s.Enqueue(ctx, wrapped, scopeA, run.ID, ""); !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestCleanupStopsOnACancelledContext(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.Cleanup(ctx, 500); err == nil {
		t.Fatal("want the context error")
	}
}

func TestRegisterCleanupAddsOneDailyJob(t *testing.T) {
	workers := river.NewWorkers()
	periodic := importrun.RegisterCleanup(workers, dbtest.Pool(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if len(periodic) != 1 {
		t.Fatalf("periodic jobs = %d", len(periodic))
	}
	if jobs.KindImportRunCleanup != "import_run_cleanup" || (importrun.CleanupArgs{}).Kind() != jobs.KindImportRunCleanup {
		t.Fatal("the kind name is stored in river_job and must stay import_run_cleanup")
	}
	opts := (importrun.CleanupArgs{}).InsertOpts()
	if opts.MaxAttempts != 3 || len(opts.UniqueOpts.ByState) == 0 {
		t.Fatalf("opts = %+v", opts)
	}
}
