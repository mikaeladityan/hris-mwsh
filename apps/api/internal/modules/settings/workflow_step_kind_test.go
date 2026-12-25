package settings

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func stepKey(s string) *string { return &s }

func kindProcess(allowsAtasan bool) store.GetWorkflowProcessRow {
	return store.GetWorkflowProcessRow{
		Key: "test.process", ApproverPermissions: []string{rbac.SettingsApprove}, AllowsAtasan: allowsAtasan,
	}
}

func kindStep(kind string, key *string) workflowStepPayload {
	return workflowStepPayload{
		ApproverKind: kind, ApproverPermission: key, EscalationPermission: rbac.CompanyAccessAll, TimeLimitHours: 24,
	}
}

// Amendment A3: the step kind rules of the workflow write (the settings delta, section 1).
func TestCheckWorkflowStepsKindRules(t *testing.T) {
	cases := []struct {
		name    string
		allows  bool
		step    workflowStepPayload
		wantErr bool
	}{
		{"atasan with null key when allowed", true, kindStep("ATASAN", nil), false},
		{"atasan refused when the process does not allow it", false, kindStep("ATASAN", nil), true},
		{"atasan with a key", true, kindStep("ATASAN", stepKey(rbac.SettingsApprove)), true},
		{"atasan with an empty key", true, kindStep("ATASAN", stepKey("")), true},
		{"permission with a null key", true, kindStep("PERMISSION", nil), true},
		{"permission with an empty key", true, kindStep("PERMISSION", stepKey("")), true},
		{"permission with an allowed key", false, kindStep("PERMISSION", stepKey(rbac.SettingsApprove)), false},
		{"permission with a key the process does not list", false, kindStep("PERMISSION", stepKey("user:delete")), true},
		{"no kind reads as permission", false, kindStep("", stepKey(rbac.SettingsApprove)), false},
		{"no kind with a null key", true, kindStep("", nil), true},
		{"unknown kind", true, kindStep("MANAGER", nil), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkWorkflowSteps(kindProcess(c.allows), []workflowStepPayload{c.step})
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
		})
	}
}

func TestStepKindOfAnOldPayloadIsPermission(t *testing.T) {
	if got := (workflowStepPayload{}).kind(); got != "PERMISSION" {
		t.Fatalf("kind = %q, want PERMISSION", got)
	}
	if got := kindStep("ATASAN", nil).kind(); got != "ATASAN" {
		t.Fatalf("kind = %q, want ATASAN", got)
	}
}
