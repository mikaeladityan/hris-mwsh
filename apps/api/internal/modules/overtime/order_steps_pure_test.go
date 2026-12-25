package overtime

import (
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

// D09: the batch insert of the steps must carry the same rows as the row-by-row form. The arrays hold one element per step,
// and an absent text or time stays absent (the query turns "" and an invalid time into NULL).
func TestBatchStepParamsMatchTheRowForm(t *testing.T) {
	now := mustTime(t, "2027-03-01T00:00:00Z")
	steps := []approval.PlannedStep{
		{Order: 1, ApproverKind: approval.KindAtasan, ApproverEmployeeID: "boss", TimeLimitHours: 24, Status: approval.StepWaiting},
		{Order: 2, ApproverKind: approval.KindAtasan, Status: approval.StepSkipped},
		{Order: 3, ApproverKind: approval.KindPermission, ApproverPermission: "overtime:hr-step:approve", TimeLimitHours: 24, Status: approval.StepWaiting},
	}
	got := batchStepParams("order-1", steps, 1, now)
	if len(got.StepOrders) != 3 || len(got.Statuses) != 3 || len(got.DueAts) != 3 {
		t.Fatalf("array lengths = %d, %d, %d; want 3 each", len(got.StepOrders), len(got.Statuses), len(got.DueAts))
	}
	for n, st := range steps {
		want := stepParams("order-1", st, st.Order == 1, now)
		if got.StepOrders[n] != want.StepOrder || got.ApproverKinds[n] != want.ApproverKind || got.Statuses[n] != want.Status {
			t.Errorf("step %d: order/kind/status = %d %s %s, want %d %s %s", st.Order,
				got.StepOrders[n], got.ApproverKinds[n], got.Statuses[n], want.StepOrder, want.ApproverKind, want.Status)
		}
		if got.ApproverEmployeeIds[n] != want.ApproverEmployeeID.String || got.PermissionKeys[n] != want.PermissionKey.String {
			t.Errorf("step %d: approver = %q %q, want %q %q", st.Order,
				got.ApproverEmployeeIds[n], got.PermissionKeys[n], want.ApproverEmployeeID.String, want.PermissionKey.String)
		}
		if got.DueAts[n] != want.DueAt || got.ActivatedAts[n] != want.ActivatedAt || got.DecidedAts[n] != want.DecidedAt {
			t.Errorf("step %d: times differ from the row form", st.Order)
		}
	}
	if !got.DueAts[0].Valid || got.DueAts[0].Time.Sub(now) != 24*time.Hour || got.DueAts[1].Valid || got.DueAts[2].Valid {
		t.Errorf("only the current step has a due time of 24 hours: %v", got.DueAts)
	}
	if got.Statuses[0] != "PENDING" || got.Statuses[1] != "SKIPPED" || got.Statuses[2] != "WAITING" || !got.DecidedAts[1].Valid {
		t.Errorf("statuses = %v, decided = %v", got.Statuses, got.DecidedAts)
	}
}
