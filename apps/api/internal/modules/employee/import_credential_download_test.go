package employee_test

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the one-time credential download (plan T45; AC115 to AC118, AC131 CSV part; BR55).

func credentialPath(batchID string) string {
	return importBase + "/batches/" + batchID + "/credentials"
}

// publishedWithCredentials publishes a batch of three creatable rows through the real worker and returns its id. The
// uploader holds the import key. The batch is PUBLISHED. The publish makes no credential file since account links, so
// the helper stores the file of a batch published before the release (EA-AC3, A9 step 1).
func (h *httpEnv) publishedWithCredentials() string {
	h.t.Helper()
	h.seedUploader(rbac.EmployeeImport)
	b := h.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})
	h.storeCompanySet(b.id)
	if err := h.runPublish(h.publishWorker(), b.id, 1); err != nil {
		h.t.Fatalf("publish: %v", err)
	}
	if got := h.batchState(b.id); got.status != "PUBLISHED" {
		h.t.Fatalf("batch = %+v, want PUBLISHED", got)
	}
	if n := h.credentialRows(b.id); n != 0 {
		h.t.Fatalf("%d credential rows after the publish, want 0 (AA-AC23)", n)
	}
	h.seedCredentialFile(b.id, 3)
	return b.id
}

// storeCompanySet gives the fixture batch the stored company set of company MDL (the upload stores it, BR25), so an
// account other than the uploader can read it inside its scope.
func (h *httpEnv) storeCompanySet(batchID string) {
	h.t.Helper()
	mustExec(h.t, h.pool, `INSERT INTO employee_import_batch_companies (batch_id, company_id) VALUES ($1, $2)`, batchID, h.companyMDL)
}

func (h *httpEnv) credentialRows(id string) int {
	h.t.Helper()
	return queryInt(h.t, h.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, id)
}

// AC115, AC131 CSV part, AC117 download part: the uploader gets the file once, with the headers, one username per
// row, one activity line without a value, and the second call answers 404 with the row gone.
func TestAC115_TheUploaderDownloadsTheCredentialFileOnce(t *testing.T) {
	h := newHTTPEnv(t)
	id := h.publishedWithCredentials()
	token := h.tokenOf(uploaderID, rbac.EmployeeImport)
	want := h.credentialsOf(id)
	reference := queryString(t, h.pool, `SELECT reference FROM employee_import_batches WHERE id = $1`, id)

	rec := h.get(credentialPath(id), token)
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("Content-Type = %q, want text/csv", ct)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got, wantName := rec.Header().Get("Content-Disposition"), `attachment; filename="kredensial-`+reference+`.csv"`; got != wantName {
		t.Fatalf("Content-Disposition = %q, want %q", got, wantName)
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(records[0], ",") != credentialHeader || len(records) != 4 {
		t.Fatalf("csv = %v, want the header and 3 rows", records)
	}
	for i, r := range records[1:] {
		if r[2] == "" || strings.Join(r, ",") != strings.Join(want[i], ",") {
			t.Fatalf("row %d = %v, want the stored row %v with a username", i, r, want[i])
		}
	}
	if n := h.credentialRows(id); n != 0 {
		t.Fatalf("%d credential rows after the download, want 0", n)
	}

	lines := h.activityLinesWith(id)
	var download string
	for _, l := range lines {
		if strings.Contains(l, "diunduh") {
			download = l
		}
	}
	if download == "" || !strings.Contains(download, "3 akun") {
		t.Fatalf("activity lines = %q, want one download line with the batch id and 3 accounts", lines)
	}
	for _, r := range want {
		if strings.Contains(download, r[3]) {
			t.Fatal("the activity line holds a password") // AC117
		}
		if strings.Contains(h.logs.String(), r[3]) {
			t.Fatal("a log line holds a password") // AC117
		}
	}
	wantError(t, h.get(credentialPath(id), token), http.StatusNotFound, "NOT_FOUND")
}

// AC116, S01: the check order is 401, 403 (key or not the uploader or act-as), 404 (scope), 409 (not PUBLISHED). Each
// refusal leaves the file in place.
func TestAC116_TheDownloadRefusesEveryoneButTheUploaderInOrder(t *testing.T) {
	h := newHTTPEnv(t)
	id := h.publishedWithCredentials()
	h.reader("other", []string{rbac.EmployeeImport}, h.companyMDL)       // another importer in the same scope
	h.reader("appr", []string{rbac.EmployeeImportApprove}, h.companyMDL) // an approver without the import key
	h.reader("far", []string{rbac.EmployeeImport}, h.companyFLB)         // an importer outside the batch company

	wantError(t, h.get(credentialPath(id), ""), http.StatusUnauthorized, "UNAUTHORIZED")
	wantError(t, h.get(credentialPath(id), h.tokenOf("other", rbac.EmployeeImport)), http.StatusForbidden, "FORBIDDEN")
	wantError(t, h.get(credentialPath(id), h.tokenOf("appr", rbac.EmployeeImportApprove)), http.StatusForbidden, "FORBIDDEN")
	wantError(t, h.get(credentialPath(id), h.tokenOf("far", rbac.EmployeeImport)), http.StatusNotFound, "NOT_FOUND")
	wantError(t, h.get(credentialPath(id), h.actAsToken(rbac.EmployeeImport)), http.StatusForbidden, "ACT_AS_BLOCKED")
	wantError(t, h.get(credentialPath("00000000-0000-0000-0000-000000000000"), h.tokenOf(uploaderID, rbac.EmployeeImport)), http.StatusNotFound, "NOT_FOUND")
	if n := h.credentialRows(id); n != 1 {
		t.Fatalf("%d credential rows after the refusals, want 1", n)
	}

	// 409: the uploader asks for a batch that is not PUBLISHED.
	approved := h.approvedBatch(fixtureRow{})
	h.storeCompanySet(approved.id)
	wantError(t, h.get(credentialPath(approved.id), h.tokenOf(uploaderID, rbac.EmployeeImport)), http.StatusConflict, "CONFLICT")
	// The state is checked after the uploader: another importer gets 403, not 409.
	wantError(t, h.get(credentialPath(approved.id), h.tokenOf("other", rbac.EmployeeImport)), http.StatusForbidden, "FORBIDDEN")
}

// AC118: a ciphertext that one byte changed answers 500 INTERNAL without a value, and the row stays.
func TestAC118_AChangedByteAnswers500AndTheFileStays(t *testing.T) {
	h := newHTTPEnv(t)
	id := h.publishedWithCredentials()
	mustExec(t, h.pool, `UPDATE employee_import_credentials
		SET ciphertext = set_byte(ciphertext, 20, get_byte(ciphertext, 20) # 1) WHERE batch_id = $1`, id)

	rec := h.get(credentialPath(id), h.tokenOf(uploaderID, rbac.EmployeeImport))
	wantError(t, rec, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR")
	if strings.Contains(rec.Body.String(), "initial_password") {
		t.Fatal("the error body holds file content")
	}
	if n := h.credentialRows(id); n != 1 {
		t.Fatalf("%d credential rows after a failed decrypt, want 1", n)
	}
	if got := h.activityLinesWith(id); len(got) > 0 && strings.Contains(strings.Join(got, "\n"), "diunduh") {
		t.Fatalf("a failed download wrote an activity line: %q", got)
	}
}

// AC117: a deployment without the key answers 503 IMPORT_CREDENTIAL_KEY_MISSING and keeps the file.
func TestAC117_NoKeyAnswers503AndTheFileStays(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{})
	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatal(err)
	}
	e.seedCredentialFile(b.id, 1)
	e.svc.SetImportCredentialKey(nil)
	ctx := auth.WithUser(context.Background(), auth.User{ID: uploaderID, Email: "uploader@example.test", Perms: []string{rbac.EmployeeImport}})

	_, err := e.svc.DownloadImportCredentials(ctx, b.id)
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != http.StatusServiceUnavailable || app.Code != employee.CodeImportCredentialKeyMissing {
		t.Fatalf("err = %v, want 503 %s", err, employee.CodeImportCredentialKeyMissing)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, b.id); n != 1 {
		t.Fatalf("%d credential rows, want 1", n)
	}
}

// L381: a held batch row makes the call wait. Two parallel calls serialize and only one returns the file.
func TestAC115_ParallelCallsSerializeOnTheRowAndOnlyOneGetsTheFile(t *testing.T) {
	h := newHTTPEnv(t)
	id := h.publishedWithCredentials()
	token := h.tokenOf(uploaderID, rbac.EmployeeImport)
	ctx := context.Background()
	holder, err := h.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if _, err := holder.Exec(ctx, `SELECT id FROM employee_import_batches WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}

	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- h.get(credentialPath(id), token).Code
		}()
	}
	select {
	case code := <-codes:
		t.Fatalf("a call ended with %d while the batch row was held, want it to wait", code)
	case <-time.After(500 * time.Millisecond):
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for code := range codes {
		got[code]++
	}
	if got[http.StatusOK] != 1 || got[http.StatusNotFound] != 1 {
		t.Fatalf("status counts = %v, want one 200 and one 404", got)
	}
}
