package calendar_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const csvPath = sourcePath + "/csv"

func csvOf(rows ...string) string { return "date,kind,name\n" + strings.Join(rows, "\n") + "\n" }

// doCSV sends a body with its own content type. The shared helper of the route tests sends JSON.
func (e *httpEnv) doCSV(token, contentType, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, csvPath, bytes.NewBufferString(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// csvIssues reads `details.errors[]` of a 422 reply.
func csvIssues(t *testing.T, rec *httptest.ResponseRecorder) []calendar.CSVIssue {
	t.Helper()
	var body struct {
		Code    string `json:"code"`
		Details struct {
			Errors []calendar.CSVIssue `json:"errors"`
		} `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %s", rec.Body.String())
	}
	if rec.Code != http.StatusUnprocessableEntity || body.Code != "VALIDATION_ERROR" {
		t.Fatalf("status = %d, code = %s, want 422 VALIDATION_ERROR; body %s", rec.Code, body.Code, rec.Body.String())
	}
	return body.Details.Errors
}

// nothingStored fails when a run, a snapshot day, a covered year, or a SYNC request exists.
func (e *httpEnv) nothingStored() {
	e.t.Helper()
	for _, table := range []string{"calendar_source_runs", "calendar_source_days", "calendar_source_run_years"} {
		if n := queryInt(e.t, e.pool, `SELECT count(*)::int FROM `+table); n != 0 {
			e.t.Fatalf("%s holds %d rows, want 0", table, n)
		}
	}
	if n := queryInt(e.t, e.pool, `SELECT count(*)::int FROM calendar_changes WHERE origin = 'SYNC'`); n != 0 {
		e.t.Fatalf("SYNC requests = %d, want 0", n)
	}
}

// S01, S06, T02: 401 without a token, 403 without the manage key, 415 for another content type, and 413 over 64 KiB.
// Each refusal stores nothing, and a valid file is the positive control after them.
func TestTheCsvRouteRefusesWithTheRightStatusAndStoresNothing(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	good := csvOf("2027-03-11,NATIONAL_HOLIDAY,Hari Raya Nyepi")

	wantError(t, e.doCSV("", "text/csv", good), http.StatusUnauthorized, "")
	wantError(t, e.doCSV(e.readOnlyToken(), "text/csv", good), http.StatusForbidden, "")
	wantError(t, e.doCSV(e.token("hr", "company:access:all"), "text/csv", good), http.StatusForbidden, "")
	wantError(t, e.doCSV(e.hrToken(), "application/json", `{"a":1}`), http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE")
	wantError(t, e.doCSV(e.hrToken(), "text/plain", good), http.StatusUnsupportedMediaType, "")
	wantError(t, e.doCSV(e.hrToken(), "", good), http.StatusUnsupportedMediaType, "")
	big := "date,kind,name\n" + strings.Repeat("2027-03-11,NATIONAL_HOLIDAY,x\n", 3000)
	if len(big) <= calendar.MaxSourceCSVBytes {
		t.Fatalf("the oversize file has %d bytes, want more than %d", len(big), calendar.MaxSourceCSVBytes)
	}
	wantError(t, e.doCSV(e.hrToken(), "text/csv", big), http.StatusRequestEntityTooLarge, "")
	e.nothingStored()

	created := data[contract.ResponseCalendarSourceCsv](t, e.doCSV(e.hrToken(), "text/csv; charset=utf-8", good), http.StatusCreated)
	if created.Status != contract.ResponseCalendarSourceCsvStatusSUCCEEDED {
		t.Fatalf("created = %+v", created)
	}
}

// C-AC49, C-AC64, BR31: a good file makes a SUCCEEDED run of kind CSV and trigger UPLOAD, started by the user, and one
// SYNC request for the calendar that follows the source. The 201 body has the run id, the status, and the counts.
// Nothing applies before the approval.
func TestAValidCsvMakesTheRunAndTheRequestButAppliesNothing(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	f := e.fx
	before := e.activityLines()

	created := data[contract.ResponseCalendarSourceCsv](t, e.doCSV(e.hrToken(), "text/csv",
		csvOf("2027-03-11,NATIONAL_HOLIDAY,Hari Raya Nyepi", "2027-03-12,COLLECTIVE_LEAVE,Cuti Bersama Nyepi", "", "2026-12-23,NATIONAL_HOLIDAY,Hari Ini")),
		http.StatusCreated)

	if created.RowsFetched != 3 || created.RequestsCreated != 1 || created.SkippedOverrides != 0 || created.SkippedPast != 1 {
		t.Fatalf("created = %+v, want 3 rows, 1 request, 1 past date", created)
	}
	if got := queryString(t, e.pool, `SELECT trigger::text || '|' || kind::text || '|' || status::text || '|' || started_by FROM calendar_source_runs WHERE id = $1`, created.RunId); got != "UPLOAD|CSV|SUCCEEDED|"+e.hr.ID {
		t.Fatalf("run = %s", got)
	}
	id := f.pendingSync(f.cal.ID)
	if id == "" || f.syncItems(id) != "ADD|2027-03-11|OFF|HOLIDAY_NATIONAL|Hari Raya Nyepi,ADD|2027-03-12|OFF|COLLECTIVE_LEAVE|Cuti Bersama Nyepi" {
		t.Fatalf("request = %q, items = %s", id, f.syncItems(id))
	}
	if f.entryCount() != 0 {
		t.Fatalf("entries = %d, want 0: an upload applies nothing before the approval", f.entryCount())
	}
	if e.activityLines()-before < 1 {
		t.Fatal("the upload wrote no activity line")
	}
}

// C-AC49: a bad date on line 3 answers 422 and names line 3. The file stores nothing.
func TestABadDateOnLineThreeAnswers422AndNamesTheLine(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)

	rec := e.doCSV(e.hrToken(), "text/csv", csvOf("2027-03-11,NATIONAL_HOLIDAY,Hari Raya Nyepi", "2027-13-40,NATIONAL_HOLIDAY,Salah", "2027-03-13,NATIONAL_HOLIDAY,Lain"))

	issues := csvIssues(t, rec)
	if len(issues) != 1 || issues[0].Line != 3 || issues[0].Code != calendar.CSVDateInvalid {
		t.Fatalf("issues = %+v, want line 3 DATE_INVALID", issues)
	}
	e.nothingStored()
}

// BR30, BR31, AB11: each bad file answers 422 with the line and the code of its first problem and stores nothing. The
// formula cases are the attack of AB11: a name that a spreadsheet would run. The ragged row proves that the route
// reaches the service with a file that the default CSV decoder would refuse.
func TestEachBadCsvAnswers422WithItsLineAndCode(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	long := strings.Repeat("a", 201)
	var manyDays []string
	for d := 0; d < 101; d++ {
		manyDays = append(manyDays, fmt.Sprintf("2027-%02d-%02d,NATIONAL_HOLIDAY,Hari %d", d/28+1, d%28+1, d))
	}
	for name, tc := range map[string]struct {
		body string
		line int
		code string
	}{
		"a wrong header":           {"tanggal,jenis,nama\n2027-03-11,NATIONAL_HOLIDAY,x\n", 1, calendar.CSVHeader},
		"a header with 2 columns":  {"date,kind\n2027-03-11,NATIONAL_HOLIDAY\n", 1, calendar.CSVHeader},
		"a ragged row":             {csvOf("2027-03-11,NATIONAL_HOLIDAY,x", "2027-03-12,NATIONAL_HOLIDAY"), 3, calendar.CSVColumnCount},
		"a row with 4 columns":     {csvOf("2027-03-11,NATIONAL_HOLIDAY,x,y"), 2, calendar.CSVColumnCount},
		"an unknown kind":          {csvOf("2027-03-11,HOLIDAY,x"), 2, calendar.CSVKindInvalid},
		"an empty name":            {csvOf("2027-03-11,NATIONAL_HOLIDAY,  "), 2, calendar.CSVNameEmpty},
		"a name over 200":          {csvOf("2027-03-11,NATIONAL_HOLIDAY," + long), 2, calendar.CSVNameTooLong},
		"a name that is a formula": {csvOf(`2027-03-11,NATIONAL_HOLIDAY,"=HYPERLINK(""http://x"",""y"")"`), 2, calendar.CSVNameFormula},
		"a name with a plus":       {csvOf("2027-03-11,NATIONAL_HOLIDAY,+1+1"), 2, calendar.CSVNameFormula},
		"a name with a minus":      {csvOf("2027-03-11,NATIONAL_HOLIDAY,-2+3"), 2, calendar.CSVNameFormula},
		"a name with an at sign":   {csvOf("2027-03-11,NATIONAL_HOLIDAY,@SUM(1)"), 2, calendar.CSVNameFormula},
		"a tab before a formula":   {csvOf("2027-03-11,NATIONAL_HOLIDAY,\t=1"), 2, calendar.CSVNameFormula},
		"a control character":      {csvOf("2027-03-11,NATIONAL_HOLIDAY,a\x01b"), 2, calendar.CSVNameControl},
		"a year out of range":      {csvOf("1999-03-11,NATIONAL_HOLIDAY,x"), 2, calendar.CSVDateRange},
		"a date with a time":       {csvOf("2027-03-11 10:00,NATIONAL_HOLIDAY,x"), 2, calendar.CSVDateInvalid},
		"a duplicate date":         {csvOf("2027-03-11,NATIONAL_HOLIDAY,x", "2027-03-11,COLLECTIVE_LEAVE,y"), 3, calendar.CSVDuplicateDate},
		"101 days in one year":     {csvOf(manyDays...), 102, calendar.CSVTooManyDays},
		"no rows":                  {"date,kind,name\n", 1, calendar.CSVNoRows},
		"a quote that is not shut": {"date,kind,name\n2027-03-11,NATIONAL_HOLIDAY,\"abc\n", 2, calendar.CSVMalformed},
		"bytes that are not UTF-8": {"date,kind,name\n2027-03-11,NATIONAL_HOLIDAY,\xff\xfe\n", 0, calendar.CSVEncoding},
	} {
		issues := csvIssues(t, e.doCSV(e.hrToken(), "text/csv", tc.body))
		if len(issues) == 0 || issues[0].Line != tc.line || issues[0].Code != tc.code {
			t.Errorf("%s: issues = %+v, want first {line %d, %s}", name, issues, tc.line, tc.code)
		}
	}
	// An empty body is a 422 too (the validator or the service answers it); it stores nothing.
	if rec := e.doCSV(e.hrToken(), "text/csv", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an empty body: status = %d, want 422; body %s", rec.Code, rec.Body.String())
	}
	e.nothingStored()
}

// The answer lists at most 20 problems, so a hostile file cannot build a large reply.
func TestTheListOfProblemsIsCapped(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	var rows []string
	for i := 0; i < 60; i++ {
		rows = append(rows, "bad,NATIONAL_HOLIDAY,x")
	}

	issues := csvIssues(t, e.doCSV(e.hrToken(), "text/csv", csvOf(rows...)))

	if len(issues) != 20 || issues[0].Line != 2 || issues[19].Line != 21 {
		t.Fatalf("issues = %d (first line %d, last line %d), want 20 from line 2 to 21", len(issues), issues[0].Line, issues[len(issues)-1].Line)
	}
}

// BR33, C-AC64: a worker run that is QUEUED or RUNNING answers 409 SYNC_RUNNING before any write.
func TestAnUploadWhileARunIsActiveAnswers409(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at) VALUES ('SCHEDULE', 'API', 'QUEUED', now(), now())`)

	wantError(t, e.doCSV(e.hrToken(), "text/csv", csvOf("2027-03-11,NATIONAL_HOLIDAY,x")), http.StatusConflict, "SYNC_RUNNING")

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_runs`); n != 1 {
		t.Fatalf("runs = %d, want only the active one", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_source_days`); n != 0 {
		t.Fatalf("snapshot days = %d, want 0", n)
	}
}

// C-AC67, D03: a failure inside the transaction stores no run, no day, no year, and no request. Here the company has
// no approval flow, which is a business state: it answers 422 NO_APPROVAL_FLOW, not 500. A later upload with the flow
// back works, so the failure left nothing behind.
func TestAnUploadForACompanyWithNoApprovalFlowAnswers422AndStoresNothing(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	f := e.fx
	body := csvOf("2027-03-11,NATIONAL_HOLIDAY,Hari Raya Nyepi")
	mustExec(t, e.pool, `UPDATE workflow_versions SET cancelled_at = now() WHERE process_key = 'calendar.change_approval'`)

	rec := e.doCSV(e.hrToken(), "text/csv", body)

	wantError(t, rec, http.StatusUnprocessableEntity, "NO_APPROVAL_FLOW")
	e.nothingStored()

	mustExec(t, e.pool, `UPDATE workflow_versions SET cancelled_at = NULL WHERE process_key = 'calendar.change_approval'`)
	data[contract.ResponseCalendarSourceCsv](t, e.doCSV(e.hrToken(), "text/csv", body), http.StatusCreated)
	if f.pendingSync(f.cal.ID) == "" {
		t.Fatal("the upload after the repair made no request")
	}
}

// The service takes no file that the route would refuse: a call with no user answers 401 and stores nothing.
func TestTheUploadServiceNeedsAUser(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)

	_, err := e.svc.UploadSourceCSV(t.Context(), csvOf("2027-03-11,NATIONAL_HOLIDAY,x"))

	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != http.StatusUnauthorized {
		t.Fatalf("err = %v, want 401", err)
	}
	e.nothingStored()
}
