package employee_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// HTTP tests of the decision routes (plan T16): submit, approve, reject, and cancel. The check order and the guards
// are the contract of this layer; the state rules are tested at the service in import_decide_test.go.

func batchPath(id, action string) string { return importBase + "/batches/" + id + "/" + action }

// clearPublishJobs empties the publish jobs of the test now and after it.
func (h *httpEnv) clearPublishJobs() {
	h.t.Helper()
	mustExec(h.t, h.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindEmployeeImportPublish)
	h.t.Cleanup(func() { mustExec(h.t, h.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindEmployeeImportPublish) })
}

// decideSetup seeds the uploader (both keys, so it may approve its own batch, BR31), a reader without any import key,
// an account with only the approve key, and one with only the upload key. It returns a STAGED batch of company MDL.
func (h *httpEnv) decideSetup() contract.ResponseEmployeeImportBatch {
	h.t.Helper()
	h.clearPublishJobs()
	h.importUploader(rbac.EmployeeImport, rbac.EmployeeImportApprove)
	h.reader("plain", []string{rbac.EmployeeRead}, h.companyMDL)
	h.reader("m", []string{rbac.EmployeeImportApprove}, h.companyMDL)
	h.reader("v", []string{rbac.EmployeeImport}, h.companyMDL)
	return h.mustStage(h.stager2(), h.importRow(nil), h.importRow(nil))
}

var allImportKeys = []string{rbac.EmployeeImport, rbac.EmployeeImportApprove}

// AC60, S01: each decision route answers 401 without a token, 403 for an account without the key of the action (also
// for a holder of the other import key), and 404 for an unknown batch.
func TestImportDecisionRoutesAnswer401403And404(t *testing.T) {
	h := newHTTPEnv(t)
	batch := h.decideSetup()
	unknown := "00000000-0000-0000-0000-000000000000"
	bodies := map[string]any{
		"submit":  map[string]any{"content_hash": batch.ContentHash, "warnings_acknowledged": false},
		"approve": map[string]any{"content_hash": batch.ContentHash},
		"reject":  map[string]any{"reason": "belum lengkap"},
		"cancel":  nil,
	}
	routes := []struct {
		action  string
		allowed string // the account that holds the key of the action
		denied  string // the account that holds only the other import key
	}{
		{"submit", "v", "m"}, {"cancel", "v", "m"}, {"approve", "m", "v"}, {"reject", "m", "v"},
	}
	for _, r := range routes {
		path := batchPath(batch.Id, r.action)
		wantError(t, h.do(http.MethodPost, path, "", bodies[r.action]), http.StatusUnauthorized, "UNAUTHORIZED")
		wantError(t, h.do(http.MethodPost, path, h.tokenOf("plain", rbac.EmployeeRead), bodies[r.action]), http.StatusForbidden, "FORBIDDEN")
		perm := map[string]string{"v": rbac.EmployeeImport, "m": rbac.EmployeeImportApprove}
		wantError(t, h.do(http.MethodPost, path, h.tokenOf(r.denied, perm[r.denied]), bodies[r.action]), http.StatusForbidden, "FORBIDDEN")
		wantError(t, h.do(http.MethodPost, batchPath(unknown, r.action), h.tokenOf(uploaderID, allImportKeys...), bodies[r.action]), http.StatusNotFound, "NOT_FOUND")
	}
	if got := h.batchStatus(batch.Id); got != "STAGED" {
		t.Fatalf("state = %s, want STAGED after the refusals", got)
	}
}

// AC58, AC62, AC74, AC65, AC64, AC72 HTTP: the flow of the uploader that also holds the approve key. Approve answers
// 202 with APPROVED; the repeat answers 409 and the one job stays.
func TestImportDecisionFlowHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	batch := h.decideSetup()
	token := h.tokenOf(uploaderID, allImportKeys...)
	submit := map[string]any{"content_hash": batch.ContentHash, "warnings_acknowledged": false}
	approve := map[string]any{"content_hash": batch.ContentHash}

	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "approve"), token, approve), http.StatusConflict, "CONFLICT") // AC58: STAGED
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "submit"), token, map[string]any{"content_hash": "0", "warnings_acknowledged": false}),
		http.StatusConflict, "IMPORT_CONTENT_CHANGED")

	rec := h.do(http.MethodPost, batchPath(batch.Id, "submit"), token, submit)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployeeImportBatch
	strictData(t, rec, &out)
	if out.Status != contract.EmployeeImportStatusSUBMITTED {
		t.Fatalf("submit = %s, want SUBMITTED", out.Status)
	}

	// AC65: the staged content changes after the approver saw it.
	// BR68 (row changed): the first data row is source line 2, the second is line 3.
	mustExec(t, h.pool, `UPDATE employee_import_rows SET full_name = 'Diubah' WHERE batch_id = $1 AND row_number = 2`, batch.Id)
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "approve"), token, approve), http.StatusConflict, "IMPORT_CONTENT_CHANGED")
	mustExec(t, h.pool, `UPDATE employee_import_rows SET full_name = (SELECT full_name_tidy FROM employee_import_rows WHERE batch_id = $1 AND row_number = 3)
		WHERE batch_id = $1 AND row_number = 2`, batch.Id) // not the original name: the hash stays different
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "reject"), token, map[string]any{"reason": ""}), http.StatusUnprocessableEntity, "")
	if h.jobCount(batch.Id) != 0 || h.batchStatus(batch.Id) != "SUBMITTED" {
		t.Fatalf("state %s and %d jobs, want SUBMITTED and 0", h.batchStatus(batch.Id), h.jobCount(batch.Id))
	}

	// A fresh batch for the success path.
	good := h.mustStage(h.stager2(), h.importRow(nil))
	submit = map[string]any{"content_hash": good.ContentHash, "warnings_acknowledged": false}
	wantStatus(t, h.do(http.MethodPost, batchPath(good.Id, "submit"), token, submit), http.StatusOK)
	approve = map[string]any{"content_hash": good.ContentHash}
	rec = h.do(http.MethodPost, batchPath(good.Id, "approve"), token, approve)
	wantStatus(t, rec, http.StatusAccepted)
	strictData(t, rec, &out)
	if out.Status != contract.EmployeeImportStatusAPPROVED {
		t.Fatalf("approve = %s, want APPROVED (L358)", out.Status)
	}
	wantError(t, h.do(http.MethodPost, batchPath(good.Id, "approve"), token, approve), http.StatusConflict, "CONFLICT") // AC74
	if n := h.jobCount(good.Id); n != 1 {
		t.Fatalf("%d jobs, want 1", n)
	}
}

// AC64, AC72 HTTP: a batch with an error row answers 422 IMPORT_NOT_SUBMITTABLE; a warning row without the acknowledgement
// answers 422 IMPORT_WARNINGS_NOT_ACKNOWLEDGED; the reject without a reason answers 422; the reject and the cancel answer 200.
func TestImportDecisionGuardsHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	h.decideSetup()
	token := h.tokenOf(uploaderID, allImportKeys...)

	bad := h.mustStage(h.stager2(), h.importRow(nil), h.importRow(csvRow{"email": "bad-email"}))
	wantError(t, h.do(http.MethodPost, batchPath(bad.Id, "submit"), token, map[string]any{"content_hash": bad.ContentHash, "warnings_acknowledged": true}),
		http.StatusUnprocessableEntity, employee.CodeImportNotSubmittable)

	h.created(h.body()) // Budi Santoso, born 1990-05-01, company MDL
	warn := h.mustStage(h.stager2(), h.importRow(csvRow{"full_name": "Budi Santoso", "birth_date": "1990-05-01"}))
	wantError(t, h.do(http.MethodPost, batchPath(warn.Id, "submit"), token, map[string]any{"content_hash": warn.ContentHash, "warnings_acknowledged": false}),
		http.StatusUnprocessableEntity, employee.CodeImportWarningsNotAcknowledged)
	wantStatus(t, h.do(http.MethodPost, batchPath(warn.Id, "submit"), token, map[string]any{"content_hash": warn.ContentHash, "warnings_acknowledged": true}), http.StatusOK)

	wantError(t, h.do(http.MethodPost, batchPath(warn.Id, "reject"), token, map[string]any{"reason": "   "}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	rec := h.do(http.MethodPost, batchPath(warn.Id, "reject"), token, map[string]any{"reason": "Data belum lengkap"})
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployeeImportBatch
	strictData(t, rec, &out)
	if out.Status != contract.EmployeeImportStatusREJECTED || out.RowsPurgedAt == nil {
		t.Fatalf("reject = %+v, want REJECTED with the rows purged", out)
	}

	rec = h.do(http.MethodPost, batchPath(bad.Id, "cancel"), token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &out)
	if out.Status != contract.EmployeeImportStatusCANCELLED {
		t.Fatalf("cancel = %s, want CANCELLED", out.Status)
	}
	wantError(t, h.do(http.MethodPost, batchPath(bad.Id, "cancel"), token, nil), http.StatusConflict, "CONFLICT")
}

// AC83 HTTP: the check order is 401, 403 permission, 404 scope, 403 not the uploader, then the state; an act-as token
// cannot approve or reject.
func TestImportDecisionCheckOrderHTTP(t *testing.T) {
	h := newHTTPEnv(t)
	batch := h.decideSetup()
	h.reader("z", []string{rbac.EmployeeImport, rbac.EmployeeImportApprove}, h.companyFLB)
	v := h.tokenOf("v", rbac.EmployeeImport)
	z := h.tokenOf("z", rbac.EmployeeImport)
	submit := map[string]any{"content_hash": batch.ContentHash, "warnings_acknowledged": false}

	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "submit"), v, submit), http.StatusForbidden, "FORBIDDEN")
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "cancel"), v, nil), http.StatusForbidden, "FORBIDDEN")
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "submit"), z, submit), http.StatusNotFound, "NOT_FOUND")
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "cancel"), z, nil), http.StatusNotFound, "NOT_FOUND")

	mustExec(t, h.pool, `UPDATE employee_import_batches SET status = 'PUBLISHED' WHERE id = $1`, batch.Id)
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "cancel"), v, nil), http.StatusForbidden, "FORBIDDEN") // not 409
	mustExec(t, h.pool, `UPDATE employee_import_batches SET status = 'SUBMITTED' WHERE id = $1`, batch.Id)

	act := h.actAsToken(rbac.EmployeeImportApprove)
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "approve"), act, map[string]any{"content_hash": batch.ContentHash}), http.StatusForbidden, "ACT_AS_BLOCKED")
	wantError(t, h.do(http.MethodPost, batchPath(batch.Id, "reject"), act, map[string]any{"reason": "x"}), http.StatusForbidden, "ACT_AS_BLOCKED")
	if h.batchStatus(batch.Id) != "SUBMITTED" || h.jobCount(batch.Id) != 0 {
		t.Fatalf("state %s and %d jobs, want SUBMITTED and 0 after the act-as refusals", h.batchStatus(batch.Id), h.jobCount(batch.Id))
	}
}
