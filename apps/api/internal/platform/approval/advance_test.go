package approval_test

import (
	"errors"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

func waiting(n int) []approval.StepState {
	out := make([]approval.StepState, n)
	for i := range out {
		out[i] = approval.StepState{Order: i + 1, Status: approval.StepWaiting}
	}
	return out
}

func statuses(steps []approval.StepState) []approval.StepStatus {
	out := make([]approval.StepStatus, len(steps))
	for i, s := range steps {
		out[i] = s.Status
	}
	return out
}

func equalStatuses(got, want []approval.StepStatus) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestAdvanceApproveOfANonLastStepOpensTheNextStep(t *testing.T) {
	res, err := approval.Advance(approval.Input{
		Steps: waiting(2), Order: 1, Decision: approval.DecisionApprove, ActorID: "approver", MakerID: "maker",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != approval.OutcomePending || res.NextOrder != 2 {
		t.Fatalf("outcome %q next %d, want PENDING and 2", res.Outcome, res.NextOrder)
	}
	if want := []approval.StepStatus{approval.StepApproved, approval.StepWaiting}; !equalStatuses(statuses(res.Steps), want) {
		t.Fatalf("statuses %v, want %v", statuses(res.Steps), want)
	}
}

func TestAdvanceApproveOfTheLastStepEndsApproved(t *testing.T) {
	steps := waiting(2)
	steps[0].Status = approval.StepApproved
	res, err := approval.Advance(approval.Input{Steps: steps, Order: 2, Decision: approval.DecisionApprove, ActorID: "a", MakerID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != approval.OutcomeApproved || res.NextOrder != 0 {
		t.Fatalf("outcome %q next %d, want APPROVED and 0", res.Outcome, res.NextOrder)
	}
}

// C-AC12, P-AC3: a reject at any step ends the request; the open steps after it are skipped.
func TestAdvanceRejectAtTheFirstStepEndsTheRequestAndSkipsTheRest(t *testing.T) {
	res, err := approval.Advance(approval.Input{Steps: waiting(3), Order: 1, Decision: approval.DecisionReject, ActorID: "a", MakerID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	want := []approval.StepStatus{approval.StepRejected, approval.StepSkipped, approval.StepSkipped}
	if res.Outcome != approval.OutcomeRejected || res.NextOrder != 0 || !equalStatuses(statuses(res.Steps), want) {
		t.Fatalf("outcome %q next %d statuses %v, want REJECTED, 0, %v", res.Outcome, res.NextOrder, statuses(res.Steps), want)
	}
}

func TestAdvanceRejectAtTheSecondStepKeepsTheFirstApproval(t *testing.T) {
	steps := waiting(3)
	steps[0].Status = approval.StepApproved
	res, err := approval.Advance(approval.Input{Steps: steps, Order: 2, Decision: approval.DecisionReject, ActorID: "a", MakerID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	want := []approval.StepStatus{approval.StepApproved, approval.StepRejected, approval.StepSkipped}
	if res.Outcome != approval.OutcomeRejected || !equalStatuses(statuses(res.Steps), want) {
		t.Fatalf("outcome %q statuses %v, want REJECTED and %v", res.Outcome, statuses(res.Steps), want)
	}
}

// C-AC11, P-AC5 (unit part): after one decision the same step is no longer waiting, so a second decision loses.
func TestAdvanceRefusesASecondDecisionOnTheSameStep(t *testing.T) {
	first, err := approval.Advance(approval.Input{Steps: waiting(1), Order: 1, Decision: approval.DecisionApprove, ActorID: "a", MakerID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []approval.Decision{approval.DecisionApprove, approval.DecisionReject} {
		_, err = approval.Advance(approval.Input{Steps: first.Steps, Order: 1, Decision: d, ActorID: "b", MakerID: "m"})
		if !errors.Is(err, approval.ErrStepNotWaiting) {
			t.Fatalf("second %s decision: err = %v, want ErrStepNotWaiting", d, err)
		}
	}
}

func TestAdvanceRefusesADecisionAfterTheRequestWasRejected(t *testing.T) {
	rejected, err := approval.Advance(approval.Input{Steps: waiting(2), Order: 1, Decision: approval.DecisionReject, ActorID: "a", MakerID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = approval.Advance(approval.Input{Steps: rejected.Steps, Order: 2, Decision: approval.DecisionApprove, ActorID: "b", MakerID: "m"})
	if !errors.Is(err, approval.ErrStepNotWaiting) {
		t.Fatalf("err = %v, want ErrStepNotWaiting (the later step is SKIPPED)", err)
	}
}

func TestAdvanceRefusesAStepWhileAnEarlierStepIsWaiting(t *testing.T) {
	_, err := approval.Advance(approval.Input{Steps: waiting(2), Order: 2, Decision: approval.DecisionApprove, ActorID: "a", MakerID: "m"})
	if !errors.Is(err, approval.ErrNotCurrent) {
		t.Fatalf("err = %v, want ErrNotCurrent", err)
	}
}

func TestAdvanceRefusesAnUnknownStep(t *testing.T) {
	for _, order := range []int{0, 3, -1} {
		_, err := approval.Advance(approval.Input{Steps: waiting(2), Order: order, Decision: approval.DecisionApprove, ActorID: "a", MakerID: "m"})
		if !errors.Is(err, approval.ErrUnknownStep) {
			t.Fatalf("order %d: err = %v, want ErrUnknownStep", order, err)
		}
	}
}

// C-AC10: the maker never decides.
func TestAdvanceRefusesTheMakerAndLeavesTheStepWaiting(t *testing.T) {
	steps := waiting(1)
	_, err := approval.Advance(approval.Input{Steps: steps, Order: 1, Decision: approval.DecisionApprove, ActorID: "maker", MakerID: "maker"})
	if !errors.Is(err, approval.ErrSelfDecision) {
		t.Fatalf("err = %v, want ErrSelfDecision", err)
	}
	if steps[0].Status != approval.StepWaiting {
		t.Fatalf("the input step changed to %q", steps[0].Status)
	}
}

// C-AC60: a SYNC request has no maker, so any actor may decide it.
func TestAdvanceLetsAnyActorDecideARequestWithoutAMaker(t *testing.T) {
	res, err := approval.Advance(approval.Input{Steps: waiting(1), Order: 1, Decision: approval.DecisionApprove, ActorID: "someone", MakerID: ""})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != approval.OutcomeApproved {
		t.Fatalf("outcome %q, want APPROVED", res.Outcome)
	}
}

func TestAdvanceRefusesAnUnknownDecisionAndDoesNotMutateItsInput(t *testing.T) {
	steps := waiting(2)
	if _, err := approval.Advance(approval.Input{Steps: steps, Order: 1, Decision: "MAYBE", ActorID: "a", MakerID: "m"}); !errors.Is(err, approval.ErrInvalidDecision) {
		t.Fatalf("err = %v, want ErrInvalidDecision", err)
	}
	if _, err := approval.Advance(approval.Input{Steps: steps, Order: 1, Decision: approval.DecisionApprove, ActorID: "a", MakerID: "m"}); err != nil {
		t.Fatal(err)
	}
	if steps[0].Status != approval.StepWaiting {
		t.Fatalf("the input slice changed: %v", statuses(steps))
	}
}

func TestAdvanceReadsStepsInOrderEvenWhenTheListIsShuffled(t *testing.T) {
	shuffled := []approval.StepState{
		{Order: 2, Status: approval.StepWaiting},
		{Order: 1, Status: approval.StepWaiting},
	}
	res, err := approval.Advance(approval.Input{Steps: shuffled, Order: 1, Decision: approval.DecisionApprove, ActorID: "a", MakerID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if res.NextOrder != 2 || res.Steps[0].Order != 1 {
		t.Fatalf("next %d first %d, want 2 and 1", res.NextOrder, res.Steps[0].Order)
	}
}
