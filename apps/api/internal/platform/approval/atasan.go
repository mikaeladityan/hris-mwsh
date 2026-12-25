package approval

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// ApproverKind is how a step names its approver. The values equal `workflow_steps.approver_kind`.
type ApproverKind string

const (
	// KindPermission means the holders of ApproverPermission decide the step.
	KindPermission ApproverKind = "PERMISSION"
	// KindAtasan means the Atasan (manager) of the subject employee decides the step.
	KindAtasan ApproverKind = "ATASAN"
)

// The keys of the HR fallback step. They differ from the queue keys `permohonan:approve` and
// `overtime:order:approve`: a queue key opens the queue, an HR step key decides an HR step.
const (
	HRStepPermohonan = "permohonan:hr-step:approve"
	HRStepOvertime   = "overtime:hr-step:approve"
)

var (
	// ErrNoSubject means the caller passed no subject employee for the ATASAN reading (S05).
	ErrNoSubject = errors.New("approval: the subject employee is required")
	// ErrUnknownHRStepKey means the fallback key is neither HRStepPermohonan nor HRStepOvertime.
	ErrUnknownHRStepKey = errors.New("approval: unknown HR step key")
	// ErrNoSteps means the workflow version has no step to plan.
	ErrNoSteps = errors.New("approval: the workflow has no step")
)

// ManagerFunc reads the Atasan of an employee on a business date. found is false when there is none.
type ManagerFunc func(ctx context.Context, employeeID string, date time.Time) (managerID string, found bool, err error)

// PlacementManagers reads the Atasan from the effective placement (`placement.ManagerOf`).
func PlacementManagers(d placement.DBTX) ManagerFunc {
	return func(ctx context.Context, employeeID string, date time.Time) (string, bool, error) {
		return placement.ManagerOf(ctx, d, employeeID, date)
	}
}

// PlanInput is what a module passes at submit. SubjectEmployeeID is the employee whose Atasan decides:
// the requester for `permohonan`, the creator for `overtime`. The workflow does not hold this reading,
// the calling module does (S05). HRStepKey is HRStepPermohonan or HRStepOvertime.
type PlanInput struct {
	Workflow          Workflow
	SubjectEmployeeID string
	OnDate            time.Time
	HRStepKey         string
}

// PlannedStep is one step instance as the module stores it at submit.
type PlannedStep struct {
	Order                int
	ApproverKind         ApproverKind
	ApproverPermission   string
	ApproverEmployeeID   string // the resolved Atasan; empty for a PERMISSION or a skipped step
	EscalationPermission string
	TimeLimitHours       int
	Status               StepStatus
	// HRFallback marks the step that PlanSteps added because no stored step was left to wait.
	HRFallback bool
}

// PlanSteps turns the steps of a workflow version into step instances. An ATASAN step resolves to the
// Atasan of the subject on the date. It is SKIPPED when there is no Atasan, or when the Atasan is the
// subject. When no step waits after that, it adds one HR step with the key of HRStepKey, after the last
// step, with the escalation key and time limit of that step. It never answers "no approver" and never
// approves: a request always has at least one WAITING step. A reader error fails the plan; it never
// skips a step. The first WAITING step becomes current, so the caller sets `due_at` when it opens.
func PlanSteps(ctx context.Context, managerOf ManagerFunc, in PlanInput) ([]PlannedStep, error) {
	if in.SubjectEmployeeID == "" {
		return nil, ErrNoSubject
	}
	if in.HRStepKey != HRStepPermohonan && in.HRStepKey != HRStepOvertime {
		return nil, ErrUnknownHRStepKey
	}
	if len(in.Workflow.Steps) == 0 {
		return nil, ErrNoSteps
	}
	steps := slices.Clone(in.Workflow.Steps)
	slices.SortFunc(steps, func(a, b Step) int { return a.Order - b.Order })

	out := make([]PlannedStep, 0, len(steps)+1)
	waiting := false
	// The Atasan is read once per plan. found=false is reused too (D09).
	var (
		manager     string
		managerDone bool
		managerOK   bool
	)
	for _, s := range steps {
		p := PlannedStep{
			Order: s.Order, ApproverKind: s.ApproverKind, ApproverPermission: s.ApproverPermission,
			EscalationPermission: s.EscalationPermission, TimeLimitHours: s.TimeLimitHours, Status: StepWaiting,
		}
		if p.ApproverKind == "" {
			p.ApproverKind = KindPermission
		}
		if p.ApproverKind == KindAtasan {
			if !managerDone {
				var err error
				manager, managerOK, err = managerOf(ctx, in.SubjectEmployeeID, in.OnDate)
				if err != nil {
					return nil, fmt.Errorf("approval: resolve the Atasan: %w", err)
				}
				managerDone = true
			}
			if !managerOK || manager == in.SubjectEmployeeID {
				p.Status = StepSkipped
			} else {
				p.ApproverEmployeeID = manager
			}
		}
		waiting = waiting || p.Status == StepWaiting
		out = append(out, p)
	}
	if !waiting {
		last := out[len(out)-1]
		out = append(out, PlannedStep{
			Order: last.Order + 1, ApproverKind: KindPermission, ApproverPermission: in.HRStepKey,
			EscalationPermission: last.EscalationPermission, TimeLimitHours: last.TimeLimitHours,
			Status: StepWaiting, HRFallback: true,
		})
	}
	return out, nil
}

// CanDecide reports whether the caller may decide the step by its kind. An ATASAN step belongs to the
// stored approver employee only: a key never opens it. A PERMISSION step belongs to the holders of its
// key. Only a WAITING step can be decided. The caller still checks the maker, the company access list,
// and the conditional write (S05, D12).
func CanDecide(step PlannedStep, callerEmployeeID string, callerHoldsKey bool) bool {
	if step.Status != StepWaiting {
		return false
	}
	if step.ApproverKind == KindAtasan {
		return step.ApproverEmployeeID != "" && callerEmployeeID == step.ApproverEmployeeID
	}
	if step.ApproverKind == KindPermission {
		return callerHoldsKey
	}
	return false
}
