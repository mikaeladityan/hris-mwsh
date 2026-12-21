package auth_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// River form of refresh-token-cleanup.queue.test.ts and refresh-token-cleanup.worker.test.ts (ADR 0034, BR14):
// the schedule, the retries, the strict payload, the log line instead of an activity entry, and the unique job
// that replaces the Redis SET NX lock.

func cleanupJob(attempt int, args string) *river.Job[auth.CleanupArgs] {
	return &river.Job[auth.CleanupArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, EncodedArgs: []byte(args)}}
}

// AC9: one periodic job at 04:00 Asia/Jakarta, which is 21:00 UTC of the day before.
func TestCleanupScheduleIsFourInTheMorningInJakarta(t *testing.T) {
	schedule := auth.CleanupSchedule()
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) // 07:00 in Jakarta
	next := schedule.Next(from)
	if want := time.Date(2026, 12, 21, 21, 0, 0, 0, time.UTC); !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next, want)
	}
	if after := schedule.Next(next); !after.Equal(next.Add(24 * time.Hour)) {
		t.Fatalf("then = %s, want one day later", after)
	}
}

func TestRegisterJobsAddsTheWorkerAndOnePeriodicJob(t *testing.T) {
	e := newEnv(t)
	workers := river.NewWorkers()

	periodic, err := auth.RegisterJobs(workers, e.d)

	if err != nil {
		t.Fatal(err)
	}
	if len(periodic) != 1 || periodic[0] == nil {
		t.Fatalf("periodic jobs = %v, want one", periodic)
	}
	// A second registration of the same kind is an error: the kind has one worker.
	if _, err := auth.RegisterJobs(workers, e.d); err == nil {
		t.Fatal("a second RegisterJobs on the same workers must fail")
	}
	if kind := (auth.CleanupArgs{}).Kind(); kind != jobs.KindRefreshTokenCleanup {
		t.Fatalf("kind = %q, want %q", kind, jobs.KindRefreshTokenCleanup)
	}
}

// J05: three attempts, then the job ends; the backoff doubles from 60 s.
func TestCleanupJobRetriesThreeTimesWithExponentialBackoff(t *testing.T) {
	if opts := (auth.CleanupArgs{}).InsertOpts(); opts.MaxAttempts != 3 {
		t.Fatalf("max attempts = %d", opts.MaxAttempts)
	}
	e := newEnv(t)
	w := auth.NewCleanupWorker(e.d)
	for attempt, want := range map[int]time.Duration{1: time.Minute, 2: 2 * time.Minute, 3: 4 * time.Minute} {
		got := time.Until(w.NextRetry(cleanupJob(attempt, "{}")))
		if got < want-5*time.Second || got > want+5*time.Second {
			t.Fatalf("attempt %d: retry in %s, want about %s", attempt, got, want)
		}
	}
}

func TestCleanupWorkerDeletesRowsPastRetentionAndWritesNoActivityEntry(t *testing.T) {
	e := cleanupEnv(t)
	now := runTime()
	insertRows(t, e, row{name: "old", expiresAt: now.Add(-45 * day)}, row{name: "keep", expiresAt: now.Add(-1 * day)})

	if err := auth.NewCleanupWorker(e.d).Work(context.Background(), cleanupJob(1, "{}")); err != nil {
		t.Fatal(err)
	}

	if got := remaining(t, e); len(got) != 1 || got[0] != "keep" {
		t.Fatalf("remaining = %v", got)
	}
	// BR7: the worker log is the record of a run; the activity log gets no entry.
	if n := scanOne[int](t, e.pool, `SELECT count(*)::int FROM logging_activities`); n != 0 {
		t.Fatalf("%d activity rows", n)
	}
}

func TestCleanupWorkerLogsOneLineWithTheDeletedCount(t *testing.T) {
	e := cleanupEnv(t)
	insertRows(t, e, row{name: "old", expiresAt: runTime().Add(-45 * day)})
	var sink strings.Builder
	d := e.d
	d.Logger = slog.New(slog.NewTextHandler(&sink, nil))

	if err := auth.NewCleanupWorker(d).Work(context.Background(), cleanupJob(1, "{}")); err != nil {
		t.Fatal(err)
	}

	out := sink.String()
	if strings.Count(out, "refresh token cleanup finished") != 1 || !strings.Contains(out, "deleted=1") {
		t.Fatalf("log = %q", out)
	}
}

// J06: the job takes no data. A payload with data is cancelled before any delete.
func TestCleanupWorkerCancelsAPayloadWithData(t *testing.T) {
	e := cleanupEnv(t)
	insertRows(t, e, row{name: "old", expiresAt: runTime().Add(-45 * day)})

	err := auth.NewCleanupWorker(e.d).Work(context.Background(), cleanupJob(1, `{"x":1}`))

	var cancel *river.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("err = %v, want a cancel error", err)
	}
	if got := remaining(t, e); len(got) != 1 {
		t.Fatalf("a row was deleted: %v", got)
	}
}

func TestCleanupWorkerReturnsTheDeleteError(t *testing.T) {
	e := cleanupEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := auth.NewCleanupWorker(e.d).Work(ctx, cleanupJob(1, "{}")); err == nil {
		t.Fatal("a cancelled context must fail the job so River retries it")
	}
}

// ADR 0034 §5, AB3: River unique jobs replace the Redis lock. A second insert while one job is waiting
// or running is skipped.
func TestTheCleanupJobIsUnique(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := jobs.Migrate(ctx, e.pool); err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}

	first, err := client.Insert(ctx, auth.CleanupArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.Insert(ctx, auth.CleanupArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if first.UniqueSkippedAsDuplicate || !second.UniqueSkippedAsDuplicate || first.Job.ID != second.Job.ID {
		t.Fatalf("first skipped = %v, second skipped = %v, ids %d / %d", first.UniqueSkippedAsDuplicate, second.UniqueSkippedAsDuplicate, first.Job.ID, second.Job.ID)
	}
	if first.Job.MaxAttempts != 3 {
		t.Fatalf("max attempts = %d", first.Job.MaxAttempts)
	}
}

// S1-F2, AC16, BR14: a finished job stays in river_job for a day. It must not block the next daily
// insert, or the cleanup would run every second day.
func TestAFinishedCleanupJobDoesNotBlockTheNextInsert(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := jobs.Migrate(ctx, e.pool); err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	first, err := client.Insert(ctx, auth.CleanupArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE river_job SET state = 'completed', finalized_at = now() WHERE id = $1`, first.Job.ID); err != nil {
		t.Fatal(err)
	}

	second, err := client.Insert(ctx, auth.CleanupArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if second.UniqueSkippedAsDuplicate || second.Job.ID == first.Job.ID {
		t.Fatalf("the insert after a completed job was skipped as a duplicate (ids %d / %d)", first.Job.ID, second.Job.ID)
	}
}
