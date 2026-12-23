package calendar_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// srcFx is the sync env (notifying service, job client, fake source, calendar that follows the source) with the helpers
// of the source CSV import.
type srcFx struct{ *syncEnv }

func newSrcFx(t *testing.T) *srcFx {
	t.Helper()
	e := newSyncEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	return &srcFx{syncEnv: e}
}

func (s *srcFx) table(rows ...string) *csvimport.Table {
	s.t.Helper()
	text := "DATE,KIND,NAME\r\n" + strings.Join(rows, "\r\n") + "\r\n"
	table, err := csvimport.Read(strings.NewReader(text), calendar.SourceImportSpec(), calendar.SourceImportLimits())
	if err != nil {
		s.t.Fatalf("read the test file: %v", err)
	}
	return table
}

func (s *srcFx) preview(rows ...string) contract.SourceImportPreview {
	s.t.Helper()
	p, err := s.svc.PreviewSourceImport(s.as(s.hr), s.table(rows...))
	if err != nil {
		s.t.Fatalf("preview: %v", err)
	}
	return p
}

func (s *srcFx) queued(rows ...string) string {
	s.t.Helper()
	p := s.preview(rows...)
	if _, err := s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId); err != nil {
		s.t.Fatalf("execute: %v", err)
	}
	return p.ImportId
}

func (s *srcFx) runJob(importID string, attempt int) error {
	s.t.Helper()
	return calendar.NewSourceImportWorker(s.deps).Work(context.Background(), &river.Job[calendar.SourceImportArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: 3},
		Args:   calendar.SourceImportArgs{ImportID: importID, OwnerAccountID: s.hr.ID},
	})
}

func (s *srcFx) importState(importID string) (state string, progress, chunks int, code string) {
	s.t.Helper()
	row := s.pool.QueryRow(context.Background(), `SELECT state, progress::int, chunks_done::int, COALESCE(failed_code, '') FROM import_runs WHERE id = $1`, importID)
	if err := row.Scan(&state, &progress, &chunks, &code); err != nil {
		s.t.Fatal(err)
	}
	return
}

func (s *srcFx) jobCount() int {
	return queryInt(s.t, s.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_source_csv_import'`)
}

func (s *srcFx) nothingStored() {
	s.t.Helper()
	for _, table := range []string{"calendar_source_runs", "calendar_source_days", "calendar_source_run_years"} {
		if n := queryInt(s.t, s.pool, `SELECT count(*)::int FROM `+table); n != 0 {
			s.t.Fatalf("%s holds %d rows, want 0", table, n)
		}
	}
	if n := queryInt(s.t, s.pool, `SELECT count(*)::int FROM calendar_changes WHERE origin = 'SYNC'`); n != 0 {
		s.t.Fatalf("SYNC requests = %d, want 0", n)
	}
}

const goodSource = "2027-03-11,NATIONAL_HOLIDAY,Hari Raya Nyepi"

// C-AC85 (source), BR54: the execute changes the run to queued, inserts the unique job, and writes its activity line with
// the import id and the day count. It writes no snapshot yet.
func TestSourceExecuteQueuesTheRunTheJobAndTheActivityLine(t *testing.T) {
	s := newSrcFx(t)
	p := s.preview(goodSource, "2027-03-12,COLLECTIVE_LEAVE,Cuti Bersama Nyepi")
	before := s.activityLines()

	got, err := s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId)

	if err != nil || got.ImportId != p.ImportId || got.State != "queued" {
		t.Fatalf("execute = %+v, %v", got, err)
	}
	if state, _, _, _ := s.importState(p.ImportId); state != "queued" || s.jobCount() != 1 || s.activityLines() != before+1 {
		t.Fatalf("state %s jobs %d lines %d, want queued, 1, %d", state, s.jobCount(), s.activityLines(), before+1)
	}
	desc := queryString(t, s.pool, `SELECT description FROM logging_activities WHERE email = $1 ORDER BY created_at DESC LIMIT 1`, s.hr.Email)
	if !strings.Contains(desc, p.ImportId) || !strings.Contains(desc, "2 days") {
		t.Fatalf("activity line = %q, want the import id and the day count", desc)
	}
	s.nothingStored()
}

// C-AC87: a preview with an error row answers 422 IMPORT_HAS_ERRORS and stores nothing: no job, the run stays previewed.
func TestSourceExecuteRefusesAPreviewWithAnErrorRow(t *testing.T) {
	s := newSrcFx(t)
	p := s.preview(goodSource, "2027-13-01,NATIONAL_HOLIDAY,Bad date")

	_, err := s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId)

	wantAppError(t, err, http.StatusUnprocessableEntity, "IMPORT_HAS_ERRORS")
	if state, _, _, _ := s.importState(p.ImportId); state != "previewed" || s.jobCount() != 0 {
		t.Fatalf("state %s jobs %d, want previewed and 0", state, s.jobCount())
	}
	s.nothingStored()
}

// C-AC88: a worker run that is QUEUED or RUNNING answers 409 SYNC_RUNNING before anything is queued.
func TestSourceExecuteAnswers409WhileAWorkerRunIsActive(t *testing.T) {
	s := newSrcFx(t)
	p := s.preview(goodSource)
	mustExec(t, s.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at) VALUES ('SCHEDULE', 'API', 'QUEUED', now(), now())`)

	_, err := s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId)

	wantAppError(t, err, http.StatusConflict, "SYNC_RUNNING")
	if state, _, _, _ := s.importState(p.ImportId); state != "previewed" || s.jobCount() != 0 {
		t.Fatalf("state %s jobs %d, want previewed and 0", state, s.jobCount())
	}
}

// BR48: a second execute is 409, a foreign, unknown, or another-type run is 404, and an old preview is 400.
func TestSourceExecuteKeepsTheRunPrivateAndRefusesASecondAndAnExpiredRun(t *testing.T) {
	s := newSrcFx(t)
	p := s.preview(goodSource)

	_, err := s.svc.ExecuteSourceImport(s.as(s.scopedA), p.ImportId)
	wantAppError(t, err, http.StatusNotFound, "")
	_, err = s.svc.ExecuteSourceImport(s.as(s.hr), "00000000-0000-4000-8000-000000000000")
	wantAppError(t, err, http.StatusNotFound, "")
	mustExec(t, s.pool, `UPDATE import_runs SET import_type = 'entries' WHERE id = $1`, p.ImportId)
	_, err = s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId)
	wantAppError(t, err, http.StatusNotFound, "")
	mustExec(t, s.pool, `UPDATE import_runs SET import_type = 'source' WHERE id = $1`, p.ImportId)

	if _, err := s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId); err != nil {
		t.Fatalf("execute: %v", err)
	}
	_, err = s.svc.ExecuteSourceImport(s.as(s.hr), p.ImportId)
	wantAppError(t, err, http.StatusConflict, "")

	old := s.preview("2027-04-01,NATIONAL_HOLIDAY,Old")
	mustExec(t, s.pool, `UPDATE import_runs SET expires_at = now() - interval '1 minute' WHERE id = $1`, old.ImportId)
	_, err = s.svc.ExecuteSourceImport(s.as(s.hr), old.ImportId)
	wantAppError(t, err, http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")
	if s.jobCount() != 1 {
		t.Fatalf("jobs = %d, want 1", s.jobCount())
	}
}

// C-AC49, C-AC64: a good file gives a SUCCEEDED run of kind CSV and trigger UPLOAD started by the owner, the days, the
// covered years, and the SYNC request, and no entry before approval. The import run completes with the result.
func TestSourceJobStoresTheSnapshotTheRunAndTheRequest(t *testing.T) {
	s := newSrcFx(t)
	id := s.queued(goodSource, "2027-03-12,COLLECTIVE_LEAVE,Cuti Bersama Nyepi", "2026-12-23,NATIONAL_HOLIDAY,Hari Ini")

	if err := s.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}

	var runID, got string
	row := s.pool.QueryRow(t.Context(), `SELECT id, trigger::text || '|' || kind::text || '|' || status::text || '|' || started_by FROM calendar_source_runs`)
	if err := row.Scan(&runID, &got); err != nil || got != "UPLOAD|CSV|SUCCEEDED|"+s.hr.ID {
		t.Fatalf("run = %s, %v; want UPLOAD|CSV|SUCCEEDED|<owner>", got, err)
	}
	if n := s.snapshotRows(runID); n != 3 {
		t.Fatalf("snapshot days = %d, want 3", n)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM calendar_source_run_years`); n != 2 {
		t.Fatalf("covered years = %d, want 2", n)
	}
	change := s.pendingSync(s.cal.ID)
	if change == "" || s.syncItems(change) != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Hari Raya Nyepi,ADD|2027-03-12|OFF|COLLECTIVE_LEAVE|Cuti Bersama Nyepi" {
		t.Fatalf("request %q items %s", change, s.syncItems(change))
	}
	if s.entryCount() != 0 {
		t.Fatalf("entries = %d, want 0 before approval", s.entryCount())
	}
	state, progress, chunks, _ := s.importState(id)
	if state != "completed" || progress != 100 || chunks != 1 {
		t.Fatalf("import run = %s %d %d, want completed 100 1", state, progress, chunks)
	}
	var res contract.SourceImportResult
	raw := queryString(t, s.pool, `SELECT result::text FROM import_runs WHERE id = $1`, id)
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		t.Fatalf("result %s: %v", raw, err)
	}
	if res.RunId != runID || res.Created != 3 || res.RequestsCreated != 1 || res.SkippedPast != 1 || res.Skipped != 0 || res.Updated != 0 || res.Failed != 0 {
		t.Fatalf("result = %+v, want run %s, 3 created, 1 request, 1 past", res, runID)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM import_runs WHERE id = $1 AND payload IS NULL`, id); n != 1 {
		t.Fatal("the payload is not deleted at completed")
	}
}

// J06: the worker refuses empty args with JobCancel.
func TestSourceJobCancelsEmptyArgs(t *testing.T) {
	s := newSrcFx(t)
	w := calendar.NewSourceImportWorker(s.deps)
	for _, args := range []calendar.SourceImportArgs{{}, {ImportID: "x"}, {OwnerAccountID: "y"}} {
		err := w.Work(context.Background(), &river.Job[calendar.SourceImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: args})
		var cancel *rivertype.JobCancelError
		if !errors.As(err, &cancel) {
			t.Fatalf("args %+v: error = %v, want a JobCancel", args, err)
		}
	}
}

// C-AC67, D03: a failure inside the transaction stores no run, no day, no year, and no request, leaves the old state,
// and River retries. The last failed attempt gives the import run `failed`.
func TestSourceJobFailureStoresNothingAndTheLastAttemptFailsTheRun(t *testing.T) {
	s := newSrcFx(t)
	id := s.queued(goodSource)
	mustExec(t, s.pool, `CREATE OR REPLACE FUNCTION cal_test_fail_sync() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql`)
	mustExec(t, s.pool, `CREATE TRIGGER cal_test_fail_sync BEFORE INSERT ON calendar_changes FOR EACH ROW EXECUTE FUNCTION cal_test_fail_sync()`)
	remove := func() { mustExec(t, s.pool, `DROP TRIGGER IF EXISTS cal_test_fail_sync ON calendar_changes`) }
	t.Cleanup(remove)

	if err := s.runJob(id, 1); err == nil {
		t.Fatal("first attempt succeeded, want the injected failure")
	}
	s.nothingStored()
	if state, _, chunks, _ := s.importState(id); state != "active" || chunks != 0 {
		t.Fatalf("after the failure: %s chunks %d, want active 0", state, chunks)
	}

	if err := s.runJob(id, 3); err == nil {
		t.Fatal("last attempt succeeded, want the failure")
	}
	s.nothingStored()
	if state, _, _, code := s.importState(id); state != "failed" || code != "INTERNAL" {
		t.Fatalf("run = %s %s, want failed INTERNAL", state, code)
	}

	remove()
}

// C-AC88: an active worker run makes the insert of the upload run fail. The job returns the error, River retries it, and
// it succeeds when the worker run has ended.
func TestSourceJobRetriesWhileAWorkerRunIsActive(t *testing.T) {
	s := newSrcFx(t)
	id := s.queued(goodSource)
	active := queryString(t, s.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'RUNNING', now(), now()) RETURNING id`)

	if err := s.runJob(id, 1); err == nil {
		t.Fatal("job succeeded while a worker run is active, want an error for the retry")
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM calendar_source_days`); n != 0 {
		t.Fatalf("snapshot days = %d, want 0", n)
	}

	mustExec(t, s.pool, `UPDATE calendar_source_runs SET status = 'SUCCEEDED', finished_at = now() WHERE id = $1`, active)
	if err := s.runJob(id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if state, _, _, _ := s.importState(id); state != "completed" {
		t.Fatalf("state = %s, want completed", state)
	}
}

// C-AC89: a retry after the commit finds chunks_done 1, completes the run record only, and makes no second run or
// request.
func TestSourceJobRetryAfterTheCommitMakesNoSecondRun(t *testing.T) {
	s := newSrcFx(t)
	id := s.queued(goodSource)
	if err := s.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}
	s.reopenAsAfterCommit(id)
	runs := queryInt(t, s.pool, `SELECT count(*)::int FROM calendar_source_runs`)

	if err := s.runJob(id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}

	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM calendar_source_runs`); n != runs {
		t.Fatalf("runs = %d, want %d", n, runs)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM calendar_changes WHERE origin = 'SYNC'`); n != 1 {
		t.Fatalf("SYNC requests = %d, want 1", n)
	}
	var res contract.SourceImportResult
	raw := queryString(t, s.pool, `SELECT result::text FROM import_runs WHERE id = $1`, id)
	if err := json.Unmarshal([]byte(raw), &res); err != nil || res.RequestsCreated != 1 || res.Created != 1 || res.RunId == "" {
		t.Fatalf("result = %s, %v; want the counts of the first run", raw, err)
	}
}

// reopenAsAfterCommit puts a completed run back to the state of a crash after the chunk commit: active, with the
// partial result that the chunk transaction stored (the id of its source run), and no final result.
func (s *srcFx) reopenAsAfterCommit(importID string) {
	s.t.Helper()
	var res contract.SourceImportResult
	raw := queryString(s.t, s.pool, `SELECT result::text FROM import_runs WHERE id = $1`, importID)
	if err := json.Unmarshal([]byte(raw), &res); err != nil || res.RunId == "" {
		s.t.Fatalf("result = %s, %v; want the source run id", raw, err)
	}
	mustExec(s.t, s.pool, `UPDATE import_runs SET state = 'active', result = jsonb_build_object('source_run_id', $2::text) WHERE id = $1`, importID, res.RunId)
}

// J03, BR37: two previews of one actor run one after the other. A retry of the first after its commit reads the counts of
// its own source run, not the newer run of the second.
func TestSourceJobRetryAfterTheCommitReadsItsOwnRun(t *testing.T) {
	s := newSrcFx(t)
	first := s.queued(goodSource)
	second := s.queued("2027-05-01,NATIONAL_HOLIDAY,Hari Buruh", "2027-05-02,COLLECTIVE_LEAVE,Cuti Bersama")
	if err := s.runJob(first, 1); err != nil {
		t.Fatalf("first job: %v", err)
	}
	if err := s.runJob(second, 1); err != nil {
		t.Fatalf("second job: %v", err)
	}
	// The test clock is fixed: make the second source run clearly the newer one.
	mustExec(t, s.pool, `UPDATE calendar_source_runs SET started_at = now() + interval '2 days' WHERE rows_fetched = 2`)
	s.reopenAsAfterCommit(first)

	if err := s.runJob(first, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}

	var res contract.SourceImportResult
	raw := queryString(t, s.pool, `SELECT result::text FROM import_runs WHERE id = $1`, first)
	if err := json.Unmarshal([]byte(raw), &res); err != nil || res.Created != 1 {
		t.Fatalf("result = %s, %v; want the 1 day of the first run, not the 2 of the second", raw, err)
	}
}

// L381: while another transaction holds an active run (the unique index), the job waits. After it ends, the job finishes.
func TestSourceJobWaitsForTheActiveRunIndex(t *testing.T) {
	s := newSrcFx(t)
	id := s.queued(goodSource)
	tx, err := s.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at) VALUES ('MANUAL', 'API', 'RUNNING', now(), now())`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.runJob(id, 1) }()

	select {
	case err := <-done:
		t.Fatalf("the job ended while the index was held: %v", err)
	case <-time.After(700 * time.Millisecond):
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("job after the lock: %v", err)
	}
	if n := queryInt(t, s.pool, `SELECT count(*)::int FROM calendar_source_runs WHERE kind = 'CSV'`); n != 1 {
		t.Fatalf("CSV runs = %d, want 1", n)
	}
}

// T19: the worker run and the CSV job reach the reconcile through one function. The source holds one call of
// reconcileCalendar, in sync_service.go.
func TestTheWorkerRunAndTheCSVJobShareOneReconcile(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, "s.reconcileCalendar(") {
				calls++
				if f != "sync_service.go" {
					t.Fatalf("reconcileCalendar is called in %s", f)
				}
			}
		}
	}
	if calls != 1 {
		t.Fatalf("calls of reconcileCalendar = %d, want 1", calls)
	}
}

// BR54: the status route answers the result of the source import, and the old upload route is gone.
func TestTheOldUploadRouteIsGone(t *testing.T) {
	raw, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "/source/csv") || !strings.Contains(string(raw), "/import/source/execute") {
		t.Fatal("routes.go must not hold /source/csv and must hold /import/source/execute")
	}
}
