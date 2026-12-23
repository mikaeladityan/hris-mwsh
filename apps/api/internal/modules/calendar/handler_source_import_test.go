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

// S01, T02: the three routes answer 401 with no token and 403 without `calendar:manage`. `calendar:read` alone is
// not enough: an import is a write path.
func TestTheSourceImportRoutesAnswer401And403(t *testing.T) {
	e := newHTTPEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	noKey := e.token("hr", "company:access:all")
	readOnly := e.readOnlyToken()

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, importSourcePath + "/template"},
		{http.MethodGet, importSourcePath + "/config"},
	} {
		wantError(t, e.do(route.method, route.path, "", nil), http.StatusUnauthorized, "")
		wantError(t, e.do(route.method, route.path, noKey, nil), http.StatusForbidden, "")
		wantError(t, e.do(route.method, route.path, readOnly, nil), http.StatusForbidden, "")
	}
	wantError(t, e.upload(importSourcePath+"/preview", "", sourceCSV("2027-03-11,NATIONAL_HOLIDAY,A")), http.StatusUnauthorized, "")
	wantError(t, e.upload(importSourcePath+"/preview", noKey, sourceCSV("2027-03-11,NATIONAL_HOLIDAY,A")), http.StatusForbidden, "")
	wantError(t, e.upload(importSourcePath+"/preview", readOnly, sourceCSV("2027-03-11,NATIONAL_HOLIDAY,A")), http.StatusForbidden, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0 after the refused calls", n)
	}
}

// C-AC84, BR50: the template has the BOM, CRLF, the header, and the `#` rows. No activity line is written.
func TestTheSourceTemplateHasTheBOMCRLFAndTheNoteRows(t *testing.T) {
	e := newHTTPEnv(t)
	linesBefore := e.activityLines()

	rec := e.do(http.MethodGet, importSourcePath+"/template", e.hrToken(), nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content type = %q, want text/csv", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "template-sumber-hari-libur.csv") {
		t.Fatalf("content disposition = %q, want the file name template-sumber-hari-libur.csv", cd)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\uFEFFDATE,KIND,NAME\r\n") {
		t.Fatalf("body starts %q, want the BOM and the header with CRLF", body[:min(40, len(body))])
	}
	lines := strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n")
	if len(lines) < 3 {
		t.Fatalf("template lines = %d, want the header and two note rows", len(lines))
	}
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "#") {
			t.Fatalf("note row %q does not start with #", l)
		}
	}
	if !strings.Contains(body, "#2027-03-11,NATIONAL_HOLIDAY,Contoh Libur Nasional") {
		t.Fatalf("template has no example row: %q", body)
	}
	if n := e.activityLines(); n != linesBefore {
		t.Fatalf("activity lines = %d, want %d: a template download writes none", n, linesBefore)
	}
}

// BR50, C-AC83: the template uploaded as it is has no data row and answers 400 IMPORT_FILE_INVALID.
func TestTheSourceTemplateUploadedUnchangedIsRefused(t *testing.T) {
	e := newHTTPEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	template := e.do(http.MethodGet, importSourcePath+"/template", e.hrToken(), nil).Body.String()

	wantError(t, e.upload(importSourcePath+"/preview", e.hrToken(), template), http.StatusBadRequest, "IMPORT_FILE_INVALID")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0", n)
	}
}

// BR30, BR51: the config has the three columns, the fixed 64 KiB cap, the 100 days a year, and a row cap that fits the
// byte cap.
func TestTheSourceConfigHasTheColumnsAndTheFixedLimits(t *testing.T) {
	e := newHTTPEnv(t)

	cfg := data[contract.ResponseCalendarSourceImportConfig](t, e.do(http.MethodGet, importSourcePath+"/config", e.hrToken(), nil), http.StatusOK)

	if cfg.TemplateVersion != 1 || cfg.MaxFileKib != 64 || cfg.MaxDaysPerYear != 100 || cfg.MaxRows < 1000 {
		t.Fatalf("config = %+v, want version 1, 64 KiB, 100 days a year, and a row cap that fits the bytes", cfg)
	}
	var names []string
	for _, c := range cfg.Columns {
		if !c.Required {
			t.Fatalf("column %s is optional, want all required", c.Name)
		}
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "DATE,KIND,NAME" {
		t.Fatalf("columns = %v, want DATE, KIND, NAME", names)
	}
}

// C-AC84: a header that is missing or unknown is 400 IMPORT_HEADER_INVALID.
func TestTheSourcePreviewRefusesABadHeader(t *testing.T) {
	e := newHTTPEnv(t)

	wantError(t, e.upload(importSourcePath+"/preview", e.hrToken(), "DATE,KIND\r\n2027-03-11,NATIONAL_HOLIDAY\r\n"), http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	wantError(t, e.upload(importSourcePath+"/preview", e.hrToken(), "DATE,KIND,NAME,EXTRA\r\n2027-03-11,NATIONAL_HOLIDAY,A,B\r\n"), http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	wantError(t, e.upload(importSourcePath+"/preview", e.hrToken(), "DATE,KIND,NAME\r\n2027-03-11,NATIONAL_HOLIDAY\r\n"), http.StatusBadRequest, "IMPORT_FILE_INVALID")
}

// S06, S19: a file over 64 KiB answers 413, and a body that is not multipart answers 415. Nothing is stored.
func TestTheSourcePreviewRefusesALargeFileAndAWrongContentType(t *testing.T) {
	e := newHTTPEnv(t)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	big := sourceCSV(strings.Repeat("2027-03-11,NATIONAL_HOLIDAY,"+strings.Repeat("n", 100)+"\r\n", 800))

	wantError(t, e.upload(importSourcePath+"/preview", e.hrToken(), big), http.StatusRequestEntityTooLarge, "")
	wantError(t, e.doRaw(http.MethodPost, importSourcePath+"/preview", e.hrToken(), "text/csv", []byte(sourceCSV("2027-03-11,NATIONAL_HOLIDAY,A"))), http.StatusUnsupportedMediaType, "")
	wantError(t, e.doRaw(http.MethodPost, importSourcePath+"/preview", e.hrToken(), "application/json", []byte(`{}`)), http.StatusUnsupportedMediaType, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("import runs = %d, want 0", n)
	}
}

// S01, T02: the execute and the status of the source import answer 401 and 403 like the other routes.
func TestTheSourceExecuteAndStatusAnswer401And403(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	noKey := e.token("hr", "company:access:all")
	id := "00000000-0000-4000-8000-000000000001"
	body := map[string]string{"import_id": id}

	for _, token := range []string{"", noKey, e.readOnlyToken()} {
		want := http.StatusForbidden
		if token == "" {
			want = http.StatusUnauthorized
		}
		wantError(t, e.do(http.MethodPost, importSourcePath+"/execute", token, body), want, "")
		wantError(t, e.do(http.MethodGet, importSourcePath+"/status/"+id, token, nil), want, "")
	}
}

// C-AC87, C-AC88, BR54: the execute answers 202 for a clean preview, 422 IMPORT_HAS_ERRORS for an error row, 409
// SYNC_RUNNING while a worker run is active, 409 for a second execute, and 404 for another account. The status of a
// previewed run is 404, and the status of a queued run has no result.
func TestTheSourceExecuteAndStatusRoutes(t *testing.T) {
	e := newSourceHTTPEnv(t, nil)
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	hr := e.hrToken()
	preview := func(rows ...string) contract.SourceImportPreview {
		return data[contract.SourceImportPreview](t, e.upload(importSourcePath+"/preview", hr, sourceCSV(rows...)), http.StatusCreated)
	}
	execute := func(token, id string) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, importSourcePath+"/execute", token, map[string]string{"import_id": id})
	}

	bad := preview("2027-03-11,NATIONAL_HOLIDAY,A", "2027-13-01,NATIONAL_HOLIDAY,B")
	wantError(t, execute(hr, bad.ImportId), http.StatusUnprocessableEntity, "IMPORT_HAS_ERRORS")

	good := preview("2027-03-11,NATIONAL_HOLIDAY,A")
	wantError(t, e.do(http.MethodGet, importSourcePath+"/status/"+good.ImportId, hr, nil), http.StatusNotFound, "")
	wantError(t, execute(e.scopedToken(), good.ImportId), http.StatusNotFound, "")
	mustExec(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, started_at, updated_at) VALUES ('SCHEDULE', 'API', 'QUEUED', now(), now())`)
	wantError(t, execute(hr, good.ImportId), http.StatusConflict, "SYNC_RUNNING")
	mustExec(t, e.pool, `DELETE FROM calendar_source_runs`)

	enq := data[contract.ImportEnqueued](t, execute(hr, good.ImportId), http.StatusAccepted)
	if enq.ImportId != good.ImportId || enq.State != "queued" {
		t.Fatalf("enqueued = %+v", enq)
	}
	wantError(t, execute(hr, good.ImportId), http.StatusConflict, "")
	status := data[contract.ImportRunStatus](t, e.do(http.MethodGet, importSourcePath+"/status/"+good.ImportId, hr, nil), http.StatusOK)
	if status.State != "queued" || status.TotalRows != 1 || status.Result != nil {
		t.Fatalf("status = %+v, want queued with 1 row and no result", status)
	}
	wantError(t, e.do(http.MethodGet, importSourcePath+"/status/"+good.ImportId, e.scopedToken(), nil), http.StatusNotFound, "")

	mustExec(t, e.pool, `UPDATE import_runs SET state = 'completed', progress = 100, chunks_done = chunk_total, payload = NULL,
		result = '{"created":1,"updated":0,"skipped":0,"failed":0,"issues":[],"issues_total":0,"run_id":"00000000-0000-4000-8000-0000000000aa","requests_created":1,"skipped_overrides":0,"skipped_past":0}'::jsonb
		WHERE id = $1`, good.ImportId)
	rec := e.do(http.MethodGet, importSourcePath+"/status/"+good.ImportId, hr, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"requests_created":1`) {
		t.Fatalf("status %d body %s, want the source result", rec.Code, rec.Body.String())
	}
}

// S15, API4: the preview takes a limited number of calls per account in the window. A later call answers 429.
func TestTheSourcePreviewIsRateLimitedPerAccount(t *testing.T) {
	e := newHTTPEnvWith(t, func(d *deps.Deps) {
		d.Redis = dbtest.Redis(t, redisSlot)
		d.Config.Env = "development"
	})
	hr := e.hrToken()
	file := sourceCSV("2027-03-11,NATIONAL_HOLIDAY,A")

	var last int
	for i := 0; i < 30; i++ {
		last = e.upload(importSourcePath+"/preview", hr, file).Code
		if last == http.StatusTooManyRequests {
			return
		}
		if last != http.StatusCreated {
			t.Fatalf("call %d: status = %d, want 201 or 429", i+1, last)
		}
	}
	t.Fatalf("no 429 after 30 calls; last status %d", last)
}
