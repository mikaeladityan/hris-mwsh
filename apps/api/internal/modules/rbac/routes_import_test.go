package rbac_test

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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	importDivBase = "/api/app/rbac/divisions/import"
	importPosBase = "/api/app/rbac/positions/import"
)

// withJobs mounts the module again with the insert-only job client that execute needs. The shared env mounts it with
// no client, as the other tests of the package never execute an import.
func withJobs(t *testing.T, f importFixture) {
	t.Helper()
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewInsertOnlyClient(f.pool)
	if err != nil {
		t.Fatal(err)
	}
	guard := middleware.NewGuard(middleware.GuardOptions{
		DB: f.pool, Tokens: f.tokens, ActAs: platformrbac.NewActAsStore(dbtest.Redis(t, redisSlot)),
	})
	mux := httpx.NewRouter()
	rbac.Register(mux, deps.Deps{
		Pool: f.pool, Tokens: f.tokens, Guard: guard, Validate: validate, Jobs: client,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now,
	})
	f.handler = dbtest.ValidateResponses(t, httpx.Base(mux))
}

func (e *env) upload(path, token, csv string) *httptest.ResponseRecorder {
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
	req := httptest.NewRequest(http.MethodPost, path+"/preview", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// importCalls are the four routes of one list.
func importCalls(base string) []endpoint {
	return []endpoint{
		{"GET", base + "/template", nil},
		{"POST", base + "/execute", map[string]any{"import_id": missingID}},
		{"GET", base + "/status/" + missingID, nil},
	}
}

// AC17 (BR12): each route answers 401 without a session; a division key does not open the position routes and the
// reverse; a manage key without `company:access:all` gets 403 on each of the eight routes; an import creates no role.
func TestStructureImportRoutesAnswer401And403(t *testing.T) { // AC17
	f := newImportFixture(t)
	withJobs(t, f)
	divOnly := f.staffAll(platformrbac.SystemDivisionManage)
	posOnly := f.staffAll(platformrbac.SystemPositionManage)
	divNoAll := f.staff(platformrbac.SystemDivisionManage)
	posNoAll := f.staff(platformrbac.SystemPositionManage)
	file := "name\r\nX\r\n"

	for _, c := range []struct {
		base            string
		allowed, wrong  string
		noAllCompanyKey string
	}{
		{importDivBase, divOnly, posOnly, divNoAll},
		{importPosBase, posOnly, divOnly, posNoAll},
	} {
		for _, call := range importCalls(c.base) {
			wantError(t, f.do(call.method, call.path, "", call.body), http.StatusUnauthorized, "", "")
			wantError(t, f.do(call.method, call.path, c.wrong, call.body), http.StatusForbidden, "", "")
			wantError(t, f.do(call.method, call.path, c.noAllCompanyKey, call.body), http.StatusForbidden, "", "")
		}
		// Review finding s9-F1: the preview upload answers 401 with no session, not 403.
		wantError(t, f.upload(c.base, "", file), http.StatusUnauthorized, "", "")
		wantError(t, f.upload(c.base, c.wrong, file), http.StatusForbidden, "", "")
		wantError(t, f.upload(c.base, c.noAllCompanyKey, file), http.StatusForbidden, "", "")
		if rec := f.do("GET", c.base+"/template", c.allowed, nil); rec.Code != http.StatusOK {
			t.Fatalf("%s template with the right keys = %d: %s", c.base, rec.Code, rec.Body.String())
		}
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
		t.Fatalf("runs = %d, want 0 after the refused calls", n)
	}
}

// The whole path over the wire for each list: preview 201, execute 202, a second execute 409 with one job, the status of
// the uploader 200 and of another account 404, the template with the documented header, and a file error 400.
func TestStructureImportRoutesRunTheFlow(t *testing.T) {
	f := newImportFixture(t)
	withJobs(t, f)
	for _, c := range []struct{ base, otherBase, key, header, row string }{
		{importDivBase, importPosBase, platformrbac.SystemDivisionManage, "name,parent_path", "Operasi,"},
		{importPosBase, importDivBase, platformrbac.SystemPositionManage, "name,is_cross_division", "Staf,ya"},
	} {
		mine, other := f.staffAll(c.key), f.staffAll(c.key)
		both := f.staffAll(platformrbac.SystemDivisionManage, platformrbac.SystemPositionManage)

		tpl := f.do("GET", c.base+"/template", mine, nil)
		if !strings.HasPrefix(tpl.Body.String(), "\uFEFF"+c.header+"\r\n#CONTOH") {
			t.Fatalf("%s template = %q", c.base, tpl.Body.String())
		}
		rec := f.upload(c.base, mine, c.header+"\r\n"+c.row+"\r\n")
		pv := data(t, rec)
		wantStatus(t, rec, http.StatusCreated)
		id, _ := pv["import_id"].(string)
		body := map[string]any{"import_id": id}

		// Review finding s9-F2 (BR59, AC84): another account that holds the same key, and the owner through the other
		// list, answer 404 and start no job.
		wantError(t, f.do("POST", c.base+"/execute", other, body), http.StatusNotFound, "", "")
		bothID, _ := data(t, f.upload(c.base, both, c.header+"\r\n"+c.row+"\r\n"))["import_id"].(string)
		wantError(t, f.do("POST", c.otherBase+"/execute", both, map[string]any{"import_id": bothID}), http.StatusNotFound, "", "")
		if n := queryInt(t, f.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'rbac_structure_import' AND args->>'import_id' IN ($1, $2)`, id, bothID); n != 0 {
			t.Fatalf("%s jobs after the refused executes = %d, want 0", c.base, n)
		}

		wantStatus(t, f.do("POST", c.base+"/execute", mine, body), http.StatusAccepted)
		wantError(t, f.do("POST", c.base+"/execute", mine, body), http.StatusConflict, "", "")
		wantError(t, f.do("GET", c.base+"/status/"+id, other, nil), http.StatusNotFound, "", "")
		st := data(t, f.do("GET", c.base+"/status/"+id, mine, nil))
		if st["state"] != "queued" || st["result"] != nil {
			t.Fatalf("%s status = %v", c.base, st)
		}
		wantError(t, f.upload(c.base, mine, "wrong,header\r\nA,B\r\n"), http.StatusBadRequest, "", "IMPORT_HEADER_INVALID")
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM river_job WHERE kind = 'rbac_structure_import'`); n != 2 {
		t.Fatalf("jobs = %d, want 2 (one for each run)", n)
	}
}

// Settings BR59: an expired preview answers 400 IMPORT_PREVIEW_EXPIRED and a run with no valid row 400
// IMPORT_NO_VALID_ROWS; the expiry check comes first.
func TestStructureImportExecuteMapsExpiryAndNoValidRows(t *testing.T) {
	f := newImportFixture(t)
	withJobs(t, f)
	token := f.staffAll(platformrbac.SystemPositionManage)
	exec := func(id string) *httptest.ResponseRecorder {
		return f.do("POST", importPosBase+"/execute", token, map[string]any{"import_id": id})
	}
	idOf := func(csv string) string {
		rec := f.upload(importPosBase, token, csv)
		wantStatus(t, rec, http.StatusCreated)
		return data(t, rec)["import_id"].(string)
	}
	expired := idOf("name\r\nStaf\r\n")
	mustExec(t, f.pool, `UPDATE import_runs SET expires_at = now() - interval '1 minute' WHERE id = $1::uuid`, expired)
	noValid := idOf("name,is_cross_division\r\nStaf,mungkin\r\n")
	noValidExpired := idOf("name,is_cross_division\r\nStaf,mungkin\r\n")
	mustExec(t, f.pool, `UPDATE import_runs SET expires_at = now() - interval '1 minute' WHERE id = $1::uuid`, noValidExpired)

	wantError(t, exec(expired), http.StatusBadRequest, "", "IMPORT_PREVIEW_EXPIRED")
	wantError(t, exec(noValid), http.StatusBadRequest, "", "IMPORT_NO_VALID_ROWS")
	// Review finding s9-F3 (AC84): a run with no valid row that is also expired answers with the expiry code first.
	wantError(t, exec(noValidExpired), http.StatusBadRequest, "", "IMPORT_PREVIEW_EXPIRED")
	wantError(t, exec(missingID), http.StatusNotFound, "", "")
}
