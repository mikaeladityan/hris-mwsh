package calendar_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

const importSourcePath = "/api/app/calendar/import/source"

// upload sends a multipart body with the one part `file`.
func (e *httpEnv) upload(path, token, content string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.uploadFields(path, token, content, nil)
}

// uploadFields is upload with text parts next to the file.
func (e *httpEnv) uploadFields(path, token, content string, fields map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, value := range fields {
		if err := mw.WriteField(name, value); err != nil {
			e.t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile("file", "hari.csv")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		e.t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		e.t.Fatal(err)
	}
	return e.doRaw(http.MethodPost, path, token, mw.FormDataContentType(), body.Bytes())
}

// doRaw sends a body with its own content type.
func (e *httpEnv) doRaw(method, path, token, contentType string, body []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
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

func sourceCSV(rows ...string) string {
	return "DATE,KIND,NAME\r\n" + strings.Join(rows, "\r\n") + "\r\n"
}

// issueAt returns the issue of the row and the column, or fails.
func issueAt(t *testing.T, p contract.SourceImportPreview, row int, column, code string) contract.ImportRowIssue {
	t.Helper()
	for _, is := range p.Issues {
		if is.RowNumber == row && is.Column != nil && *is.Column == column && is.Code == code {
			return is
		}
	}
	t.Fatalf("no issue %s at row %d column %s; issues %+v", code, row, column, p.Issues)
	return contract.ImportRowIssue{}
}

// C-AC84, C-AC49: a file with a BOM, semicolons, and lower-case headers is accepted. The preview has the counts, the
// years table, the sample rows, and a stored run of the module `calendar` and the type `source`.
func TestTheSourcePreviewAcceptsABOMSemicolonsAndLowerCaseHeaders(t *testing.T) {
	e := newHTTPEnv(t)
	content := "\uFEFFdate;kind;name\r\n2027-03-11;NATIONAL_HOLIDAY;Hari Raya\r\n2027-03-12;COLLECTIVE_LEAVE;Cuti Bersama\r\n2028-01-01;NATIONAL_HOLIDAY;Tahun Baru\r\n"

	p := data[contract.SourceImportPreview](t, e.upload(importSourcePath+"/preview", e.hrToken(), content), http.StatusCreated)

	if p.TotalRows != 3 || p.ValidRows != 3 || p.ErrorRows != 0 || p.WarningRows != 0 || p.DayCount != 3 || p.IssuesTotal != 0 {
		t.Fatalf("counts = %+v, want 3 total, 3 valid, 0 error, 3 days", p)
	}
	if len(p.Years) != 2 || p.Years[0].Year != 2027 || p.Years[0].DayCount != 2 || p.Years[1].Year != 2028 || p.Years[1].DayCount != 1 {
		t.Fatalf("years = %+v, want 2027 with 2 days and 2028 with 1", p.Years)
	}
	if len(p.SampleRows) != 3 || p.SampleRows[0].RowNumber != 2 || p.SampleRows[0].Cells["NAME"] != "Hari Raya" {
		t.Fatalf("sample rows = %+v", p.SampleRows)
	}
	if got := strings.Join(p.Headers, ","); got != "DATE,KIND,NAME" {
		t.Fatalf("headers = %s, want the canonical names", got)
	}
	if !time.Time(p.ExpiresAt).After(time.Date(2026, 12, 23, 10, 20, 0, 0, time.UTC)) {
		t.Fatalf("expires_at = %v, want 30 minutes after the clock", time.Time(p.ExpiresAt))
	}

	var module, importType, owner, state string
	row := e.pool.QueryRow(t.Context(), `SELECT module, import_type, owner_account_id, state FROM import_runs WHERE id = $1`, p.ImportId)
	if err := row.Scan(&module, &importType, &owner, &state); err != nil {
		t.Fatal(err)
	}
	if module != "calendar" || importType != "source" || owner != acctID("hr") || state != "previewed" {
		t.Fatalf("run = %s %s %s %s, want calendar source <actor> previewed", module, importType, owner, state)
	}
	if n := queryInt(t, e.pool, `SELECT chunk_total::int FROM import_runs WHERE id = $1`, p.ImportId); n != 1 {
		t.Fatalf("chunk_total = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT total_rows::int FROM import_runs WHERE id = $1`, p.ImportId); n != 3 {
		t.Fatalf("total_rows = %d, want 3", n)
	}
	e.nothingStored()
}

// C-AC84: a formula cell is FORMULA_CHARACTER at its line.
func TestTheSourcePreviewRefusesAFormulaCell(t *testing.T) {
	e := newHTTPEnv(t)

	p := data[contract.SourceImportPreview](t, e.upload(importSourcePath+"/preview", e.hrToken(),
		sourceCSV("2027-03-11,NATIONAL_HOLIDAY,Hari Raya", "2027-03-12,NATIONAL_HOLIDAY,=1+1")), http.StatusCreated)

	issueAt(t, p, 3, "NAME", "FORMULA_CHARACTER")
	if p.ErrorRows != 1 || p.ValidRows != 1 {
		t.Fatalf("counts = %+v, want 1 error row and 1 valid row", p)
	}
}

// C-AC87: the checks of BR30 and the mapping of BR23 give an error row for each fault, and the other rows go on.
func TestTheSourcePreviewGivesAnErrorRowForEachFault(t *testing.T) {
	e := newHTTPEnv(t)
	rows := []string{
		"2027-03-11,NATIONAL_HOLIDAY,Ok",                          // row 2, valid
		"2027-13-40,NATIONAL_HOLIDAY,Bad date",                    // row 3
		"1999-01-01,NATIONAL_HOLIDAY,Old",                         // row 4
		"2101-01-01,NATIONAL_HOLIDAY,Far",                         // row 5
		"2027-04-01,PERSONAL_LEAVE,Other kind",                    // row 6
		"2027-03-11,COLLECTIVE_LEAVE,Same date",                   // row 7, duplicate of row 2
		"2027-05-01,NATIONAL_HOLIDAY,",                            // row 8, empty name
		"2027-05-02,NATIONAL_HOLIDAY," + strings.Repeat("x", 201), // row 9
		",NATIONAL_HOLIDAY,No date",                               // row 10
		"2027-05-03,,No kind",                                     // row 11
		"2027-05-04,NATIONAL_HOLIDAY,Control\x07char",             // row 12
	}

	p := data[contract.SourceImportPreview](t, e.upload(importSourcePath+"/preview", e.hrToken(), sourceCSV(rows...)), http.StatusCreated)

	issueAt(t, p, 3, "DATE", "DATE_INVALID")
	issueAt(t, p, 4, "DATE", "YEAR_OUT_OF_RANGE")
	issueAt(t, p, 5, "DATE", "YEAR_OUT_OF_RANGE")
	issueAt(t, p, 6, "KIND", "KIND_INVALID")
	issueAt(t, p, 7, "DATE", "DUPLICATE_DATE")
	issueAt(t, p, 8, "NAME", "REQUIRED_MISSING")
	issueAt(t, p, 9, "NAME", "NAME_INVALID")
	issueAt(t, p, 10, "DATE", "REQUIRED_MISSING")
	issueAt(t, p, 11, "KIND", "REQUIRED_MISSING")
	issueAt(t, p, 12, "NAME", "NAME_INVALID")
	if p.TotalRows != 11 || p.ValidRows != 1 || p.ErrorRows != 10 || p.DayCount != 1 {
		t.Fatalf("counts = %+v, want 11 total, 1 valid, 10 error", p)
	}
	if len(p.Years) != 1 || p.Years[0].Year != 2027 || p.Years[0].DayCount != 1 {
		t.Fatalf("years = %+v, want 2027 with the 1 valid day", p.Years)
	}
	// Nothing in an error row reaches the issue params (BR26).
	for _, is := range p.Issues {
		if is.Params != nil {
			for _, v := range *is.Params {
				if strings.Contains(v, "xxx") || strings.Contains(v, "Bad date") {
					t.Fatalf("issue %+v holds cell text", is)
				}
			}
		}
	}
}

// C-AC87: more than 100 days in one year is an error row from the 101st day.
func TestTheSourcePreviewRefusesMoreThan100DaysInOneYear(t *testing.T) {
	e := newHTTPEnv(t)
	var rows []string
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 101; i++ {
		rows = append(rows, fmt.Sprintf("%s,NATIONAL_HOLIDAY,Hari %d", start.AddDate(0, 0, i).Format(time.DateOnly), i))
	}

	p := data[contract.SourceImportPreview](t, e.upload(importSourcePath+"/preview", e.hrToken(), sourceCSV(rows...)), http.StatusCreated)

	issueAt(t, p, 102, "DATE", "YEAR_TOO_MANY_DAYS")
	if p.ErrorRows != 1 || p.ValidRows != 100 || p.Years[0].DayCount != 100 {
		t.Fatalf("counts = %+v, want 100 valid days and 1 error row", p)
	}
}
