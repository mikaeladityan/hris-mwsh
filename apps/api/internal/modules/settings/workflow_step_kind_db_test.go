package settings_test

import (
	"encoding/json"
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
	e.allowAtasanFor(processKey, allowed)
}

func (e *env) allowAtasanFor(key string, allowed bool) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE workflow_processes SET allows_atasan = $2 WHERE key = $1`, key, allowed)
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
	detail := e.do(http.MethodGet, workflowVersionsPath+"/"+versionID, reader.Token, nil)
	strictData(t, detail, &one)
	// The JSON itself: the field is present with null for ATASAN, and present with the key for PERMISSION (H06). A Go pointer
	// is nil for a missing field too, so the decoded struct cannot show this.
	var raw struct {
		Data struct {
			Steps []map[string]json.RawMessage `json:"steps"`
		} `json:"data"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	wantRawStepKinds(t, "version detail", raw.Data.Steps)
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

// wantRawStepKinds checks two steps in raw JSON: step 1 is an ATASAN step with approver_permission present as null, and step 2
// is a PERMISSION step with the key of settings:approve.
func wantRawStepKinds(t *testing.T, where string, steps []map[string]json.RawMessage) {
	t.Helper()
	if len(steps) != 2 {
		t.Fatalf("%s: %d steps, want 2", where, len(steps))
	}
	if got := string(steps[0]["approver_kind"]); got != `"ATASAN"` {
		t.Fatalf("%s step 1: approver_kind = %s, want \"ATASAN\"", where, got)
	}
	if got, present := steps[0]["approver_permission"]; !present || string(got) != "null" {
		t.Fatalf("%s step 1: approver_permission = %s (present %v), want present as null", where, got, present)
	}
	if got := string(steps[1]["approver_kind"]); got != `"PERMISSION"` {
		t.Fatalf("%s step 2: approver_kind = %s, want \"PERMISSION\"", where, got)
	}
	if got := string(steps[1]["approver_permission"]); got != `"`+rbac.SettingsApprove+`"` {
		t.Fatalf("%s step 2: approver_permission = %s, want the key %q", where, got, rbac.SettingsApprove)
	}
}

// to-be-deltas-r1-s12-F1 (A3, T25), tobd-r3-r3-s1-F1: the change is a new version of a process that allows ATASAN, and its
// active version has an ATASAN step. The change copies those old steps into its snapshot (old_value) with their kind. A copier
// that always writes PERMISSION fails here. The new steps (new_value) keep their kind too, and both lists show
// approver_permission as null in the JSON.
//
// The approval chain of the change is the active version of settings.change_approval. That process accepts PERMISSION steps only
// (docs/modules/settings/delta-time-off.md §1), so its two steps hold two different keys, and the test checks the key copied at
// each step_order. The ATASAN steps sit only in the version of the changed process.
func TestWorkflowChangeSnapshotKeepsStepKinds(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.seedApproval()
	const changed = "fixture.atasan_process"
	path := "/api/app/settings/workflows/" + changed + "/versions"
	mustExec(t, e.pool, `INSERT INTO workflow_processes (key, name, approver_permissions, conditions, updated_at)
		VALUES ($1, 'Fixture process with Atasan', ARRAY['settings:approve'], '{}', now())`, changed)
	e.allowAtasanFor(changed, true)

	// The approval chain: two PERMISSION steps with two different keys.
	chain := queryString(t, e.pool, `INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at)
		VALUES ($1, NULL, '2020-01-01', now()) RETURNING id`, processKey)
	mustExec(t, e.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
		VALUES ($1, 1, 'PERMISSION', $2, $3, 72), ($1, 2, 'PERMISSION', $3, $3, 72)`, chain, rbac.SettingsApprove, rbac.CompanyAccessAll)
	// The active version of the changed process: step 1 PERMISSION, step 2 ATASAN.
	active := queryString(t, e.pool, `INSERT INTO workflow_versions (process_key, company_id, effective_from, updated_at)
		VALUES ($1, NULL, '2020-01-01', now()) RETURNING id`, changed)
	mustExec(t, e.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
		VALUES ($1, 1, 'PERMISSION', $2, $3, 72), ($1, 2, 'ATASAN', NULL, $3, 72)`, active, rbac.SettingsApprove, rbac.CompanyAccessAll)

	rec := e.do(http.MethodPost, path, e.maker().Token, e.stepBody("2027-04-01", atasanStep(), permissionStep()))
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)

	// The approval steps copied at submit (to-be-deltas-r2-s4-F1). The table has no kind column (migration 00003): it keeps the
	// key of each step. The two keys differ, so a copy that repeats one key fails on the second step_order.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_change_steps WHERE change_id = $1`, c.Id); n != 2 {
		t.Fatalf("copied steps = %d, want 2 (one for each step of the approval chain)", n)
	}
	for order, want := range map[int]string{1: rbac.SettingsApprove, 2: rbac.CompanyAccessAll} {
		if got := queryString(t, e.pool, `SELECT approver_permission FROM settings_change_steps WHERE change_id = $1 AND step_order = $2`, c.Id, order); got != want {
			t.Fatalf("copied step %d key = %q, want %q", order, got, want)
		}
	}
	if got := queryString(t, e.pool, `SELECT status::text FROM settings_change_steps WHERE change_id = $1 AND step_order = 2`, c.Id); got != "waiting" {
		t.Fatalf("copied step 2 status = %q, want waiting", got)
	}

	detail := e.do(http.MethodGet, changePath(c.Id), e.staff(rbac.SettingsRead).Token, nil)
	wantStatus(t, detail, http.StatusOK)
	var raw struct {
		Data struct {
			OldValue []map[string]json.RawMessage `json:"old_value"`
			NewValue []map[string]json.RawMessage `json:"new_value"`
		} `json:"data"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	// Old steps are the active version: PERMISSION then ATASAN. New steps are the ones that the maker sent: ATASAN then PERMISSION.
	old := raw.Data.OldValue
	if len(old) != 2 || string(old[0]["approver_kind"]) != `"PERMISSION"` || string(old[1]["approver_kind"]) != `"ATASAN"` {
		t.Fatalf("old_value = %v, want a PERMISSION step then an ATASAN step", old)
	}
	if got, present := old[1]["approver_permission"]; !present || string(got) != "null" {
		t.Fatalf("old_value step 2: approver_permission = %s (present %v), want present as null", got, present)
	}
	wantRawStepKinds(t, "new_value", raw.Data.NewValue)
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
