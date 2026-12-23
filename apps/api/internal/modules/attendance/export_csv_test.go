package attendance_test

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	exportPath      = "/export"
	exportPrintPath = "/export/print"
	exportRange     = "?from=2027-01-01&until=2027-01-31"
)

var exportHeader = []string{
	"No. Karyawan", "Nama", "Tanggal", "Periode", "Mode Kerja", "Lokasi", "Zona Waktu", "Status", "Masuk", "Keluar",
	"Terlambat (menit)", "Pulang Cepat (menit)", "Istirahat (menit)", "Anomali",
}

func (e *env) exportToken() string { return e.token(rbac.AttendanceExport, rbac.CompanyAccessAll) }

// exportRows parses a CSV answer: it checks the BOM and the CRLF line ends, and returns the records with the header.
func exportRows(t *testing.T, rec *httptest.ResponseRecorder) [][]string {
	t.Helper()
	wantStatus(t, rec, http.StatusOK, "")
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte("\xEF\xBB\xBF")) {
		t.Fatal("the file has no UTF-8 BOM")
	}
	body = body[3:]
	if bytes.Count(body, []byte("\n")) != bytes.Count(body, []byte("\r\n")) {
		t.Fatal("a line ends with LF only; every line must end with CRLF")
	}
	rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return rows
}

func (e *env) activityLines(like string) int {
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE $1`, like)
}

// S01, AC74: both routes answer 401 with no token and 403 without attendance:export (the read key does not count).
func TestExportRoutesAnswer401And403(t *testing.T) {
	e := newEnv(t)
	readOnly := e.token(rbac.AttendanceRead, rbac.CompanyAccessAll)
	for _, p := range []string{exportPath, exportPrintPath} {
		wantStatus(t, e.do(http.MethodGet, apiBase+p+exportRange, "", nil), http.StatusUnauthorized, "")
		wantStatus(t, e.do(http.MethodGet, apiBase+p+exportRange, readOnly, nil), http.StatusForbidden, "")
	}
	if n := e.activityLines("Attendance export%"); n != 0 {
		t.Fatalf("a refused export wrote %d activity lines", n)
	}
}

// AC40, BR29, S18: BOM, CRLF, the fixed columns, a formula cell is escaped, no selfie, GPS, or original time, one
// activity line with no row data.
func TestExportCSVShapeAC40(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.other)
	mustExec(t, e.pool, `UPDATE employees SET full_name = '=HYPERLINK("http://x","go")' WHERE id = $1`, a)
	mustExec(t, e.pool, `UPDATE employees SET full_name = '-1+2, "quoted"' WHERE id = $1`, b)
	ra := e.sqlRecord(a, e.location, "2027-01-05", 1)
	e.sqlPunch(ra, a, "CLOCK_IN", "")
	e.sqlAnomaly(ra, "LATE")
	e.sqlRecord(b, e.otherSite, "2027-01-05", 1)

	rec := e.do(http.MethodGet, apiBase+exportPath+exportRange, e.exportToken(), nil)
	rows := exportRows(t, rec)
	if len(rows) != 3 {
		t.Fatalf("records = %d, want a header and 2 rows", len(rows))
	}
	if strings.Join(rows[0], "|") != strings.Join(exportHeader, "|") {
		t.Fatalf("header = %v", rows[0])
	}
	byName := map[string][]string{}
	for _, r := range rows[1:] {
		byName[r[1]] = r
	}
	formula := byName[`'=HYPERLINK("http://x","go")`]
	signed := byName[`'-1+2, "quoted"`]
	if formula == nil || signed == nil {
		t.Fatalf("a formula cell must start with an apostrophe: %v", rows[1:])
	}
	if formula[2] != "2027-01-05" || formula[3] != "1" || formula[4] != "WFO" || formula[6] != "Asia/Jakarta" || formula[10] != "5" || formula[13] != "LATE" {
		t.Fatalf("row = %v", formula)
	}
	if !strings.HasPrefix(formula[8], "2027-01-05T09:05:00+07:00") {
		t.Fatalf("the effective time is local with its offset: %q", formula[8])
	}
	if signed[6] != "Asia/Makassar" {
		t.Fatalf("zone = %q", signed[6])
	}
	body := strings.ToLower(rec.Body.String())
	for _, banned := range []string{"selfie", "106.81", "-6.2", "latitude", "longitude", "server_at", "original"} {
		if strings.Contains(body, banned) {
			t.Fatalf("the file holds %q (BR29)", banned)
		}
	}
	if n := e.activityLines("Attendance export%"); n != 1 {
		t.Fatalf("activity lines = %d, want 1 (S18)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Attendance export%' AND (description LIKE '%HYPERLINK%' OR description LIKE '%Karyawan%')`); n != 0 {
		t.Fatal("the activity line holds row data")
	}
}

// AC40: 366 days pass, 367 give 422 RANGE_TOO_LONG, a bad range and any format value give 422.
func TestExportRangeAndFormatAC40(t *testing.T) {
	e := newEnv(t)
	tok := e.exportToken()
	get := func(q string) *httptest.ResponseRecorder { return e.do(http.MethodGet, apiBase+exportPath+q, tok, nil) }
	exportRows(t, get("?from=2028-01-01&until=2028-12-31")) // 366 days in a leap year
	wantStatus(t, get("?from=2028-01-01&until=2029-01-01"), http.StatusUnprocessableEntity, "RANGE_TOO_LONG")
	wantStatus(t, get("?from=2027-02-01&until=2027-01-01"), http.StatusUnprocessableEntity, "")
	wantStatus(t, get("?from=2027-01-01"), http.StatusUnprocessableEntity, "")
	wantStatus(t, get(exportRange+"&format=xlsx"), http.StatusUnprocessableEntity, "")
	wantStatus(t, get(exportRange+"&format=csv"), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.do(http.MethodGet, apiBase+exportPrintPath+"?from=2028-01-01&until=2029-01-01", tok, nil), http.StatusUnprocessableEntity, "RANGE_TOO_LONG")
}

// S05, AB4: the scope of the export is the scope of the record list (company list, manager chain, nothing).
func TestExportFollowsTheScopeOfTheRecordList(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.other)
	e.sqlRecord(a, e.location, "2027-01-05", 1)
	e.sqlRecord(b, e.otherSite, "2027-01-05", 1)

	none := e.token(rbac.AttendanceExport) // no access list, no team
	if rows := exportRows(t, e.do(http.MethodGet, apiBase+exportPath+exportRange, none, nil)); len(rows) != 1 {
		t.Fatalf("an empty scope got %d rows, want the header only", len(rows))
	}
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)
	rows := exportRows(t, e.do(http.MethodGet, apiBase+exportPath+exportRange, none, nil))
	if len(rows) != 2 || rows[1][5] != "Kantor A" {
		t.Fatalf("the list of company A got %v", rows)
	}
	if rows := exportRows(t, e.do(http.MethodGet, apiBase+exportPath+exportRange, e.exportToken(), nil)); len(rows) != 3 {
		t.Fatalf("all companies got %d records, want 3", len(rows))
	}

	// The manager chain: an Atasan with the key and no list sees the team only.
	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = 'acc'`)
	boss := e.asEmployee()
	e.assign(boss, "div", nil)
	e.assign(a, "div", &boss)
	team := exportRows(t, e.do(http.MethodGet, apiBase+exportPath+exportRange, none, nil))
	if len(team) != 2 {
		t.Fatalf("the Atasan got %d records, want the header and the team row", len(team))
	}
}

// BR29: the division filter keeps the rows of that division only.
func TestExportDivisionFilter(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.company)
	const division = "00000000-0000-4000-8000-0000000000d2"
	dbtest.SeedDivision(t, e.pool, division, "")
	e.assign(a, division, nil)
	e.assign(b, "div", nil)
	e.sqlRecord(a, e.location, "2027-01-05", 1)
	e.sqlRecord(b, e.location, "2027-01-05", 1)
	rows := exportRows(t, e.do(http.MethodGet, apiBase+exportPath+exportRange+"&division_id="+division, e.exportToken(), nil))
	if len(rows) != 2 {
		t.Fatalf("the division filter kept %d records, want the header and 1 row", len(rows)-1)
	}
}

// S18: the row cap runs on the count, before any row is read or any activity line is written. 50,000 pass, 50,001 do not.
func TestExportRowCapS18(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `INSERT INTO employees (employee_number, company_id, status, full_name, join_date, updated_at)
		SELECT 'ATT20260101' || lpad(g::text, 4, '0'), $1, 'CANCELLED', 'Bulk ' || g, '2026-01-01', now() FROM generate_series(1, 140) g`, e.company)
	mustExec(t, e.pool, `INSERT INTO attendance_records (employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		SELECT e.id, d::date, 1, $1, 'WFO', 'Asia/Jakarta', d + time '02:00', d + time '10:00', now()
		FROM employees e, generate_series('2027-01-01'::date, '2027-12-31', '1 day') d
		WHERE e.full_name LIKE 'Bulk %' ORDER BY e.id, d LIMIT 50001`, e.location)
	tok := e.exportToken()
	const year = "?from=2027-01-01&until=2027-12-31"
	wantStatus(t, e.do(http.MethodGet, apiBase+exportPath+year, tok, nil), http.StatusUnprocessableEntity, "FILTER_TOO_BROAD")
	wantStatus(t, e.do(http.MethodGet, apiBase+exportPrintPath+year, tok, nil), http.StatusUnprocessableEntity, "FILTER_TOO_BROAD")
	if n := e.activityLines("Attendance export%"); n != 0 {
		t.Fatalf("a refused export wrote %d activity lines", n)
	}
	mustExec(t, e.pool, `DELETE FROM attendance_records WHERE id = (SELECT id FROM attendance_records ORDER BY id LIMIT 1)`)
	if rows := exportRows(t, e.do(http.MethodGet, apiBase+exportPath+year, tok, nil)); len(rows) != 50001 {
		t.Fatalf("records = %d, want the header and 50,000 rows", len(rows))
	}
}

// AC74, BR29: the print data holds the same columns and rows as the CSV, plain text, the division name, and one
// activity line.
func TestExportPrintAC74(t *testing.T) {
	e := newEnv(t)
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.company)
	const division = "00000000-0000-4000-8000-0000000000d3"
	dbtest.SeedDivision(t, e.pool, division, "")
	e.assign(a, division, nil)
	e.assign(b, "div", nil)
	mustExec(t, e.pool, `UPDATE employees SET full_name = '=SUM(A1)' WHERE id = $1`, a)
	ra := e.sqlRecord(a, e.location, "2027-01-05", 1)
	e.sqlPunch(ra, a, "CLOCK_IN", "")
	e.sqlRecord(b, e.location, "2027-01-05", 1)
	tok := e.exportToken()

	var all contract.ResponseAttendancePrint
	rec := e.do(http.MethodGet, apiBase+exportPrintPath+exportRange, tok, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &all)
	if all.Total != 2 || len(all.Rows) != 2 || all.DivisionName != nil || len(all.Columns) != len(exportHeader) {
		t.Fatalf("print = %+v", all)
	}
	for i, c := range all.Columns {
		if c.Label != exportHeader[i] {
			t.Fatalf("column %d label = %q, want %q", i, c.Label, exportHeader[i])
		}
		for _, row := range all.Rows {
			if _, ok := row[c.Key]; !ok {
				t.Fatalf("a row has no cell for the column %q", c.Key)
			}
		}
	}
	for _, banned := range []string{"selfie", "latitude", "longitude", "server_at"} {
		if strings.Contains(strings.ToLower(rec.Body.String()), banned) {
			t.Fatalf("the print data holds %q (BR29)", banned)
		}
	}

	var one contract.ResponseAttendancePrint
	data(t, e.do(http.MethodGet, apiBase+exportPrintPath+exportRange+"&division_id="+division, tok, nil), &one)
	if one.Total != 1 || one.DivisionName == nil || *one.DivisionName != division {
		t.Fatalf("division print = %+v", one)
	}
	if got := one.Rows[0]["employee_name"]; got != "=SUM(A1)" {
		t.Fatalf("print cell = %q: the print is display text and is not escaped", got)
	}
	if n := e.activityLines("Attendance export%"); n != 2 {
		t.Fatalf("activity lines = %d, want 2 (one per request)", n)
	}
}
