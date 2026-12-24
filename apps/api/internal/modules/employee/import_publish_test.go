package employee_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the publish worker (plan T9; docs/modules/employee README AC66 to AC71, AC74, AC82 and flow.md rules
// 1 to 5, 7, 10, 11). A test inserts an approved batch with the fixture of import_fixture_test.go and runs the real
// worker on the real test database. Nothing is mocked.

// BR47, BR77: the publish job writes the tidy values that the preview stored. It reads no rules and tidies nothing
// again: a rule change after the preview changes no stored spelling.
func TestAC165_ThePublishWritesTheStoredSpellingWhenTheRulesChangeAfterThePreview(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	// The raw cell differs from the tidy result, so a worker that copies the cell stores another text. With the first
	// value `von` is not listed, so the staged tidy name is Hans Von Braun.
	batch := e.mustStage(ctx, e.goodRow(csvRow{"full_name": "HANS VON BRAUN"}))
	if got := queryString(t, e.pool, `SELECT full_name_tidy FROM employee_import_rows WHERE batch_id = $1`, batch.Id); got != "Hans Von Braun" {
		t.Fatalf("staged name = %q, want Hans Von Braun", got)
	}

	e.setSetting(nameTidyKey, `{"fixed_words":["von"],"short_capitals_max_letters":3}`)
	e.publishStaged(batch)

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE full_name = 'Hans Von Braun'`); n != 1 {
		t.Fatal("the published name changed after the rules changed")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE full_name = 'Hans von Braun'`); n != 0 {
		t.Fatal("the publish tidied the name again")
	}
}

// wantCancel asserts that the job ended with river.JobCancel: a business failure that no retry can fix.
func wantCancel(t *testing.T, err error) {
	t.Helper()
	var cancel *river.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("err = %v, want a river.JobCancel", err)
	}
}

// activityLines returns the descriptions of the import lines of the activity log, oldest first.
func (e *env) activityLines() []string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT description FROM logging_activities WHERE description LIKE 'Impor karyawan batch%' ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestAC66_AnApprovedBatchOfThreeRowsCreatesThreeEmployeesWithAccountsAndOnePrimaryAssignmentEach(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	for i, want := range []string{"MDL202612220001", "MDL202612220002", "MDL202612220003"} {
		if got := e.numberOf(b.emails[i]); got != want {
			t.Fatalf("number of row %d = %q, want %q (file order inside the company)", i+1, got, want)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts a JOIN employees x ON x.account_id = a.id
		WHERE a.status = 'ACTIVE' AND a.must_change_password`); n != 3 {
		t.Fatalf("%d ACTIVE accounts with the flag, want 3", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments`); n != 3 {
		t.Fatalf("%d assignments, want one primary assignment for each of the 3 employees", n)
	}
	// BR53 (r2b): each account has a random password of its own, so the three hashes differ, and none is the default.
	if n := queryInt(t, e.pool, `SELECT count(DISTINCT a.password)::int FROM accounts a JOIN employees x ON x.account_id = a.id`); n != 3 {
		t.Fatalf("%d distinct password hashes, want 3 (one password for each account)", n)
	}
	if got := queryString(t, e.pool, `SELECT a.password FROM accounts a JOIN employees x ON x.account_id = a.id LIMIT 1`); got == defaultPassword || got == "" {
		t.Fatal("the stored password is the plain default or empty, want a hash")
	}
	// Rule 12 (r2): the staged rows are deleted at the end of the same transaction (BR36).
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1`, b.id); n != 0 {
		t.Fatalf("%d staged rows remain, want 0 (deleted with the commit)", n)
	}
	got := e.batchState(b.id)
	if got.status != "PUBLISHED" || got.created != 3 || got.failedCode != "" {
		t.Fatalf("batch = %+v, want PUBLISHED with created 3", got)
	}
	if !got.purged {
		t.Fatal("rows_purged_at is empty on a PUBLISHED batch, want the purge time (BR36)")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_batches WHERE id = $1 AND publish_started_at IS NOT NULL AND publish_finished_at IS NOT NULL`, b.id); n != 1 {
		t.Fatal("the batch holds no publish start and finish time")
	}
}

func TestAC66_TheNumbersFollowTheFileOrderInsideEachCompanyWhenTheFileMixesCompanies(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{company: "MDL"}, fixtureRow{company: "FLB"}, fixtureRow{company: "MDL"}, fixtureRow{company: "FLB"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	for i, want := range []string{"MDL202612220001", "FLB202612220001", "MDL202612220002", "FLB202612220002"} {
		if got := e.numberOf(b.emails[i]); got != want {
			t.Fatalf("number of row %d = %q, want %q", i+1, got, want)
		}
	}
	if got := e.batchState(b.id); got.status != "PUBLISHED" || got.created != 4 {
		t.Fatalf("batch = %+v, want PUBLISHED with created 4", got)
	}
}

func TestAC66_ARowWithAManagerWritesTheManagerOnTheFirstAssignment(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	manager := e.created(e.body())
	b := e.approvedBatch(fixtureRow{manager: manager.Id})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if got := queryString(t, e.pool, `SELECT a.manager_id FROM employee_assignments a JOIN employees x ON x.id = a.employee_id
		JOIN accounts c ON c.id = x.account_id WHERE c.email = $1`, b.emails[0]); got != manager.Id {
		t.Fatalf("manager of the new employee = %q, want %q", got, manager.Id)
	}
}

func TestAC67_ARowThatFailsAtPublishFailsTheWholeBatchAndCreatesNothing(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})
	// After the approve, the 3rd data row (source line 4, BR68) loses its location (a fixture, as in the example of AC67).
	mustExec(t, e.pool, `UPDATE employee_import_rows SET location_id = 'gone' WHERE batch_id = $1 AND row_number = 4`, b.id)
	before := e.rows()
	counter := e.counter(e.companyMDL)

	err := e.runPublish(e.publishWorker(), b.id, 1)

	wantCancel(t, err)
	got := e.batchState(b.id)
	if got.status != "FAILED" || got.failedCode != "LOCATION_INVALID" || got.failedRow != 4 || got.created != 0 {
		t.Fatalf("batch = %+v, want FAILED, LOCATION_INVALID, line 4, created 0", got)
	}
	if !got.purged {
		t.Fatal("rows_purged_at is empty on a FAILED batch, want the purge time (BR36)")
	}
	e.wantNothingCreated(before, map[string]int{e.companyMDL: counter})
	line := strings.Join(e.activityLines(), "\n")
	if !strings.Contains(line, b.id) || !strings.Contains(line, "LOCATION_INVALID") || !strings.Contains(line, "baris 4") { // source line (BR68)
		t.Fatalf("fail line %q lacks the batch id, the code, or the row number", line)
	}
}

func TestAC68_ARowWithAFutureJoinDateMakesAPreOnboardingEmployeeAndAPendingAccount(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{join: "2027-02-01"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if got := e.numberOf(b.emails[0]); got != "MDL202702010001" {
		t.Fatalf("number = %q, want MDL202702010001", got)
	}
	if got := queryString(t, e.pool, `SELECT x.status::text || '/' || a.status::text FROM employees x JOIN accounts a ON a.id = x.account_id WHERE a.email = $1`, b.emails[0]); got != "PRE_ONBOARDING/PENDING" {
		t.Fatalf("employee and account status = %s, want PRE_ONBOARDING/PENDING (BR10)", got)
	}
}

func TestAC69_AnEmailTakenAfterTheApproveFailsTheBatchAndLeavesTheOtherEmployeeUnchanged(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	other := e.body()
	b := e.approvedBatch(fixtureRow{}, fixtureRow{email: string(*other.Email)}, fixtureRow{})
	// Another employee takes the email of row 2 after the preview.
	existing := e.created(other)
	updated := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, existing.Id)
	before := e.rows()
	counter := e.counter(e.companyMDL)

	err := e.runPublish(e.publishWorker(), b.id, 1)

	wantCancel(t, err)
	got := e.batchState(b.id)
	if got.status != "FAILED" || got.failedCode != "EMAIL_TAKEN" || got.failedRow != 3 {
		t.Fatalf("batch = %+v, want FAILED, EMAIL_TAKEN, line 3 (the 2nd data row)", got)
	}
	e.wantNothingCreated(before, map[string]int{e.companyMDL: counter})
	if now := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, existing.Id); now != updated {
		t.Fatal("the other employee changed")
	}
}

// BR33: every check that runs before the first write ends the batch with one fixed code, and nothing is created.
func TestAC70_TheRecheckOfTheBatchFailsItWithAFixedCodeAndCreatesNothing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rows     []fixtureRow
		change   func(t *testing.T, e *env, b importBatch)
		wantCode string
		wantRow  int
	}{
		{
			name: "AC70 the uploader lost a key of the Jabatan of row 2",
			rows: []fixtureRow{{}, {position: "pos-keyed"}, {}},
			change: func(t *testing.T, e *env, _ importBatch) {
				mustExec(t, e.pool, `UPDATE roles SET permissions = ARRAY['employee:import'] WHERE id = 'role-upl'`)
			},
			wantCode: "JABATAN_NOT_ASSIGNABLE", wantRow: 3, // the 2nd data row is source line 3 (BR68)
		},
		{
			// The staged ids have no foreign key, so a pair can lose its Jabatan after the staging (BR33).
			name:     "the pair of row 2 has no Jabatan",
			rows:     []fixtureRow{{}, {position: "pos-nojabatan"}},
			change:   func(*testing.T, *env, importBatch) {},
			wantCode: "JABATAN_NOT_ASSIGNABLE", wantRow: 3,
		},
		{
			name: "the uploader lost the import key",
			rows: []fixtureRow{{}, {}},
			change: func(t *testing.T, e *env, _ importBatch) {
				mustExec(t, e.pool, `UPDATE roles SET permissions = '{}' WHERE id = 'role-upl'`)
			},
			wantCode: "UPLOADER_UNAVAILABLE",
		},
		{
			name: "the account of the uploader is suspended",
			rows: []fixtureRow{{}, {}},
			change: func(t *testing.T, e *env, _ importBatch) {
				mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'uploader'`)
			},
			wantCode: "UPLOADER_UNAVAILABLE",
		},
		{
			name: "the uploader lost the access to company FLB",
			rows: []fixtureRow{{company: "MDL"}, {company: "FLB"}},
			change: func(t *testing.T, e *env, _ importBatch) {
				mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = 'uploader' AND company_id = $1`, e.companyFLB)
			},
			wantCode: "SCOPE_LOST",
		},
		{
			name: "a staged cell changed after the approve",
			rows: []fixtureRow{{}, {}},
			change: func(t *testing.T, e *env, b importBatch) {
				mustExec(t, e.pool, `UPDATE employee_import_rows SET full_name = 'Orang Lain' WHERE batch_id = $1 AND row_number = 2`, b.id)
			},
			wantCode: "CONTENT_CHANGED",
		},
		{
			name: "the row limit fell below the batch size",
			rows: []fixtureRow{{}, {}, {}},
			change: func(t *testing.T, e *env, _ importBatch) {
				e.setSetting("employee.import.max_rows", `2`)
			},
			wantCode: "ROW_LIMIT",
		},
		{
			name: "a required field of the moment is missing in row 1",
			rows: []fixtureRow{{}, {}},
			change: func(t *testing.T, e *env, _ importBatch) {
				e.setSetting("employee.required_fields", `{"fields":["birth_date","phone","personal_email","gender"]}`)
			},
			wantCode: "ROW_INVALID", wantRow: 2, // the 1st data row is source line 2 (BR68)
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.seedUploader(rbac.EmployeeImport, "settings:manage")
			b := e.approvedBatch(tc.rows...)
			tc.change(t, e, b)
			before := e.rows()
			counters := map[string]int{e.companyMDL: e.counter(e.companyMDL), e.companyFLB: e.counter(e.companyFLB)}

			err := e.runPublish(e.publishWorker(), b.id, 1)

			wantCancel(t, err)
			got := e.batchState(b.id)
			if got.status != "FAILED" || got.failedCode != tc.wantCode || got.failedRow != tc.wantRow || got.created != 0 {
				t.Fatalf("batch = %+v, want FAILED, %s, row %d, created 0", got, tc.wantCode, tc.wantRow)
			}
			e.wantNothingCreated(before, counters)
		})
	}
}

func TestAC71_ADuplicateRowIsSkippedAndTheExistingEmployeeIsUnchanged(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	in := e.body()
	existing := e.created(in)
	updated := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, existing.Id)
	b := e.approvedBatch(fixtureRow{email: string(*in.Email), duplicate: true}, fixtureRow{}, fixtureRow{})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	got := e.batchState(b.id)
	if got.status != "PUBLISHED" || got.created != 2 || got.duplicate != 1 {
		t.Fatalf("batch = %+v, want PUBLISHED with created 2 and duplicate 1", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); n != 3 {
		t.Fatalf("%d employees, want 3 (the existing one and 2 new)", n)
	}
	if now := queryString(t, e.pool, `SELECT updated_at::text FROM employees WHERE id = $1`, existing.Id); now != updated {
		t.Fatal("the existing employee changed")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1`, b.id); n != 0 {
		t.Fatalf("%d staged rows remain, want 0 (the duplicate row goes with the others)", n)
	}
}

func TestAC74_AJobThatRunsTwiceCreatesOneEmployeePerRow(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})
	w := e.publishWorker()
	if err := e.runPublish(w, b.id, 1); err != nil {
		t.Fatalf("first run: %v", err)
	}
	after := e.rows()
	lines := len(e.activityLines())

	// The retry after a lost commit: the second run stops at the state check.
	if err := e.runPublish(w, b.id, 2); err != nil {
		t.Fatalf("second run: %v, want nil (the state check stops it)", err)
	}

	if got := e.rows(); got != after {
		t.Fatalf("rows after the second run = %+v, want %+v", got, after)
	}
	if got := len(e.activityLines()); got != lines {
		t.Fatalf("%d import lines after the second run, want %d", got, lines)
	}
	if got := e.batchState(b.id); got.status != "PUBLISHED" || got.created != 3 {
		t.Fatalf("batch = %+v, want PUBLISHED with created 3", got)
	}
}

func TestAC74_TheDatabaseRefusesASecondRowForTheSameEmployee(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{})
	// The rows are deleted at the end of a publish (rule 12), so the guard is tested on staged rows of a batch
	// that is not published: row 1 holds an employee, and row 2 may not hold the same one.
	existing := e.created(e.body())
	mustExec(t, e.pool, `UPDATE employee_import_rows SET employee_id = $2 WHERE batch_id = $1 AND row_number = 2`, b.id, existing.Id)

	_, err := e.pool.Exec(context.Background(), `UPDATE employee_import_rows SET employee_id = $2 WHERE batch_id = $1 AND row_number = 3`, b.id, existing.Id)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("err = %v, want a unique violation (23505) of the partial index on employee_id", err)
	}
}

func TestAC74_TheApproveInsertsOneUniquePublishJobForABatchId(t *testing.T) {
	e := newEnv(t)
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindEmployeeImportPublish)
	t.Cleanup(func() { mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindEmployeeImportPublish) })
	args := employee.ImportPublishArgs{BatchID: "11111111-1111-1111-1111-111111111111"}

	first, err := client.Insert(context.Background(), args, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.Insert(context.Background(), args, nil)
	if err != nil {
		t.Fatal(err)
	}
	other, err := client.Insert(context.Background(), employee.ImportPublishArgs{BatchID: "22222222-2222-2222-2222-222222222222"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if first.UniqueSkippedAsDuplicate || !second.UniqueSkippedAsDuplicate || other.UniqueSkippedAsDuplicate {
		t.Fatalf("skipped: first %v, second %v, other batch %v; want false, true, false", first.UniqueSkippedAsDuplicate, second.UniqueSkippedAsDuplicate, other.UniqueSkippedAsDuplicate)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = $1 AND args->>'batch_id' = $2`, jobs.KindEmployeeImportPublish, args.BatchID); n != 1 {
		t.Fatalf("%d jobs for the batch, want 1", n)
	}
	if got := queryInt(t, e.pool, `SELECT max_attempts FROM river_job WHERE id = $1`, first.Job.ID); got != 3 {
		t.Fatalf("max attempts = %d, want 3", got)
	}
}

// AC82: the publish line holds the batch id and the counts, the fail line the batch id, the code, and the row number.
// Neither holds a cell value or an email.
func TestAC82_ThePublishAndFailLinesHoldCountsAndNoCellValueOrEmail(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	ok := e.approvedBatch(fixtureRow{name: "Siti Rahayu"}, fixtureRow{name: "Agus Wijaya"}, fixtureRow{duplicate: true})
	if err := e.runPublish(e.publishWorker(), ok.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	bad := e.approvedBatch(fixtureRow{name: "Dewi Lestari"}, fixtureRow{name: "Bambang Sutrisno"})
	mustExec(t, e.pool, `UPDATE employee_import_rows SET location_id = 'gone' WHERE batch_id = $1 AND row_number = 3`, bad.id)
	wantCancel(t, e.runPublish(e.publishWorker(), bad.id, 1))

	lines := e.activityLines()
	var publish, fail string
	for _, l := range lines {
		switch {
		case strings.Contains(l, ok.id):
			publish = l
		case strings.Contains(l, bad.id):
			fail = l
		}
	}
	if !strings.Contains(publish, "2 karyawan dibuat") || !strings.Contains(publish, "1 baris duplikat") {
		t.Fatalf("publish line %q lacks the counts", publish)
	}
	if !strings.Contains(fail, "LOCATION_INVALID") || !strings.Contains(fail, "baris 3") { // source line (BR68)
		t.Fatalf("fail line %q lacks the code or the row number", fail)
	}
	for _, line := range []string{publish, fail} {
		for _, secret := range append(append(ok.emails, bad.emails...), "Siti", "Agus", "Dewi", "Bambang", "@", "081234567890", "1990-05-01") {
			if strings.Contains(line, secret) {
				t.Fatalf("line %q holds %q, want no cell value and no email (BR41)", line, secret)
			}
		}
	}
}

// ---- held locks (flow.md rules 7 and 10; L381) ----------------------------------------------------------------------

// A second transaction that holds the batch row makes the job wait (lock step 0). When it commits, the job runs.
func TestAC74_AHeldBatchRowMakesTheJobWaitAndThenItPublishes(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{})
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if _, err := holder.Exec(ctx, `SELECT id FROM employee_import_batches WHERE id = $1 FOR UPDATE`, b.id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- e.runPublish(e.publishWorker(), b.id, 1) }()

	select {
	case err := <-done:
		t.Fatalf("the job ended (%v) while the batch row was held, want it to wait", err)
	case <-time.After(500 * time.Millisecond):
	}
	if got := e.batchState(b.id); got.status != "APPROVED" {
		t.Fatalf("status while the row is held = %s, want APPROVED", got.status)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("publish after the release: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the job did not finish after the batch row was released")
	}
	if got := e.batchState(b.id); got.status != "PUBLISHED" || got.created != 1 {
		t.Fatalf("batch = %+v, want PUBLISHED with created 1", got)
	}
}

// A held RBAC_GRANT lock past lock_timeout is a transient error: River retries, and the last attempt marks the
// batch FAILED with LOCK_TIMEOUT. In both cases nothing is created.
func TestAC67_AHeldRbacGrantLockEndsAsLockTimeoutAfterTheLastAttempt(t *testing.T) {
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
	before := e.rows()
	counter := e.counter(e.companyMDL)

	err = e.runPublish(w, b.id, 1)

	var cancel *river.JobCancelError
	if err == nil || errors.As(err, &cancel) {
		t.Fatalf("first attempt err = %v, want a plain error so that River retries", err)
	}
	if got := e.batchState(b.id); got.status != "APPROVED" {
		t.Fatalf("status after a transient failure = %s, want APPROVED (the transaction rolled back)", got.status)
	}
	if after := e.rows(); after != before {
		t.Fatalf("rows changed after a transient failure: before %+v, after %+v", before, after)
	}

	wantCancel(t, e.runPublish(w, b.id, 3))

	got := e.batchState(b.id)
	if got.status != "FAILED" || got.failedCode != "LOCK_TIMEOUT" || got.failedRow != 0 || got.created != 0 {
		t.Fatalf("batch = %+v, want FAILED with LOCK_TIMEOUT and no row number", got)
	}
	e.wantNothingCreated(before, map[string]int{e.companyMDL: counter})
}

// A statement over statement_timeout ends the batch as TIMEOUT at once, with no retry (flow.md rule 7).
func TestAC67_AStatementOverItsLimitEndsAsTimeoutAtOnce(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{})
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
	// The wait for the lock is one statement. It passes the statement limit long before the lock limit.
	w.SetLimits(10*time.Second, 300*time.Millisecond)
	before := e.rows()
	counter := e.counter(e.companyMDL)

	wantCancel(t, e.runPublish(w, b.id, 1))

	got := e.batchState(b.id)
	if got.status != "FAILED" || got.failedCode != "TIMEOUT" || got.created != 0 {
		t.Fatalf("batch = %+v, want FAILED with TIMEOUT on the first attempt", got)
	}
	e.wantNothingCreated(before, map[string]int{e.companyMDL: counter})
}

// A batch that does not exist cancels the job: no retry can make it appear (J06).
func TestAC74_AJobForAMissingBatchIsCancelled(t *testing.T) {
	e := newEnv(t)

	err := e.runPublish(e.publishWorker(), "00000000-0000-0000-0000-000000000000", 1)

	wantCancel(t, err)
}

// A batch in any other state than APPROVED needs no work: the state check stops the job (AC74).
func TestAC74_ABatchThatIsNotApprovedIsLeftAlone(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	for _, status := range []string{"SUBMITTED", "REJECTED", "CANCELLED", "EXPIRED"} {
		b := e.approvedBatch(fixtureRow{})
		mustExec(t, e.pool, `UPDATE employee_import_batches SET status = $2::employee_import_status, decision_reason = 'x' WHERE id = $1`, b.id, status)
		before := e.rows()

		if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
			t.Fatalf("%s: err = %v, want nil", status, err)
		}

		if after := e.rows(); after != before {
			t.Fatalf("%s: rows changed: before %+v, after %+v", status, before, after)
		}
		if got := e.batchState(b.id); got.status != status {
			t.Fatalf("status = %s, want %s unchanged", got.status, status)
		}
	}
}
