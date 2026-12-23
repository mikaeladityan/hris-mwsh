package employee_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The r2 tests of the publish worker (plan T9 rework): the file number, the placeholder email, the resign row, the
// personal columns, the delete of the staged rows, and the failure codes. docs/modules/employee README AC85, AC88,
// AC95, AC101, AC104, AC105, AC107, AC126, AB21, AB31.

func (e *env) rowsOf(batchID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1`, batchID)
}

// AC85 worker part: a file number is the employee number and takes no value from the counter; an empty cell is generated.
func TestAC85_AFileNumberIsTheEmployeeNumberAndTheCounterDidNotMove(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{number: "2021000123"}, fixtureRow{})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if got := e.numberOf(b.emails[0]); got != "2021000123" {
		t.Fatalf("number of row 1 = %q, want 2021000123", got)
	}
	if got := e.numberOf(b.emails[1]); got != "MDL202612220001" {
		t.Fatalf("number of row 2 = %q, want MDL202612220001", got)
	}
	if c := e.counter(e.companyMDL); c != 1 {
		t.Fatalf("counter = %d, want 1 (only the generated number took a value)", c)
	}
}

// AC88 worker part: a row with no email gets the placeholder account and no EMAIL identifier row.
func TestAC88_ARowWithNoEmailGetsThePlaceholderAccount(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{noEmail: true, number: "NOMAIL-1"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	account := queryString(t, e.pool, `SELECT account_id FROM employees WHERE employee_number = 'NOMAIL-1'`)
	if got := queryString(t, e.pool, `SELECT email FROM accounts WHERE id = $1`, account); got != "nomail-1@no-email.invalid" {
		t.Fatalf("account email = %q, want the placeholder", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMAIL'`, account); n != 0 {
		t.Fatalf("EMAIL identifier rows = %d, want 0", n)
	}
}

// AC95 and AB31: a resign row ends INACTIVE with history, an assignment end, and a SUSPENDED account with no period.
func TestAC95_TheWorkerPublishesAResignRowAsInactiveWithAnEndedAssignmentAndASuspendedAccount(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{join: "2020-01-01", resign: "2024-06-30", number: "RES-1"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	id := queryString(t, e.pool, `SELECT id FROM employees WHERE employee_number = 'RES-1'`)
	if got := queryString(t, e.pool, `SELECT status::text || '/' || resign_date::text FROM employees WHERE id = $1`, id); got != "INACTIVE/2024-06-30" {
		t.Fatalf("employee = %s, want INACTIVE/2024-06-30", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_status_history h JOIN reference_list_items r ON r.id = h.reason_id
		WHERE h.employee_id = $1 AND h.from_status = 'DRAFT' AND h.to_status = 'INACTIVE' AND r.code = 'EMPLOYEE_CREATED'`, id); n != 1 {
		t.Fatalf("DRAFT to INACTIVE history rows = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_status_history WHERE employee_id = $1`, id); n != 1 {
		t.Fatalf("history rows = %d, want only the one of the create (AB31)", n)
	}
	if got := queryString(t, e.pool, `SELECT upper(period)::text FROM employee_assignments WHERE employee_id = $1`, id); got != "2024-06-30" {
		t.Fatalf("assignment end = %s, want 2024-06-30", got)
	}
	if got := queryString(t, e.pool, `SELECT a.status::text || '/' || a.must_change_password::text || '/' || COALESCE(a.default_password_since::text, 'none')
		FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.id = $1`, id); got != "SUSPENDED/true/none" {
		t.Fatalf("account = %s, want SUSPENDED/true/none (no period)", got)
	}
}

// AC101 worker part: the personal columns and the sensitive fields reach the employee.
func TestAC101_ThePersonalColumnsReachTheEmployee(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{
		religion: "HINDU", marital: "MARRIED", blood: "AB", grade: "G3", class: "A", jobLevel: "Staff", birthPlace: "Jakarta Barat",
		nik: "3201010101010001", addressIDCard: "Jl. KTP 1", addressRes: "Jl. Rumah 2",
	})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	got := queryString(t, e.pool, `SELECT concat_ws('|', religion::text, marital_status::text, blood_type::text, grade, employee_class, job_level,
			birth_place, nik, address_id_card, address_residential) FROM employees`)
	if want := "HINDU|MARRIED|AB|G3|A|Staff|Jakarta Barat|3201010101010001|Jl. KTP 1|Jl. Rumah 2"; got != want {
		t.Fatalf("personal columns = %q, want %q", got, want)
	}
}

// AC104: FAILED deletes the rows in the second transaction; the header keeps the code and the row number.
func TestAC104_AFailedBatchDeletesItsRowsAndKeepsTheFailure(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})
	mustExec(t, e.pool, `UPDATE employee_import_rows SET location_id = 'gone' WHERE batch_id = $1 AND row_number = 4`, b.id) // the 3rd data row, source line 4 (BR68)

	wantCancel(t, e.runPublish(e.publishWorker(), b.id, 1))

	if got := e.batchState(b.id); got.status != "FAILED" || got.failedCode != "LOCATION_INVALID" || got.failedRow != 4 {
		t.Fatalf("batch = %+v, want FAILED, LOCATION_INVALID, line 4", got)
	}
	if n := e.rowsOf(b.id); n != 0 {
		t.Fatalf("%d staged rows remain, want 0", n)
	}
}

// AC105: a transient failure rolls back with the delete, so the rows stay and the retry runs; a rerun after the
// commit stops at the state check (AB21).
func TestAC105_ATransientFailureKeepsTheRowsAndTheRetryPublishes(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{})
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := accountadmin.LockRbacGrant(ctx, holder); err != nil {
		t.Fatal(err)
	}
	w := e.publishWorker()
	w.SetLimits(300*time.Millisecond, 30*time.Second)

	if err := e.runPublish(w, b.id, 1); err == nil {
		t.Fatal("first attempt err = nil, want a transient error")
	}
	if got := e.batchState(b.id); got.status != "APPROVED" || e.rowsOf(b.id) != 2 {
		t.Fatalf("after the crash: status %s, rows %d; want APPROVED and 2 rows", got.status, e.rowsOf(b.id))
	}

	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.runPublish(w, b.id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := e.batchState(b.id); got.status != "PUBLISHED" || got.created != 2 || e.rowsOf(b.id) != 0 {
		t.Fatalf("after the retry: %+v, rows %d; want PUBLISHED, created 2, no rows", got, e.rowsOf(b.id))
	}
	after := e.rows()
	if err := e.runPublish(w, b.id, 3); err != nil {
		t.Fatalf("third run: %v, want nil (the state check stops it)", err)
	}
	if got := e.rows(); got != after {
		t.Fatalf("rows after the third run = %+v, want %+v", got, after)
	}
}

// AC107: a file number that another employee took after the approve fails the batch with NUMBER_TAKEN.
func TestAC107_AFileNumberTakenAfterTheApproveFailsTheBatch(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{number: "TAKEN-1"}, fixtureRow{})
	other := e.createdAsImport(e.importBody(), employee.CreateExtras{Number: "TAKEN-1"})
	updated := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, other.Id)
	before := e.rows()
	counter := e.counter(e.companyMDL)

	wantCancel(t, e.runPublish(e.publishWorker(), b.id, 1))

	got := e.batchState(b.id)
	if got.status != "FAILED" || got.failedCode != "NUMBER_TAKEN" || got.failedRow != 3 || got.created != 0 {
		t.Fatalf("batch = %+v, want FAILED, NUMBER_TAKEN, line 3", got)
	}
	e.wantNothingCreated(before, map[string]int{e.companyMDL: counter})
	if now := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, other.Id); now != updated {
		t.Fatal("the other employee changed")
	}
}

// AC126 worker part: three rows with one name (Budi Santoso) get the base and the next two candidates in row order
// (bus, bsa, bsn: BR58 item 5); a file number that equals an existing username is NUMBER_TAKEN.
func TestAC126_ThreeRowsWithOneNameGetTheBaseThenTheNextCandidates(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	for i, want := range []string{"bus", "bsa", "bsn"} {
		got := queryString(t, e.pool, `SELECT l.identifier FROM login_identifiers l JOIN employees x ON x.account_id = l.account_id
			WHERE l.kind = 'USERNAME' AND x.employee_number = $1`, []string{"MDL202612220001", "MDL202612220002", "MDL202612220003"}[i])
		if got != want {
			t.Fatalf("username of row %d = %q, want %q", i+1, got, want)
		}
	}
}

func TestAC126_AFileNumberEqualToAnExistingUsernameIsNumberTaken(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{number: "BUS"})
	before := e.rows()
	counter := e.counter(e.companyMDL)

	wantCancel(t, e.runPublish(e.publishWorker(), b.id, 1))

	got := e.batchState(b.id)
	if got.status != "FAILED" || got.failedCode != "NUMBER_TAKEN" || got.failedRow != 3 {
		t.Fatalf("batch = %+v, want FAILED, NUMBER_TAKEN, line 3", got)
	}
	e.wantNothingCreated(before, map[string]int{e.companyMDL: counter})
}

// The River timeout of the publish job is 300 s (flow.md rule 7, r2).
func TestThePublishJobTimeoutIs300Seconds(t *testing.T) {
	if got := employee.ImportPublishTimeout(); got != 300*time.Second {
		t.Fatalf("timeout = %s, want 5m0s", got)
	}
}
