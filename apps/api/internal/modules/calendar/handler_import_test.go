package calendar_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
)

const importEntriesPath = "/api/app/calendar/import/entries"

// importEnv is the HTTP env with a job client, the fixture of company A, and the import caps.
func newImportHTTPEnv(t *testing.T, change func(*deps.Deps)) *httpEnv {
	t.Helper()
	e := newSourceHTTPEnv(t, change)
	setImportLimits(t, e.env, 500, 100, 256)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	return e
}

func entriesCSV(rows ...string) string {
	return importHeader + "\r\n" + strings.Join(rows, "\r\n") + "\r\n"
}

func okRow(day string) string {
	return csvRow("CALA", "", "", day, "OFF", "CAL_TEST_DT", "Libur Uji")
}

func (e *httpEnv) previewEntries(token, content, reason string) *httptest.ResponseRecorder {
	e.t.Helper()
	fields := map[string]string{}
	if reason != "" {
		fields["reason"] = reason
	}
	return e.uploadFields(importEntriesPath+"/preview", token, content, fields)
}

// S01, T02, C-AC85: every import route answers 401 with no token and 403 without `calendar:manage`.
// `calendar:read` alone is not enough.
func TestTheEntryImportRoutesAnswer401And403(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	noKey := e.token("hr", "company:access:all")
	readOnly := e.readOnlyToken()
	id := "00000000-0000-4000-8000-000000000001"

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, importEntriesPath + "/config"},
		{http.MethodGet, importEntriesPath + "/template"},
		{http.MethodGet, importEntriesPath + "/status/" + id},
	} {
		wantError(t, e.do(route.method, route.path, "", nil), http.StatusUnauthorized, "")
		wantError(t, e.do(route.method, route.path, noKey, nil), http.StatusForbidden, "")
		wantError(t, e.do(route.method, route.path, readOnly, nil), http.StatusForbidden, "")
	}
	body := map[string]string{"import_id": id}
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", "", body), http.StatusUnauthorized, "")
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", noKey, body), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", readOnly, body), http.StatusForbidden, "")
	file := entriesCSV(okRow("2027-05-01"))
	wantError(t, e.previewEntries("", file, "Alasan"), http.StatusUnauthorized, "")
	wantError(t, e.previewEntries(noKey, file, "Alasan"), http.StatusForbidden, "")
	wantError(t, e.previewEntries(readOnly, file, "Alasan"), http.StatusForbidden, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0 after the refused calls", n)
	}
}

// C-AC77, C-AC83: the config has the Settings values at the call, the separator, and the columns in order.
func TestTheEntryConfigHasTheSettingsValuesAndTheColumns(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	setImportLimits(t, e.env, 300, 40, 128)

	cfg := data[contract.ResponseCalendarEntryImportConfig](t, e.do(http.MethodGet, importEntriesPath+"/config", e.hrToken(), nil), http.StatusOK)

	if cfg.TemplateVersion != 1 || cfg.MaxRows != 300 || cfg.MaxItems != 40 || cfg.MaxFileKib != 128 || cfg.ListSeparator != "|" {
		t.Fatalf("config = %+v, want version 1, 300, 40, 128, and |", cfg)
	}
	var names []string
	required := map[string]bool{}
	for _, c := range cfg.Columns {
		names = append(names, c.Name)
		required[c.Name] = c.Required
	}
	if strings.Join(names, ",") != importHeader {
		t.Fatalf("columns = %v, want the header of the template", names)
	}
	for _, name := range []string{"COMPANY_CODE", "DATE", "EFFECT", "DAY_TYPE_CODE", "NAME"} {
		if !required[name] {
			t.Fatalf("column %s is not required", name)
		}
	}
	if required["CALENDAR_NAME"] || required["LOCATION_CODE"] || required["EMPLOYEE_TYPE_CODES"] {
		t.Fatalf("an optional column is marked required: %v", required)
	}
}

// C-AC83: the template has the BOM, CRLF, the header of the config, the `#` rows, no activity line, and an unedited
// upload answers 400 IMPORT_FILE_INVALID.
func TestTheEntryTemplateHasTheBOMCRLFAndNoDataRow(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	linesBefore := e.activityLines()

	rec := e.do(http.MethodGet, importEntriesPath+"/template", e.hrToken(), nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "template-hari-kalender.csv") {
		t.Fatalf("content disposition = %q", cd)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\uFEFF"+importHeader+"\r\n") {
		t.Fatalf("body starts %q, want the BOM and the header with CRLF", body[:min(60, len(body))])
	}
	for _, l := range strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n")[1:] {
		if !strings.HasPrefix(l, "#") {
			t.Fatalf("note row %q does not start with #", l)
		}
	}
	if !strings.Contains(body, "#MDL,Kalender Kantor,,2027-05-14,OFF,HOLIDAY_COMPANY,Hari Ulang Tahun Perusahaan,,,TETAP|KONTRAK") {
		t.Fatalf("template has no example row: %q", body)
	}
	if n := e.activityLines(); n != linesBefore {
		t.Fatalf("activity lines = %d, want %d", n, linesBefore)
	}
	wantError(t, e.previewEntries(e.hrToken(), body, "Alasan"), http.StatusBadRequest, "IMPORT_FILE_INVALID")
}

// C-AC76, C-AC83: a valid file and a reason give 201 with the counts and the group. The run is stored for the actor.
func TestTheEntryPreviewAnswers201AndStoresTheRun(t *testing.T) {
	e := newImportHTTPEnv(t, nil)

	p := data[contract.EntryImportPreview](t, e.previewEntries(e.hrToken(), entriesCSV(okRow("2027-05-01"), okRow("2027-05-02")), "Libur 2027"), http.StatusCreated)

	if p.TotalRows != 2 || p.ValidRows != 2 || p.ErrorRows != 0 || len(p.Groups) != 1 || p.Groups[0].ItemCount != 2 {
		t.Fatalf("preview = %+v, want 2 valid rows in 1 group", p)
	}
	row := queryString(t, e.pool, `SELECT module || ':' || import_type || ':' || owner_account_id FROM import_runs WHERE id = $1`, p.ImportId)
	if row != "calendar:entries:"+acctID("hr") {
		t.Fatalf("run = %s, want the actor's calendar entries run", row)
	}
	if reason := queryString(t, e.pool, `SELECT payload->>'reason' FROM import_runs WHERE id = $1`, p.ImportId); reason != "Libur 2027" {
		t.Fatalf("stored reason = %q, want the reason of the form", reason)
	}
}

// C-AC83, C-AC77: the file errors are 400 and 413 before any row check, and a part that is not declared is 400.
func TestTheEntryPreviewRefusesABadFileTheCapsAndAWrongBody(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	hr := e.hrToken()

	wantError(t, e.previewEntries(hr, "COMPANY_CODE,DATE\r\nCALA,2027-05-01\r\n", "Alasan"), http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	wantError(t, e.previewEntries(hr, importHeader+"\r\nCALA,,\r\n", "Alasan"), http.StatusBadRequest, "IMPORT_FILE_INVALID")

	setImportLimits(t, e.env, 2, 100, 256)
	wantError(t, e.previewEntries(hr, entriesCSV(okRow("2027-05-01"), okRow("2027-05-02"), okRow("2027-05-03")), "Alasan"), http.StatusRequestEntityTooLarge, "IMPORT_ROW_LIMIT")
	setImportLimits(t, e.env, 500, 100, 16)
	big := entriesCSV(strings.Repeat(csvRow("CALA", "", "", "2027-05-01", "OFF", "CAL_TEST_DT", strings.Repeat("n", 90))+"\r\n", 220))
	wantError(t, e.previewEntries(hr, big, "Alasan"), http.StatusRequestEntityTooLarge, "IMPORT_FILE_TOO_LARGE")

	wantError(t, e.doRaw(http.MethodPost, importEntriesPath+"/preview", hr, "text/csv", []byte(entriesCSV(okRow("2027-05-01")))), http.StatusUnsupportedMediaType, "")
	wantError(t, e.doRaw(http.MethodPost, importEntriesPath+"/preview", hr, "application/json", []byte(`{}`)), http.StatusUnsupportedMediaType, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0", n)
	}
}

// The request validator refuses a part that the spec does not declare and a reason of 0 or more than 500 characters with
// 422 before the handler runs. The spec declares that answer, and nothing is stored.
func TestTheEntryPreviewAnswers422ForAnUndeclaredPartAndAWrongReason(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	hr := e.hrToken()
	file := entriesCSV(okRow("2027-05-01"))

	wantError(t, e.uploadFields(importEntriesPath+"/preview", hr, file, map[string]string{"reason": "Alasan", "extra": "x"}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.previewEntries(hr, file, ""), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.uploadFields(importEntriesPath+"/preview", hr, file, map[string]string{"reason": strings.Repeat("a", 501)}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.uploadFields(importSourcePath+"/preview", hr, sourceCSV("2027-03-11,NATIONAL_HOLIDAY,A"), map[string]string{"extra": "x"}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0", n)
	}
}

// C-AC80, C-AC81, C-AC85: the execute answers 202 and queues the job and one activity line. A second execute is 409.
// The run of another account, an unknown id, and a run of another type are 404 on the execute and the status.
func TestTheEntryExecuteAndStatusKeepTheRunPrivate(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	hr := e.hrToken()
	p := data[contract.EntryImportPreview](t, e.previewEntries(hr, entriesCSV(okRow("2027-05-01")), "Alasan"), http.StatusCreated)
	body := map[string]string{"import_id": p.ImportId}
	other := e.scopedToken()

	// A previewed run has no status yet.
	wantError(t, e.do(http.MethodGet, importEntriesPath+"/status/"+p.ImportId, hr, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", other, body), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", hr, map[string]string{"import_id": "00000000-0000-4000-8000-000000000009"}), http.StatusNotFound, "")

	linesBefore := e.activityLines()
	enq := data[contract.ImportEnqueued](t, e.do(http.MethodPost, importEntriesPath+"/execute", hr, body), http.StatusAccepted)
	if enq.ImportId != p.ImportId || enq.State != "queued" {
		t.Fatalf("enqueued = %+v", enq)
	}
	if n := e.activityLines(); n != linesBefore+1 {
		t.Fatalf("activity lines = %d, want %d", n, linesBefore+1)
	}
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", hr, body), http.StatusConflict, "")

	status := data[contract.ImportRunStatus](t, e.do(http.MethodGet, importEntriesPath+"/status/"+p.ImportId, hr, nil), http.StatusOK)
	if status.State != "queued" || status.TotalRows != 1 || status.Result != nil {
		t.Fatalf("status = %+v, want queued with 1 row and no result", status)
	}
	wantError(t, e.do(http.MethodGet, importEntriesPath+"/status/"+p.ImportId, other, nil), http.StatusNotFound, "")
	mustExec(t, e.pool, `UPDATE import_runs SET import_type = 'source' WHERE id = $1`, p.ImportId)
	wantError(t, e.do(http.MethodGet, importEntriesPath+"/status/"+p.ImportId, hr, nil), http.StatusNotFound, "")
	mustExec(t, e.pool, `UPDATE import_runs SET import_type = 'entries', module = 'schedule' WHERE id = $1`, p.ImportId)
	wantError(t, e.do(http.MethodGet, importEntriesPath+"/status/"+p.ImportId, hr, nil), http.StatusNotFound, "")
}

// C-AC76, C-AC80: 0 valid rows is 400 IMPORT_NO_VALID_ROWS and an old preview is 400 IMPORT_PREVIEW_EXPIRED.
func TestTheEntryExecuteRefusesAnEmptyAndAnExpiredRun(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	hr := e.hrToken()
	empty := data[contract.EntryImportPreview](t, e.previewEntries(hr, entriesCSV(csvRow("CALA", "", "", "2027-05-01", "OFF", "NOPE", "x")), "Alasan"), http.StatusCreated)
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", hr, map[string]string{"import_id": empty.ImportId}), http.StatusBadRequest, "IMPORT_NO_VALID_ROWS")

	old := data[contract.EntryImportPreview](t, e.previewEntries(hr, entriesCSV(okRow("2027-05-01")), "Alasan"), http.StatusCreated)
	mustExec(t, e.pool, `UPDATE import_runs SET expires_at = now() - interval '1 minute' WHERE id = $1`, old.ImportId)
	wantError(t, e.do(http.MethodPost, importEntriesPath+"/execute", hr, map[string]string{"import_id": old.ImportId}), http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'calendar_entry_import'`); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}

// BR49: the status of a finished run has the counts and the requests, and the issues of the skipped rows.
func TestTheEntryStatusOfACompletedRunHasTheRequests(t *testing.T) {
	e := newImportHTTPEnv(t, nil)
	hr := e.hrToken()
	p := data[contract.EntryImportPreview](t, e.previewEntries(hr, entriesCSV(okRow("2027-05-01")), "Alasan"), http.StatusCreated)
	data[contract.ImportEnqueued](t, e.do(http.MethodPost, importEntriesPath+"/execute", hr, map[string]string{"import_id": p.ImportId}), http.StatusAccepted)
	mustExec(t, e.pool, `UPDATE import_runs SET state = 'completed', progress = 100, chunks_done = chunk_total, payload = NULL,
		result = '{"created":1,"updated":0,"skipped":1,"failed":0,"issues":[{"row_number":3,"column":"DATE","code":"DATE_BEGUN","severity":"ERROR"}],"issues_total":1,"requests":[{"change_id":"00000000-0000-4000-8000-0000000000aa","calendar":{"id":"00000000-0000-4000-8000-0000000000bb","name":"Kalender Kantor"},"item_count":1}]}'::jsonb
		WHERE id = $1`, p.ImportId)

	rec := e.do(http.MethodGet, importEntriesPath+"/status/"+p.ImportId, hr, nil)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"requests":[{`) || !strings.Contains(rec.Body.String(), `"DATE_BEGUN"`) {
		t.Fatalf("status %d body %s, want the requests and the issue in the result", rec.Code, rec.Body.String())
	}
}

// S15: the preview and the execute are rate limited per account.
func TestTheEntryPreviewAndExecuteAreRateLimited(t *testing.T) {
	e := newImportHTTPEnv(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	hr := e.hrToken()
	file := entriesCSV(okRow("2027-05-01"))

	limited := false
	for i := 0; i < 30 && !limited; i++ {
		limited = e.previewEntries(hr, file, "Alasan").Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("no 429 on the preview after 30 calls")
	}
	limited = false
	body := map[string]string{"import_id": "00000000-0000-4000-8000-000000000001"}
	for i := 0; i < 30 && !limited; i++ {
		limited = e.do(http.MethodPost, importEntriesPath+"/execute", hr, body).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("no 429 on the execute after 30 calls")
	}
}
