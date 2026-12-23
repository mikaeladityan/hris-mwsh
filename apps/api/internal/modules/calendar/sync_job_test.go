package calendar_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// fakeFetcher stands in for the holiday source. The test counts its calls: only the worker may make one (BR24).
type fakeFetcher struct {
	body    []byte
	err     error
	calls   atomic.Int32
	onFetch func()
}

func (f *fakeFetcher) Fetch(context.Context) ([]byte, error) {
	f.calls.Add(1)
	if f.onFetch != nil {
		f.onFetch()
	}
	return f.body, f.err
}

func (f *fakeFetcher) Host() string { return "holidays.example.test" }

func icsEvent(start, end, summary, description string) string {
	return "BEGIN:VEVENT\r\nDTSTART;VALUE=DATE:" + start + "\r\nDTEND;VALUE=DATE:" + end + "\r\nSUMMARY:" + summary +
		"\r\nDESCRIPTION:" + description + "\r\nEND:VEVENT\r\n"
}

func icsFile(events ...string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.Join(events, "") + "END:VCALENDAR\r\n")
}

// sampleICS holds two national holidays, a cuti bersama, an observance (dropped), and a day of 2028 (outside the years).
func sampleICS() []byte {
	return icsFile(
		icsEvent("20261225", "20261226", "Hari Raya Natal", "Hari libur nasional"),
		icsEvent("20261226", "20261227", "Cuti Bersama Natal", "Hari libur nasional"),
		icsEvent("20270311", "20270312", "Hari Raya Nyepi", "Hari libur nasional"),
		icsEvent("20270401", "20270402", "Hari Perayaan", "Perayaan"),
		icsEvent("20280101", "20280102", "Tahun Baru 2028", "Hari libur nasional"),
	)
}

// setSyncSettings writes the two global parameters of the sync. The catalog sync writes them in a real deployment; the
// test writes the catalog row too, in case the template has none.
func setSyncSettings(t testing.TB, pool *pgxpool.Pool, enabled bool, yearsAhead int) {
	t.Helper()
	value := map[string]string{"calendar.sync.enabled": strconv.FormatBool(enabled), "calendar.sync.years_ahead": strconv.Itoa(yearsAhead)}
	kinds := map[string]string{"calendar.sync.enabled": "boolean", "calendar.sync.years_ahead": "integer"}
	clean := func() {
		for key := range value {
			mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
		}
	}
	for key, v := range value {
		mustExec(t, pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
			VALUES ($1, 'calendar', $1, $2::settings_value_type, '{}'::jsonb, '{global}'::settings_scope_level[], now())
			ON CONFLICT (key) DO NOTHING`, key, kinds[key])
		mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
		mustExec(t, pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			VALUES ($1, 'global', $2::jsonb, '2020-01-01', now())`, key, v)
	}
	t.Cleanup(clean)
}

// syncEnv is the notifying service with a fake source and the Settings of a new deployment.
type syncEnv struct {
	*notifyEnv
	fetch *fakeFetcher
}

func newSyncEnv(t *testing.T) *syncEnv {
	t.Helper()
	e := newNotifyEnv(t, day23, true)
	e.syncSetup()
	setSyncSettings(t, e.pool, true, 1)
	fetch := &fakeFetcher{body: sampleICS()}
	e.svc = calendar.NewNotifyingService(e.deps).WithSourceSync(settings.NewReader(), e.deps.Jobs, fetch)
	return &syncEnv{notifyEnv: e, fetch: fetch}
}

// queuedRun inserts a QUEUED run as the manual start does.
func (e *syncEnv) queuedRun() string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_by, started_at, updated_at)
		VALUES ('MANUAL', 'API', 'QUEUED', $1, now(), now()) RETURNING id`, e.hr.ID)
}

func (e *syncEnv) runCount() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM calendar_source_runs`)
}

func (e *syncEnv) runError(runID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT COALESCE(error_code, '-') FROM calendar_source_runs WHERE id = $1`, runID)
}

func (e *syncEnv) lastRun() string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT id FROM calendar_source_runs ORDER BY updated_at DESC, id DESC LIMIT 1`) // the test clock is fixed: started_at ties
}

// J07, J09, C-AC46: the kind name is stored, and the schedule is Monday 03:00 in the business zone. The clock is a
// Wednesday, so the next run is Monday 2026-12-28 03:00 in Jakarta, 20:00 UTC on Sunday.
func TestTheSourceJobKindAndTheScheduleAreTheStoredNames(t *testing.T) {
	if got := (calendar.SourceSyncArgs{}).Kind(); got != "calendar_source_sync" || calendar.KindSourceSync != "calendar_source_sync" {
		t.Fatalf("kind = %q", got)
	}
	from := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	if next := calendar.SourceSyncSchedule("Asia/Jakarta").Next(from); !next.Equal(time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("next run = %v, want Monday 03:00 Asia/Jakarta (Sunday 20:00 UTC)", next)
	}
	if next := calendar.SourceSyncSchedule("").Next(from); !next.Equal(time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("next run with no zone = %v, want the Asia/Jakarta default", next)
	}
}

// C-AC46, J09: a second trigger of the periodic job in the same minute inserts no second job. A manual job with its
// own run id is a different payload and is inserted.
func TestASecondPeriodicTriggerInTheSameMinuteInsertsNoSecondJob(t *testing.T) {
	e := newNotifyEnv(t, day23, true)
	ctx := context.Background()

	first, err := e.deps.Jobs.Insert(ctx, calendar.SourceSyncArgs{}, nil)
	if err != nil || first.UniqueSkippedAsDuplicate {
		t.Fatalf("first insert: skipped = %v, err = %v", first != nil && first.UniqueSkippedAsDuplicate, err)
	}
	second, err := e.deps.Jobs.Insert(ctx, calendar.SourceSyncArgs{}, nil)
	if err != nil || !second.UniqueSkippedAsDuplicate {
		t.Fatalf("second insert: skipped = %v, err = %v, want a duplicate", second != nil && second.UniqueSkippedAsDuplicate, err)
	}
	if _, err := e.deps.Jobs.Insert(ctx, calendar.SourceSyncArgs{RunID: "run-1"}, nil); err != nil {
		t.Fatal(err)
	}

	if n := e.jobCount(calendar.KindSourceSync); n != 2 {
		t.Fatalf("source jobs = %d, want 2 (one periodic, one manual)", n)
	}
}

// C-AC34, C-AC37, BR24, BR29: the periodic run fetches once, reads the years of the current year and the Settings
// years ahead, stores the snapshot, and creates one SYNC request for the calendar that follows the source. It queues
// the escalation job of the request, because the request commits with its job (J02).
func TestThePeriodicRunStoresTheSnapshotAndCreatesTheSyncRequest(t *testing.T) {
	e := newSyncEnv(t)

	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}

	run := e.lastRun()
	if e.fetch.calls.Load() != 1 || e.runCount() != 1 {
		t.Fatalf("fetch calls = %d, runs = %d, want 1 and 1", e.fetch.calls.Load(), e.runCount())
	}
	if got := e.runRow(run); got != "SUCCEEDED|3|1|0|0" {
		t.Fatalf("run row = %s", got)
	}
	if got := queryString(t, e.pool, `SELECT trigger::text || '|' || kind::text || '|' || COALESCE(started_by, '-') FROM calendar_source_runs WHERE id = $1`, run); got != "SCHEDULE|API|-" {
		t.Fatalf("run = %s, want SCHEDULE, API, no starter", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_run_years WHERE run_id = $1 AND year IN (2026, 2027)`, run); n != 2 {
		t.Fatalf("covered years = %d, want 2026 and 2027", n)
	}
	id := e.pendingSync(e.cal.ID)
	want := "ADD|2026-12-25|OFF|HOLIDAY_NATIONAL|Hari Raya Natal,ADD|2026-12-26|OFF|COLLECTIVE_LEAVE|Cuti Bersama Natal,ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Hari Raya Nyepi"
	if id == "" || e.syncItems(id) != want {
		t.Fatalf("request = %q, items = %s", id, e.syncItems(id))
	}
	if e.jobCount("calendar_step_escalation") != 1 {
		t.Fatalf("escalation jobs = %d, want 1: the worker queues the job of the request", e.jobCount("calendar_step_escalation"))
	}
	if e.entryCount() != 0 {
		t.Fatalf("entries = %d, want 0: a run applies nothing", e.entryCount())
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = 'system' AND description LIKE '%'||$1||'%'`, run); n < 2 {
		t.Fatalf("activity lines of the system that name the run = %d, want the start and the end", n)
	}
}

// BR29: the years ahead come from Settings. With 0 the run keeps the current year only.
func TestTheYearsAheadComeFromTheSettings(t *testing.T) {
	e := newSyncEnv(t)
	setSyncSettings(t, e.pool, true, 0)

	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}

	run := e.lastRun()
	if got := e.runRow(run); got != "SUCCEEDED|2|1|0|0" {
		t.Fatalf("run row = %s, want the two days of 2026", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_run_years WHERE run_id = $1`, run); n != 1 {
		t.Fatalf("covered years = %d, want 1", n)
	}
}

// C-AC51, C-AC52, BR24: the manual start inserts the QUEUED run and the job in one transaction and makes no call.
// Then the worker takes the run to SUCCEEDED. A second press while the run is active answers 409 SYNC_RUNNING.
func TestTheManualStartQueuesTheRunAndTheWorkerFinishesIt(t *testing.T) {
	e := newSyncEnv(t)
	ctx := e.as(e.hr)

	run, err := e.svc.StartSourceRun(ctx)

	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "QUEUED" || run.Trigger != "MANUAL" || run.Kind != "API" || run.FinishedAt != nil {
		t.Fatalf("run = %+v", run)
	}
	if e.fetch.calls.Load() != 0 {
		t.Fatal("the manual start called the source: only the worker may (BR24, C-AC36)")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_source_sync' AND args->>'run_id' = $1`, run.ID); n != 1 {
		t.Fatalf("source jobs for the run = %d, want 1", n)
	}
	if got := queryString(t, e.pool, `SELECT started_by FROM calendar_source_runs WHERE id = $1`, run.ID); got != e.hr.ID {
		t.Fatalf("started_by = %s, want %s", got, e.hr.ID)
	}

	_, err = e.svc.StartSourceRun(ctx)
	wantApp(t, err, 409, "SYNC_RUNNING")
	if e.runCount() != 1 || e.jobCount(calendar.KindSourceSync) != 1 {
		t.Fatalf("runs = %d, jobs = %d, want 1 and 1: the refused press adds none", e.runCount(), e.jobCount(calendar.KindSourceSync))
	}

	if err := e.svc.RunSourceSync(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.runRow(run.ID); got != "SUCCEEDED|3|1|0|0" || e.fetch.calls.Load() != 1 {
		t.Fatalf("run row = %s, fetch calls = %d", got, e.fetch.calls.Load())
	}
	if _, err := e.svc.StartSourceRun(ctx); err != nil {
		t.Fatalf("a press after the run finished: %v", err)
	}
}

// C-AC36, BR24: the read paths call no source. The status, the run list, and the day list read the database only.
func TestTheReadPathsMakeNoOutboundCall(t *testing.T) {
	e := newSyncEnv(t)
	ctx := e.as(e.hr)
	if _, err := e.svc.StartSourceRun(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.SourceStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ListSourceRuns(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ListSourceDays(ctx, 2027); err != nil {
		t.Fatal(err)
	}

	if e.fetch.calls.Load() != 0 {
		t.Fatalf("source calls = %d, want 0", e.fetch.calls.Load())
	}
}

// C-AC45, BR29: the kill switch off makes the periodic job end SKIPPED with no call, and the manual start answers
// 409 SYNC_DISABLED with no new run and no job.
func TestTheKillSwitchSkipsTheRunAndRefusesTheManualStart(t *testing.T) {
	e := newSyncEnv(t)
	setSyncSettings(t, e.pool, false, 1)

	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	run := e.lastRun()
	_, err := e.svc.StartSourceRun(e.as(e.hr))

	if got := e.runRow(run); got != "SKIPPED|0|0|0|0" || e.runError(run) != "-" {
		t.Fatalf("scheduled run = %s (error %s), want SKIPPED with no code", got, e.runError(run))
	}
	wantApp(t, err, 409, "SYNC_DISABLED")
	if e.fetch.calls.Load() != 0 || e.runCount() != 1 || e.jobCount(calendar.KindSourceSync) != 0 {
		t.Fatalf("fetch calls = %d, runs = %d, jobs = %d, want 0, 1, 0", e.fetch.calls.Load(), e.runCount(), e.jobCount(calendar.KindSourceSync))
	}
	if e.pendingSync(e.cal.ID) != "" || e.snapshotRows(run) != 0 {
		t.Fatal("a skipped run stored a request or a snapshot")
	}
}

// A queued run that the kill switch stops ends SKIPPED (the worker reads the switch, not the handler).
func TestAQueuedRunEndsSkippedWhenTheKillSwitchWentOff(t *testing.T) {
	e := newSyncEnv(t)
	queued := e.queuedRun()
	setSyncSettings(t, e.pool, false, 1)

	if err := e.svc.RunSourceSync(context.Background(), queued); err != nil {
		t.Fatal(err)
	}

	if got := e.runRow(queued); got != "SKIPPED|0|0|0|0" || e.fetch.calls.Load() != 0 {
		t.Fatalf("run row = %s, fetch calls = %d", got, e.fetch.calls.Load())
	}
}

// BR21, BR29: a source with no URL ends the run SKIPPED and makes no call. The status says so.
func TestASourceWithNoUrlEndsTheRunSkipped(t *testing.T) {
	e := newSyncEnv(t)
	e.svc = calendar.NewNotifyingService(e.deps).WithSourceSync(settings.NewReader(), e.deps.Jobs, nil)

	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}

	if got := e.runRow(e.lastRun()); got != "SKIPPED|0|0|0|0" {
		t.Fatalf("run row = %s", got)
	}
	st, err := e.svc.SourceStatus(context.Background())
	if err != nil || !st.Enabled || st.Configured || st.Host != "" {
		t.Fatalf("status = %+v, err = %v, want enabled and not configured", st, err)
	}
}

// BR33: the weekly job meets an active run. The unique index refuses a second run, so the job ends with no run, no
// call, and no error.
func TestThePeriodicRunDoesNothingWhileAnotherRunIsActive(t *testing.T) {
	e := newSyncEnv(t)
	active := e.queuedRun()

	err := e.svc.RunSourceSync(context.Background(), "")

	if err != nil || e.runCount() != 1 || e.fetch.calls.Load() != 0 || e.runRow(active) != "QUEUED|0|0|0|0" {
		t.Fatalf("err = %v, runs = %d, fetch calls = %d, active run = %s", err, e.runCount(), e.fetch.calls.Load(), e.runRow(active))
	}
}

// D12, J01: a rerun of a job whose run finished changes nothing. A run that is RUNNING (the worker stopped before the
// end) is taken again.
func TestARerunOfAFinishedRunChangesNothingAndARunningRunIsTakenAgain(t *testing.T) {
	e := newSyncEnv(t)
	done := e.queuedRun()
	if err := e.svc.RunSourceSync(context.Background(), done); err != nil {
		t.Fatal(err)
	}
	before := e.runRow(done)

	if err := e.svc.RunSourceSync(context.Background(), done); err != nil {
		t.Fatal(err)
	}

	if e.runRow(done) != before || e.fetch.calls.Load() != 1 {
		t.Fatalf("after the rerun: run row = %s (was %s), fetch calls = %d, want no change and 1", e.runRow(done), before, e.fetch.calls.Load())
	}

	running := queryString(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'RUNNING', now(), now()) RETURNING id`)
	if err := e.svc.RunSourceSync(context.Background(), running); err != nil {
		t.Fatal(err)
	}
	if got := e.runRow(running); got != "SUCCEEDED|3|1|0|0" {
		t.Fatalf("a RUNNING run after the retry = %s", got)
	}
}

// BR30, C-AC61: a failed fetch sets the run FAILED with a short code and stores nothing. The old pending SYNC
// request stays PENDING. The job returns no error, so River does not repeat the call.
func TestAFailedFetchSetsTheRunFailedAndKeepsThePendingRequest(t *testing.T) {
	e := newSyncEnv(t)
	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	pending := e.pendingSync(e.cal.ID)
	e.fetch.err = errors.New("the source is down")

	err := e.svc.RunSourceSync(context.Background(), "")

	run := e.lastRun()
	if err != nil {
		t.Fatalf("the job returned %v, want nil", err)
	}
	if got := e.runRow(run); got != "FAILED|0|0|0|0" || e.runError(run) != calendar.RunCodeFetchFailed {
		t.Fatalf("run row = %s, code = %s", got, e.runError(run))
	}
	if e.pendingSync(e.cal.ID) != pending || e.status(pending) != "PENDING" || e.snapshotRows(run) != 0 {
		t.Fatalf("pending = %q (was %q), status = %s, snapshot rows = %d", e.pendingSync(e.cal.ID), pending, e.status(pending), e.snapshotRows(run))
	}
}

// BR30: a file with a wrong shape fails the run with its own code.
func TestAFileWithAWrongShapeSetsTheRunFailed(t *testing.T) {
	e := newSyncEnv(t)
	e.fetch.body = []byte("<html>not a calendar</html>")

	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}

	if run := e.lastRun(); e.runError(run) != calendar.RunCodeParseFailed || e.pendingSync(e.cal.ID) != "" {
		t.Fatalf("code = %s, pending = %q", e.runError(e.lastRun()), e.pendingSync(e.cal.ID))
	}
}

// C-AC61, C-AC67: an error inside the promotion rolls it back. The run is then FAILED with the code of the error,
// in its own transaction. Here the company has no approval flow.
func TestAPromotionErrorSetsTheRunFailedWithItsCode(t *testing.T) {
	e := newSyncEnv(t)
	mustExec(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = 'calendar.change_approval'`)

	if err := e.svc.RunSourceSync(context.Background(), ""); err != nil {
		t.Fatal(err)
	}

	run := e.lastRun()
	if e.runError(run) != calendar.SyncCodeNoApprovalFlow || e.snapshotRows(run) != 0 || e.pendingSync(e.cal.ID) != "" {
		t.Fatalf("code = %s, snapshot rows = %d, pending = %q", e.runError(run), e.snapshotRows(run), e.pendingSync(e.cal.ID))
	}
}

// J01: a stop of the worker (the context ends during the fetch) returns the error, so River runs the job again. The
// run stays RUNNING and is not set FAILED.
func TestAStopOfTheWorkerLeavesTheRunRunningAndReturnsTheError(t *testing.T) {
	e := newSyncEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.fetch.onFetch = cancel
	e.fetch.err = context.Canceled
	run := e.queuedRun()

	err := e.svc.RunSourceSync(ctx, run)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if got := e.runRow(run); got != "RUNNING|0|0|0|0" {
		t.Fatalf("run row = %s, want RUNNING", got)
	}
}

// J01: the worker type runs the same body. With no source URL in the process configuration, the run it takes ends
// SKIPPED and no call happens.
func TestTheWorkerRunsTheSourceBody(t *testing.T) {
	e := newSyncEnv(t)
	run := e.queuedRun()

	err := calendar.NewSourceSyncWorker(e.deps).Work(context.Background(), fakeJob(calendar.SourceSyncArgs{RunID: run}))

	if err != nil || e.runRow(run) != "SKIPPED|0|0|0|0" {
		t.Fatalf("err = %v, run row = %s", err, e.runRow(run))
	}
}

// J01, J09: the source worker and the two periodic jobs are registered.
func TestRegisterJobsAddsTheSourceWorker(t *testing.T) {
	e := newNotifyEnv(t, day23, true)
	workers := river.NewWorkers()

	periodic, err := calendar.RegisterJobs(workers, e.deps)

	if err != nil || len(periodic) != 2 {
		t.Fatalf("periodic = %d, err = %v", len(periodic), err)
	}
	if err := river.AddWorkerSafely(workers, calendar.NewSourceSyncWorker(e.deps)); err == nil {
		t.Fatal("a second registration of the source worker succeeded: it was not registered")
	}
}

// C-AC52: the status reads the last success, the last failure, and the next weekly run. The failure has the short
// code only; the handler adds the text.
func TestTheStatusReadsTheLastSuccessAndTheLastFailure(t *testing.T) {
	e := newSyncEnv(t)
	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, finished_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'SUCCEEDED', '2026-12-20 03:00+00', '2026-12-20 03:00:05+00', now())`)
	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, finished_at, error_code, updated_at)
		VALUES ('MANUAL', 'API', 'FAILED', '2026-12-22 03:00+00', '2026-12-22 03:00:05+00', 'SOURCE_FETCH_FAILED', now())`)

	st, err := e.svc.SourceStatus(context.Background())

	if err != nil || !st.Enabled || !st.Configured || st.Host != "holidays.example.test" {
		t.Fatalf("status = %+v, err = %v", st, err)
	}
	if st.LastSuccessAt == nil || !st.LastSuccessAt.Equal(time.Date(2026, 12, 20, 3, 0, 5, 0, time.UTC)) {
		t.Fatalf("last success = %v", st.LastSuccessAt)
	}
	if st.LastFailure == nil || st.LastFailure.ErrorCode != "SOURCE_FETCH_FAILED" || !st.LastFailure.At.Equal(time.Date(2026, 12, 22, 3, 0, 5, 0, time.UTC)) {
		t.Fatalf("last failure = %+v", st.LastFailure)
	}
	if st.NextRunAt == nil || !st.NextRunAt.Equal(time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("next run = %v, want Monday 03:00 Asia/Jakarta", st.NextRunAt)
	}
}

// C-AC52: the list holds the last 20 runs, newest first. The days come from the latest SUCCEEDED run that covers the
// year, and a year that no run covers has none.
func TestTheRunListAndTheDayListReadTheLatestRuns(t *testing.T) {
	e := newSyncEnv(t)
	for i := 0; i < 22; i++ {
		mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, finished_at, updated_at)
			VALUES ('SCHEDULE', 'API', 'SKIPPED', '2026-11-01 03:00+00'::timestamptz + make_interval(days => $1), '2026-11-01 03:00+00'::timestamptz + make_interval(days => $1), now())`, i)
	}
	runs, err := e.svc.ListSourceRuns(context.Background())
	if err != nil || len(runs) != 20 {
		t.Fatalf("runs = %d, err = %v, want 20", len(runs), err)
	}
	if !runs[0].StartedAt.After(runs[19].StartedAt) {
		t.Fatalf("runs are not newest first: %v then %v", runs[0].StartedAt, runs[19].StartedAt)
	}

	mustExec(t, e.pool, `DELETE FROM calendar_source_runs`)
	older := e.mustPromote(year2027, snat("2027-03-11", "Libur Lama"))
	// The test clock is fixed, so both runs end at the same instant. Move the first one back to give an order.
	mustExec(t, e.pool, `UPDATE calendar_source_runs SET finished_at = finished_at - interval '1 day' WHERE id = $1`, older.RunID)
	e.mustPromote(year2027, snat("2027-03-11", "Libur Baru"), scol("2027-03-12", "Cuti Baru"))

	days, err := e.svc.ListSourceDays(context.Background(), 2027)
	if err != nil || len(days) != 2 || days[0].Name != "Libur Baru" || days[1].Kind != calendar.SourceKindCollective {
		t.Fatalf("days = %+v, err = %v, want the two days of the latest run in date order", days, err)
	}
	if none, err := e.svc.ListSourceDays(context.Background(), 2026); err != nil || len(none) != 0 {
		t.Fatalf("days of an uncovered year = %+v, err = %v, want none", none, err)
	}
}

// D12, BR33: the unique index of one active run is the guard. While another transaction holds an uncommitted QUEUED
// run, the start waits on the index. After the commit it answers 409 SYNC_RUNNING and queues no job.
func TestTheStartWaitsOnTheActiveRunIndexAndThenAnswers409(t *testing.T) {
	e := newSyncEnv(t)
	hold := e.holdTx()
	ctx := context.Background()
	if _, err := hold.Exec(ctx, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at)
		VALUES ('MANUAL', 'API', 'QUEUED', now(), now())`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.StartSourceRun(e.as(e.hr))
		done <- err
	}()

	assertBlocks(t, done, "the start")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	wantApp(t, <-done, 409, "SYNC_RUNNING")
	if e.runCount() != 1 || e.jobCount(calendar.KindSourceSync) != 0 {
		t.Fatalf("runs = %d, jobs = %d, want 1 and 0", e.runCount(), e.jobCount(calendar.KindSourceSync))
	}
}
