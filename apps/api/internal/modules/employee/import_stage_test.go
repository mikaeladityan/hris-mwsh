package employee_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Tests of the upload service (plan T12): the staging of a file into a batch and its rows. The service is called
// directly; the route comes in T14. Every case reads the staged rows back from Postgres.

// csvRow is one data row of a test file, by column key.
type csvRow map[string]string

// csvOf writes the rows as an HRIS template file: the header of the column list, then the rows.
func fileOf(rows ...csvRow) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := employee.ImportHeader()
	_ = w.Write(header)
	for _, r := range rows {
		record := make([]string, len(header))
		for i, key := range header {
			record[i] = r[key]
		}
		_ = w.Write(record)
	}
	w.Flush()
	return buf.Bytes()
}

// goodRow is a valid row of company MDL. The overrides replace or add cells; an override of "" empties the cell.
func (e *env) goodRow(over csvRow) csvRow {
	e.seq++
	r := csvRow{
		"company_code": "MDL", "full_name": fmt.Sprintf("Karyawan Uji %d", e.seq), "join_date": "2026-12-22", "birth_date": "1990-05-01",
		"division": e.division, "position": e.position, "location_code": "LMDL", "employee_type": "TEST_ET",
		"work_arrangement": "FULL_WFO", "email": fmt.Sprintf("stage%d@test.local", e.seq), "phone": "081234567890",
		// The seeded Settings list `employee.required_fields` requires the personal email.
		"personal_email": fmt.Sprintf("pribadi%d@test.local", e.seq),
	}
	for k, v := range over {
		r[k] = v
	}
	return r
}

var importKeys = []string{rbac.EmployeeImport}

// stager is an uploader that holds perms: the DB role of the uploader and the request context.
func (e *env) stager(perms ...string) context.Context {
	e.t.Helper()
	e.seedUploader(perms...)
	return auth.WithUser(context.Background(), auth.User{ID: uploaderID, Email: uploaderID + "@example.test", Perms: perms})
}

// readImportTable reads the bytes the way the upload handler does: the spec and the limits of the service
// (`ImportFileRules`), then `csvimport.Read`. A refused file comes back as its `AppError`, as in the route (BR60, BR61).
func readImportTable(svc *employee.Service, ctx context.Context, data []byte) (*csvimport.Table, error) {
	spec, limits, err := svc.ImportFileRules(ctx)
	if err != nil {
		return nil, err
	}
	table, err := csvimport.Read(bytes.NewReader(data), spec, limits)
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return nil, fe.AppError()
		}
		return nil, err
	}
	return table, nil
}

// stageBytes reads the bytes and stages the table, with the two Talenta parameters when they are set.
func stageBytes(svc *employee.Service, ctx context.Context, data []byte, companyCode, workArrangement string) (contract.ResponseEmployeeImportBatch, error) {
	table, err := readImportTable(svc, ctx, data)
	if err != nil {
		return contract.ResponseEmployeeImportBatch{}, err
	}
	return svc.StageImport(ctx, employee.StageImportInput{Table: table, CompanyCode: companyCode, WorkArrangement: workArrangement})
}

func (e *env) stage(ctx context.Context, data []byte) (contract.ResponseEmployeeImportBatch, error) {
	e.t.Helper()
	return stageBytes(e.svc, ctx, data, "", "")
}

func (e *env) mustStage(ctx context.Context, rows ...csvRow) contract.ResponseEmployeeImportBatch {
	e.t.Helper()
	batch, err := e.stage(ctx, fileOf(rows...))
	if err != nil {
		e.t.Fatalf("stage: %v", err)
	}
	return batch
}

// stagedRowView is a staged row as the tests read it.
type stagedRowView struct {
	number     int
	state      string
	hasWarning bool
	issues     []struct{ Severity, Column, Code string }
	numberVal  string
	positionID string
	managerID  string
	createsPos bool
	createsJab bool
	religion   string
}

// code returns "SEVERITY:CODE" of the issue of the column, or "".
func (v stagedRowView) code(column string) string {
	for _, i := range v.issues {
		if i.Column == column {
			return i.Severity + ":" + i.Code
		}
	}
	return ""
}

func (e *env) stagedRows(batchID string) []stagedRowView {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT row_number, state::text, has_warning, issues::text,
			COALESCE(employee_number_value, ''), COALESCE(position_id, ''), COALESCE(manager_id, ''), creates_position, creates_jabatan,
			COALESCE(religion_value::text, '')
		FROM employee_import_rows WHERE batch_id = $1 ORDER BY row_number`, batchID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []stagedRowView
	for rows.Next() {
		var v stagedRowView
		var issues string
		if err := rows.Scan(&v.number, &v.state, &v.hasWarning, &issues, &v.numberVal, &v.positionID, &v.managerID, &v.createsPos, &v.createsJab, &v.religion); err != nil {
			e.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(issues), &v.issues); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func (e *env) wantRow(rows []stagedRowView, n int, state, column, code string) {
	e.t.Helper()
	v := rows[n-1]
	if v.state != state || (column != "" && v.code(column) != code) {
		e.t.Fatalf("row %d = state %s issues %+v, want state %s and %s on %s", n, v.state, v.issues, state, code, column)
	}
}

func (e *env) batchCount() int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_import_batches`)
}

// publishStaged approves a staged batch by hand and runs the real publish worker (the approve route is T15).
func (e *env) publishStaged(batch contract.ResponseEmployeeImportBatch) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE employee_import_batches SET status = 'APPROVED', approved_content_hash = content_hash,
		submitted_at = now(), submitted_by = $2, decided_by_account_id = $2, decided_by_name = 'Approver', decided_at = now()
		WHERE id = $1`, batch.Id, uploaderID)
	if err := e.runPublish(e.publishWorker(), batch.Id, 1); err != nil {
		e.t.Fatalf("publish: %v", err)
	}
}

// AC46 service part: 1,001 data rows answer 413 IMPORT_ROW_LIMIT and no batch exists; 1,000 rows with comment rows
// are accepted. The numbers follow the row limit that T10 measured (seed 1,000).
func TestStageImportRowLimit(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)

	over := make([]csvRow, 0, 1001)
	for i := 0; i < 1001; i++ {
		over = append(over, e.goodRow(nil))
	}
	_, err := e.stage(ctx, fileOf(over...))
	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if n := e.batchCount(); n != 0 {
		t.Fatalf("%d batches after a refused file, want 0", n)
	}

	data := append(fileOf(over[:1000]...), []byte("#comment one\n#comment two\n#comment three\n")...)
	batch, err := e.stage(ctx, data)
	if err != nil {
		t.Fatalf("1,000 rows with 3 comment rows: %v", err)
	}
	if batch.TotalRows != 1000 || batch.ReadyRows != 1000 {
		t.Fatalf("batch = total %d ready %d, want 1000 and 1000", batch.TotalRows, batch.ReadyRows)
	}
}

// AC57: the preview reads the database a fixed number of times. A file of 10 rows and a file of 1,000 rows send the
// same number of statements.
func TestStageImportStatementCount(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	counter := &statementCounter{}
	svc := e.tracedService(counter)

	run := func(n int) int64 {
		rows := make([]csvRow, 0, n)
		for i := 0; i < n; i++ {
			rows = append(rows, e.goodRow(csvRow{"manager_number": "NOBODY", "employee_number": fmt.Sprintf("CNT-%d-%d", n, i)}))
		}
		before := counter.n.Load()
		if _, err := stageBytes(svc, ctx, fileOf(rows...), "", ""); err != nil {
			t.Fatalf("stage %d rows: %v", n, err)
		}
		return counter.n.Load() - before
	}
	run(1) // the first upload also fills the Settings cache
	small, large := run(10), run(1000)
	if small != large {
		t.Fatalf("statements = %d for 10 rows and %d for 1,000 rows, want equal", small, large)
	}
	if large > 30 {
		t.Fatalf("%d statements for one upload, want at most 30", large)
	}
}

// tracedService is the service on a pool that counts statements.
func (e *env) tracedService(counter *statementCounter) *employee.Service {
	e.t.Helper()
	cfg := e.pool.Config().Copy()
	cfg.ConnConfig.Tracer = counter
	traced, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(traced.Close)
	svc := employee.NewService(traced, slog.New(slog.NewTextHandler(io.Discard, nil)), clock, "Asia/Jakarta",
		hrsettings.NewPolicy(settings.NewReader()))
	return svc
}

// AC165 (BR77): the preview and the stored row use the rules in force at the upload. With `von` in the fixed words,
// `Hans Von Braun` is `Hans von Braun` in the staged column that the preview shows and in the employee row.
func TestAC165_TheUploadTidiesWithTheLoadedRules(t *testing.T) {
	e := newEnv(t)
	// The uploader may not create a position or a Jabatan (BR50), so the tidy position exists with a Jabatan in `div`.
	dbtest.SeedPosition(t, e.pool, "Kepala von Gudang", nil, false)
	dbtest.SeedRole(t, e.pool, "role-kvg", "div", "Kepala von Gudang", nil)
	ctx := e.stager(importKeys...)
	e.setSetting(nameTidyKey, `{"fixed_words":["von"],"short_capitals_max_letters":3}`)

	batch := e.mustStage(ctx, e.goodRow(csvRow{"full_name": "Hans Von Braun", "position": "kepala Von gudang"}))

	got := queryString(t, e.pool, `SELECT full_name_tidy || '|' || position_tidy FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	if got != "Hans von Braun|Kepala von Gudang" {
		t.Fatalf("staged tidy columns = %q, want Hans von Braun|Kepala von Gudang", got)
	}
	e.publishStaged(batch)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE full_name = 'Hans von Braun'`); n != 1 {
		t.Fatal("the stored employee does not hold the tidy name")
	}
}

// BR77: the AC99 results hold for the first value that the catalog gives, through the whole upload.
func TestAC99_TheUploadWithTheFirstValueTidiesTheNames(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)

	batch := e.mustStage(ctx, e.goodRow(csvRow{"full_name": "BUDI  SANTOSO", "preferred_name": "bin ANI", "birth_place": "jakarta barat"}))

	got := queryString(t, e.pool, `SELECT full_name_tidy || '|' || preferred_name_tidy || '|' || birth_place_tidy FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	if got != "Budi Santoso|bin Ani|Jakarta Barat" {
		t.Fatalf("staged tidy columns = %q, want Budi Santoso|bin Ani|Jakarta Barat", got)
	}
}

// BR77: the upload reads the rules exactly once per file, whatever the number of rows. The service calls the observer
// after each read of `name_tidy.rules` (and of no other value), so a second read per upload fails both counts.
func TestAC165_TheUploadReadsTheRulesOncePerFile(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	reads := 0
	e.svc.ObserveNameTidyRulesForTest(func(time.Time) { reads++ })

	for _, n := range []int{2, 60} {
		rows := make([]csvRow, 0, n)
		for i := 0; i < n; i++ {
			rows = append(rows, e.goodRow(nil))
		}
		reads = 0
		if _, err := stageBytes(e.svc, ctx, fileOf(rows...), "", ""); err != nil {
			t.Fatalf("stage %d rows: %v", n, err)
		}
		if reads != 1 {
			t.Fatalf("the rules were read %d times for %d rows, want exactly 1 (one read per file)", reads, n)
		}
	}
}

// One upload uses one business date: the day of the rules read is the day of the row checks. The clock moves to the
// next day right after the rules read, so a second businessDate call inside the upload would see the next day and
// accept a birth date of that day. With one call the birth date is in the future and the row fails (BR77).
func TestAC165_TheUploadTakesTheBusinessDateOnce(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	day := clock()
	svc := employee.NewService(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return day }, "Asia/Jakarta",
		hrsettings.NewPolicy(settings.NewReader()))
	svc.ObserveNameTidyRulesForTest(func(time.Time) { day = day.AddDate(0, 0, 1) })

	nextDay := clock().AddDate(0, 0, 1).Format("2006-01-02")
	batch, err := stageBytes(svc, ctx, fileOf(e.goodRow(csvRow{"birth_date": nextDay})), "", "")
	if err != nil {
		t.Fatal(err)
	}
	row := e.stagedRows(batch.Id)[0]
	if row.state != "ERROR" || row.code("birth_date") != "ERROR:INVALID_DATE" {
		t.Fatalf("row = %+v, want ERROR with birth_date INVALID_DATE (a birth date after the one business date)", row)
	}
}

// BR79, AC168: a missing rules value fails the upload with a plain error (the handler answers 500) and stages nothing.
// The error text holds no name.
func TestAC168_AMissingRulesValueFailsTheUploadAndStagesNothing(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	data := fileOf(e.goodRow(csvRow{"full_name": "RAHASIA   Nama"}))
	e.removeNameTidyRules()
	before := e.batchCount()

	_, err := e.stage(ctx, data)

	var app *httpx.AppError
	if err == nil || errors.As(err, &app) {
		t.Fatalf("err = %v, want a plain error that the handler answers with 500", err)
	}
	if strings.Contains(err.Error(), "RAHASIA") || strings.Contains(e.logs.String(), "RAHASIA") {
		t.Fatal("the error or the log holds the name")
	}
	if e.batchCount() != before {
		t.Fatal("a batch exists after the failed upload")
	}
}

// AC48, AB17: a row of a company outside the list and a row of an unknown code get the same error.
func TestStageImportCompanyScope(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = $1 AND company_id = $2`, uploaderID, e.companyFLB)

	batch := e.mustStage(ctx,
		e.goodRow(nil),
		e.goodRow(csvRow{"company_code": "FLB", "location_code": "LFLB"}),
		e.goodRow(csvRow{"company_code": "NOPE"}))
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	e.wantRow(rows, 2, "ERROR", "company_code", "ERROR:COMPANY_NOT_FOUND")
	e.wantRow(rows, 3, "ERROR", "company_code", "ERROR:COMPANY_NOT_FOUND")
	if batch.ErrorRows != 2 || batch.ReadyRows != 1 || len(batch.Companies) != 1 || batch.Companies[0].Code != "MDL" {
		t.Fatalf("batch = %+v, want 1 ready, 2 errors, company MDL only", batch)
	}
}

// AC50: the names map to ids; a name that matches nothing is a row error.
func TestStageImportMapsMasterData(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	batch := e.mustStage(ctx,
		e.goodRow(nil),
		e.goodRow(csvRow{"division": "Unknown Division"}),
		e.goodRow(csvRow{"location_code": "NOPE"}),
		e.goodRow(csvRow{"employee_type": "NOPE"}),
		e.goodRow(csvRow{"work_arrangement": "NOPE"}))
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	e.wantRow(rows, 2, "ERROR", "division", "ERROR:DIVISION_NOT_FOUND")
	e.wantRow(rows, 3, "ERROR", "location_code", "ERROR:LOCATION_NOT_FOUND")
	e.wantRow(rows, 4, "ERROR", "employee_type", "ERROR:EMPLOYEE_TYPE_NOT_FOUND")
	e.wantRow(rows, 5, "ERROR", "work_arrangement", "ERROR:WORK_ARRANGEMENT_NOT_FOUND")
	if rows[0].positionID != e.position {
		t.Fatalf("position id = %q, want %q", rows[0].positionID, e.position)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1 AND division_id = $2
		AND location_id = $3 AND employee_type_id = $4 AND work_arrangement_id = $5 AND company_id = $6 AND row_number = 2`, // the first data row is source line 2 (BR68)
		batch.Id, e.division, e.locMDL, e.employeeType, e.workArrangement, e.companyMDL); n != 1 {
		t.Fatalf("the ids of row 1 did not resolve")
	}
}

// AC54, AC92: one error per problem with the row number and the column; no issue holds a cell value.
func TestStageImportIssuesHoldNoValue(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	e.setSetting("employee.required_fields", `{"fields":["birth_date"]}`)
	batch := e.mustStage(ctx, e.goodRow(csvRow{"birth_date": "", "email": "not-an-email-9", "join_date": "22-12-2026"}))
	row := e.stagedRows(batch.Id)[0]
	if row.state != "ERROR" || row.code("birth_date") != "ERROR:REQUIRED" || row.code("email") != "ERROR:INVALID_EMAIL" || row.code("join_date") != "ERROR:INVALID_DATE" {
		t.Fatalf("row = %+v, want REQUIRED, INVALID_EMAIL, and INVALID_DATE", row)
	}
	issues := queryString(t, e.pool, `SELECT issues::text FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	for _, value := range []string{"not-an-email-9", "22-12-2026"} {
		if strings.Contains(issues, value) {
			t.Fatalf("the issues %s hold the cell value %q", issues, value)
		}
	}
}

// AC56, AB20: a Jabatan whose keys the uploader lacks is a row error. A Jabatan that the uploader may give is fine.
func TestStageImportJabatanAssignable(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	batch := e.mustStage(ctx, e.goodRow(nil), e.goodRow(csvRow{"position": "pos-keyed"}))
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	e.wantRow(rows, 2, "ERROR", "position", "ERROR:JABATAN_NOT_ASSIGNABLE")
}

// AC71 preview, AC72, AC73, AB18, AB25: duplicates by number, errors for a taken email and for repeats, a warning for
// a name and birth date match.
func TestStageImportDuplicates(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)

	existing := e.created(e.body()) // MDL, Budi Santoso, born 1990-05-01
	// A generated number has the shape that a file number may not have (BR42), so the employee holds a file number.
	mustExec(t, e.pool, `UPDATE employees SET employee_number = '2021000123' WHERE id = $1`, existing.Id)
	existing.EmployeeNumber = "2021000123"
	takenEmail := queryString(t, e.pool, `SELECT email FROM accounts WHERE id = (SELECT account_id FROM employees WHERE id = $1)`, existing.Id)

	batch := e.mustStage(ctx,
		e.goodRow(csvRow{"employee_number": strings.ToLower(existing.EmployeeNumber), "email": takenEmail}),   // 1 duplicate by number, any case
		e.goodRow(csvRow{"employee_number": "NEW-1", "email": takenEmail}),                                    // 2 a new number, an email that an account holds
		e.goodRow(csvRow{"employee_number": "NEW-2", "email": "same@test.local", "full_name": "Siti Aminah"}), // 3 ok
		e.goodRow(csvRow{"employee_number": "NEW-2", "full_name": "Siti Lain"}),                               // 4 the number of row 3 again
		e.goodRow(csvRow{"employee_number": "NEW-4", "email": "same@test.local", "full_name": "Siti Baru"}),   // 5 the email of row 3 again
		e.goodRow(csvRow{"employee_number": "NEW-5", "full_name": "budi  SANTOSO"}),                           // 6 the name and birth date of an employee
		e.goodRow(csvRow{"full_name": "Orang Baru"}),                                                          // 7 no number: ready
	)
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "DUPLICATE", "", "")
	e.wantRow(rows, 2, "ERROR", "email", "ERROR:EMAIL_TAKEN")
	e.wantRow(rows, 3, "READY", "", "")
	e.wantRow(rows, 4, "ERROR", "employee_number", "ERROR:NUMBER_REPEATED_IN_FILE")
	e.wantRow(rows, 5, "ERROR", "email", "ERROR:EMAIL_TAKEN")
	e.wantRow(rows, 6, "READY", "full_name", "WARNING:POSSIBLE_DUPLICATE_PERSON")
	e.wantRow(rows, 7, "READY", "", "")
	if !rows[5].hasWarning || rows[0].hasWarning {
		t.Fatalf("has_warning = %v on row 6 and %v on row 1, want true and false", rows[5].hasWarning, rows[0].hasWarning)
	}
	if batch.DuplicateRows != 1 || batch.ErrorRows != 3 || batch.ReadyRows != 3 || batch.WarningRows != 1 || batch.TotalRows != 7 {
		t.Fatalf("counts = %+v, want total 7, ready 3, duplicate 1, error 3, warning 1", batch)
	}
	// The message of a duplicate row holds no employee data (AB18): a duplicate has no issue at all.
	if len(rows[0].issues) != 0 {
		t.Fatalf("duplicate row issues = %+v, want none", rows[0].issues)
	}
}

// AC73, AB27: the same file with numbers, published once and uploaded again, is all DUPLICATE. Rows without a number
// have no duplicate key: the name and birth date warning is the only guard.
func TestStageImportSameFileAgain(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	file := []csvRow{
		e.goodRow(csvRow{"employee_number": "SAME-1", "full_name": "Ani Satu", "birth_date": "1991-01-01"}),
		e.goodRow(csvRow{"employee_number": "SAME-2", "full_name": "Ani Dua", "birth_date": "1991-01-02"}),
		e.goodRow(csvRow{"full_name": "Ani Tiga", "birth_date": "1991-01-03"}), // no number
	}
	first := e.mustStage(ctx, file...)
	e.publishStaged(first)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE employee_number IN ('SAME-1','SAME-2')`); n != 2 {
		t.Fatalf("%d employees with the file numbers, want 2", n)
	}

	file[0]["email"], file[1]["email"], file[2]["email"] = "a1@test.local", "a2@test.local", "a3@test.local" // new emails, same people
	second := e.mustStage(ctx, file...)
	rows := e.stagedRows(second.Id)
	e.wantRow(rows, 1, "DUPLICATE", "", "")
	e.wantRow(rows, 2, "DUPLICATE", "", "")
	e.wantRow(rows, 3, "READY", "full_name", "WARNING:POSSIBLE_DUPLICATE_PERSON")
	if second.DuplicateRows != 2 || second.ReadyRows != 1 || second.WarningRows != 1 {
		t.Fatalf("second = %+v, want 2 duplicate and 1 ready with a warning", second)
	}
}

// AC85, AC86: the file number is shown trimmed and in upper case; an empty cell has no number value; a number with the
// shape of a generated number is an error; a month 13 and an unknown company code are accepted.
func TestStageImportNumbers(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	batch := e.mustStage(ctx,
		e.goodRow(csvRow{"employee_number": " abc-77 "}),
		e.goodRow(nil),
		e.goodRow(csvRow{"employee_number": "-5"}),
		e.goodRow(csvRow{"employee_number": "A B"}),
		e.goodRow(csvRow{"employee_number": strings.Repeat("A", 41)}),
		e.goodRow(csvRow{"employee_number": "MDL202612220042"}),
		e.goodRow(csvRow{"employee_number": "mdl202612220042"}),
		e.goodRow(csvRow{"employee_number": "MDL202613450042"}),
		e.goodRow(csvRow{"employee_number": "ZZZ202612220042"}),
	)
	rows := e.stagedRows(batch.Id)
	if rows[0].numberVal != "ABC-77" || rows[1].numberVal != "" {
		t.Fatalf("number values = %q and %q, want ABC-77 and empty", rows[0].numberVal, rows[1].numberVal)
	}
	e.wantRow(rows, 3, "ERROR", "employee_number", "ERROR:FORMULA_CHARACTER") // a leading minus is a formula character
	for _, n := range []int{4, 5} {
		e.wantRow(rows, n, "ERROR", "employee_number", "ERROR:INVALID_NUMBER_FORMAT")
	}
	e.wantRow(rows, 6, "ERROR", "employee_number", "ERROR:NUMBER_GENERATED_SHAPE")
	e.wantRow(rows, 7, "ERROR", "employee_number", "ERROR:NUMBER_GENERATED_SHAPE")
	e.wantRow(rows, 8, "READY", "", "")
	e.wantRow(rows, 9, "READY", "", "")
	if batch.FileNumberCount != 3 || batch.AutoNumberCount != 1 { // ready rows 1, 8, 9 bring a number; row 2 is generated
		t.Fatalf("counts = file %d auto %d, want file 3 and auto 1", batch.FileNumberCount, batch.AutoNumberCount)
	}
}

// AC93, AC94: a Talenta file needs the two parameters; its values map to the fixed lists; the financial columns are
// never staged; an unknown employee type is an error.
func TestStageImportTalenta(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	// The Talenta file has no personal email column, so the default list of required fields would fail every row.
	e.setSetting("employee.required_fields", `{"fields":["birth_date"]}`)

	header := employee.TalentaHeaders()
	talenta := func(rows ...map[string]string) []byte {
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write(header)
		for _, r := range rows {
			record := make([]string, len(header))
			for i, h := range header {
				record[i] = r[h]
			}
			_ = w.Write(record)
		}
		w.Flush()
		return buf.Bytes()
	}
	base := func(over map[string]string) map[string]string {
		e.seq++
		r := map[string]string{
			"Employee ID": fmt.Sprintf("TAL-%d", e.seq), "Full Name": "Tika Wulandari", "Organization": e.division, "Job Position": e.position,
			"Join Date": "2026-12-22", "Status Employee": "TEST_ET", "Email": fmt.Sprintf("tal%d@test.local", e.seq),
			"Birth Date": "1992-02-02", "Branch Name": "LMDL", "NPWP": "12.345.678.9-012.000", "Bank Account": "9876543210",
			"Religion": "Muslim", "Gender": "Pria", "Marital Status": "Single", "Blood Type": "A+",
		}
		for k, v := range over {
			r[k] = v
		}
		return r
	}

	_, err := stageBytes(e.svc, ctx, talenta(base(nil)), "", "")
	wantCode(t, err, http.StatusBadRequest, employee.CodeImportParametersRequired)
	if e.batchCount() != 0 {
		t.Fatal("a batch exists after the 400")
	}

	batch, err := stageBytes(e.svc, ctx,
		talenta(base(nil), base(map[string]string{"Religion": "Protestan", "Blood Type": "O"}),
			base(map[string]string{"Religion": "Budha"}), base(map[string]string{"Religion": "Agnostik"}),
			base(map[string]string{"Status Employee": "Permanent"})),
		"mdl", "full_wfo")
	if err != nil {
		t.Fatalf("talenta upload: %v", err)
	}
	if batch.SourceFormat == nil || *batch.SourceFormat != contract.TALENTA {
		t.Fatalf("source format = %v, want TALENTA", batch.SourceFormat)
	}
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	if rows[0].religion != "ISLAM" || rows[1].religion != "CHRISTIAN" || rows[2].religion != "BUDDHIST" || rows[3].religion != "" {
		t.Fatalf("religions = %q %q %q %q", rows[0].religion, rows[1].religion, rows[2].religion, rows[3].religion)
	}
	e.wantRow(rows, 4, "READY", "religion", "WARNING:VALUE_UNMAPPED")
	e.wantRow(rows, 5, "ERROR", "employee_type", "ERROR:EMPLOYEE_TYPE_NOT_FOUND")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_rows WHERE batch_id = $1 AND gender_value = 'MALE'
		AND marital_status_value = 'SINGLE' AND blood_type_value = 'A' AND row_number = 2`, batch.Id); n != 1 { // source line 2 (BR68)
		t.Fatal("Pria, Single, and A+ did not map to MALE, SINGLE, and A")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_batches WHERE id = $1 AND batch_company_id = $2 AND default_work_arrangement_id = $3`,
		batch.Id, e.companyMDL, e.workArrangement); n != 1 {
		t.Fatal("the batch does not hold the two Talenta parameters")
	}
	// No financial value is staged anywhere in the row (BR45).
	dump := queryString(t, e.pool, `SELECT string_agg(r::text, ' ') FROM employee_import_rows r WHERE batch_id = $1`, batch.Id)
	for _, secret := range []string{"12.345.678.9-012.000", "9876543210"} {
		if strings.Contains(dump, secret) {
			t.Fatalf("the staged rows hold the financial value %q", secret)
		}
	}

	// A company outside the list reads like an unknown one.
	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = $1 AND company_id = $2`, uploaderID, e.companyFLB)
	_, err = stageBytes(e.svc, ctx, talenta(base(nil)), "FLB", "FULL_WFO")
	wantCode(t, err, http.StatusBadRequest, employee.CodeImportParametersRequired)

	// A header that is neither format answers 400 and names the first unknown header.
	bad := bytes.Replace(fileOf(e.goodRow(nil)), []byte("company_code"), []byte("kode_perusahaan"), 1)
	_, err = e.stage(ctx, bad)
	wantCode(t, err, http.StatusBadRequest, employee.CodeImportHeaderInvalid)
}

// BR25 r11, AC135 (write part): the upload stores the company set of the batch with the rows, in one transaction:
// the distinct companies that the rows resolved to. An unknown code adds none. The set stays when the rows go.
func TestStageImportStoresTheCompanySetOfTheBatch(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)

	batch := e.mustStage(ctx,
		e.goodRow(nil), e.goodRow(nil),
		e.goodRow(csvRow{"company_code": "FLB", "location_code": "LFLB"}),
		e.goodRow(csvRow{"company_code": "NOPE"}),
	)

	got := queryString(t, e.pool, `SELECT COALESCE(string_agg(company_id, ',' ORDER BY company_id), '') FROM employee_import_batch_companies WHERE batch_id = $1`, batch.Id)
	want := e.companyMDL + "," + e.companyFLB
	if e.companyFLB < e.companyMDL {
		want = e.companyFLB + "," + e.companyMDL
	}
	if got != want {
		t.Fatalf("stored company set = %q, want %q (two distinct companies, none for the unknown code)", got, want)
	}

	// The set is part of the batch, not of the rows: it stays when the rows are deleted (BR36).
	mustExec(t, e.pool, `DELETE FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_batch_companies WHERE batch_id = $1`, batch.Id); n != 2 {
		t.Fatalf("%d companies in the set after the purge, want 2", n)
	}
}

// BR9, BR43, BR45: the default seed of `employee.required_fields` has no personal email, so a Talenta row with no
// email and no personal email passes the required check. The list set here equals the catalog seed, which
// `hrsettings_test.go` pins; a template database seeded before the change would keep the old stored value.
func TestStageImportTalentaRowWithoutEmailPassesTheDefaultRequiredFields(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	e.setSetting("employee.required_fields", `{"fields":["birth_date","phone"]}`)

	header := employee.TalentaHeaders()
	row := map[string]string{
		"Employee ID": "TAL-NOEMAIL", "Full Name": "Tika Wulandari", "Organization": e.division, "Job Position": e.position,
		"Join Date": "2026-12-22", "Status Employee": "TEST_ET", "Birth Date": "1992-02-02", "Mobile Phone": "081234567890",
		"Branch Name": "LMDL",
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(header)
	record := make([]string, len(header))
	for i, h := range header {
		record[i] = row[h]
	}
	_ = w.Write(record)
	w.Flush()

	batch, err := stageBytes(e.svc, ctx, buf.Bytes(), "mdl", "full_wfo")
	if err != nil {
		t.Fatalf("talenta upload: %v", err)
	}
	e.wantRow(e.stagedRows(batch.Id), 1, "READY", "", "")
}

// AC97, AC98, AB29: the creation of positions and Jabatan at preview. No key is an error; the keys give warnings and
// the flags; a missing division is an error; the limit counts new position names; a name that matches an existing
// position (without case) creates nothing.
func TestStageImportNewPositions(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "pos-bare", nil, false) // an existing position with no Jabatan in div
	dbtest.SeedPosition(t, e.pool, "STAFF", nil, false)

	// The uploader lacks both keys.
	ctx := e.stager(importKeys...)
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM positions`)
	rolesBefore := queryInt(t, e.pool, `SELECT count(*)::int FROM roles`)
	batch := e.mustStage(ctx, e.goodRow(csvRow{"position": "Staf Baru"}), e.goodRow(csvRow{"position": "pos-bare"}))
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "ERROR", "position", "ERROR:JABATAN_CREATE_FORBIDDEN")
	e.wantRow(rows, 2, "ERROR", "position", "ERROR:JABATAN_CREATE_FORBIDDEN")

	// The uploader holds both keys.
	ctx = auth.WithUser(context.Background(), auth.User{ID: uploaderID, Email: uploaderID + "@example.test",
		Perms: []string{rbac.EmployeeImport, rbac.SystemPositionManage, rbac.SystemRoleManage}})
	mustExec(t, e.pool, `UPDATE roles SET permissions = $1::text[] WHERE id = 'role-upl'`, []string{rbac.EmployeeImport, rbac.SystemPositionManage, rbac.SystemRoleManage})
	batch = e.mustStage(ctx,
		e.goodRow(csvRow{"position": "  staf   baru "}), // new position and Jabatan; the name is tidied
		e.goodRow(csvRow{"position": "STAF BARU"}),      // the same name: one new position
		e.goodRow(csvRow{"position": "pos-bare"}),       // an existing position, a new Jabatan
		e.goodRow(csvRow{"position": "staff"}),          // matches STAFF without case: no new position
		e.goodRow(csvRow{"division": "Missing Division", "position": "Posisi Lain"}),
	)
	rows = e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "position", "WARNING:NEW_POSITION")
	e.wantRow(rows, 2, "READY", "position", "WARNING:NEW_POSITION")
	e.wantRow(rows, 3, "READY", "position", "WARNING:NEW_JABATAN")
	e.wantRow(rows, 4, "READY", "position", "WARNING:NEW_JABATAN")
	e.wantRow(rows, 5, "ERROR", "division", "ERROR:DIVISION_NOT_FOUND")
	if !rows[0].createsPos || !rows[0].createsJab || rows[0].positionID != "" {
		t.Fatalf("row 1 = %+v, want creates_position, creates_jabatan, and no position id", rows[0])
	}
	if rows[2].createsPos || !rows[2].createsJab || rows[2].positionID != "pos-bare" {
		t.Fatalf("row 3 = %+v, want only creates_jabatan on pos-bare", rows[2])
	}
	if rows[3].createsPos || rows[3].positionID != "STAFF" {
		t.Fatalf("row 4 = %+v, want the existing position STAFF", rows[3])
	}
	if batch.NewPositionCount == nil || *batch.NewPositionCount != 1 || batch.NewJabatanCount == nil || *batch.NewJabatanCount != 3 {
		t.Fatalf("new counts = %v and %v, want 1 position and 3 Jabatan", batch.NewPositionCount, batch.NewJabatanCount)
	}
	// Nothing is created at upload (BR50 item 6).
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM positions`); got != before {
		t.Fatalf("%d positions, want %d: the upload creates none", got, before)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM roles`); got != rolesBefore {
		t.Fatalf("%d roles, want %d: the upload creates none", got, rolesBefore)
	}

	// AC98: at most max_new_positions new names.
	e.setSetting("employee.import.max_new_positions", "2")
	batch = e.mustStage(ctx,
		e.goodRow(csvRow{"position": "Satu"}), e.goodRow(csvRow{"position": "Dua"}),
		e.goodRow(csvRow{"position": "Tiga"}), e.goodRow(csvRow{"position": "Tiga"}), e.goodRow(csvRow{"position": "satu"}))
	rows = e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "position", "WARNING:NEW_POSITION")
	e.wantRow(rows, 2, "READY", "position", "WARNING:NEW_POSITION")
	e.wantRow(rows, 3, "ERROR", "position", "ERROR:NEW_POSITION_LIMIT")
	e.wantRow(rows, 4, "ERROR", "position", "ERROR:NEW_POSITION_LIMIT")
	e.wantRow(rows, 5, "READY", "position", "WARNING:NEW_POSITION")
}

// BR58 item 6 (rule of 2026-12-23): a name with fewer than 3 letters gets no username. The row stays READY and gets
// the warning USERNAME_NOT_GENERATED on the name column; a name of 3 letters or more gets none.
func TestStageImportAShortNameWarnsThatNoUsernameIsMade(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	batch := e.mustStage(ctx,
		e.goodRow(csvRow{"full_name": "Al"}),
		e.goodRow(csvRow{"full_name": "Budi Santoso"}),
		e.goodRow(csvRow{"full_name": "A 1 B"}),
	)
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "full_name", "WARNING:USERNAME_NOT_GENERATED")
	e.wantRow(rows, 2, "READY", "", "")
	e.wantRow(rows, 3, "READY", "full_name", "WARNING:USERNAME_NOT_GENERATED")
}

// AC102: the manager is found by the number of an employee of the company; a miss and a manager of the same file are
// warnings and the manager stays empty.
func TestStageImportManager(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	manager := e.created(e.body())
	batch := e.mustStage(ctx,
		e.goodRow(csvRow{"manager_number": manager.EmployeeNumber}),
		e.goodRow(csvRow{"manager_number": "GHOST-1"}),
		e.goodRow(csvRow{"employee_number": "MGR-FILE"}),
		e.goodRow(csvRow{"manager_number": "MGR-FILE"}),
	)
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	if rows[0].managerID != manager.Id {
		t.Fatalf("manager id = %q, want %q", rows[0].managerID, manager.Id)
	}
	e.wantRow(rows, 2, "READY", "manager_number", "WARNING:MANAGER_NOT_FOUND")
	e.wantRow(rows, 4, "READY", "manager_number", "WARNING:MANAGER_NOT_FOUND")
	if rows[1].managerID != "" || rows[3].managerID != "" {
		t.Fatal("a manager id was set for a warning row")
	}
}

// AC82, AC92: one activity line for the upload with the batch id and the counts; no log line, activity row, or issue
// holds a NIK, an address, or an email of the file.
func TestStageImportNoPersonalDataInLogs(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	const (
		nik     = "3201010101010001"
		address = "Jalan Rahasia Nomor 99"
		email   = "rahasia.orang@test.local"
	)
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`)
	batch := e.mustStage(ctx,
		e.goodRow(csvRow{"nik": nik, "address_id_card": address, "address_residential": address, "email": email}),
		e.goodRow(csvRow{"nik": "123", "email": "bad-email"}))
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`); after != before+1 {
		t.Fatalf("%d activity rows, want %d (one upload line)", after, before+1)
	}
	line := queryString(t, e.pool, `SELECT description FROM logging_activities ORDER BY created_at DESC LIMIT 1`)
	if !strings.Contains(line, batch.Id) || !strings.Contains(line, "2 baris") {
		t.Fatalf("activity line %q holds no batch id and counts", line)
	}
	scan := line + e.logs.String() + queryString(t, e.pool, `SELECT string_agg(issues::text, ' ') FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	for _, value := range []string{nik, address, email, "bad-email"} {
		if strings.Contains(scan, value) {
			t.Fatalf("a log, activity row, or issue holds %q", value)
		}
	}
}

// withLinesAfterHeader puts the extra lines (a comment line, a blank line) right after the header line of a file.
func withLinesAfterHeader(data []byte, lines string) []byte {
	header, rest, _ := bytes.Cut(data, []byte("\n"))
	out := append([]byte{}, header...)
	out = append(out, '\n')
	out = append(out, lines...)
	return append(out, rest...)
}

// AC149, BR68: a header, a comment line, a blank line, then two data rows: the staged rows have the numbers 4 and 5.
func TestStageImportRowNumberIsTheSourceLine(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	data := withLinesAfterHeader(fileOf(e.goodRow(nil), e.goodRow(nil)), "#komentar\n\n")

	batch, err := e.stage(ctx, data)
	if err != nil {
		t.Fatal(err)
	}

	rows := e.stagedRows(batch.Id)
	if len(rows) != 2 || rows[0].number != 4 || rows[1].number != 5 {
		t.Fatalf("rows = %+v, want the numbers 4 and 5", rows)
	}
}

// AC145, BR64, BR68: the first data row (line 4) has no full_name. The row list answers row_number 4 and the issue item
// {row_number 4, column full_name, code REQUIRED, severity ERROR} with no params.
func TestStageImportIssueItemCarriesTheSourceLine(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	data := withLinesAfterHeader(fileOf(e.goodRow(csvRow{"full_name": ""})), "#WAJIB\n#CONTOH\n")

	batch, err := e.stage(ctx, data)
	if err != nil {
		t.Fatal(err)
	}

	list, err := e.svc.ListImportRows(ctx, batch.Id, employee.ImportRowQuery{Page: 1, Take: 25, Tab: "all", SortOrder: "asc"})
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("rows = %+v, err %v, want one row", list, err)
	}
	row := list.Items[0]
	if row.RowNumber != 4 || len(row.Issues) != 1 {
		t.Fatalf("row = %+v, want row_number 4 and one issue", row)
	}
	issue := row.Issues[0]
	if issue.RowNumber != 4 || issue.Column == nil || *issue.Column != "full_name" || issue.Code != "REQUIRED" ||
		issue.Severity != contract.ImportIssueSeverity("ERROR") || issue.Params != nil {
		t.Fatalf("issue = %+v, want {4, full_name, REQUIRED, ERROR} with no params", issue)
	}
}

// AC143, BR63: `=1+1` in full_name is FORMULA_CHARACTER, `+6281234567` in phone passes, and `+62 812` in phone is INVALID_PHONE.
func TestStageImportFormulaCheckAndThePhoneRule(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)

	batch := e.mustStage(ctx,
		e.goodRow(csvRow{"full_name": "=1+1"}),
		e.goodRow(csvRow{"phone": "+6281234567"}),
		e.goodRow(csvRow{"phone": "+62 812"}),
		e.goodRow(csvRow{"phone": "-62812345"}),
	)

	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "ERROR", "full_name", "ERROR:FORMULA_CHARACTER")
	e.wantRow(rows, 2, "READY", "", "")
	if code := rows[1].code("phone"); code != "" {
		t.Fatalf("phone +6281234567: issue %q, want none", code)
	}
	e.wantRow(rows, 3, "ERROR", "phone", "ERROR:INVALID_PHONE")
	e.wantRow(rows, 4, "ERROR", "phone", "ERROR:FORMULA_CHARACTER") // AC144: a leading minus stays a formula character
}

// AC144, BR63, AB39: a leading tab, and a quoted leading carriage return, are edge space: no FORMULA_CHARACTER, and the
// staged values are the trimmed text.
func TestStageImportTrimsALeadingTabAndCarriageReturn(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)

	batch := e.mustStage(ctx, e.goodRow(csvRow{"full_name": "\tBudi", "birth_place": "\rSari"}), e.goodRow(csvRow{"full_name": "  Sari Trim  "}))

	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	if rows[0].code("full_name") != "" || rows[0].code("birth_place") != "" {
		t.Fatalf("issues = %+v, want no FORMULA_CHARACTER", rows[0].issues)
	}
	if name := queryString(t, e.pool, `SELECT full_name FROM employee_import_rows WHERE batch_id = $1 AND row_number = 2`, batch.Id); name != "Budi" {
		t.Fatalf("staged full_name = %q, want Budi", name)
	}
	if place := queryString(t, e.pool, `SELECT birth_place FROM employee_import_rows WHERE batch_id = $1 AND row_number = 2`, batch.Id); place != "Sari" {
		t.Fatalf("staged birth_place = %q, want Sari", place)
	}
	if name := queryString(t, e.pool, `SELECT full_name FROM employee_import_rows WHERE batch_id = $1 AND row_number = 3`, batch.Id); name != "Sari Trim" {
		t.Fatalf("staged full_name = %q, want Sari Trim", name)
	}
}

// AC137, BR60: the header of the HRIS template in another case, with semicolons, maps to the canonical column names.
func TestStageImportHeaderInAnotherCaseWithSemicolons(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	// A distinct value in each column, so that a column mapped to the wrong place changes the staged text below.
	// All 27 columns are filled with a valid value; the manager is an employee of the company.
	manager := e.created(e.body())
	source := e.goodRow(csvRow{
		"employee_number": "HR-0001", "birth_place": "Bandung", "job_level": "JL-7", "grade": "G-9", "employee_class": "C-3",
		"address_id_card": "Jl. KTP 11", "address_residential": "Jl. Rumah 22",
		"preferred_name": "Bud", "join_date": "2025-01-06", "resign_date": "2026-06-30", "gender": "Pria", "religion": "Islam",
		"marital_status": "Menikah", "blood_type": "AB+", "nik": "3201010101010002", "manager_number": manager.EmployeeNumber,
	})
	data := fileOf(source)
	header, rest, _ := bytes.Cut(data, []byte("\n"))
	upper := strings.ReplaceAll(strings.ToUpper(string(header)), ",", ";")
	rest = bytes.ReplaceAll(rest, []byte(","), []byte(";"))

	batch, err := e.stage(ctx, append([]byte(upper+"\n"), rest...))
	if err != nil {
		t.Fatal(err)
	}

	if batch.Status != contract.EmployeeImportStatusSTAGED || batch.SourceFormat == nil || *batch.SourceFormat != contract.HRISTEMPLATE {
		t.Fatalf("batch = %+v, want STAGED from the HRIS template", batch)
	}
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	if len(rows[0].issues) != 0 || rows[0].hasWarning {
		t.Fatalf("issues = %+v warning %v, want none", rows[0].issues, rows[0].hasWarning)
	}
	staged := queryString(t, e.pool, `SELECT concat_ws('|', row_number, company_code, employee_number, full_name, join_date, birth_date,
			birth_place, division_name, position_name, location_code, employee_type, work_arrangement, email, phone, personal_email,
			job_level, grade, employee_class, address_id_card, address_residential, preferred_name, resign_date, gender, religion,
			marital_status, blood_type, nik, manager_number)
		FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	want := "2|MDL|HR-0001|" + source["full_name"] + "|2025-01-06|1990-05-01|Bandung|div|pos|LMDL|TEST_ET|FULL_WFO|" + source["email"] +
		"|081234567890|" + source["personal_email"] + "|JL-7|G-9|C-3|Jl. KTP 11|Jl. Rumah 22|Bud|2026-06-30|Pria|Islam|Menikah|AB+|3201010101010002|" + manager.EmployeeNumber
	if staged != want {
		t.Fatalf("staged row = %q, want %q", staged, want)
	}
	derived := queryString(t, e.pool, `SELECT concat_ws('|', gender_value, religion_value, marital_status_value, blood_type_value, is_resigned, manager_id)
		FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	if wantDerived := "MALE|ISLAM|MARRIED|AB|t|" + manager.Id; derived != wantDerived {
		t.Fatalf("derived values = %q, want %q", derived, wantDerived)
	}
}

// AC139, BR60, BR69: the 35 Talenta headers in upper case with edge spaces, with company_code and work_arrangement, stage a
// TALENTA batch. No financial value is staged (AC93).
func TestStageImportTalentaHeaderInAnotherCase(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	header := employee.TalentaHeaders()
	manager := e.created(e.body())
	// A distinct, valid value for each of the 23 mapped columns (S19 and AC93 are about the other columns).
	row := map[string]string{
		"Employee ID": "TAL-CASE", "Full Name": "Tika Wulandari", "Organization": e.division, "Job Position": e.position,
		"Job Level": "JL-7", "Join Date": "2026-12-22", "Status Employee": "TEST_ET", "Email": "Tika.Case@Test.Local",
		"Birth Date": "1992-02-02", "Birth Place": "Bandung", "Citizen ID Address": "Jl. KTP 11", "Residential Address": "Jl. Rumah 22",
		"Mobile Phone": "081234567890", "Branch Name": "LMDL", "Grade": "G-9", "Class": "C-3",
		// The 7 columns that were empty before: each has a valid value. The manager is an employee of the company.
		"Resign Date": "2026-12-23", "NIK (NPWP 16 Digit)": "3201010101010002", "Religion": "Islam", "Gender": "Pria",
		"Marital Status": "Menikah", "Blood Type": "AB+", "Manager": manager.EmployeeNumber,
	}
	mapped := []string{
		"Employee ID", "Full Name", "Organization", "Job Position", "Job Level", "Join Date", "Resign Date", "Status Employee",
		"Email", "Birth Date", "Birth Place", "Citizen ID Address", "Residential Address", "NIK (NPWP 16 Digit)", "Mobile Phone",
		"Branch Name", "Religion", "Gender", "Marital Status", "Blood Type", "Manager", "Grade", "Class",
	}
	// Every other column is discarded (S19, AC93): a unique value that starts with a formula character, so that a column
	// that was read would also give a FORMULA_CHARACTER issue.
	prefixes := []string{"=", "+", "-", "@"}
	var discarded []string
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	spaced := make([]string, len(header))
	record := make([]string, len(header))
	for i, h := range header {
		spaced[i] = "  " + strings.ToUpper(h) + " "
		if v, ok := row[h]; ok {
			record[i] = v
		} else if !slices.Contains(mapped, h) {
			record[i] = fmt.Sprintf("%sDISCARD%02dZ", prefixes[len(discarded)%len(prefixes)], len(discarded))
			discarded = append(discarded, record[i])
		}
	}
	if len(discarded) == 0 {
		t.Fatal("the test file has no discarded column")
	}
	_ = w.Write(spaced)
	_ = w.Write(record)
	w.Flush()

	batch, err := stageBytes(e.svc, ctx, buf.Bytes(), "mdl", "full_wfo")

	if err != nil {
		t.Fatalf("talenta upload: %v", err)
	}
	if batch.Status != contract.EmployeeImportStatusSTAGED || batch.SourceFormat == nil || *batch.SourceFormat != contract.TALENTA {
		t.Fatalf("batch = %+v, want STAGED with source TALENTA", batch)
	}
	// The row state and the issues are explicit: the row is READY with no issue at all, so no issue names a discarded
	// cell (FORMULA_CHARACTER or other).
	rows := e.stagedRows(batch.Id)
	e.wantRow(rows, 1, "READY", "", "")
	if len(rows[0].issues) != 0 || rows[0].hasWarning {
		t.Fatalf("issues = %+v warning %v, want none", rows[0].issues, rows[0].hasWarning)
	}
	staged := queryString(t, e.pool, `SELECT concat_ws('|', row_number, employee_number, full_name, division_name, position_name, job_level,
			join_date, employee_type, email, birth_date, birth_place, address_id_card, address_residential, phone, location_code,
			grade, employee_class, company_code, work_arrangement, resign_date, nik, religion, gender, marital_status, blood_type,
			manager_number)
		FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	want := "2|TAL-CASE|Tika Wulandari|div|pos|JL-7|2026-12-22|TEST_ET|tika.case@test.local|1992-02-02|Bandung|Jl. KTP 11|Jl. Rumah 22|" +
		"081234567890|LMDL|G-9|C-3|MDL|full_wfo|2026-12-23|3201010101010002|Islam|Pria|Menikah|AB+|" + manager.EmployeeNumber
	if staged != want {
		t.Fatalf("staged row = %q, want %q", staged, want)
	}
	// The cells that map to a fixed list or to a person resolve (BR45, BR51): the derived values and the manager id.
	derived := queryString(t, e.pool, `SELECT concat_ws('|', gender_value, religion_value, marital_status_value, blood_type_value, is_resigned, manager_id)
		FROM employee_import_rows WHERE batch_id = $1`, batch.Id)
	if wantDerived := "MALE|ISLAM|MARRIED|AB|t|" + manager.Id; derived != wantDerived {
		t.Fatalf("derived values = %q, want %q", derived, wantDerived)
	}
	// S19: no staged column, no issue, and no log line holds a discarded value.
	dump := queryString(t, e.pool, `SELECT string_agg(r::text, ' ') FROM employee_import_rows r WHERE batch_id = $1`, batch.Id)
	scan := dump + e.logs.String()
	for _, value := range discarded {
		if strings.Contains(scan, value) {
			t.Fatalf("a staged row, an issue, or a log line holds the discarded value %q", value)
		}
	}
}

// N3, BR60: the row limit is `employee.import.max_rows` at the moment of the upload. A file at the Settings value is
// staged, and one row above it answers 413 IMPORT_ROW_LIMIT with no batch.
func TestStageImportRowLimitFollowsTheSettingsValue(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	e.setSetting("employee.import.max_rows", `3`)

	batch, err := e.stage(ctx, fileOf(e.goodRow(nil), e.goodRow(nil), e.goodRow(nil)))
	if err != nil || batch.TotalRows != 3 {
		t.Fatalf("3 rows at the limit 3: %+v, err %v", batch, err)
	}
	before := e.batchCount()
	_, err = e.stage(ctx, fileOf(e.goodRow(nil), e.goodRow(nil), e.goodRow(nil), e.goodRow(nil)))
	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if e.batchCount() != before {
		t.Fatal("a batch exists after the 413")
	}
}

// N3, BR60, AC140: the same rule at the Settings maximum 2,000. A file of 2,000 rows is staged, and one of 2,001 rows
// answers 413 IMPORT_ROW_LIMIT with no new batch. The file stays under the 5 MiB byte limit, so the row limit decides.
func TestStageImportRowLimitAtTheSettingsMaximum(t *testing.T) {
	const maxRows = 2000
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	e.setSetting("employee.import.max_rows", strconv.Itoa(maxRows))

	rows := make([]csvRow, maxRows+1)
	for i := range rows {
		rows[i] = e.goodRow(nil)
	}

	batch, err := e.stage(ctx, fileOf(rows[:maxRows]...))
	if err != nil || batch.TotalRows != maxRows {
		t.Fatalf("%d rows at the limit %d: %+v, err %v", maxRows, maxRows, batch, err)
	}
	if staged := len(e.stagedRows(batch.Id)); staged != maxRows {
		t.Fatalf("staged rows = %d, want %d", staged, maxRows)
	}

	before := e.batchCount()
	_, err = e.stage(ctx, fileOf(rows...))
	wantCode(t, err, http.StatusRequestEntityTooLarge, employee.CodeImportRowLimit)
	if e.batchCount() != before {
		t.Fatal("a batch exists after the 413")
	}
}

// BR68, AC149: a publish failure of a file that has a comment line and a blank line stores the source line of the failed
// row in `failed_row_number`.
func TestStageImportPublishFailureStoresTheSourceLine(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	data := withLinesAfterHeader(fileOf(e.goodRow(nil), e.goodRow(nil), e.goodRow(nil)), "#komentar\n\n")
	batch, err := e.stage(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, e.pool, `UPDATE employee_import_batches SET status = 'APPROVED', approved_content_hash = content_hash,
		submitted_at = now(), submitted_by = $2, decided_by_account_id = $2, decided_by_name = 'Approver', decided_at = now()
		WHERE id = $1`, batch.Id, uploaderID)
	// The 2nd data row is source line 5: header 1, comment 2, blank 3, data rows 4, 5, 6.
	mustExec(t, e.pool, `UPDATE employee_import_rows SET location_id = 'gone' WHERE batch_id = $1 AND row_number = 5`, batch.Id)

	wantCancel(t, e.runPublish(e.publishWorker(), batch.Id, 1))

	if got := e.batchState(batch.Id); got.status != "FAILED" || got.failedRow != 5 {
		t.Fatalf("batch = %+v, want FAILED with failed_row_number 5 (the source line)", got)
	}
}

// The stage, the content hash, and the publish agree: a staged batch that is approved publishes, so the stored hash
// equals the hash that the publish recomputes from the 27 stored cells (BR31, BR33).
func TestStageImportPublishes(t *testing.T) {
	e := newEnv(t)
	ctx := e.stager(importKeys...)
	row := e.goodRow(csvRow{
		"employee_number": "pub-1", "preferred_name": "Bud", "birth_place": "bandung", "gender": "Pria", "religion": "Islam",
		"marital_status": "Menikah", "blood_type": "AB+", "nik": "3201010101010002", "address_id_card": "Jalan A 1",
		"grade": "G3", "employee_class": "A", "job_level": "Staff", "personal_email": "pribadi@test.local",
	})
	second := e.goodRow(csvRow{"join_date": "2025-01-06", "resign_date": "2026-06-30", "full_name": "Rina Lama"})
	batch := e.mustStage(ctx, row, second)

	want := make([][]any, 0, 2)
	for i, r := range []csvRow{row, second} {
		tuple := []any{i + 2} // the row number is the source line: the header is line 1 (BR68)
		for _, key := range employee.ImportHeader() {
			v := strings.TrimSpace(r[key])
			if key == "email" {
				v = strings.ToLower(v)
			}
			if v == "" {
				tuple = append(tuple, nil)
			} else {
				tuple = append(tuple, v)
			}
		}
		want = append(want, tuple)
	}
	if got := testContentHash(want); got != batch.ContentHash {
		t.Fatalf("content hash = %s, want %s (the hash of the api.md text over the 27 cells)", batch.ContentHash, got)
	}

	e.publishStaged(batch)
	if got := e.batchState(batch.Id); got.status != "PUBLISHED" || got.created != 2 {
		t.Fatalf("batch = %+v, want PUBLISHED with 2 created", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE employee_number = 'PUB-1' AND gender = 'MALE' AND religion = 'ISLAM'
		AND marital_status = 'MARRIED' AND blood_type = 'AB' AND birth_place = 'Bandung'`); n != 1 {
		t.Fatal("the published employee does not hold the mapped and tidied values")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE status = 'INACTIVE' AND full_name = 'Rina Lama'`); n != 1 {
		t.Fatal("the resign row is not an INACTIVE employee")
	}
}
