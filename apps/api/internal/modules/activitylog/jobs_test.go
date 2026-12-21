package activitylog

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// Port of apps/api/src/test/activity-log/processor.test.ts, cleanup-lock.test.ts, and bootstrap.test.ts.
// The Redis lock of cleanup-lock.test.ts becomes River unique jobs (route_test.go, ADR 0034 item 5).
// The BullMQ repeatable "wipe" entry never existed in River, so bootstrap.test.ts has no Go port;
// the schedule test below proves the one daily 03:00 WIB entry (BR14, AC6).

func newTestWorker(e *env) *cleanupWorker {
	return newCleanupWorker(newService(e.pool, time.Now), slog.New(slog.DiscardHandler))
}

func work(w *cleanupWorker, ctx context.Context, args CleanArgs) error {
	return w.Work(ctx, &river.Job[CleanArgs]{JobRow: &rivertype.JobRow{ID: 1}, Args: args})
}

func manualClean(days int) CleanArgs {
	return CleanArgs{Days: days, ActorEmail: "proc@test.local"}
}

func cleanLogs(t *testing.T, e *env, email string) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT description FROM logging_activities WHERE email = $1 AND activity = 'CLEAN' ORDER BY id`, email)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func TestManualCleanDeletesOldRowsAndWritesOneCleanLog(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "proc-old@test.local", "LOGIN", "old", 1, time.Now().Add(-366*day), time.Second)
	seedSeries(t, e.pool, "proc-new@test.local", "LOGIN", "new", 1, time.Now().Add(-day), time.Second)

	if err := work(newTestWorker(e), context.Background(), manualClean(365)); err != nil {
		t.Fatal(err)
	}

	if n := countRows(t, e.pool, `email = 'proc-old@test.local'`); n != 0 {
		t.Fatalf("old row stays: %d", n)
	}
	if n := countRows(t, e.pool, `email = 'proc-new@test.local'`); n != 1 {
		t.Fatalf("new row gone: %d", n)
	}
	logs := cleanLogs(t, e, "proc@test.local")
	if len(logs) != 1 || logs[0] != "Bersihkan 1 log aktivitas (lebih tua dari 365 hari)" {
		t.Fatalf("logs = %q", logs)
	}
}

// The audit identity of an act-as clean: the real actor is the email, the account acted as is the prefix.
func TestManualCleanLogsTheActAsIdentity(t *testing.T) {
	e := newEnv(t)
	args := CleanArgs{Days: 365, ActorEmail: "target@test.local", ActAsActorEmail: "boss@test.local"}

	if err := work(newTestWorker(e), context.Background(), args); err != nil {
		t.Fatal(err)
	}

	logs := cleanLogs(t, e, "boss@test.local")
	if len(logs) != 1 || !strings.HasPrefix(logs[0], "[act-as target@test.local] Bersihkan 0") {
		t.Fatalf("logs = %q", logs)
	}
}

// BR5: a payload below the floor or above the ceiling, or a malformed one, is refused before any delete.
// River cancels such a job: a retry could never succeed.
func TestManualCleanRefusesABadPayloadBeforeDeleting(t *testing.T) {
	cases := map[string]CleanArgs{
		"below the 365 floor":     manualClean(30),
		"above the 36500 ceiling": manualClean(36501),
		"no days":                 {ActorEmail: "proc@test.local"},
		"no actor":                {Days: 365},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			seedSeries(t, e.pool, "proc@test.local", "LOGIN", "old", 2, time.Now().Add(-40*day), time.Second)
			seedSeries(t, e.pool, "proc@test.local", "LOGIN", "ancient", 2, time.Now().Add(-40000*day), time.Second)

			err := work(newTestWorker(e), context.Background(), args)

			var cancel *river.JobCancelError
			if !errors.As(err, &cancel) {
				t.Fatalf("err = %v, want a JobCancelError", err)
			}
			if n := countRows(t, e.pool, `true`); n != 4 {
				t.Fatalf("%d rows left, want 4", n)
			}
		})
	}
}

// AC3c: a run whose context ends stops before its next batch (the lock of the BullMQ run is the context now).
func TestCleanStopsWhenTheContextEnds(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "proc@test.local", "LOGIN", "aged", 5, time.Now().Add(-366*day), time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := work(newTestWorker(e), ctx, manualClean(365))

	if err == nil {
		t.Fatal("a cancelled run must return an error so River retries it")
	}
	if n := countRows(t, e.pool, `activity = 'LOGIN'`); n != 5 {
		t.Fatalf("%d rows left, want 5", n)
	}
}

// AC4: a retention run that finds no old row writes no CLEAN row.
func TestRetentionWritesNoCleanLogWhenNothingIsDeleted(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "proc@test.local", "LOGIN", "recent", 2, time.Now().Add(-day), time.Second)

	if err := work(newTestWorker(e), context.Background(), retentionArgs()); err != nil {
		t.Fatal(err)
	}

	if logs := cleanLogs(t, e, "system@system.local"); len(logs) != 0 {
		t.Fatalf("logs = %q", logs)
	}
	if n := countRows(t, e.pool, `true`); n != 2 {
		t.Fatalf("%d rows left, want 2", n)
	}
}

// AC5: a run that deletes 3 rows writes one CLEAN row by system@system.local.
func TestRetentionWritesOneCleanLogBySystem(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "proc@test.local", "LOGIN", "old", 3, time.Now().Add(-366*day), time.Second)

	if err := work(newTestWorker(e), context.Background(), retentionArgs()); err != nil {
		t.Fatal(err)
	}

	logs := cleanLogs(t, e, "system@system.local")
	if len(logs) != 1 || logs[0] != "Retensi log: 3 log lebih tua dari 365 hari dihapus" {
		t.Fatalf("logs = %q", logs)
	}
	if n := countRows(t, e.pool, `email = 'proc@test.local'`); n != 0 {
		t.Fatalf("%d old rows left", n)
	}
}

// A retention payload ignores any days value: the retention is 365 days (BR2).
func TestRetentionAlwaysUses365Days(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "proc@test.local", "LOGIN", "mid", 2, time.Now().Add(-40*day), time.Second)
	args := retentionArgs()
	args.Days = 30

	if err := work(newTestWorker(e), context.Background(), args); err != nil {
		t.Fatal(err)
	}

	if n := countRows(t, e.pool, `email = 'proc@test.local'`); n != 2 {
		t.Fatalf("%d rows left, want 2", n)
	}
}

// BR14, AC6: one periodic job, every day at 03:00 WIB (UTC+7), 365-day retention.
func TestDailyScheduleFiresAt0300WIB(t *testing.T) {
	cases := []struct{ from, want string }{
		{"2026-12-21T19:59:59Z", "2026-12-21T20:00:00Z"},
		{"2026-12-21T20:00:00Z", "2026-12-22T20:00:00Z"},
		{"2026-12-21T00:00:00Z", "2026-12-21T20:00:00Z"},
		{"2026-12-31T21:30:00Z", "2027-01-01T20:00:00Z"},
	}
	for _, tc := range cases {
		from, _ := time.Parse(time.RFC3339, tc.from)
		want, _ := time.Parse(time.RFC3339, tc.want)
		if got := (dailyAt0300WIB{}).Next(from); !got.Equal(want) {
			t.Errorf("Next(%s) = %s, want %s", tc.from, got.Format(time.RFC3339), tc.want)
		}
	}
}

func TestRegisterJobsAddsTheWorkerAndOnePeriodicJob(t *testing.T) {
	e := newEnv(t)
	workers := river.NewWorkers()

	periodic := RegisterJobs(workers, e.pool, slog.New(slog.DiscardHandler))

	if len(periodic) != 1 {
		t.Fatalf("%d periodic jobs, want 1", len(periodic))
	}
	if _, err := jobs.NewWorkerClient(e.pool, workers, periodic); err != nil {
		t.Fatal(err)
	}
}

// End to end on a real River client: POST a clean, the worker runs it, the status reports completed
// with the deleted count (AC8 and the status route, with a job that finished).
func TestCleanRunsToCompletionOnAWorkerClient(t *testing.T) {
	e := newEnv(t)
	seedSeries(t, e.pool, "e2e@test.local", "LOGIN", "old", 7, time.Now().Add(-366*day), time.Second)
	workers := river.NewWorkers()
	periodic := RegisterJobs(workers, e.pool, slog.New(slog.DiscardHandler))
	client, err := jobs.NewWorkerClient(e.pool, workers, periodic)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.Stop(stopCtx)
	})
	tok := e.token(t, userCleaner)
	jobID := dataOf(t, wantStatus(t, e.call("POST", cleanPath, tok, cleanBody(365)), 202, ""))["jobId"].(string)
	if _, err := strconv.ParseInt(jobID, 10, 64); err != nil {
		t.Fatalf("job id %q is not a River id", jobID)
	}

	deadline := time.Now().Add(20 * time.Second)
	for {
		d := dataOf(t, wantStatus(t, e.call("GET", cleanPath+"/"+jobID, tok, ""), 200, ""))
		if d["status"] == "completed" {
			if d["deleted"] != float64(7) {
				t.Fatalf("data = %v", d)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not complete: %v", d)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if n := countRows(t, e.pool, `email = 'e2e@test.local'`); n != 0 {
		t.Fatalf("%d old rows left", n)
	}
	if logs := cleanLogs(t, e, "cleaner@example.test"); len(logs) != 2 {
		t.Fatalf("CLEAN logs = %q, want the start and the end", logs)
	}
}
