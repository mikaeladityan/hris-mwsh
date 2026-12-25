package organization_test

import (
	"bytes"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

const importPath = contractTypesPath + "/import"

// newImportHTTPEnv mounts the module as cmd/api does, with the insert-only job client that execute needs, and seeds the
// row cap.
func newImportHTTPEnv(t *testing.T) *httpEnv {
	t.Helper()
	e := newEnvAt(t, "2026-12-22", defaultPolicy())
	mustExec(t, e.pool, `DELETE FROM import_runs`)
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = 'organization_contract_type_import'`)
	mustExec(t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('master_data.import.max_rows', 'settings', 'Row cap', 'integer', '{"type":"integer","minimum":1,"maximum":5000}'::jsonb,
		        ARRAY['global']::settings_scope_level[], now()) ON CONFLICT (key) DO NOTHING`)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'master_data.import.max_rows'`)
	mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('master_data.import.max_rows', 'global', '1000'::jsonb, '2026-01-01', now())`)
	tk, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	mux := httpx.NewRouter()
	d := deps.Deps{
		Pool: e.pool, Tokens: tk, Guard: middleware.NewGuard(middleware.GuardOptions{DB: e.pool, Tokens: tk}), Validate: validate,
		Jobs: client, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time { return date("2026-12-22").Add(12 * time.Hour) },
	}
	organization.Register(mux, d, defaultPolicy())
	return &httpEnv{env: e, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk}
}

func (e *httpEnv) upload(token, csv string) *httptest.ResponseRecorder {
	e.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "import.csv")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := part.Write([]byte(csv)); err != nil {
		e.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, importPath+"/preview", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

const importFile = "name,category,default_months\r\nMagang,Lainnya,6\r\n"

// AC48 (BR30): each of the four routes answers 401 without a session and 403 without `master-data:manage`, and an
// import changes no contract.
func TestContractTypeImportRoutesAnswer401And403(t *testing.T) { // AC48
	e := newImportHTTPEnv(t)
	noKey := e.token("hr2", "employee:read", "employee:manage")
	calls := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, importPath + "/template", nil},
		{http.MethodPost, importPath + "/execute", map[string]any{"import_id": missingRunID}},
		{http.MethodGet, importPath + "/status/" + missingRunID, nil},
	}

	for _, c := range calls {
		wantError(t, e.do(c.method, c.path, "", c.body), http.StatusUnauthorized, "")
		wantError(t, e.do(c.method, c.path, noKey, c.body), http.StatusForbidden, "")
	}
	// Review finding s4-F1: the preview upload answers 401 with no session, not 403.
	wantError(t, e.upload("", importFile), http.StatusUnauthorized, "")
	wantError(t, e.upload(noKey, importFile), http.StatusForbidden, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0 after the refused calls", n)
	}
	rec := e.do(http.MethodGet, importPath+"/template", e.manageToken(), nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "\uFEFFname,category,default_months\r\n#CONTOH") {
		t.Fatalf("template = %d %q", rec.Code, rec.Body.String())
	}
}

// The whole path over the wire: preview 201, execute 202, a second execute 409 with one job, the status of the
// uploader 200 and of another account 404, and the file errors 400 and 413.
func TestContractTypeImportRoutesRunTheFlow(t *testing.T) {
	e := newImportHTTPEnv(t)
	manage := e.manageToken()
	other := e.token("hr2", "master-data:manage")

	rec := e.upload(manage, importFile)
	pv := data[contract.ResponseOrganizationImportPreview](t, rec, http.StatusCreated)
	if pv.ValidRows != 1 || pv.TotalRows != 1 {
		t.Fatalf("preview = %+v", pv)
	}
	body := map[string]any{"import_id": pv.ImportId, "mode": "skip"}

	// Review finding s4-F2 (BR59, AC84): another account with the same key cannot execute the run, and no job starts.
	wantError(t, e.do(http.MethodPost, importPath+"/execute", other, body), http.StatusNotFound, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'organization_contract_type_import'`); n != 0 {
		t.Fatalf("jobs after the refused execute = %d, want 0", n)
	}

	got := data[contract.ImportEnqueued](t, e.do(http.MethodPost, importPath+"/execute", manage, body), http.StatusAccepted)
	if got.State != "queued" {
		t.Fatalf("execute = %+v", got)
	}
	wantError(t, e.do(http.MethodPost, importPath+"/execute", manage, body), http.StatusConflict, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'organization_contract_type_import'`); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
	st := data[contract.ResponseOrganizationImportStatus](t, e.do(http.MethodGet, importPath+"/status/"+pv.ImportId, manage, nil), http.StatusOK)
	if st.State != "queued" || st.Result != nil {
		t.Fatalf("status = %+v", st)
	}
	wantError(t, e.do(http.MethodGet, importPath+"/status/"+pv.ImportId, other, nil), http.StatusNotFound, "")

	wantError(t, e.upload(manage, "name,category,active\r\nA,Tetap,true\r\n"), http.StatusBadRequest, "IMPORT_HEADER_INVALID")
	mustExec(t, e.pool, `UPDATE settings_parameter_versions SET value = '1'::jsonb WHERE parameter_key = 'master_data.import.max_rows'`)
	wantError(t, e.upload(manage, "name,category\r\nA,Tetap\r\nB,Tetap\r\n"), http.StatusRequestEntityTooLarge, "IMPORT_ROW_LIMIT")
}

// Settings BR59: an expired preview answers 400 IMPORT_PREVIEW_EXPIRED, and a run with no valid row 400
// IMPORT_NO_VALID_ROWS; the expiry check comes first.
func TestContractTypeImportExecuteMapsExpiryAndNoValidRows(t *testing.T) {
	e := newImportHTTPEnv(t)
	manage := e.manageToken()
	exec := func(id string) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, importPath+"/execute", manage, map[string]any{"import_id": id})
	}
	expired := data[contract.ResponseOrganizationImportPreview](t, e.upload(manage, importFile), http.StatusCreated).ImportId
	mustExec(t, e.pool, `UPDATE import_runs SET expires_at = $2 WHERE id = $1::uuid`, expired, date("2026-12-22")) // the service clock is fixed at noon of this day
	noValid := data[contract.ResponseOrganizationImportPreview](t, e.upload(manage, "name,category\r\nA,Honorer\r\n"), http.StatusCreated).ImportId

	noValidExpired := data[contract.ResponseOrganizationImportPreview](t, e.upload(manage, "name,category\r\nA,Honorer\r\n"), http.StatusCreated).ImportId
	mustExec(t, e.pool, `UPDATE import_runs SET expires_at = $2 WHERE id = $1::uuid`, noValidExpired, date("2026-12-22"))

	wantError(t, exec(expired), http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")
	wantError(t, exec(noValid), http.StatusBadRequest, "IMPORT_NO_VALID_ROWS")
	// Review finding s4-F4 (AC84): a run with no valid row that is also expired answers with the expiry code first.
	wantError(t, exec(noValidExpired), http.StatusBadRequest, "IMPORT_PREVIEW_EXPIRED")
	wantError(t, exec(missingRunID), http.StatusNotFound, "")
}
