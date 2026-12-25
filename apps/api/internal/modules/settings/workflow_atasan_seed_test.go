package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

// TestSeedAtasanResponseOldAndNewShape_H06 (plan T89): after `migrate seed-atasan` the workflow read answers the
// ATASAN step with a null approver_permission and kind ATASAN, and the HR step with its key. The key stays on the wire
// as a string for a PERMISSION step, so an old client keeps reading it.
func TestSeedAtasanResponseOldAndNewShape_H06(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	const process = "permohonan.time_off"
	t.Cleanup(func() { mustExec(t, e.pool, `DELETE FROM workflow_versions WHERE process_key = $1`, process) })
	if _, err := seed.SeedAtasan(context.Background(), e.pool, time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	versionID := queryString(t, e.pool, `SELECT id FROM workflow_versions WHERE process_key = $1`, process)
	reader := e.staff(rbac.SettingsRead)

	rec := e.do(http.MethodGet, "/api/app/settings/workflows/"+process+"/versions/"+versionID, reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var one contract.ResponseSettingsWorkflowVersionDetail
	strictData(t, rec, &one)

	if len(one.Steps) != 2 {
		t.Fatalf("steps = %+v, want two", one.Steps)
	}
	if k := one.Steps[0].ApproverKind; k == nil || *k != contract.WorkflowApproverKindATASAN || one.Steps[0].ApproverPermission != nil {
		t.Fatalf("step 1 = %+v, want kind ATASAN and a null approver_permission", one.Steps[0])
	}
	if k := one.Steps[1].ApproverKind; k == nil || *k != contract.WorkflowApproverKindPERMISSION || one.Steps[1].ApproverPermission == nil ||
		*one.Steps[1].ApproverPermission != rbac.PermohonanHrStepApprove {
		t.Fatalf("step 2 = %+v, want kind PERMISSION with %q", one.Steps[1], rbac.PermohonanHrStepApprove)
	}

	// The wire keys are literals: a rename of the generated tag must not pass unnoticed.
	var raw struct {
		Data struct {
			Steps []map[string]any `json:"steps"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if v, present := raw.Data.Steps[0]["approver_permission"]; !present || v != nil {
		t.Fatalf("step 1 approver_permission = %#v (present %v), want an explicit null", v, present)
	}
	if v, ok := raw.Data.Steps[1]["approver_permission"].(string); !ok || v != rbac.PermohonanHrStepApprove {
		t.Fatalf("step 2 approver_permission = %#v, want the string %q", raw.Data.Steps[1]["approver_permission"], rbac.PermohonanHrStepApprove)
	}
}
