package settings_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const importBase = base + "/master-data/import"

var allImportLists = []string{
	"companies", "locations", "location-types", "employee-types", "work-arrangements", "assignment-types", "status-change-reasons",
}

// upload sends a multipart file through the whole chain (route, validator, handler).
func (f importFixture) upload(list, token, csv string) *httptest.ResponseRecorder {
	f.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "import.csv")
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := part.Write([]byte(csv)); err != nil {
		f.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		f.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, importBase+"/"+list+"/preview", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f importFixture) previewID(list, token, csv string) string {
	f.t.Helper()
	rec := f.upload(list, token, csv)
	wantStatus(f.t, rec, http.StatusCreated)
	return data(f.t, rec)["import_id"].(string)
}

func (f importFixture) execute(list, token, importID string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.do("POST", importBase+"/"+list+"/execute", token, map[string]any{"import_id": importID, "mode": "skip"})
}

func (f importFixture) jobCount() int {
	f.t.Helper()
	return queryInt(f.t, f.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'settings_master_data_import'`)
}

const oneCompany = "code,legal_name\r\nT01,Test Co\r\n"

// AC77, AC88 (BR53): every route of every list answers 401 without a session and 403 without the key; the four routes
// of the companies list also answer 403 for a holder of `master-data:manage` alone.
func TestImportRoutesAnswer401And403(t *testing.T) { // AC77, AC88
	f := newImportFixture(t)
	reader := f.staff(rbac.SettingsRead)
	manager := f.staff(rbac.MasterDataManage)

	calls := func(list string) []struct {
		method, path string
		body         any
	} {
		return []struct {
			method, path string
			body         any
		}{
			{"GET", importBase + "/" + list + "/template", nil},
			{"POST", importBase + "/" + list + "/execute", map[string]any{"import_id": missingID}},
			{"GET", importBase + "/" + list + "/status/" + missingID, nil},
		}
	}
	for _, list := range allImportLists {
		for _, c := range calls(list) {
			wantError(t, f.do(c.method, c.path, "", c.body), http.StatusUnauthorized, "")
			wantError(t, f.do(c.method, c.path, reader.Token, c.body), http.StatusForbidden, "")
		}
		// Review finding s16-F2: the preview upload answers 401 with no session, not 403.
		wantError(t, f.upload(list, "", oneCompany), http.StatusUnauthorized, "")
		wantError(t, f.upload(list, reader.Token, oneCompany), http.StatusForbidden, "")
	}
	for _, c := range calls("companies") {
		wantError(t, f.do(c.method, c.path, manager.Token, c.body), http.StatusForbidden, "")
	}
	wantError(t, f.upload("companies", manager.Token, oneCompany), http.StatusForbidden, "")
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0 after the refused calls", n)
	}
	// The manager of a non-company list passes the guard: the template answers 200.
	if rec := f.do("GET", importBase+"/locations/template", manager.Token, nil); rec.Code != http.StatusOK {
		t.Fatalf("locations template with the manage key = %d: %s", rec.Code, rec.Body.String())
	}
}

// An unknown {list} never reaches a handler through the router: the request validator checks the `list` enum of the
// contract first and answers 422. The 404 that the plan names is the service answer, for a caller that skips the
// validator (the spec declares no 422 on the template and status routes: a finding for the contract owner).
func TestImportServiceAnswers404ForAnUnknownList(t *testing.T) {
	f := newImportFixture(t)

	_, _, err := f.svc.ImportUploadRules(f.ctx, "divisions")
	_ = appErr(t, err, http.StatusNotFound, "")
	_, err = f.svc.ImportStatus(f.ctx, "divisions", missingID)
	_ = appErr(t, err, http.StatusNotFound, "")
	_, err = f.svc.ExecuteImport(f.ctx, "divisions", missingID, "skip")
	_ = appErr(t, err, http.StatusNotFound, "")
}

// AC63 over the wire: the template has the BOM, CRLF, and no activity line.
func TestImportTemplateRouteSendsTheCSV(t *testing.T) { // AC63
	f := newImportFixture(t)

	rec := f.do("GET", importBase+"/locations/template", f.actor.Token, nil)

	wantStatus(t, rec, http.StatusOK)
	if !strings.HasPrefix(rec.Body.String(), "\uFEFFcompany_code,code,name,location_type_code,time_zone\r\n#CONTOH") {
		t.Fatalf("template = %q", rec.Body.String())
	}
	if len(f.activityLog()) != 0 {
		t.Fatalf("activity lines = %v, want none", f.activityLog())
	}
}

// AC64, AC76 over the wire: 413 over the row cap and 400 for a bad header, each with no run.
func TestImportPreviewRouteMapsFileErrors(t *testing.T) { // AC64, AC76
	f := newImportFixture(t)
	f.setMaxRows(1)

	wantError(t, f.upload("companies", f.actor.Token, "code,legal_name\r\nT01,A\r\nT02,B\r\n"), http.StatusRequestEntityTooLarge, "IMPORT_ROW_LIMIT")
	wantError(t, f.upload("companies", f.actor.Token, "code,legal_name,active\r\nT01,A,true\r\n"), http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0", n)
	}
	wantStatus(t, f.upload("companies", f.actor.Token, oneCompany), http.StatusCreated)
}

// AC74 (BR52): a second execute of one import id is 409 and one job exists; two runs of one list are both accepted.
func TestImportSecondExecuteAnswers409AndTwoRunsOfOneListAreAccepted(t *testing.T) { // AC74
	f := newImportFixture(t)
	first := f.previewID("companies", f.actor.Token, oneCompany)
	second := f.previewID("companies", f.actor.Token, "code,legal_name\r\nT02,Second Co\r\n")

	rec := f.execute("companies", f.actor.Token, first)
	wantStatus(t, rec, http.StatusAccepted)
	if d := data(t, rec); d["state"] != "queued" || d["import_id"] != first {
		t.Fatalf("execute body = %v", d)
	}
	wantError(t, f.execute("companies", f.actor.Token, first), http.StatusConflict, "")
	wantStatus(t, f.execute("companies", f.actor.Token, second), http.StatusAccepted)

	if n := f.jobCount(); n != 2 {
		t.Fatalf("jobs = %d, want 2 (one for each run)", n)
	}
}

// AC84 (BR59): the one mapping of the execute reply, in check order.
func TestImportExecuteReplyMappingInCheckOrder(t *testing.T) { // AC84
	f := newImportFixture(t)
	other := f.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	own := f.previewID("companies", f.actor.Token, oneCompany)

	// 404: unknown id, an id of another account, an id of another list.
	wantError(t, f.execute("companies", f.actor.Token, missingID), http.StatusNotFound, "")
	wantError(t, f.execute("companies", other.Token, own), http.StatusNotFound, "")
	wantError(t, f.execute("employee-types", f.actor.Token, own), http.StatusNotFound, "")

	// 400: expired preview, also when it has no valid row (the expiry check comes first); no valid row.
	expired := f.previewID("companies", f.actor.Token, "code,legal_name\r\nT05,Five Co\r\n")
	mustExec(t, f.pool, `UPDATE import_runs SET expires_at = $2 WHERE id = $1::uuid`, expired, time.Now().Add(-time.Minute))
	wantError(t, f.execute("companies", f.actor.Token, expired), http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")
	noValid := f.previewID("companies", f.actor.Token, "code,legal_name\r\nbad code,Bad\r\n")
	wantError(t, f.execute("companies", f.actor.Token, noValid), http.StatusBadRequest, "IMPORT_NO_VALID_ROWS")
	noValidExpired := f.previewID("companies", f.actor.Token, "code,legal_name\r\nbad code,Bad\r\n")
	mustExec(t, f.pool, `UPDATE import_runs SET expires_at = $2 WHERE id = $1::uuid`, noValidExpired, time.Now().Add(-time.Minute))
	wantError(t, f.execute("companies", f.actor.Token, noValidExpired), http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")

	// The status of a previewed run is 404; a valid previewed run answers 202; then 409 in every later state.
	wantError(t, f.do("GET", importBase+"/companies/status/"+own, f.actor.Token, nil), http.StatusNotFound, "")
	wantStatus(t, f.execute("companies", f.actor.Token, own), http.StatusAccepted)
	for _, state := range []string{"queued", "active", "completed", "failed"} {
		// The table checks: a finished run has no payload (BR15), and a failed run has a fixed code.
		mustExec(t, f.pool, `UPDATE import_runs SET state = $2, payload = CASE WHEN $2 IN ('completed', 'failed') THEN NULL ELSE payload END,
			failed_code = CASE WHEN $2 = 'failed' THEN 'INTERNAL' ELSE NULL END WHERE id = $1::uuid`, own, state)
		wantError(t, f.execute("companies", f.actor.Token, own), http.StatusConflict, "")
	}
}

// AC75 (BR54): another account with the same key reads no status of a run it did not upload.
func TestImportStatusIsVisibleOnlyToTheUploader(t *testing.T) { // AC75
	f := newImportFixture(t)
	other := f.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	id := f.previewID("companies", f.actor.Token, oneCompany)
	wantStatus(t, f.execute("companies", f.actor.Token, id), http.StatusAccepted)

	wantError(t, f.do("GET", importBase+"/companies/status/"+id, other.Token, nil), http.StatusNotFound, "")
	rec := f.do("GET", importBase+"/companies/status/"+id, f.actor.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	if d := data(t, rec); d["state"] != "queued" || d["result"] != nil {
		t.Fatalf("status = %v, want queued with no result", d)
	}
}

// AC86 (BR52): a forced error in the job insert gives 500, leaves the run `previewed`, makes no job and no activity
// line, and the same import id then executes with 202.
func TestImportExecuteRollsBackWhenTheJobInsertFails(t *testing.T) { // AC86
	f := newImportFixture(t)
	id := f.previewID("companies", f.actor.Token, oneCompany)
	mustExec(t, f.pool, `CREATE OR REPLACE FUNCTION import_test_no_job() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN IF NEW.kind = 'settings_master_data_import' THEN RAISE EXCEPTION 'forced failure'; END IF; RETURN NEW; END $$`)
	mustExec(t, f.pool, `CREATE TRIGGER import_test_no_job BEFORE INSERT ON river_job FOR EACH ROW EXECUTE FUNCTION import_test_no_job()`)
	drop := func() {
		mustExec(t, f.pool, `DROP TRIGGER IF EXISTS import_test_no_job ON river_job`)
		mustExec(t, f.pool, `DROP FUNCTION IF EXISTS import_test_no_job()`)
	}
	t.Cleanup(drop)

	wantError(t, f.execute("companies", f.actor.Token, id), http.StatusInternalServerError, "")

	if state := queryString(t, f.pool, `SELECT state FROM import_runs WHERE id = $1::uuid`, id); state != "previewed" {
		t.Fatalf("state = %q, want previewed", state)
	}
	if n := f.jobCount(); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
	for _, l := range f.activityLog() {
		if strings.Contains(l, "Impor") {
			t.Fatalf("activity line after the rollback: %q", l)
		}
	}
	drop()
	wantStatus(t, f.execute("companies", f.actor.Token, id), http.StatusAccepted)
}

// AC84, AC87: a finished run stays readable by status and answers 409 on execute; the status of a completed run
// carries the result with `rejected`.
func TestImportStatusOfACompletedRunCarriesTheResult(t *testing.T) {
	f := newImportFixture(t)
	id := f.previewID("companies", f.actor.Token, "code,legal_name\r\nT01,First Co\r\nbad code,Bad\r\n")
	wantStatus(t, f.execute("companies", f.actor.Token, id), http.StatusAccepted)
	if err := f.runJob(id, "companies", 1, 3); err != nil {
		t.Fatal(err)
	}

	rec := f.do("GET", importBase+"/companies/status/"+id, f.actor.Token, nil)

	wantStatus(t, rec, http.StatusOK)
	d := data(t, rec)
	result, _ := d["result"].(map[string]any)
	if d["state"] != "completed" || d["progress"] != float64(100) || result == nil || result["created"] != float64(1) || result["rejected"] != float64(1) {
		t.Fatalf("status = %v", d)
	}
	wantError(t, f.execute("companies", f.actor.Token, id), http.StatusConflict, "")
}
