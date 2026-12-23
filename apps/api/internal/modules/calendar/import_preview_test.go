package calendar_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

const importHeader = "COMPANY_CODE,CALENDAR_NAME,LOCATION_CODE,DATE,EFFECT,DAY_TYPE_CODE,NAME,WORK_FROM,WORK_UNTIL,EMPLOYEE_TYPE_CODES"

// setImportLimits writes the three global caps of BR45. The catalog sync writes them in a deployment.
func setImportLimits(t testing.TB, e *env, rows, items, kib int) {
	t.Helper()
	for key, v := range map[string]int{"calendar.import.max_rows": rows, "calendar.import.max_items": items, "calendar.import.max_file_kib": kib} {
		mustExec(t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
			VALUES ($1, 'calendar', $1, 'integer'::settings_value_type, '{}'::jsonb, '{global}'::settings_scope_level[], now())
			ON CONFLICT (key) DO NOTHING`, key)
		mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
		mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			VALUES ($1, 'global', to_jsonb($2::int), '2020-01-01', now())`, key, v)
	}
	t.Cleanup(func() {
		for _, key := range []string{"calendar.import.max_rows", "calendar.import.max_items", "calendar.import.max_file_kib"} {
			mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
		}
	})
}

// importFx is the fixture of the entry import preview: company A (CALA) with the default calendar "Kalender Kantor"
// and a second calendar "Kalender Cabang" that the location LJYP uses; company B (CALB) with its own default calendar.
// The clock is 16:30 UTC: it is 23:30 on 2026-12-23 in Jakarta and 01:30 on 2026-12-24 in Jayapura (C-AC13).
type importFx struct {
	*fixture
	branch calendar.Calendar
	calB   calendar.Calendar
}

func newImportFx(t *testing.T) *importFx {
	t.Helper()
	return importFxOf(t, newFixtureAt(t, time.Date(2026, 12, 23, 16, 30, 0, 0, time.UTC)))
}

// importFxOf adds the calendars, the assignment, and the Settings of the import to a fixture that exists.
func importFxOf(t *testing.T, f *fixture) *importFx {
	t.Helper()
	setImportLimits(t, f.env, 500, 100, 256)
	fx := &importFx{fixture: f}
	fx.branch = f.newCalendar(f.companyA, "Kalender Cabang", false)
	fx.calB = f.newCalendar(f.companyB, "Kalender B", true)
	mustExec(t, f.pool, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at)
		VALUES ($1, $2, $3, daterange('2026-01-01', NULL, '[)'), 'seed', now())`, f.locJayapura, fx.branch.ID, f.companyA)
	return fx
}

// csvRow writes one data row: company, calendar, location, date, effect, day type, name, from, until, types.
func csvRow(cells ...string) string {
	for len(cells) < 10 {
		cells = append(cells, "")
	}
	return strings.Join(cells, ",")
}

func (fx *importFx) table(rows ...string) *csvimport.Table {
	fx.t.Helper()
	text := importHeader + "\r\n" + strings.Join(rows, "\r\n") + "\r\n"
	table, err := csvimport.Read(strings.NewReader(text), calendar.EntryImportSpec(), csvimport.Limits{MaxBytes: 4 << 20, MaxRows: 2000})
	if err != nil {
		fx.t.Fatalf("read the test file: %v", err)
	}
	return table
}

func (fx *importFx) preview(user context.Context, rows ...string) contract.EntryImportPreview {
	fx.t.Helper()
	p, err := fx.svc.PreviewEntryImport(user, fx.table(rows...), "Libur perusahaan 2027")
	if err != nil {
		fx.t.Fatalf("preview: %v", err)
	}
	return p
}

func (fx *importFx) hrPreview(rows ...string) contract.EntryImportPreview {
	fx.t.Helper()
	return fx.preview(fx.as(fx.hr), rows...)
}

// row builds a data row for company A with the test day type. Empty cells stay empty.
func (fx *importFx) row(cal, loc, day, effect, name string, rest ...string) string {
	return csvRow(append([]string{"CALA", cal, loc, day, effect, "CAL_TEST_DT", name}, rest...)...)
}

func findIssue(t *testing.T, p contract.EntryImportPreview, row int, column, code string) contract.ImportRowIssue {
	t.Helper()
	for _, is := range p.Issues {
		if is.RowNumber == row && is.Column != nil && *is.Column == column && is.Code == code {
			return is
		}
	}
	t.Fatalf("no issue %s at row %d column %s; issues %+v", code, row, column, p.Issues)
	return contract.ImportRowIssue{}
}

func noIssueAt(t *testing.T, p contract.EntryImportPreview, row int, severity contract.ImportIssueSeverity) {
	t.Helper()
	for _, is := range p.Issues {
		if is.RowNumber == row && is.Severity == severity {
			t.Fatalf("row %d has the %s issue %+v, want none", row, severity, is)
		}
	}
}

func groupOf(t *testing.T, p contract.EntryImportPreview, calendarName string) contract.EntryImportGroup {
	t.Helper()
	for _, g := range p.Groups {
		if g.Calendar.Name == calendarName {
			return g
		}
	}
	t.Fatalf("no group for %q; groups %+v", calendarName, p.Groups)
	return contract.EntryImportGroup{}
}

// C-AC70, C-AC72: the target is found by calendar name, by location (its assignment on the date, else the default
// calendar), by both when they agree, or by neither (the default calendar). A mismatch and an unknown name or code
// are error rows. A location that shares its calendar with others gets the warning, and the row stays valid.
func TestEntryPreviewResolvesTheTargetCalendar(t *testing.T) {
	fx := newImportFx(t)
	p := fx.hrPreview(
		fx.row("Kalender Kantor", "", "2027-01-04", "OFF", "By name"),              // 2
		fx.row("", "LJYP", "2027-01-05", "OFF", "By location with an assignment"),  // 3
		fx.row("Kalender Cabang", "LJYP", "2027-01-06", "OFF", "Both agree"),       // 4
		fx.row("Kalender Kantor", "LJYP", "2027-01-07", "OFF", "Both disagree"),    // 5
		fx.row("", "", "2027-01-08", "OFF", "Neither"),                             // 6
		fx.row("Tidak Ada", "", "2027-01-09", "OFF", "Unknown calendar"),           // 7
		fx.row("", "LXXX", "2027-01-10", "OFF", "Unknown location"),                // 8
		fx.row("", "LJKT", "2027-01-11", "OFF", "Location with no assignment"),     // 9
		fx.row("kalender kantor", "", "2027-01-12", "OFF", "Name case is ignored"), // 10
	)

	findIssue(t, p, 5, "LOCATION_CODE", "TARGET_MISMATCH")
	findIssue(t, p, 7, "CALENDAR_NAME", "CALENDAR_NOT_FOUND")
	findIssue(t, p, 8, "LOCATION_CODE", "LOCATION_NOT_FOUND")
	if got := groupOf(t, p, "Kalender Kantor").ItemCount; got != 4 { // rows 2, 6, 9, 10
		t.Fatalf("Kantor items = %d, want 4", got)
	}
	if got := groupOf(t, p, "Kalender Cabang").ItemCount; got != 2 { // rows 3, 4
		t.Fatalf("Cabang items = %d, want 2", got)
	}
	// C-AC72: LJKT uses the default calendar of a company with two locations. The warning does not block.
	findIssue(t, p, 9, "LOCATION_CODE", "LOCATION_SHARED_CALENDAR")
	if is := findIssue(t, p, 9, "LOCATION_CODE", "LOCATION_SHARED_CALENDAR"); is.Severity != contract.ImportIssueSeverityWARNING {
		t.Fatalf("severity = %s, want WARNING", is.Severity)
	}
	noIssueAt(t, p, 9, contract.ImportIssueSeverityERROR)
	noIssueAt(t, p, 3, contract.ImportIssueSeverityWARNING) // one location uses Cabang: not shared
	if p.TotalRows != 9 || p.ValidRows != 6 || p.ErrorRows != 3 || p.WarningRows != 1 {
		t.Fatalf("counts = total %d valid %d error %d warning %d, want 9, 6, 3, 1", p.TotalRows, p.ValidRows, p.ErrorRows, p.WarningRows)
	}
}

// C-AC71: an unknown company and a company outside the access list give the same row error, compared by value.
func TestEntryPreviewGivesOneErrorForAnUnknownAndAForeignCompany(t *testing.T) {
	fx := newImportFx(t)
	scoped := fx.as(fx.scopedA)
	unknown := fx.preview(scoped, csvRow("NOPE", "", "", "2027-02-01", "OFF", "CAL_TEST_DT", "Libur"))
	foreign := fx.preview(scoped, csvRow("CALB", "", "", "2027-02-01", "OFF", "CAL_TEST_DT", "Libur"))

	a := findIssue(t, unknown, 2, "COMPANY_CODE", "COMPANY_NOT_FOUND")
	b := findIssue(t, foreign, 2, "COMPANY_CODE", "COMPANY_NOT_FOUND")
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("issues differ: %s and %s", ja, jb)
	}
	if len(unknown.Issues) != len(foreign.Issues) {
		t.Fatalf("issue counts differ: %d and %d", len(unknown.Issues), len(foreign.Issues))
	}
	// The same file by the actor with the all scope finds company B.
	ok := fx.hrPreview(csvRow("CALB", "", "", "2027-02-01", "OFF", "CAL_TEST_DT", "Libur"))
	if ok.ValidRows != 1 {
		t.Fatalf("valid rows = %d, want 1 for the all scope", ok.ValidRows)
	}
}

// C-AC73: the shared item check gives the time errors of BR28.
func TestEntryPreviewChecksTheTimesOfEachEffect(t *testing.T) {
	fx := newImportFx(t)
	p := fx.hrPreview(
		fx.row("", "", "2027-03-01", "HALF", "No time"),                     // 2
		fx.row("", "", "2027-03-02", "OFF", "Off with time", "08:00"),       // 3
		fx.row("", "", "2027-03-03", "WORK", "Work with time", "", "17:00"), // 4
		fx.row("", "", "2027-03-04", "HALF", "Bad format", "8:00"),          // 5
		fx.row("", "", "2027-03-05", "HALF", "Bad order", "17:00", "08:00"), // 6
		fx.row("", "", "2027-03-06", "HALF", "From only", "08:00"),          // 7
		fx.row("", "", "2027-03-07", "HALF", "Both", "08:00", "12:00"),      // 8
		fx.row("", "", "2027-03-08", "SOMETIMES", "Bad effect"),             // 9
	)

	findIssue(t, p, 2, "WORK_FROM", "TIME_REQUIRED")
	findIssue(t, p, 3, "WORK_FROM", "TIME_NOT_ALLOWED")
	findIssue(t, p, 4, "WORK_FROM", "TIME_NOT_ALLOWED")
	findIssue(t, p, 5, "WORK_FROM", "TIME_INVALID")
	findIssue(t, p, 6, "WORK_UNTIL", "TIME_ORDER")
	findIssue(t, p, 9, "EFFECT", "EFFECT_INVALID")
	noIssueAt(t, p, 7, contract.ImportIssueSeverityERROR)
	noIssueAt(t, p, 8, contract.ImportIssueSeverityERROR)
	if p.ValidRows != 2 {
		t.Fatalf("valid rows = %d, want 2", p.ValidRows)
	}
}

// The required cells, the codes of the lists, the name length, and the formula guard.
func TestEntryPreviewChecksTheRequiredCellsTheCodesAndTheFormulaGuard(t *testing.T) {
	fx := newImportFx(t)
	p := fx.hrPreview(
		csvRow("", "", "", "2027-04-01", "OFF", "CAL_TEST_DT", "No company"),                               // 2
		csvRow("CALA", "", "", "", "OFF", "CAL_TEST_DT", "No date"),                                        // 3
		csvRow("CALA", "", "", "2027-04-02", "", "CAL_TEST_DT", "No effect"),                               // 4
		csvRow("CALA", "", "", "2027-04-03", "OFF", "", "No day type"),                                     // 5
		csvRow("CALA", "", "", "2027-04-04", "OFF", "CAL_TEST_DT", ""),                                     // 6
		csvRow("CALA", "", "", "2027-04-05", "OFF", "NOT_A_TYPE", "Bad day type"),                          // 7
		csvRow("CALA", "", "", "2027-04-06", "OFF", "CAL_TEST_DT", "Bad type", "", "", "CAL_TEST_FT|NOPE"), // 8
		csvRow("CALA", "", "", "2027-04-07", "OFF", "CAL_TEST_DT", strings.Repeat("n", 101)),               // 9
		csvRow("CALA", "", "", "2027-04-08", "OFF", "CAL_TEST_DT", "=1+1"),                                 // 10
		csvRow("CALA", "", "", "2027-04-09", "OFF", "CAL_TEST_DT", "-5"),                                   // 11
		csvRow("CALA", "", "", "2027-02-30", "OFF", "CAL_TEST_DT", "Bad date"),                             // 12
	)

	findIssue(t, p, 2, "COMPANY_CODE", "REQUIRED_MISSING")
	findIssue(t, p, 3, "DATE", "REQUIRED_MISSING")
	findIssue(t, p, 4, "EFFECT", "REQUIRED_MISSING")
	findIssue(t, p, 5, "DAY_TYPE_CODE", "REQUIRED_MISSING")
	findIssue(t, p, 6, "NAME", "REQUIRED_MISSING")
	findIssue(t, p, 7, "DAY_TYPE_CODE", "DAY_TYPE_INVALID")
	findIssue(t, p, 8, "EMPLOYEE_TYPE_CODES", "EMPLOYEE_TYPE_INVALID")
	findIssue(t, p, 9, "NAME", "NAME_INVALID")
	findIssue(t, p, 10, "NAME", "FORMULA_CHARACTER")
	findIssue(t, p, 11, "NAME", "FORMULA_CHARACTER")
	findIssue(t, p, 12, "DATE", "DATE_INVALID")
	if p.ValidRows != 0 || p.ErrorRows != 11 {
		t.Fatalf("counts = valid %d error %d, want 0 and 11", p.ValidRows, p.ErrorRows)
	}
}

// C-AC74: a date has begun when it has begun at any active location of the company, each in its own zone. At the
// clock of the fixture it is 2026-12-24 in Jayapura (company A) and still 2026-12-23 in Jakarta (company B).
func TestEntryPreviewRefusesADateThatBegunAtAnyLocation(t *testing.T) {
	fx := newImportFx(t)
	p := fx.hrPreview(
		fx.row("", "", "2026-12-23", "OFF", "Past in A"),                                        // 2
		fx.row("", "", "2026-12-24", "OFF", "Begun in Jayapura"),                                // 3
		fx.row("", "", "2026-12-25", "OFF", "Tomorrow in A"),                                    // 4
		csvRow("CALB", "", "", "2026-12-24", "OFF", "CAL_TEST_DT", "Not begun in Jakarta only"), // 5
		csvRow("CALB", "", "", "2026-12-23", "OFF", "CAL_TEST_DT", "Begun in Jakarta"),          // 6
	)

	findIssue(t, p, 2, "DATE", "DATE_BEGUN")
	findIssue(t, p, 3, "DATE", "DATE_BEGUN")
	findIssue(t, p, 6, "DATE", "DATE_BEGUN")
	noIssueAt(t, p, 4, contract.ImportIssueSeverityERROR)
	noIssueAt(t, p, 5, contract.ImportIssueSeverityERROR)
	if p.ValidRows != 2 {
		t.Fatalf("valid rows = %d, want 2", p.ValidRows)
	}
}

// C-AC75: a repeated calendar, date, and overlapping scope in the file, and a live entry of the calendar, are errors.
// All types overlaps one type; two different types do not overlap.
func TestEntryPreviewFindsDuplicatesInTheFileAndLiveEntries(t *testing.T) {
	fx := newImportFx(t)
	fx.liveEntry("2027-06-10", "OFF", "Existing", fx.typeFT)
	p := fx.hrPreview(
		fx.row("", "", "2027-06-01", "OFF", "First"),                                             // 2
		fx.row("", "", "2027-06-01", "OFF", "Same date all types"),                               // 3 duplicate
		fx.row("", "", "2027-06-02", "OFF", "One type", "", "", "CAL_TEST_FT"),                   // 4
		fx.row("", "", "2027-06-02", "OFF", "All types after one", "", "", ""),                   // 5 duplicate (all overlaps one)
		fx.row("", "", "2027-06-03", "OFF", "Type FT", "", "", "CAL_TEST_FT"),                    // 6
		fx.row("", "", "2027-06-03", "OFF", "Type PT", "", "", "CAL_TEST_PT"),                    // 7 ok
		fx.row("", "", "2027-06-10", "OFF", "On a live entry all types"),                         // 8 exists
		fx.row("", "", "2027-06-10", "OFF", "On a live entry same type", "", "", "CAL_TEST_FT"),  // 9 exists
		fx.row("", "", "2027-06-10", "OFF", "On a live entry other type", "", "", "CAL_TEST_PT"), // 10 ok
		fx.row("Kalender Cabang", "", "2027-06-10", "OFF", "Other calendar same date"),           // 11 ok
	)

	findIssue(t, p, 3, "DATE", "DUPLICATE_IN_FILE")
	findIssue(t, p, 5, "DATE", "DUPLICATE_IN_FILE")
	findIssue(t, p, 8, "DATE", "ENTRY_EXISTS")
	findIssue(t, p, 9, "DATE", "ENTRY_EXISTS")
	for _, ok := range []int{2, 4, 6, 7, 10, 11} {
		noIssueAt(t, p, ok, contract.ImportIssueSeverityERROR)
	}
	if p.ValidRows != 6 || p.ErrorRows != 4 {
		t.Fatalf("counts = valid %d error %d, want 6 and 4", p.ValidRows, p.ErrorRows)
	}
}

// C-AC76: the counts add up, and the stored run holds the reason and the valid rows grouped by calendar, with no error
// row. The run belongs to the actor, the module `calendar`, and the type `entries`.
func TestEntryPreviewStoresTheValidRowsOnly(t *testing.T) {
	fx := newImportFx(t)
	p := fx.hrPreview(
		fx.row("", "", "2027-07-01", "OFF", "Valid one"),
		csvRow("CALA", "", "", "2027-07-02", "OFF", "BAD_CODE", "secret-name"),
		csvRow("CALA", "", "", "2027-07-03", "OFF", "BAD_CODE", "Bad code row"),
		fx.row("Kalender Cabang", "", "2027-07-04", "HALF", "Valid half", "08:00", "12:00", "CAL_TEST_FT|CAL_TEST_PT"),
	)

	if p.ValidRows+p.ErrorRows != p.TotalRows || p.ValidRows != 2 || p.ErrorRows != 2 {
		t.Fatalf("counts = %+v, want 2 valid and 2 error of 4", p)
	}
	if len(p.SampleRows) != 2 || p.SampleRows[0].Cells["NAME"] != "Valid one" {
		t.Fatalf("sample rows = %+v, want the 3 valid rows", p.SampleRows)
	}

	var module, importType, owner, state, payload string
	var chunks, total int
	row := fx.pool.QueryRow(t.Context(), `SELECT module, import_type, owner_account_id, state, chunk_total, total_rows, payload::text FROM import_runs WHERE id = $1`, p.ImportId)
	if err := row.Scan(&module, &importType, &owner, &state, &chunks, &total, &payload); err != nil {
		t.Fatal(err)
	}
	if module != "calendar" || importType != "entries" || owner != fx.hr.ID || state != "previewed" || chunks != 2 || total != 2 {
		t.Fatalf("run = %s %s %s %s chunks %d total %d, want calendar entries <actor> previewed 2 2", module, importType, owner, state, chunks, total)
	}
	var stored struct {
		Reason string `json:"reason"`
		Groups []struct {
			CalendarID string `json:"calendar_id"`
			Items      []struct {
				Row  int    `json:"row"`
				Name string `json:"name"`
			} `json:"items"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(payload), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Reason != "Libur perusahaan 2027" || len(stored.Groups) != 2 || stored.Groups[0].CalendarID >= stored.Groups[1].CalendarID {
		t.Fatalf("payload = %s, want the reason and 2 groups in ascending calendar id", payload)
	}
	names := ""
	for _, g := range stored.Groups {
		for _, it := range g.Items {
			names += it.Name + ";"
		}
	}
	if strings.Contains(names, "secret-name") || strings.Contains(names, "Bad code") || !strings.Contains(names, "Valid half") {
		t.Fatalf("payload names = %s, want the valid rows only", names)
	}
	// The preview wrote no change request, no entry, and no activity line of a request (BR40).
	if n := queryInt(t, fx.pool, `SELECT count(*)::int FROM calendar_changes`); n != 0 {
		t.Fatalf("changes = %d, want 0", n)
	}
}

// C-AC77: the cap of rows for one calendar comes from Settings. The rows after the first max_items valid rows of one
// calendar are ITEM_LIMIT. The reader returns the three values.
func TestEntryPreviewCutsAfterTheItemCapOfSettings(t *testing.T) {
	fx := newImportFx(t)
	setImportLimits(t, fx.env, 800, 2, 64)

	limits, err := fx.svc.EntryImportLimits(context.Background())
	if err != nil || limits.MaxRows != 800 || limits.MaxItems != 2 || limits.MaxFileKiB != 64 {
		t.Fatalf("limits = %+v, %v; want 800, 2, 64 from Settings", limits, err)
	}
	p := fx.hrPreview(
		fx.row("", "", "2027-08-01", "OFF", "One"),
		fx.row("", "", "2027-08-02", "OFF", "Two"),
		fx.row("", "", "2027-08-03", "OFF", "Three"),
		fx.row("Kalender Cabang", "", "2027-08-03", "OFF", "Other calendar"),
	)

	is := findIssue(t, p, 4, "DATE", "ITEM_LIMIT")
	if is.Params == nil || (*is.Params)["max"] != "2" {
		t.Fatalf("params = %v, want max 2", is.Params)
	}
	if groupOf(t, p, "Kalender Kantor").ItemCount != 2 || groupOf(t, p, "Kalender Cabang").ItemCount != 1 {
		t.Fatalf("groups = %+v, want 2 and 1", p.Groups)
	}
}

// C-AC78 (preview part): every row of a company with no workflow step is NO_APPROVAL_FLOW. The group of a company with
// a flow shows its steps.
func TestEntryPreviewMarksACompanyWithNoApprovalFlow(t *testing.T) {
	fx := newImportFx(t)
	mustExec(t, fx.pool, `INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at)
		VALUES ('calendar.change_approval', $1, '2026-01-01', now())`, fx.companyB)

	p := fx.hrPreview(
		fx.row("", "", "2027-09-01", "OFF", "Company A has a flow"),
		csvRow("CALB", "", "", "2027-09-01", "OFF", "CAL_TEST_DT", "B has none"),
		csvRow("CALB", "", "", "2027-09-02", "OFF", "CAL_TEST_DT", "B has none"),
	)

	findIssue(t, p, 3, "COMPANY_CODE", "NO_APPROVAL_FLOW")
	findIssue(t, p, 4, "COMPANY_CODE", "NO_APPROVAL_FLOW")
	if p.ValidRows != 1 || len(p.Groups) != 1 {
		t.Fatalf("valid %d groups %d, want 1 and 1", p.ValidRows, len(p.Groups))
	}
	flow := p.Groups[0].Flow
	if len(flow.Steps) != 2 || flow.Steps[0].StepOrder != 1 || flow.WorkflowVersionId == nil {
		t.Fatalf("flow = %+v, want the two steps of the seeded workflow", flow)
	}
}

// BR43 (DRY): the manual submit and the import refuse the same item for the same reason.
func TestEntryPreviewAndTheManualSubmitShareTheItemCheck(t *testing.T) {
	fx := newImportFx(t)
	halfNoTime := fx.add("2027-10-01")
	halfNoTime.Effect = ptr("HALF")

	_, submitErr := fx.submit(halfNoTime)
	p := fx.hrPreview(fx.row("", "", "2027-10-01", "HALF", "Half without time"))

	if submitErr == nil || !strings.Contains(submitErr.Error(), "Validasi gagal") {
		t.Fatalf("submit error = %v, want a validation error", submitErr)
	}
	findIssue(t, p, 2, "WORK_FROM", "TIME_REQUIRED")
}

// A reason of 0 or more than 500 characters is a 422 before any row check.
func TestEntryPreviewNeedsAReasonOf1To500Characters(t *testing.T) {
	fx := newImportFx(t)
	for _, reason := range []string{"", "   ", strings.Repeat("a", 501)} {
		if _, err := fx.svc.PreviewEntryImport(fx.as(fx.hr), fx.table(fx.row("", "", "2027-11-01", "OFF", "A")), reason); err == nil {
			t.Fatalf("reason %q accepted, want 422", reason[:min(len(reason), 10)])
		}
	}
	if n := queryInt(t, fx.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0", n)
	}
}

type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// D09: the number of queries does not depend on the number of rows.
func TestEntryPreviewRunsTheSameNumberOfQueriesFor5And500Rows(t *testing.T) {
	fx := newImportFx(t)
	setImportLimits(t, fx.env, 2000, 100, 256)

	measure := func(rows int) int64 {
		counter := &queryCounter{}
		cfg := fx.pool.Config()
		cfg.ConnConfig.Tracer = counter
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		svc := calendar.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return time.Date(2026, 12, 23, 16, 30, 0, 0, time.UTC) }, "Asia/Jakarta")
		var lines []string
		start := date("2027-01-01")
		for i := 0; i < rows; i++ {
			kind := []string{"", "Kalender Cabang"}[i%2]
			lines = append(lines, fx.row(kind, "", start.AddDate(0, 0, i).Format(time.DateOnly), "OFF", "Hari", "", "", "CAL_TEST_FT"))
		}
		before := counter.n.Load()
		if _, err := svc.PreviewEntryImport(fx.as(fx.hr), fx.table(lines...), "Alasan"); err != nil {
			t.Fatalf("preview of %d rows: %v", rows, err)
		}
		return counter.n.Load() - before
	}

	few, many := measure(5), measure(500)
	if few != many {
		t.Fatalf("queries = %d for 5 rows and %d for 500 rows, want the same number", few, many)
	}
}
