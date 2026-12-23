package calendar_test

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
)

// runJob runs the worker once with the given attempt of three.
func (j *jobFx) runJob(importID string, attempt int) error {
	j.t.Helper()
	w := calendar.NewEntryImportWorker(j.env.deps)
	return w.Work(context.Background(), &river.Job[calendar.EntryImportArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: 3},
		Args:   calendar.EntryImportArgs{ImportID: importID, OwnerAccountID: j.hr.ID},
	})
}

// queued previews and executes the rows as the HR actor and returns the import id.
func (j *jobFx) queued(rows ...string) string {
	j.t.Helper()
	p := j.hrPreview(rows...)
	if _, err := j.executeAs(j.as(j.hr), p.ImportId); err != nil {
		j.t.Fatalf("execute: %v", err)
	}
	return p.ImportId
}

func (j *jobFx) runState(importID string) (state string, progress, chunks int, code string) {
	j.t.Helper()
	row := j.pool.QueryRow(context.Background(), `SELECT state, progress::int, chunks_done::int, COALESCE(failed_code, '') FROM import_runs WHERE id = $1`, importID)
	if err := row.Scan(&state, &progress, &chunks, &code); err != nil {
		j.t.Fatal(err)
	}
	return
}

func (j *jobFx) result(importID string) contract.EntryImportResult {
	j.t.Helper()
	raw := queryString(j.t, j.pool, `SELECT result::text FROM import_runs WHERE id = $1`, importID)
	var out contract.EntryImportResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		j.t.Fatalf("result %s: %v", raw, err)
	}
	return out
}

// requestsOf returns the item counts of the requests of the actor by calendar id.
func (j *jobFx) requestsOf() map[string]int {
	j.t.Helper()
	rows, err := j.pool.Query(context.Background(), `SELECT c.calendar_id, (SELECT count(*) FROM calendar_change_items i WHERE i.change_id = c.id)::int
		FROM calendar_changes c WHERE c.maker_account_id = $1`, j.hr.ID)
	if err != nil {
		j.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			j.t.Fatal(err)
		}
		out[id] = n
	}
	return out
}

// C-AC69, C-AC76, C-AC82, C-AC85: the job makes one request for each calendar with its item count, the uploader as
// maker, status PENDING, and no entry before approval. The run completes with progress 100, the payload is deleted,
// and each request writes one activity line without cell data.
func TestEntryJobMakesOneRequestForEachCalendarAndNoEntry(t *testing.T) {
	j := newJobFx(t)
	id := j.queued(append(j.twoCalendarRows(), csvRow("CALA", "", "", "2027-01-08", "OFF", "BAD_CODE", "secret-name"))...)
	linesBefore := j.activityLines()

	if err := j.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}

	got := j.requestsOf()
	if len(got) != 2 || got[j.cal.ID] != 2 || got[j.branch.ID] != 1 {
		t.Fatalf("requests by calendar = %v, want 2 items for Kantor and 1 for Cabang", got)
	}
	if n := queryInt(t, j.pool, `SELECT count(*)::int FROM calendar_changes WHERE status = 'PENDING' AND origin = 'MANUAL' AND maker_account_id = $1`, j.hr.ID); n != 2 {
		t.Fatalf("pending manual requests = %d, want 2", n)
	}
	if n := queryInt(t, j.pool, `SELECT count(*)::int FROM calendar_entries WHERE created_by_change_id IN (SELECT id FROM calendar_changes WHERE maker_account_id = $1)`, j.hr.ID); n != 0 {
		t.Fatalf("entries = %d, want 0 before approval", n)
	}
	state, progress, chunks, _ := j.runState(id)
	if state != "completed" || progress != 100 || chunks != 2 {
		t.Fatalf("run = %s progress %d chunks %d, want completed 100 2", state, progress, chunks)
	}
	if n := queryInt(t, j.pool, `SELECT count(*)::int FROM import_runs WHERE id = $1 AND payload IS NULL`, id); n != 1 {
		t.Fatal("the payload is not deleted at completed")
	}
	res := j.result(id)
	if res.Created != 3 || res.Skipped != 0 || len(res.Requests) != 2 {
		t.Fatalf("result = %+v, want 3 created, 0 skipped, 2 requests", res)
	}
	if res.Requests[0].Calendar.Id >= res.Requests[1].Calendar.Id {
		t.Fatalf("requests = %+v, want ascending calendar id", res.Requests)
	}
	if n := j.activityLines(); n != linesBefore+2 {
		t.Fatalf("activity lines = %d, want %d (one for each request)", n, linesBefore+2)
	}
	desc := queryString(t, j.pool, `SELECT description FROM logging_activities WHERE email = $1 ORDER BY created_at DESC LIMIT 1`, j.hr.Email)
	if desc == "" || !containsAll(desc, "via import") || containsAll(desc, "Kantor satu") || containsAll(desc, "secret-name") {
		t.Fatalf("activity line = %q, want the calendar name, the count, and via import, and no cell", desc)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

// J06: the worker refuses empty args with JobCancel.
func TestEntryJobCancelsEmptyArgs(t *testing.T) {
	j := newJobFx(t)
	w := calendar.NewEntryImportWorker(j.env.deps)
	for _, args := range []calendar.EntryImportArgs{{}, {ImportID: "x"}, {OwnerAccountID: "y"}} {
		err := w.Work(context.Background(), &river.Job[calendar.EntryImportArgs]{JobRow: &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3}, Args: args})
		var cancel *rivertype.JobCancelError
		if !errors.As(err, &cancel) {
			t.Fatalf("args %+v: error = %v, want a JobCancel", args, err)
		}
	}
}

// C-AC79: the re-check skips a row whose date began or whose calendar got a live entry since the preview. The other
// rows still make the request. The skipped rows are in the result with their codes.
func TestEntryJobChecksEveryRowAgainAndSkipsTheOnesThatNoLongerPass(t *testing.T) {
	j := newJobFx(t)
	id := j.queued(
		j.row("", "", "2027-01-04", "OFF", "Begun by then"),                 // 2
		j.row("", "", "2027-01-20", "OFF", "Gets an entry"),                 // 3
		j.row("", "", "2027-01-21", "OFF", "Still fine"),                    // 4
		j.row("Kalender Cabang", "", "2027-01-22", "OFF", "Other calendar"), // 5
	)
	j.liveEntry("2027-01-20", "OFF", "New entry", "*")
	j.env.clock.set(time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC))

	if err := j.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}

	got := j.requestsOf()
	if got[j.cal.ID] != 1 || got[j.branch.ID] != 1 {
		t.Fatalf("requests = %v, want 1 item each", got)
	}
	res := j.result(id)
	if res.Created != 2 || res.Skipped != 2 || res.IssuesTotal != 2 {
		t.Fatalf("result = %+v, want 2 created and 2 skipped", res)
	}
	codes := map[int]string{}
	for _, is := range res.Issues {
		codes[is.RowNumber] = is.Code
	}
	if codes[2] != "DATE_BEGUN" || codes[3] != "ENTRY_EXISTS" {
		t.Fatalf("skipped codes = %v, want DATE_BEGUN at row 2 and ENTRY_EXISTS at row 3", codes)
	}
}

// C-AC78 (job part): a company that lost its workflow steps since the preview is skipped with NO_APPROVAL_FLOW and
// makes no request.
func TestEntryJobSkipsACompanyThatLostItsWorkflowSteps(t *testing.T) {
	j := newJobFx(t)
	id := j.queued(j.twoCalendarRows()...)
	mustExec(t, j.pool, `INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at)
		VALUES ('calendar.change_approval', $1, '2026-01-01', now())`, j.companyA)

	if err := j.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}

	if got := j.requestsOf(); len(got) != 0 {
		t.Fatalf("requests = %v, want none", got)
	}
	res := j.result(id)
	if res.Created != 0 || res.Skipped != 3 || len(res.Requests) != 0 {
		t.Fatalf("result = %+v, want 3 skipped", res)
	}
	for _, is := range res.Issues {
		if is.Code != "NO_APPROVAL_FLOW" {
			t.Fatalf("issue = %+v, want NO_APPROVAL_FLOW", is)
		}
	}
}

// failOn installs a trigger that makes the insert of a request for the calendar fail, and removes it at cleanup.
func (j *jobFx) failOn(calendarID string) (remove func()) {
	j.t.Helper()
	mustExec(j.t, j.pool, `CREATE OR REPLACE FUNCTION cal_test_fail_import() RETURNS trigger AS $$
		BEGIN IF NEW.calendar_id = '`+calendarID+`' THEN RAISE EXCEPTION 'injected failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`)
	mustExec(j.t, j.pool, `DROP TRIGGER IF EXISTS cal_test_fail_import ON calendar_changes`)
	mustExec(j.t, j.pool, `CREATE TRIGGER cal_test_fail_import BEFORE INSERT ON calendar_changes FOR EACH ROW EXECUTE FUNCTION cal_test_fail_import()`)
	remove = func() {
		mustExec(j.t, j.pool, `DROP TRIGGER IF EXISTS cal_test_fail_import ON calendar_changes`)
	}
	j.t.Cleanup(remove)
	return remove
}

// threeCalendars returns the ids of three calendars of company A in ascending id order, with rows for each.
func (j *jobFx) threeCalendars() (ids []string, rows []string) {
	j.t.Helper()
	third := j.newCalendar(j.companyA, "Kalender Tiga", false)
	names := map[string]string{j.cal.ID: "Kalender Kantor", j.branch.ID: "Kalender Cabang", third.ID: "Kalender Tiga"}
	for id := range names {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for i, id := range ids {
		rows = append(rows, j.row(names[id], "", "2027-02-0"+string(rune('1'+i)), "OFF", "Hari "+names[id]))
	}
	return ids, rows
}

// C-AC81, C-AC82: a failure after group 2 of 3 is retried and resumes at chunks_done. No second request is made, the
// keys hold one row each, and the result lists the three requests.
func TestEntryJobResumesAtTheChunkAfterAFailure(t *testing.T) {
	j := newJobFx(t)
	ids, rows := j.threeCalendars()
	id := j.queued(rows...)
	remove := j.failOn(ids[2])

	if err := j.runJob(id, 1); err == nil {
		t.Fatal("first attempt succeeded, want the injected failure")
	}

	state, progress, chunks, _ := j.runState(id)
	if state != "active" || chunks != 2 || progress != 67 {
		t.Fatalf("after the failure: %s progress %d chunks %d, want active 67 2", state, progress, chunks)
	}
	if got := j.requestsOf(); len(got) != 2 {
		t.Fatalf("requests after the failure = %v, want 2", got)
	}

	remove()
	if err := j.runJob(id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := j.requestsOf(); len(got) != 3 {
		t.Fatalf("requests after the retry = %v, want 3 with no second request", got)
	}
	if n := queryInt(t, j.pool, `SELECT count(*)::int FROM calendar_requests WHERE account_id = $1`, j.hr.ID); n != 3 {
		t.Fatalf("idempotency rows = %d, want 3", n)
	}
	if state, _, _, _ := j.runState(id); state != "completed" {
		t.Fatalf("state = %s, want completed", state)
	}
	if res := j.result(id); res.Created != 3 || len(res.Requests) != 3 {
		t.Fatalf("result = %+v, want 3 created and 3 requests", res)
	}
}

// C-AC82: the last failed attempt gives `failed` with a fixed code. The created requests stay and the payload is
// deleted.
func TestEntryJobFailsAtTheLastAttemptAndKeepsTheCreatedRequests(t *testing.T) {
	j := newJobFx(t)
	ids, rows := j.threeCalendars()
	id := j.queued(rows...)
	j.failOn(ids[2])

	if err := j.runJob(id, 3); err == nil {
		t.Fatal("last attempt succeeded, want the failure")
	}

	state, _, _, code := j.runState(id)
	if state != "failed" || code != "INTERNAL" {
		t.Fatalf("run = %s %s, want failed INTERNAL", state, code)
	}
	if got := j.requestsOf(); len(got) != 2 {
		t.Fatalf("requests = %v, want the 2 created ones to stay", got)
	}
	if n := queryInt(t, j.pool, `SELECT count(*)::int FROM import_runs WHERE id = $1 AND payload IS NULL`, id); n != 1 {
		t.Fatal("the payload is not deleted at failed")
	}
}

// A payload that cannot decode fails the run with INVALID_PAYLOAD and cancels the job (J06).
func TestEntryJobFailsAnInvalidPayloadWithoutRetry(t *testing.T) {
	j := newJobFx(t)
	id := j.queued(j.twoCalendarRows()...)
	mustExec(t, j.pool, `UPDATE import_runs SET payload = '[]'::jsonb WHERE id = $1`, id)

	err := j.runJob(id, 1)

	var cancel *rivertype.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("error = %v, want a JobCancel", err)
	}
	if state, _, _, code := j.runState(id); state != "failed" || code != "INVALID_PAYLOAD" {
		t.Fatalf("run = %s %s, want failed INVALID_PAYLOAD", state, code)
	}
}

// L381, L475: the job waits for the idempotency lock of a group. While another transaction holds it, the job makes
// no request; after it ends, the job finishes with one request.
func TestEntryJobWaitsForTheIdempotencyLock(t *testing.T) {
	j := newJobFx(t)
	id := j.queued(j.row("", "", "2027-03-01", "OFF", "Locked group"))
	key := calendar.EntryImportRequestKey(id, j.cal.ID)

	tx, err := j.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `SELECT pg_advisory_xact_lock(7308002, hashtext($1::text))`, j.hr.ID+":"+key); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- j.runJob(id, 1) }()

	select {
	case err := <-done:
		t.Fatalf("the job ended while the lock was held: %v", err)
	case <-time.After(700 * time.Millisecond):
	}
	if got := j.requestsOf(); len(got) != 0 {
		t.Fatalf("requests while the lock is held = %v, want none", got)
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("job after the lock: %v", err)
	}
	if got := j.requestsOf(); len(got) != 1 {
		t.Fatalf("requests = %v, want 1", got)
	}
}

// BR42: two jobs that share calendars take their groups in the same ascending order, so they finish with no deadlock.
func TestEntryJobsWithOverlappingCalendarsDoNotDeadlock(t *testing.T) {
	j := newJobFx(t)
	_, rowsA := j.threeCalendars()
	idA := j.queued(rowsA...)
	rowsB := make([]string, 0, len(rowsA))
	for i := len(rowsA) - 1; i >= 0; i-- { // the file order is the reverse
		rowsB = append(rowsB, replaceDate(rowsA[i], "2027-02-0", "2027-04-0"))
	}
	idB := j.queued(rowsB...)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []string{idA, idB} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = j.runJob(id, 1)
		}()
	}
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("jobs = %v, %v, want both to finish", errs[0], errs[1])
	}
	if n := queryInt(t, j.pool, `SELECT count(*)::int FROM calendar_changes WHERE maker_account_id = $1`, j.hr.ID); n != 6 {
		t.Fatalf("requests = %d, want 6", n)
	}
}

func replaceDate(row, from, to string) string {
	for i := 0; i+len(from) <= len(row); i++ {
		if row[i:i+len(from)] == from {
			return row[:i] + to + row[i+len(from):]
		}
	}
	return row
}
