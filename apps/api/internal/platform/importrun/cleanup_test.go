package importrun_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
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

	doneOld := activeRun(t, s, 2, 1)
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
