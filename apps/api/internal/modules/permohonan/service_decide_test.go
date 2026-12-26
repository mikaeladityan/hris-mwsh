package permohonan

// Pure tests of the decision rules (plan T45). The transaction tests are in service_decide_db_test.go.

import (
	"errors"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

func stepRow(order int32, status store.PermohonanStepStatus) store.PermohonanStep {
	return store.PermohonanStep{StepOrder: order, Status: status}
}

// BR7: a decision moves a PENDING request to PENDING, APPROVED, or REJECTED. No other status comes from a decision.
func TestStatusTransitionsTable_BR7(t *testing.T) {
	two := []store.PermohonanStep{stepRow(1, store.PermohonanStepStatusWAITING), stepRow(2, store.PermohonanStepStatusWAITING)}
	skippedFirst := []store.PermohonanStep{stepRow(1, store.PermohonanStepStatusSKIPPED), stepRow(2, store.PermohonanStepStatusWAITING)}
	cases := []struct {
		name     string
		steps    []store.PermohonanStep
		order    int
		decision approval.Decision
		status   store.PermohonanStatus
		next     int
	}{
		{"approve a middle step", two, 1, approval.DecisionApprove, store.PermohonanStatusPENDING, 2},
		{"approve the last step", two[1:], 2, approval.DecisionApprove, store.PermohonanStatusAPPROVED, 0},
		{"approve the last step after a skipped step", skippedFirst, 2, approval.DecisionApprove, store.PermohonanStatusAPPROVED, 0},
		{"reject the first step", two, 1, approval.DecisionReject, store.PermohonanStatusREJECTED, 0},
		{"reject the last step", two[1:], 2, approval.DecisionReject, store.PermohonanStatusREJECTED, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := planDecision(c.steps, c.order, c.decision)
			if err != nil {
				t.Fatal(err)
			}
			if statusAfter(got.Outcome) != c.status || got.NextOrder != c.next {
				t.Fatalf("status %s next %d, want %s next %d", statusAfter(got.Outcome), got.NextOrder, c.status, c.next)
			}
		})
	}

	// A step that is not WAITING, or that has an earlier WAITING step, is never decided.
	if _, err := planDecision(two, 2, approval.DecisionApprove); !errors.Is(err, approval.ErrNotCurrent) {
		t.Fatalf("error %v, want ErrNotCurrent", err)
	}
	if _, err := planDecision(skippedFirst, 1, approval.DecisionApprove); !errors.Is(err, approval.ErrStepNotWaiting) {
		t.Fatalf("error %v, want ErrStepNotWaiting", err)
	}
	if _, err := planDecision(two, 1, "MAYBE"); !errors.Is(err, approval.ErrInvalidDecision) {
		t.Fatalf("error %v, want ErrInvalidDecision", err)
	}
}

// S11: the hash holds the scope, the target, the decision, the step, and the note, so a reuse of the key with any other
// part gives another hash (AC29).
func TestDecisionHashChangesWithEveryPart(t *testing.T) {
	base := decisionHash("req-a", approval.DecisionApprove, 1, "ok")
	if base != decisionHash("req-a", approval.DecisionApprove, 1, "ok") {
		t.Fatal("the same command has two hashes")
	}
	for name, other := range map[string]string{
		"target":   decisionHash("req-b", approval.DecisionApprove, 1, "ok"),
		"decision": decisionHash("req-a", approval.DecisionReject, 1, "ok"),
		"step":     decisionHash("req-a", approval.DecisionApprove, 2, "ok"),
		"note":     decisionHash("req-a", approval.DecisionApprove, 1, "no"),
	} {
		if other == base {
			t.Fatalf("a change of the %s keeps the hash", name)
		}
	}
	if len(base) > 128 {
		t.Fatalf("hash length %d, the column holds 128", len(base))
	}
}

// BR21: the next step uses the limit of its own workflow step. The HR fallback step is not in the version and uses the
// limit of the last step.
func TestStepLimitHours(t *testing.T) {
	rows := []store.ListWorkflowStepLimitsRow{{StepOrder: 1, TimeLimitHours: 24}, {StepOrder: 2, TimeLimitHours: 72}}
	if got := stepLimitHours(rows, 1); got != 24 {
		t.Fatalf("step 1 limit %d, want 24", got)
	}
	if got := stepLimitHours(rows, 2); got != 72 {
		t.Fatalf("step 2 limit %d, want 72", got)
	}
	if got := stepLimitHours(rows, 3); got != 72 {
		t.Fatalf("fallback step limit %d, want the last limit 72", got)
	}
	if got := stepLimitHours(nil, 1); got != 0 {
		t.Fatalf("no rows give limit %d, want 0", got)
	}
}
