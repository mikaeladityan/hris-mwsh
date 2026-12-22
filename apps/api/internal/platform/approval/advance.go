package approval

import (
	"errors"
	"slices"
)

// StepStatus is the state of one step instance. The values equal the `calendar_step_status` values.
type StepStatus string

const (
	StepWaiting  StepStatus = "WAITING"
	StepApproved StepStatus = "APPROVED"
	StepRejected StepStatus = "REJECTED"
	StepSkipped  StepStatus = "SKIPPED"
	StepExpired  StepStatus = "EXPIRED"
)

// Decision is what a decider does to the current step.
type Decision string

const (
	DecisionApprove Decision = "APPROVE"
	DecisionReject  Decision = "REJECT"
)

// Outcome is the state of the whole request after a decision.
type Outcome string

const (
	OutcomePending  Outcome = "PENDING"
	OutcomeApproved Outcome = "APPROVED"
	OutcomeRejected Outcome = "REJECTED"
)

var (
	// ErrInvalidDecision means the decision is neither approve nor reject.
	ErrInvalidDecision = errors.New("approval: invalid decision")
	// ErrUnknownStep means the request has no step with that order.
	ErrUnknownStep = errors.New("approval: unknown step")
	// ErrSelfDecision means the actor is the maker of the request (BR7, S14).
	ErrSelfDecision = errors.New("approval: the maker cannot decide")
	// ErrStepNotWaiting means the step already ended: a second decision, or a step skipped after a reject.
	ErrStepNotWaiting = errors.New("approval: the step is not waiting")
	// ErrNotCurrent means an earlier step is still waiting.
	ErrNotCurrent = errors.New("approval: an earlier step is still waiting")
)

// StepState is the part of a step instance that the advance reads.
type StepState struct {
	Order  int
	Status StepStatus
}

// Input is one decision. MakerID is "" for a request with no maker (the origin SYNC of calendar),
// so any actor may decide it.
type Input struct {
	Steps    []StepState
	Order    int
	Decision Decision
	ActorID  string
	MakerID  string
}

// Result is the state after the decision. Steps is a new slice in step order. NextOrder is the step
// that becomes current, or 0 when the request ended.
type Result struct {
	Steps     []StepState
	Outcome   Outcome
	NextOrder int
}

// Advance moves a list of steps forward after one decision. It is pure (A09): no I/O, no clock, and
// it never changes its input. The step must be the first WAITING step. An approve closes it and opens
// the next one, or ends the request after the last step. A reject closes it, skips every later
// WAITING step, and ends the request at once. The caller still guards the write with a conditional
// UPDATE, so two parallel decisions have one winner (D12); this function states the rule that the
// UPDATE enforces.
func Advance(in Input) (Result, error) {
	if in.Decision != DecisionApprove && in.Decision != DecisionReject {
		return Result{}, ErrInvalidDecision
	}
	steps := slices.Clone(in.Steps)
	slices.SortFunc(steps, func(a, b StepState) int { return a.Order - b.Order })

	idx := slices.IndexFunc(steps, func(s StepState) bool { return s.Order == in.Order })
	if idx < 0 {
		return Result{}, ErrUnknownStep
	}
	if in.MakerID != "" && in.ActorID == in.MakerID {
		return Result{}, ErrSelfDecision
	}
	if steps[idx].Status != StepWaiting {
		return Result{}, ErrStepNotWaiting
	}
	for _, earlier := range steps[:idx] {
		if earlier.Status == StepWaiting {
			return Result{}, ErrNotCurrent
		}
	}

	if in.Decision == DecisionReject {
		steps[idx].Status = StepRejected
		for i := idx + 1; i < len(steps); i++ {
			if steps[i].Status == StepWaiting {
				steps[i].Status = StepSkipped
			}
		}
		return Result{Steps: steps, Outcome: OutcomeRejected}, nil
	}

	steps[idx].Status = StepApproved
	for _, later := range steps[idx+1:] {
		if later.Status == StepWaiting {
			return Result{Steps: steps, Outcome: OutcomePending, NextOrder: later.Order}, nil
		}
	}
	return Result{Steps: steps, Outcome: OutcomeApproved}, nil
}
