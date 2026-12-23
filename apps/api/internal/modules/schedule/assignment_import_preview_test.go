package schedule_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const importHeader = "COMPANY_CODE,PATTERN_NAME,TARGET_LEVEL,TARGET,VALID_FROM,VALID_UNTIL"

// importEnv is an env with the import limits at 2000 rows and 1 MiB, one pattern "Toko" of company SCA, and one
// employee type, so a row can name each target level.
func importEnv(t testing.TB) *env {
	t.Helper()
	e := newEnv(t)
	e.intSetting(plannedwork.KeyImportMaxRows.String(), 2000)
	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 1048576)
	e.createShiftPattern("Toko", "2027-04-01", shift("A", "07:00", "15:00"))
	e.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type') ON CONFLICT DO NOTHING`)
	e.exec(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('employee_type', 'SCH_ET', 'SCH_ET', true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true`)
	return e
}

// table reads a CSV text (header line added) through the platform reader with the limits of Settings.
func (e *env) importTable(lines ...string) *csvimport.Table {
	e.t.Helper()
	lim, err := e.svc.AssignmentImportLimits(e.ctx)
	if err != nil {
		e.t.Fatalf("limits: %v", err)
	}
	tbl, err := csvimport.Read(strings.NewReader(importHeader+"\r\n"+strings.Join(lines, "\r\n")+"\r\n"), schedule.AssignmentImportSpec(), lim)
	if err != nil {
		e.t.Fatalf("read: %v", err)
	}
	return tbl
}

func (e *env) preview(lines ...string) contract.ScheduleAssignmentImportPreview {
	e.t.Helper()
	got, err := e.svc.PreviewAssignmentImport(e.ctx, e.importTable(lines...))
	if err != nil {
		e.t.Fatalf("preview: %v", err)
	}
	return got
}

// issueAt returns the code of the only issue of a source line, or "" when the row has none.
func issueAt(t testing.TB, p contract.ScheduleAssignmentImportPreview, row int) string {
	t.Helper()
	code := ""
	for _, is := range p.Issues {
		if is.RowNumber != row {
			continue
		}
		if code != "" {
			t.Fatalf("row %d has more than one issue: %+v", row, p.Issues)
		}
		code = is.Code
	}
	return code
}

func wantCounts(t testing.TB, p contract.ScheduleAssignmentImportPreview, total, valid, invalid int) {
	t.Helper()
	if p.TotalRows != total || p.ValidRows != valid || p.ErrorRows != invalid {
		t.Fatalf("counts = total %d, valid %d, invalid %d; want %d, %d, %d (issues %+v)",
			p.TotalRows, p.ValidRows, p.ErrorRows, total, valid, invalid, p.Issues)
	}
}

func (e *env) liveAssignment(patternID, level, column, target, from, until string) {
	e.t.Helper()
	untilArg := any(nil)
	if until != "" {
		untilArg = until
	}
	e.exec(`INSERT INTO schedule_assignments (company_id, pattern_id, target_level, `+column+`, period, updated_at)
		VALUES ($1, $2, $3::schedule_target_level, $4, daterange($5::date, $6::date), now())`,
		e.company, patternID, level, target, from, untilArg)
}

// AC86, BR41: the template has a BOM, CRLF line ends, the header row, and one example row that starts with `#`.
// The reader skips the example row, so an unedited template imports nothing.
func TestAssignmentImportTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := schedule.WriteAssignmentImportTemplate(rec); err != nil {
		t.Fatalf("template: %v", err)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\uFEFF"+importHeader+"\r\n#") {
		t.Fatalf("template = %q, want BOM, header row, CRLF, and a # example row", body)
	}
	if strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Fatal("template has a bare LF")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content type = %q", ct)
	}
	_, err := csvimport.Read(strings.NewReader(body), schedule.AssignmentImportSpec(), csvimport.Limits{MaxBytes: 1 << 20, MaxRows: 2000})
	var fe *csvimport.FileError
	if !errors.As(err, &fe) || fe.Code != csvimport.CodeFileInvalid {
		t.Fatalf("unedited template err = %v, want IMPORT_FILE_INVALID (no data row)", err)
	}
}

// AC87, BR40, BR42: three valid rows for a location, an employee type, and an employee give valid 3, invalid 0, and no
// assignment row. The run is `previewed` and belongs to the actor.
func TestAssignmentImportPreviewValidRowsWriteNothing(t *testing.T) {
	e := importEnv(t)
	emp := e.employee(e.company, "", "ACTIVE")
	number := e.str(`SELECT employee_number FROM employees WHERE id = $1`, emp)
	got := e.preview(
		"SCA,Toko,LOCATION,LA,2027-04-01,",
		"sca,toko,employee_type,sch_et,2027-04-01,2027-09-01",
		"SCA,Toko,EMPLOYEE,"+number+",2027-04-02,",
	)
	wantCounts(t, got, 3, 3, 0)
	if got.IssuesTotal != 0 || len(got.SampleRows) != 3 || got.CloseCount != 0 {
		t.Fatalf("preview = %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM schedule_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0", n)
	}
	var state string
	var total int
	if err := e.pool.QueryRow(context.Background(), `SELECT state, total_rows FROM import_runs WHERE id = $1`, got.ImportId).Scan(&state, &total); err != nil {
		t.Fatalf("run: %v", err)
	}
	if state != importrun.StatePreviewed || total != 3 {
		t.Fatalf("run = %s, %d rows; want previewed, 3", state, total)
	}
	run, err := importrun.NewStore(e.pool).Get(context.Background(), e.pool, importrun.Scope{Module: "schedule", ImportType: "assignments", OwnerAccountID: "acc"}, got.ImportId)
	if err != nil || run.ChunkTotal != 1 || len(run.Payload) == 0 {
		t.Fatalf("run for the actor = %+v, %v", run, err)
	}
}

// AC88, BR42: an unknown pattern, an unknown employee number, and a date in the wrong format each give one row issue
// with the row number; the other rows stay valid. A division and a position resolve by name.
func TestAssignmentImportPreviewRowErrors(t *testing.T) {
	e := importEnv(t)
	got := e.preview(
		"SCA,Toko,LOCATION,LA,2027-04-01,",            // line 2: valid
		"SCA,Tidak Ada,LOCATION,LA,2027-04-01,",       // line 3: pattern
		"SCA,Toko,EMPLOYEE,NOPE000000001,2027-04-01,", // line 4: employee
		"SCA,Toko,DIVISION,div,01-04-2027,",           // line 5: date
		"SCA,Toko,POSITION,pos,2027-04-01,",           // line 6: valid
		"SCA,Toko,COMPANY,,2027-04-01,",               // line 7: valid
	)
	wantCounts(t, got, 6, 3, 3)
	for row, want := range map[int]string{3: "PATTERN_NOT_FOUND", 4: "TARGET_NOT_FOUND", 5: "DATE_INVALID", 2: "", 6: "", 7: ""} {
		if code := issueAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
}

// BR41, BR42: the level, the target, and the company rules of one row.
func TestAssignmentImportPreviewTargetRules(t *testing.T) {
	e := importEnv(t)
	other := e.employee(e.other, "", "ACTIVE")
	otherNumber := e.str(`SELECT employee_number FROM employees WHERE id = $1`, other)
	e.exec(`INSERT INTO divisions (id, name, slug, parent_id, updated_at) VALUES ('d-twin-a', 'Kembar', 'kembar-a', NULL, now()),
		('d-twin-b', 'Kembar', 'kembar-b', 'd-twin-a', now())`)
	got := e.preview(
		"SCA,Toko,PLANET,LA,2027-04-01,",                // 2 level
		"SCA,Toko,LOCATION,,2027-04-01,",                // 3 target required
		"SCA,Toko,COMPANY,LA,2027-04-01,",               // 4 target not allowed
		",Toko,LOCATION,LA,2027-04-01,",                 // 5 required missing
		"SCA,Toko,EMPLOYEE,"+otherNumber+",2027-04-01,", // 6 employee of company B
		"SCA,Toko,DIVISION,Kembar,2027-04-01,",          // 7 ambiguous
		"SCA,Toko,LOCATION,LA,2027-04-01,2027-04-01",    // 8 period
		"SCA,Toko,LOCATION,LA,2027-04-01,2027-13-01",    // 9 until format
		"SCB,Toko,LOCATION,LA,2027-04-01,",              // 10 pattern is of company A
		"SCA,Toko,LOCATION,LB,2027-04-01,",              // 11 no such location
	)
	wantCounts(t, got, 10, 0, 10)
	for row, want := range map[int]string{
		2: "LEVEL_INVALID", 3: "TARGET_REQUIRED", 4: "TARGET_NOT_ALLOWED", 5: "REQUIRED_MISSING", 6: "TARGET_COMPANY_MISMATCH",
		7: "TARGET_AMBIGUOUS", 8: "PERIOD_INVALID", 9: "DATE_INVALID", 10: "PATTERN_NOT_FOUND", 11: "TARGET_NOT_FOUND",
	} {
		if code := issueAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
}

// AC89, AB16: today is 2027-03-10. A start date of today or earlier has begun and the row is invalid; the next day is
// valid. An end equal to or before the start is invalid.
func TestAssignmentImportPreviewBegunAndPeriod(t *testing.T) {
	e := importEnv(t)
	emp := e.employee(e.company, "", "ACTIVE")
	number := e.str(`SELECT employee_number FROM employees WHERE id = $1`, emp)
	got := e.preview(
		"SCA,Toko,LOCATION,LA,2027-03-10,",                   // 2 today
		"SCA,Toko,EMPLOYEE_TYPE,SCH_ET,2027-03-01,",          // 3 past
		"SCA,Toko,DIVISION,div,2027-03-11,",                  // 4 tomorrow: valid
		"SCA,Toko,POSITION,pos,2027-04-01,2027-04-01",        // 5 end = start
		"SCA,Toko,EMPLOYEE,"+number+",2027-04-01,2027-03-20", // 6 end before start
	)
	wantCounts(t, got, 5, 1, 4)
	for row, want := range map[int]string{2: "DATE_BEGUN", 3: "DATE_BEGUN", 4: "", 5: "PERIOD_INVALID", 6: "PERIOD_INVALID"} {
		if code := issueAt(t, got, row); code != want {
			t.Errorf("row %d issue = %q, want %q", row, code, want)
		}
	}
}

// AC90, BR40: a live open-ended row of the target closes at the new start (close_count 1); a live row that starts
// after the new start is an overlap.
func TestAssignmentImportPreviewLiveRows(t *testing.T) {
	e := importEnv(t)
	other := e.createShiftPattern("Lama", "2027-04-01", shift("B", "09:00", "17:00"))
	e.liveAssignment(other, "LOCATION", "location_id", e.location, "2027-01-01", "")
	etID := e.str(`SELECT id FROM reference_list_items WHERE kind = 'employee_type' AND code = 'SCH_ET'`)
	e.liveAssignment(other, "EMPLOYEE_TYPE", "employee_type_id", etID, "2027-05-01", "")

	got := e.preview(
		"SCA,Toko,LOCATION,LA,2027-04-01,",
		"SCA,Toko,EMPLOYEE_TYPE,SCH_ET,2027-04-01,",
	)
	wantCounts(t, got, 2, 1, 1)
	if got.CloseCount != 1 {
		t.Fatalf("close count = %d, want 1", got.CloseCount)
	}
	if code := issueAt(t, got, 3); code != "OVERLAP_LIVE" {
		t.Fatalf("row 3 issue = %q, want OVERLAP_LIVE", code)
	}
	if n := e.count(`SELECT count(*) FROM schedule_assignments WHERE upper_inf(period)`); n != 2 {
		t.Fatalf("open rows = %d, want 2 (the preview closes nothing)", n)
	}
}

// AC91, BR42, A15: a row that overlaps an earlier row of the same file is invalid and the earlier row stays valid; a
// row that starts on the end date of the earlier row is valid. A row of the file never closes an earlier row.
func TestAssignmentImportPreviewOverlapInFile(t *testing.T) {
	e := importEnv(t)
	got := e.preview(
		"SCA,Toko,LOCATION,LA,2027-04-01,2027-06-01",
		"SCA,Toko,LOCATION,LA,2027-05-01,",
		"SCA,Toko,LOCATION,LA,2027-06-01,",
	)
	wantCounts(t, got, 3, 2, 1)
	if code := issueAt(t, got, 3); code != "OVERLAP_IN_FILE" {
		t.Fatalf("row 3 issue = %q, want OVERLAP_IN_FILE", code)
	}
	again := e.preview(
		"SCA,Toko,LOCATION,LA,2027-04-01,",
		"SCA,Toko,LOCATION,LA,2027-06-01,",
	)
	wantCounts(t, again, 2, 1, 1)
	if code := issueAt(t, again, 3); code != "OVERLAP_IN_FILE" {
		t.Fatalf("an open-ended row of the file is not closed by a later row: row 3 issue = %q", code)
	}
}

// AC92, AB14, S05: a company outside the access list gives the same issue as an unknown code, and another actor
// cannot read the run (404).
func TestAssignmentImportPreviewCompanyScopeAndOwner(t *testing.T) {
	e := importEnv(t)
	e.exec(`INSERT INTO schedule_patterns (company_id, name, pattern_type, updated_at) VALUES ($1, 'Toko', 'SHIFT', now())`, e.other)
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)
	e.ctx = auth.WithUser(context.Background(), auth.User{ID: "acc", Perms: []string{rbac.ScheduleManage}})

	got := e.preview(
		"SCA,Toko,LOCATION,LA,2027-04-01,",
		"SCB,Toko,COMPANY,,2027-04-01,",
		"NOPE,Toko,COMPANY,,2027-04-01,",
	)
	wantCounts(t, got, 3, 1, 2)
	for _, row := range []int{3, 4} {
		if code := issueAt(t, got, row); code != "COMPANY_NOT_FOUND" {
			t.Errorf("row %d issue = %q, want COMPANY_NOT_FOUND (the same for an unknown code)", row, code)
		}
	}
	_, err := importrun.NewStore(e.pool).Get(context.Background(), e.pool,
		importrun.Scope{Module: "schedule", ImportType: "assignments", OwnerAccountID: "someone-else"}, got.ImportId)
	if !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("run of another actor: err = %v, want ErrNotFound", err)
	}
}

// AC93, AB12, AB13, BR41, BR45: the row cap comes from Settings (change it to 5 and a 6-row file is refused with 413);
// a file above the byte limit gives 413; a missing header gives 400 with its name; a semicolon separator and a BOM are
// accepted; a cell `=1+1` in TARGET is a row error.
func TestAssignmentImportFileLimitsAndFormat(t *testing.T) {
	e := importEnv(t)
	rows := strings.Repeat("SCA,Toko,COMPANY,,2027-04-01,\r\n", 6)
	read := func(text string) error {
		lim, err := e.svc.AssignmentImportLimits(e.ctx)
		if err != nil {
			t.Fatalf("limits: %v", err)
		}
		_, err = csvimport.Read(strings.NewReader(text), schedule.AssignmentImportSpec(), lim)
		return err
	}
	wantFileErr := func(err error, status int, code string) {
		t.Helper()
		var fe *csvimport.FileError
		if !errors.As(err, &fe) || fe.Status != status || fe.Code != code {
			t.Fatalf("err = %v, want %d %s", err, status, code)
		}
	}

	e.intSetting(plannedwork.KeyImportMaxRows.String(), 5)
	wantFileErr(read(importHeader+"\r\n"+rows), 413, "IMPORT_ROW_LIMIT")
	e.intSetting(plannedwork.KeyImportMaxRows.String(), 2000)
	if err := read(importHeader + "\r\n" + rows); err != nil {
		t.Fatalf("6 rows under a cap of 2000: %v", err)
	}

	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 1024)
	wantFileErr(read(importHeader+"\r\n"+strings.Repeat(rows, 8)), 413, "IMPORT_FILE_TOO_LARGE")
	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 1048576)

	err := read("COMPANY_CODE,PATTERN_NAME,TARGET_LEVEL,TARGET,VALID_FROM\r\nSCA,Toko,COMPANY,,2027-04-01\r\n")
	wantFileErr(err, 400, "IMPORT_HEADER_INVALID")
	if !strings.Contains(err.Error(), "VALID_UNTIL") {
		t.Fatalf("header error = %v, want the header name", err)
	}
	if err := read("\uFEFF" + strings.ReplaceAll(importHeader, ",", ";") + "\r\nSCA;Toko;COMPANY;;2027-04-01;\r\n"); err != nil {
		t.Fatalf("semicolon and BOM: %v", err)
	}

	got := e.preview(
		"SCA,Toko,LOCATION,=1+1,2027-04-01,",
		"SCA,Toko,LOCATION,LA,2027-04-01,",
	)
	wantCounts(t, got, 2, 1, 1)
	if code := issueAt(t, got, 2); code != "FORMULA_CHARACTER" {
		t.Fatalf("row 2 issue = %q, want FORMULA_CHARACTER", code)
	}
}

// BR45: the limits come from Settings and nothing else; a value outside the platform ceiling is a configuration fault.
func TestAssignmentImportLimitsFollowSettings(t *testing.T) {
	e := importEnv(t)
	e.intSetting(plannedwork.KeyImportMaxRows.String(), 7)
	e.intSetting(plannedwork.KeyImportMaxFileBytes.String(), 4096)
	lim, err := e.svc.AssignmentImportLimits(e.ctx)
	if err != nil || lim.MaxRows != 7 || lim.MaxBytes != 4096 {
		t.Fatalf("limits = %+v, %v; want 7 rows and 4096 bytes", lim, err)
	}
	e.intSetting(plannedwork.KeyImportMaxRows.String(), csvimport.CeilingRows+1)
	if _, err := e.svc.AssignmentImportLimits(e.ctx); err == nil {
		t.Fatal("a cap above the platform ceiling must fail")
	}
}
