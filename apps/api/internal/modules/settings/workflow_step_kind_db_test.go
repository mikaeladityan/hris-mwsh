package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Amendment A3 and task T25: the workflow write reads the step kind. These tests run in CI
// (`backend-integration`); they need Postgres.

const workflowVersionsPath = "/api/app/settings/workflows/" + processKey + "/versions"

func (e *env) allowAtasan(allowed bool) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE workflow_processes SET allows_atasan = $2 WHERE key = $1`, processKey, allowed)
}

func (e *env) stepBody(from string, steps ...map[string]any) map[string]any {
	return map[string]any{
		"company_id": nil, "effective_from": from, "reason": "Ubah langkah", "idempotency_key": e.newKey(), "steps": steps,
	}
}

func permissionStep() map[string]any {
	return map[string]any{
		"approver_permission": rbac.SettingsApprove, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 24,
	}
}

func atasanStep() map[string]any {
	return map[string]any{
		"approver_kind": "ATASAN", "approver_permission": nil, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 24,
	}
}

func (e *env) workflowChangeCount() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE target_type = 'workflow'`)
}

// TestWorkflowWriteAtasanStep: an ATASAN step with a null key is stored with the kind and a NULL key.
func TestWorkflowWriteAtasanStep(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.allowAtasan(true)
	maker := e.maker()

	rec := e.do(http.MethodPost, workflowVersionsPath, maker.Token, e.stepBody("2027-04-01", atasanStep(), permissionStep()))
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)

	versionID := queryString(t, e.pool, `SELECT id FROM workflow_versions WHERE process_key = $1 AND effective_from = '2027-04-01'`, processKey)
	if got := queryString(t, e.pool, `SELECT approver_kind FROM workflow_steps WHERE version_id = $1 AND step_order = 1`, versionID); got != "ATASAN" {
		t.Fatalf("step 1 kind = %q, want ATASAN", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM workflow_steps WHERE version_id = $1 AND step_order = 1 AND approver_permission IS NULL`, versionID); n != 1 {
		t.Fatalf("step 1 key is not NULL")
	}
	if got := queryString(t, e.pool, `SELECT approver_kind FROM workflow_steps WHERE version_id = $1 AND step_order = 2`, versionID); got != "PERMISSION" {
		t.Fatalf("step 2 kind = %q, want PERMISSION", got)
	}
	if got := queryString(t, e.pool, `SELECT approver_permission FROM workflow_steps WHERE version_id = $1 AND step_order = 2`, versionID); got != rbac.SettingsApprove {
		t.Fatalf("step 2 key = %q, want %q", got, rbac.SettingsApprove)
	}
}

// TestWorkflowStepKindAtasan: the pending change and the version answer an ATASAN step with a null key.
func TestWorkflowStepKindAtasan(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.allowAtasan(true)
	reader := e.staff(rbac.SettingsRead)

	rec := e.do(http.MethodPost, workflowVersionsPath, e.maker().Token, e.stepBody("2027-04-01", atasanStep()))
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)

	versionID := queryString(t, e.pool, `SELECT id FROM workflow_versions WHERE process_key = $1 AND effective_from = '2027-04-01'`, processKey)
	var one contract.ResponseSettingsWorkflowVersionDetail
	strictData(t, e.do(http.MethodGet, workflowVersionsPath+"/"+versionID, reader.Token, nil), &one)
	if len(one.Steps) != 1 {
		t.Fatalf("steps = %+v, want one", one.Steps)
	}
	st := one.Steps[0]
	if st.ApproverKind == nil || *st.ApproverKind != contract.WorkflowApproverKindATASAN || st.ApproverPermission != nil {
		t.Fatalf("step = %+v, want kind ATASAN and a null key", st)
	}
}

// TestWorkflowResponseBothStepKinds: one version answers a PERMISSION step and an ATASAN step in their own shapes.
func TestWorkflowResponseBothStepKinds(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.allowAtasan(true)
	reader := e.staff(rbac.SettingsRead)

	rec := e.do(http.MethodPost, workflowVersionsPath, e.maker().Token, e.stepBody("2027-04-01", atasanStep(), permissionStep()))
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)

	versionID := queryString(t, e.pool, `SELECT id FROM workflow_versions WHERE process_key = $1 AND effective_from = '2027-04-01'`, processKey)
	var one contract.ResponseSettingsWorkflowVersionDetail
	strictData(t, e.do(http.MethodGet, workflowVersionsPath+"/"+versionID, reader.Token, nil), &one)
	if len(one.Steps) != 2 {
		t.Fatalf("steps = %+v, want two", one.Steps)
	}
	first, second := one.Steps[0], one.Steps[1]
	if first.ApproverKind == nil || *first.ApproverKind != contract.WorkflowApproverKindATASAN || first.ApproverPermission != nil {
		t.Fatalf("step 1 = %+v, want ATASAN and a null key", first)
	}
	if second.ApproverKind == nil || *second.ApproverKind != contract.WorkflowApproverKindPERMISSION ||
		second.ApproverPermission == nil || *second.ApproverPermission != rbac.SettingsApprove {
		t.Fatalf("step 2 = %+v, want PERMISSION and the key", second)
	}
}

// TestWorkflowWriteKindKeyMismatch422: ATASAN with a key, PERMISSION or no kind with a null or empty key.
func TestWorkflowWriteKindKeyMismatch422(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.allowAtasan(true)
	maker := e.maker()

	atasanWithKey := atasanStep()
	atasanWithKey["approver_permission"] = rbac.SettingsApprove
	atasanWithEmptyKey := atasanStep()
	atasanWithEmptyKey["approver_permission"] = ""
	permissionNull := permissionStep()
	permissionNull["approver_kind"] = "PERMISSION"
	permissionNull["approver_permission"] = nil
	permissionEmpty := permissionStep()
	permissionEmpty["approver_permission"] = ""
	noKindNull := permissionStep()
	noKindNull["approver_permission"] = nil

	for name, step := range map[string]map[string]any{
		"atasan with a key": atasanWithKey, "atasan with an empty key": atasanWithEmptyKey,
		"permission with a null key": permissionNull, "permission with an empty key": permissionEmpty, "no kind with a null key": noKindNull,
	} {
		wantError(t, e.do(http.MethodPost, workflowVersionsPath, maker.Token, e.stepBody("2027-04-01", step)), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if n := e.workflowChangeCount(); n != 0 {
			t.Fatalf("%s: %d workflow changes after the refusal, want 0", name, n)
		}
	}
}

// TestWorkflowWriteAtasanRefusedWhenNotAllowed422: a process with allows_atasan = false refuses ATASAN.
func TestWorkflowWriteAtasanRefusedWhenNotAllowed422(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.allowAtasan(false)

	wantError(t, e.do(http.MethodPost, workflowVersionsPath, e.maker().Token, e.stepBody("2027-04-01", atasanStep())), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.workflowChangeCount(); n != 0 {
		t.Fatalf("%d workflow changes after the refusal, want 0", n)
	}
}

// TestWorkflowAtasanRefusedWhenNotAllowed: the same refusal for the maker that also holds the approver key.
func TestWorkflowAtasanRefusedWhenNotAllowed(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	wantError(t, e.do(http.MethodPost, workflowVersionsPath, e.makerApprover().Token, e.stepBody("2027-04-01", permissionStep(), atasanStep())), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

// TestWorkflowWriteStepKindRoutesAnswer401And403: the write route keeps its chain with the new body.
func TestWorkflowWriteStepKindRoutesAnswer401And403(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	e.allowAtasan(true)
	body := e.stepBody("2027-04-01", atasanStep())
	wantError(t, e.do(http.MethodPost, workflowVersionsPath, "", body), http.StatusUnauthorized, "")
	wantError(t, e.do(http.MethodPost, workflowVersionsPath, e.staff(rbac.SettingsRead).Token, body), http.StatusForbidden, "")
}
