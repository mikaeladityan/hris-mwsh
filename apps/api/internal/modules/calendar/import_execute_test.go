package calendar_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// jobFx is the import fixture with the notifying service, a movable clock, and an insert-only River client.
type jobFx struct {
	*importFx
	env *notifyEnv
}

func newJobFx(t *testing.T) *jobFx {
	t.Helper()
	e := newNotifyEnv(t, day23, true)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	return &jobFx{importFx: importFxOf(t, e.fixture), env: e}
}

// twoCalendarRows are valid rows for Kantor and Cabang.
func (j *jobFx) twoCalendarRows() []string {
	return []string{
		j.row("", "", "2027-01-04", "OFF", "Kantor satu"),
		j.row("", "", "2027-01-05", "OFF", "Kantor dua"),
		j.row("Kalender Cabang", "", "2027-01-06", "OFF", "Cabang satu"),
	}
}

func (j *jobFx) executeAs(user context.Context, importID string) (contract.ImportEnqueued, error) {
	return j.svc.ExecuteEntryImport(user, importID)
}

func (j *jobFx) jobCount() int {
	return queryInt(j.t, j.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_entry_import'`)
}

func wantAppError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var appErr *httpx.AppError
	if !errors.As(err, &appErr) || appErr.Status != status || (code != "" && appErr.Code != code) {
		t.Fatalf("error = %v, want status %d code %q", err, status, code)
	}
}

// C-AC85, C-AC81: the execute changes the run to queued, inserts the unique job, and writes its activity line in
// one transaction. The line holds the import id and the two counts, and no cell of the file.
func TestEntryExecuteQueuesTheRunTheJobAndTheActivityLine(t *testing.T) {
	j := newJobFx(t)
	p := j.hrPreview(append(j.twoCalendarRows(), csvRow("CALA", "", "", "2027-01-07", "OFF", "BAD_CODE", "secret-name"))...)
	linesBefore := j.activityLines()

	got, err := j.executeAs(j.as(j.hr), p.ImportId)

	if err != nil || got.ImportId != p.ImportId || got.State != contract.ImportRunState("queued") {
		t.Fatalf("execute = %+v, %v; want the queued run", got, err)
	}
	if state := queryString(t, j.pool, `SELECT state FROM import_runs WHERE id = $1`, p.ImportId); state != "queued" {
		t.Fatalf("state = %s, want queued", state)
	}
	if n := j.jobCount(); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
	if n := j.activityLines(); n != linesBefore+1 {
		t.Fatalf("activity lines = %d, want %d", n, linesBefore+1)
	}
	desc := queryString(t, j.pool, `SELECT description FROM logging_activities WHERE email = $1 ORDER BY created_at DESC LIMIT 1`, j.hr.Email)
	if !strings.Contains(desc, p.ImportId) || !strings.Contains(desc, "3 valid") || !strings.Contains(desc, "1 error") || strings.Contains(desc, "secret-name") {
		t.Fatalf("activity line = %q, want the import id and both counts and no cell", desc)
	}
}

// C-AC81: a second execute answers 409, and two parallel executes make one job.
func TestEntryExecuteASecondTimeAnswers409AndParallelCallsMakeOneJob(t *testing.T) {
	j := newJobFx(t)
	p := j.hrPreview(j.twoCalendarRows()...)

	var wg sync.WaitGroup
	results := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = j.executeAs(j.as(j.hr), p.ImportId)
		}()
	}
	wg.Wait()

	wins := 0
	for _, err := range results {
		if err == nil {
			wins++
			continue
		}
		wantAppError(t, err, http.StatusConflict, "")
	}
	if wins != 1 || j.jobCount() != 1 {
		t.Fatalf("wins = %d, jobs = %d, want 1 and 1", wins, j.jobCount())
	}
	_, err := j.executeAs(j.as(j.hr), p.ImportId)
	wantAppError(t, err, http.StatusConflict, "")
}

// C-AC76, C-AC80: 0 valid rows is 400 IMPORT_NO_VALID_ROWS, an expired run is 400 IMPORT_PREVIEW_EXPIRED, and a
// foreign, an unknown, or a malformed id is 404. Nothing is queued.
func TestEntryExecuteRefusesAnEmptyAnExpiredAndAForeignRun(t *testing.T) {
	j := newJobFx(t)
	empty := j.hrPreview(csvRow("CALA", "", "", "2027-01-07", "OFF", "BAD_CODE", "x"))
	_, err := j.executeAs(j.as(j.hr), empty.ImportId)
	wantAppError(t, err, http.StatusBadRequest, "IMPORT_NO_VALID_ROWS")

	old := j.hrPreview(j.twoCalendarRows()...)
	mustExec(t, j.pool, `UPDATE import_runs SET expires_at = now() - interval '1 minute' WHERE id = $1`, old.ImportId)
	_, err = j.executeAs(j.as(j.hr), old.ImportId)
	wantAppError(t, err, http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")

	mine := j.hrPreview(j.twoCalendarRows()...)
	_, err = j.executeAs(j.as(j.scopedA), mine.ImportId)
	wantAppError(t, err, http.StatusNotFound, "")
	mustExec(t, j.pool, `UPDATE import_runs SET module = 'schedule' WHERE id = $1`, mine.ImportId)
	_, err = j.executeAs(j.as(j.hr), mine.ImportId)
	wantAppError(t, err, http.StatusNotFound, "")
	_, err = j.executeAs(j.as(j.hr), "00000000-0000-4000-8000-000000000000")
	wantAppError(t, err, http.StatusNotFound, "")
	_, err = j.executeAs(j.as(j.hr), "not-a-uuid")
	wantAppError(t, err, http.StatusNotFound, "")
	if n := j.jobCount(); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}
