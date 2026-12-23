package schedule_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// jobEnv is an importEnv with the insert-only River client, so execute can insert its job, and the deps of the worker.
type jobEnv struct {
	*env
	deps deps.Deps
}

func newJobEnv(t testing.TB) *jobEnv {
	t.Helper()
	e := importEnv(t)
	e.exec(`DELETE FROM import_runs`)
	e.exec(`DELETE FROM river_job`)
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatalf("river client: %v", err)
	}
	e.svc.WithJobs(client)
	// The job reads the access list of its owner from the database (S05). The owner is an HR actor with the all scope,
	// as the token of the HTTP tests; a test of the scope removes the key.
	e.exec(`UPDATE roles SET permissions = ARRAY['company:access:all'] WHERE id = 'role'`)
	return &jobEnv{env: e, deps: deps.Deps{Pool: e.pool, Logger: slog.Default(), Jobs: client, Now: func() time.Time { return clock }}}
}

// bulkEmployees inserts n employees with the numbers EMP20260101<offset+1> to <offset+n> and answers the numbers. The
// employees are CANCELLED, so they need no account; the import does not read the status (BR3).
func (e *env) bulkEmployees(offset, n int) []string {
	e.t.Helper()
	e.exec(`INSERT INTO employees (employee_number, company_id, status, full_name, join_date, updated_at)
		SELECT 'EMP20260101' || lpad(g::text, 4, '0'), $1, 'CANCELLED'::employee_status, 'Pegawai', '2026-01-01', now()
		FROM generate_series($2::int, $3::int) g`, e.company, offset+1, offset+n)
	numbers := make([]string, n)
	for i := range numbers {
		numbers[i] = fmt.Sprintf("EMP20260101%04d", offset+1+i)
	}
	return numbers
}

func employeeLines(numbers []string, from, until string) []string {
	lines := make([]string, len(numbers))
	for i, n := range numbers {
		lines[i] = "SCA,Toko,EMPLOYEE," + n + "," + from + "," + until
	}
	return lines
}

func (j *jobEnv) runJob(importID string, attempt int) error {
	j.t.Helper()
	return j.runJobWith(j.deps, importID, attempt)
}

func (j *jobEnv) runJobWith(d deps.Deps, importID string, attempt int) error {
	j.t.Helper()
	w := schedule.NewAssignmentImportWorker(d)
	return w.Work(context.Background(), &river.Job[schedule.AssignmentImportArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: 3},
		Args:   schedule.AssignmentImportArgs{ImportID: importID, OwnerAccountID: "acc"},
	})
}

func (j *jobEnv) runState(importID string) (state string, progress, chunks int, code string) {
	j.t.Helper()
	row := j.pool.QueryRow(context.Background(), `SELECT state, progress::int, chunks_done::int, COALESCE(failed_code, '') FROM import_runs WHERE id = $1`, importID)
	if err := row.Scan(&state, &progress, &chunks, &code); err != nil {
		j.t.Fatal(err)
	}
	return
}

func (j *jobEnv) result(importID string) contract.ScheduleAssignmentImportResult {
	j.t.Helper()
	var out contract.ScheduleAssignmentImportResult
	if err := json.Unmarshal([]byte(j.str(`SELECT result::text FROM import_runs WHERE id = $1`, importID)), &out); err != nil {
		j.t.Fatalf("result: %v", err)
	}
	return out
}

func (j *jobEnv) jobCount(importID string) int {
	return j.count(`SELECT count(*) FROM river_job WHERE kind = $1 AND args->>'import_id' = $2`, schedule.KindAssignmentImport, importID)
}

// previewAndExecute previews the lines and executes the run as the HR actor. It answers the import id.
func (j *jobEnv) previewAndExecute(lines ...string) string {
	j.t.Helper()
	p := j.preview(lines...)
	if _, err := j.svc.ExecuteAssignmentImport(j.ctx, p.ImportId); err != nil {
		j.t.Fatalf("execute: %v", err)
	}
	return p.ImportId
}

// AC94, BR43, BR40: a valid preview of 450 rows executes as 202 `queued`, the job writes 3 chunks of 200 rows, and the
// run ends `completed` with progress 100 and the counts. An imported row equals the row of the manual create.
func TestAssignmentImportExecuteWritesTheRows(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 450)
	p := j.preview(employeeLines(numbers, "2027-04-01", "2027-09-01")...)
	wantCounts(t, p, 450, 450, 0)

	enq, err := j.svc.ExecuteAssignmentImport(j.ctx, p.ImportId)
	if err != nil || enq.State != contract.ImportRunState("queued") || enq.ImportId != p.ImportId {
		t.Fatalf("execute = %+v, %v; want queued", enq, err)
	}
	if state, _, _, _ := j.runState(p.ImportId); state != "queued" {
		t.Fatalf("state after execute = %s, want queued", state)
	}
	if n := j.jobCount(p.ImportId); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}

	if err := j.runJob(p.ImportId, 1); err != nil {
		t.Fatalf("job: %v", err)
	}
	state, progress, chunks, code := j.runState(p.ImportId)
	if state != "completed" || progress != 100 || chunks != 3 || code != "" {
		t.Fatalf("run = %s, %d%%, %d chunks, %q; want completed, 100, 3", state, progress, chunks, code)
	}
	res := j.result(p.ImportId)
	if res.Created != 450 || res.Closed != 0 || res.Skipped != 0 || res.Failed != 0 || res.Updated != 0 {
		t.Fatalf("result = %+v, want 450 created", res)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments`); n != 450 {
		t.Fatalf("assignments = %d, want 450", n)
	}

	manual := j.employee(j.company, "", "ACTIVE")
	pattern := j.str(`SELECT id FROM schedule_patterns WHERE name = 'Toko'`)
	until := "2027-09-01"
	id, err := j.assign(pattern, "EMPLOYEE", &manual, "2027-04-01", &until)
	if err != nil {
		t.Fatalf("manual: %v", err)
	}
	imported := j.str(`SELECT a.id FROM schedule_assignments a JOIN employees e ON e.id = a.employee_id WHERE e.employee_number = $1`, numbers[0])
	shape := `SELECT target_level::text || ' ' || pattern_id || ' ' || period::text || ' ' || company_id FROM schedule_assignments WHERE id = $1`
	if a, b := j.str(shape, imported), j.str(shape, id); a != b {
		t.Fatalf("imported row %q differs from the manual row %q", a, b)
	}

	// A second run of a finished job writes nothing.
	if err := j.runJob(p.ImportId, 1); err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments WHERE employee_id IS NOT NULL`); n != 451 {
		t.Fatalf("assignments after rerun = %d, want 451", n)
	}
}

// AC95, AC97, AB15, AB17: a second execute and a parallel execute give one job and 409; a preview with no valid row, an
// expired preview, an unknown id, and the id of another actor give 400, 400, 404, 404 and insert no job.
func TestAssignmentImportExecuteGuards(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 3)

	first := j.previewAndExecute(employeeLines(numbers[:1], "2027-04-01", "")...)
	_, err := j.svc.ExecuteAssignmentImport(j.ctx, first)
	wantErr(t, err, 409, "CONFLICT")
	if n := j.jobCount(first); n != 1 {
		t.Fatalf("jobs after a second execute = %d, want 1", n)
	}

	parallel := j.preview(employeeLines(numbers[1:2], "2027-04-01", "")...)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = j.svc.ExecuteAssignmentImport(j.ctx, parallel.ImportId)
		}()
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("parallel executes = %v, %v; want exactly one success", errs[0], errs[1])
	}
	for _, e := range errs {
		if e != nil {
			wantErr(t, e, 409, "CONFLICT")
		}
	}
	if n := j.jobCount(parallel.ImportId); n != 1 {
		t.Fatalf("jobs after a parallel execute = %d, want 1", n)
	}

	none := j.preview("SCA,Tidak Ada,COMPANY,,2027-04-01,")
	wantCounts(t, none, 1, 0, 1)
	_, err = j.svc.ExecuteAssignmentImport(j.ctx, none.ImportId)
	wantErr(t, err, 400, "IMPORT_NO_VALID_ROWS")

	old := j.preview(employeeLines(numbers[2:], "2027-04-01", "")...)
	later := schedule.NewService(j.pool, slog.Default(), func() time.Time { return clock.Add(31 * time.Minute) }, "Asia/Jakarta").WithJobs(j.deps.Jobs)
	_, err = later.ExecuteAssignmentImport(j.ctx, old.ImportId)
	wantErr(t, err, 400, "IMPORT_PREVIEW_EXPIRED")

	_, err = j.svc.ExecuteAssignmentImport(j.ctx, uuid.NewString())
	wantErr(t, err, 404, "NOT_FOUND")
	_, err = j.svc.ExecuteAssignmentImport(j.ctx, "not-a-uuid")
	wantErr(t, err, 404, "NOT_FOUND")

	stranger := auth.WithUser(context.Background(), auth.User{ID: "stranger", Email: "s@example.test", Perms: []string{rbac.CompanyAccessAll, rbac.ScheduleManage}})
	other := j.preview(employeeLines(numbers[2:], "2027-05-01", "")...)
	_, err = j.svc.ExecuteAssignmentImport(stranger, other.ImportId)
	wantErr(t, err, 404, "NOT_FOUND")
	_, err = j.svc.AssignmentImportRun(stranger, other.ImportId)
	wantErr(t, err, 404, "NOT_FOUND")

	for _, id := range []string{none.ImportId, old.ImportId, other.ImportId} {
		if n := j.jobCount(id); n != 0 {
			t.Fatalf("a refused execute inserted %d job(s)", n)
		}
	}
	if state, _, _, _ := j.runState(none.ImportId); state != importrun.StatePreviewed {
		t.Fatalf("state of the refused run = %s, want previewed", state)
	}
}

// AC96, AB16: a manual assignment that appears after the preview, and a start date that has begun by the time the
// job runs, make the row skipped and listed with its row number. The other rows are written.
func TestAssignmentImportJobSkipsRowsThatChanged(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 3)
	lines := []string{
		"SCA,Toko,EMPLOYEE," + numbers[0] + ",2027-05-01,",
		"SCA,Toko,EMPLOYEE," + numbers[1] + ",2027-05-01,",
		"SCA,Toko,EMPLOYEE," + numbers[2] + ",2027-04-01,",
	}
	id := j.previewAndExecute(lines...)
	pattern := j.str(`SELECT id FROM schedule_patterns WHERE name = 'Toko'`)
	j.liveAssignment(pattern, "EMPLOYEE", "employee_id", j.str(`SELECT id FROM employees WHERE employee_number = $1`, numbers[1]), "2027-05-10", "2027-12-01")

	later := j.deps
	later.Now = func() time.Time { return time.Date(2027, 4, 5, 12, 0, 0, 0, time.UTC) }
	if err := j.runJobWith(later, id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}
	if state, progress, _, _ := j.runState(id); state != "completed" || progress != 100 {
		t.Fatalf("run = %s, %d%%; want completed", state, progress)
	}
	res := j.result(id)
	if res.Created != 1 || res.Skipped != 2 || res.IssuesTotal != 2 || len(res.Issues) != 2 {
		t.Fatalf("result = %+v, want 1 created and 2 skipped", res)
	}
	got := map[int]string{}
	for _, is := range res.Issues {
		got[is.RowNumber] = is.Code
	}
	if got[3] != "OVERLAP_LIVE" || got[4] != "DATE_BEGUN" {
		t.Fatalf("skipped rows = %v, want 3 OVERLAP_LIVE and 4 DATE_BEGUN", got)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments a JOIN employees e ON e.id = a.employee_id WHERE e.employee_number = $1`, numbers[2]); n != 0 {
		t.Fatalf("the begun row was written (%d rows)", n)
	}
}

// AC90 (execute side), AC100, BR45: the job closes the previous open row at the new start and writes the activity log:
// one line for each assignment written or closed, with the import actor, and one summary line with the import id and the
// counts. It sends no notification (AC81).
func TestAssignmentImportJobClosesAndLogsEachChange(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 2)
	old := j.createShiftPattern("Lama", "2027-04-01", shift("B", "09:00", "17:00"))
	j.liveAssignment(old, "LOCATION", "location_id", j.location, "2027-01-01", "")
	j.exec(`DELETE FROM logging_activities`)
	notifications := j.count(`SELECT count(*) FROM notifications`)

	lines := append([]string{"SCA,Toko,LOCATION,LA,2027-04-01,"}, employeeLines(numbers, "2027-04-01", "")...)
	id := j.previewAndExecute(lines...)
	if err := j.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}
	res := j.result(id)
	if res.Created != 3 || res.Closed != 1 || res.Skipped != 0 {
		t.Fatalf("result = %+v, want 3 created, 1 closed", res)
	}
	if from, until := j.period(j.str(`SELECT id FROM schedule_assignments WHERE pattern_id = $1`, old)); from != "2027-01-01" || until != "2027-04-01" {
		t.Fatalf("previous row = [%s, %s), want [2027-01-01, 2027-04-01)", from, until)
	}
	if n := j.count(`SELECT count(*) FROM logging_activities WHERE email = 'acc@example.test' AND description LIKE 'Impor penetapan pola%'`); n != 5 {
		t.Fatalf("activity lines = %d, want 5 (3 written, 1 closed, 1 summary)", n)
	}
	summary := j.str(`SELECT description FROM logging_activities WHERE description LIKE 'Impor penetapan pola %' || $1 || '%'`, id)
	for _, want := range []string{"3 dibuat", "1 ditutup", "0 dilewati"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary %q lacks %q", summary, want)
		}
	}
	if after := j.count(`SELECT count(*) FROM notifications`); after != notifications {
		t.Fatalf("notifications grew by %d", after-notifications)
	}
}

// failOn makes an insert of an assignment for the employee fail, as a fault in the database would. The trigger reads a
// table, so the test removes the row to let the retry pass. The test cleans up in the same call.
func (j *jobEnv) failOn(employeeID string) (release func()) {
	return j.failWith(employeeID, "P0001")
}

// failWith is failOn with the SQLSTATE of the error: P0001 is a plain fault, 23P01 an overlap that the database found.
func (j *jobEnv) failWith(employeeID, sqlstate string) (release func()) {
	j.t.Helper()
	j.exec(`CREATE TABLE sch_import_fail (employee_id TEXT NOT NULL, sqlstate TEXT NOT NULL DEFAULT 'P0001')`)
	j.exec(`CREATE FUNCTION sch_import_fail_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE c TEXT;
		BEGIN
			SELECT sqlstate INTO c FROM sch_import_fail WHERE employee_id = NEW.employee_id;
			IF c IS NOT NULL THEN RAISE EXCEPTION 'forced failure' USING ERRCODE = c; END IF;
			RETURN NEW;
		END $$`)
	j.exec(`CREATE TRIGGER sch_import_fail_trg BEFORE INSERT ON schedule_assignments FOR EACH ROW EXECUTE FUNCTION sch_import_fail_fn()`)
	j.t.Cleanup(func() {
		j.exec(`DROP TRIGGER IF EXISTS sch_import_fail_trg ON schedule_assignments`)
		j.exec(`DROP FUNCTION IF EXISTS sch_import_fail_fn()`)
		j.exec(`DROP TABLE IF EXISTS sch_import_fail`)
	})
	j.exec(`INSERT INTO sch_import_fail (employee_id, sqlstate) VALUES ($1, $2)`, employeeID, sqlstate)
	return func() { j.exec(`DELETE FROM sch_import_fail`) }
}

// AC96 (database side), D03: an overlap that appears after the re-check makes the bulk insert fail with 23P01. The
// chunk replays row by row: the refused row is skipped with its row number, and the others are written once. The close of
// the refused row is undone with its savepoint.
func TestAssignmentImportJobReplaysAChunkOnAnOverlap(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 4)
	old := j.createShiftPattern("Lama", "2027-04-01", shift("B", "09:00", "17:00"))
	refused := j.str(`SELECT id FROM employees WHERE employee_number = $1`, numbers[1])
	j.liveAssignment(old, "EMPLOYEE", "employee_id", refused, "2027-01-01", "")
	id := j.previewAndExecute(employeeLines(numbers, "2027-04-01", "")...)
	j.failWith(refused, "23P01")

	if err := j.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}
	res := j.result(id)
	if res.Created != 3 || res.Skipped != 1 || res.Closed != 0 || len(res.Issues) != 1 || res.Issues[0].RowNumber != 3 || res.Issues[0].Code != "OVERLAP_LIVE" {
		t.Fatalf("result = %+v, want 3 created, 1 skipped (row 3), and 0 closed", res)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments WHERE employee_id = $1`, refused); n != 1 {
		t.Fatalf("rows of the refused target = %d, want only the old one", n)
	}
	if _, until := j.period(j.str(`SELECT id FROM schedule_assignments WHERE pattern_id = $1`, old)); until != "" {
		t.Fatalf("the close of the refused row stayed (until %s)", until)
	}
}

// AC99, BR43: a job of 5 chunks that fails in chunk 3 keeps chunks 1 and 2, the retry resumes at chunk 3, every row
// exists once, and the counts add up. A job that fails for good has the state `failed` with a fixed code, and the
// written rows stay.
func TestAssignmentImportJobResumesAtTheFailedChunk(t *testing.T) {
	j := newJobEnv(t)
	j.svc.WithImportChunkRows(2)
	numbers := j.bulkEmployees(1000, 10)
	id := j.previewAndExecute(employeeLines(numbers, "2027-04-01", "")...)
	if state, _, _, _ := j.runState(id); state != "queued" {
		t.Fatalf("state = %s", state)
	}
	var chunkTotal int
	if err := j.pool.QueryRow(context.Background(), `SELECT chunk_total FROM import_runs WHERE id = $1`, id).Scan(&chunkTotal); err != nil || chunkTotal != 5 {
		t.Fatalf("chunk total = %d, %v; want 5", chunkTotal, err)
	}
	release := j.failOn(j.str(`SELECT id FROM employees WHERE employee_number = $1`, numbers[4]))

	err := j.runJob(id, 1)
	if err == nil {
		t.Fatal("the first attempt must fail in chunk 3")
	}
	state, _, chunks, code := j.runState(id)
	if state != "active" || chunks != 2 || code != "" {
		t.Fatalf("after the failure: %s, %d chunks, %q; want active, 2 chunks", state, chunks, code)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments`); n != 4 {
		t.Fatalf("rows of chunks 1 and 2 = %d, want 4", n)
	}

	release()
	if err := j.runJob(id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}
	state, progress, chunks, _ := j.runState(id)
	if state != "completed" || progress != 100 || chunks != 5 {
		t.Fatalf("after the retry: %s, %d%%, %d chunks; want completed, 100, 5", state, progress, chunks)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments`); n != 10 {
		t.Fatalf("assignments = %d, want 10 (each row once)", n)
	}
	if res := j.result(id); res.Created != 10 || res.Skipped != 0 {
		t.Fatalf("result = %+v, want 10 created", res)
	}

	// A job that fails for good: the last attempt marks the run failed with a fixed code, and the rows stay.
	again := j.bulkEmployees(2000, 6)
	failing := j.previewAndExecute(employeeLines(again, "2027-06-01", "")...)
	j.exec(`INSERT INTO sch_import_fail (employee_id) VALUES ($1)`, j.str(`SELECT id FROM employees WHERE employee_number = $1`, again[4]))
	if err := j.runJob(failing, 3); err == nil {
		t.Fatal("the last attempt must return the error")
	}
	state, _, chunks, code = j.runState(failing)
	if state != "failed" || code != "INTERNAL" || chunks != 2 {
		t.Fatalf("failed run = %s, %d chunks, %q; want failed, 2 chunks, INTERNAL", state, chunks, code)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments WHERE lower(period) = '2027-06-01'`); n != 4 {
		t.Fatalf("rows of the failed run = %d, want 4 (written rows stay)", n)
	}
	run, err := j.svc.AssignmentImportRun(j.ctx, failing)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	status, err := importrun.ToStatus(run)
	if err != nil || status.State != contract.ImportRunState("failed") || status.FailedCode == nil || *status.FailedCode != "INTERNAL" {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

// S05, S14 (security review finding 1): an actor whose access to the company is removed between the preview and the
// execute gets 404, the run stays `previewed`, and no job exists. The preview holds the ids of the companies that the
// actor could reach at that time, so the execute checks the list again.
func TestAssignmentImportExecuteChecksTheCompanyAccessAgain(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 2)
	j.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, j.company)
	j.ctx = auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.ScheduleManage}})

	p := j.preview(employeeLines(numbers, "2027-04-01", "")...)
	wantCounts(t, p, 2, 2, 0)
	j.exec(`DELETE FROM account_companies WHERE account_id = 'acc'`)

	_, err := j.svc.ExecuteAssignmentImport(j.ctx, p.ImportId)
	wantErr(t, err, 404, "NOT_FOUND")
	if n := j.jobCount(p.ImportId); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
	if state, _, _, _ := j.runState(p.ImportId); state != importrun.StatePreviewed {
		t.Fatalf("state = %s, want previewed", state)
	}

	j.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, j.company)
	if _, err := j.svc.ExecuteAssignmentImport(j.ctx, p.ImportId); err != nil {
		t.Fatalf("execute with the access back: %v", err)
	}
}

// S05 (code review s1-F1): a job that a retry starts long after the execute reads the access list again before each
// chunk. A row of a company that the owner can no longer reach is skipped with the code of the preview (COMPANY_NOT_FOUND,
// the same answer for an unknown company, S05) and nothing is written for it.
func TestAssignmentImportJobSkipsRowsOfACompanyOutOfScope(t *testing.T) {
	j := newJobEnv(t)
	numbers := j.bulkEmployees(1000, 2)
	j.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, j.company)
	j.ctx = auth.WithUser(context.Background(), auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.ScheduleManage}})

	id := j.previewAndExecute(employeeLines(numbers, "2027-04-01", "")...)
	j.exec(`DELETE FROM account_companies WHERE account_id = 'acc'`)
	j.exec(`UPDATE roles SET permissions = '{}' WHERE id = 'role'`)

	if err := j.runJob(id, 1); err != nil {
		t.Fatalf("job: %v", err)
	}
	if n := j.count(`SELECT count(*) FROM schedule_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0 (the company is out of scope)", n)
	}
	res := j.result(id)
	if res.Created != 0 || res.Skipped != 2 || len(res.Issues) != 2 {
		t.Fatalf("result = %+v, want 2 skipped with 2 issues", res)
	}
	for _, is := range res.Issues {
		if is.Code != "COMPANY_NOT_FOUND" {
			t.Fatalf("issue code = %q, want COMPANY_NOT_FOUND", is.Code)
		}
	}
}
