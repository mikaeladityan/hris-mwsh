package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// submit stores a pending change (BR14). It runs in one transaction: the idempotency lock, the target
// lock, the checks of the target, the workflow copy, the change and its steps, the notifications, and the
// activity log. The lock order is the one of flow.md: the target lock first, then the change row (D14).
func (s *Service) submit(ctx context.Context, user auth.User, scope companyScope, req request, nc newChange) (contract.ResponseSettingsChange, error) {
	var out contract.ResponseSettingsChange
	err := s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			out, err = s.loadChangeResponse(ctx, q, scope, user, replay.resultID)
			return err
		}
		if err := lockScope(ctx, q, nc.lockNamespace, nc.lockKey); err != nil {
			return err
		}
		today, err := s.businessToday(ctx, q)
		if err != nil {
			return err
		}
		prep, err := nc.prepare(ctx, q, today)
		if err != nil {
			return err
		}
		workflowID, rows, err := s.workflowFor(ctx, q, nc.governingCompany, today)
		if err != nil {
			return err
		}
		plan, err := planSteps(rows, changeFacts{targetType: nc.targetType, targetKey: nc.targetKey, level: nc.scope.level})
		if err != nil {
			return err
		}
		first := slices.IndexFunc(plan, func(p stepPlan) bool { return !p.skipped })

		payload := nc.payload
		payload.OldValue, payload.OldSteps = prep.oldValue, prep.oldSteps
		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal payload: %w", err)
		}
		impactJSON, err := json.Marshal(prep.impact)
		if err != nil {
			return fmt.Errorf("marshal impact: %w", err)
		}
		company, location, division, position, employeeType, employee, leaveType := nc.scope.params()
		id, err := q.InsertChange(ctx, store.InsertChangeParams{
			TargetType: nc.targetType, TargetKey: nc.targetKey, TargetVersionID: optionalText(nc.targetVersionID),
			Action: nc.action, ScopeLevel: nc.scope.level, CompanyID: company, LocationID: location, DivisionID: division,
			PositionID: position, EmployeeTypeID: employeeType, EmployeeID: employee, LeaveTypeID: leaveType, EffectiveFrom: dateArg(nc.from), WorkflowVersionID: workflowID,
			CurrentStep: plan[first].row.StepOrder, Payload: payloadJSON, Impact: impactJSON, Reason: nc.reason, MakerID: user.ID,
		})
		if db.ErrorCode(err) == pgUniqueViolation && pgConstraint(err) == onePendingPerScope {
			return conflict("Sudah ada perubahan yang menunggu persetujuan untuk target dan cakupan ini")
		}
		if err != nil {
			return fmt.Errorf("insert change: %w", err)
		}
		for _, p := range plan {
			status := store.SettingsStepStatusWaiting
			if p.skipped {
				status = store.SettingsStepStatusSkipped
			}
			if err := q.InsertChangeStep(ctx, store.InsertChangeStepParams{
				ChangeID: id, StepOrder: p.row.StepOrder, ApproverPermission: p.row.ApproverPermission.String,
				EscalationPermission: p.row.EscalationPermission, Condition: p.row.Condition, TimeLimitHours: p.row.TimeLimitHours,
				Status: status, MakerID: user.ID,
			}); err != nil {
				return fmt.Errorf("insert change step: %w", err)
			}
		}
		if err := s.startStep(ctx, tx, q, id, plan[first].row, user.ID, nc.governingCompany, subjectText(nc), today); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultChange, id); err != nil {
			return err
		}
		if err := s.logActivityFor(ctx, tx, nc.governingCompany, activity.Create, `Perubahan "`+nc.targetKey+`" diajukan untuk persetujuan`); err != nil {
			return err
		}
		out, err = s.loadChangeResponse(ctx, q, scope, user, id)
		return err
	})
	return out, err
}

// startStep starts the time limit of a step and tells its holders (BR23, BR25).
func (s *Service) startStep(ctx context.Context, tx pgx.Tx, q *store.Queries, changeID string, step store.ListWorkflowStepsRow,
	makerID, company, subject string, today time.Time) error {
	due, err := q.StartChangeStep(ctx, store.StartChangeStepParams{
		Now: pgtype.Timestamptz{Time: s.now(), Valid: true}, ChangeID: changeID, StepOrder: step.StepOrder,
	})
	if err != nil {
		return fmt.Errorf("start change step: %w", err)
	}
	// J02: the escalation job commits with the step, so a rolled-back submit leaves no job.
	if err := s.insertEscalationJob(ctx, tx, changeID, step.StepOrder, due.Time); err != nil {
		return err
	}
	return s.notifyHolders(ctx, tx, q, changeID, makerID, company, step.ApproverPermission.String, subject, today)
}

// ---- Parameter changes --------------------------------------------------------------------------------

// paramChange is a sensitive parameter write that became a pending change (BR14).
type paramChange struct {
	key       string
	action    store.SettingsChangeAction
	target    scopeTarget
	versionID string // correct and cancel
	value     []byte // create and correct
	from      time.Time
	reason    string
}

// governingCompany is the company whose workflow version governs a change at the scope (BR22). A scope
// that is not bound to one company has none, so the all-companies version governs it.
func (s *Service) governingCompany(ctx context.Context, q *store.Queries, target scopeTarget) (string, error) {
	switch target.level {
	case store.SettingsScopeLevelCompany:
		return target.id, nil
	case store.SettingsScopeLevelLocation:
		loc, err := q.GetLocation(ctx, store.GetLocationParams{ID: target.id, ScopeAll: true, CompanyIds: []string{}})
		if err != nil {
			return "", fmt.Errorf("get location: %w", err)
		}
		return loc.CompanyID, nil
	case store.SettingsScopeLevelEmployee:
		emp, err := q.GetEmployeeTarget(ctx, store.GetEmployeeTargetParams{ID: target.id, ScopeAll: true, CompanyIds: []string{}})
		if err != nil {
			return "", fmt.Errorf("get employee: %w", err)
		}
		return emp.CompanyID, nil
	}
	return "", nil
}

// submitParameterChange turns a sensitive create, correct, or cancel into a pending change.
func (s *Service) submitParameterChange(ctx context.Context, user auth.User, scope companyScope, param store.GetParameterRow,
	req request, p paramChange) (versionOutcome, error) {
	company, err := s.governingCompany(ctx, store.New(s.pool), p.target)
	if err != nil {
		return versionOutcome{}, err
	}
	nc := newChange{
		targetType: store.SettingsTargetTypeParameter, targetKey: p.key, subject: param.Name, targetVersionID: p.versionID,
		action: p.action, scope: p.target, governingCompany: company, from: p.from, reason: p.reason,
		payload: changePayload{Value: json.RawMessage(p.value)}, lockNamespace: scopeLockNamespace, lockKey: p.key + "|" + p.target.key(),
		prepare: func(ctx context.Context, q *store.Queries, today time.Time) (prepared, error) {
			return s.prepareParameter(ctx, q, p, today)
		},
	}
	change, err := s.submit(ctx, user, scope, req, nc)
	if err != nil {
		return versionOutcome{}, err
	}
	return versionOutcome{Change: &change}, nil
}

// prepareParameter runs the date rules of the direct write under the scope lock (BR9, BR11, BR12) and
// reads the value that the change replaces, plus the impact snapshot (BR33).
func (s *Service) prepareParameter(ctx context.Context, q *store.Queries, p paramChange, today time.Time) (prepared, error) {
	var out prepared
	var versionID *string
	// SP-BR3: the pair of session keys is checked at the save, under the scope lock; applyChange checks it again.
	if p.action != store.SettingsChangeActionCancel {
		if err := s.checkSessionLimits(ctx, q, p.key, p.value, p.from); err != nil {
			return prepared{}, err
		}
	}
	switch p.action {
	case store.SettingsChangeActionCreate:
		if !p.from.After(today) {
			return prepared{}, errDateBegun(today)
		}
		open, err := q.ListLiveOpenVersions(ctx, store.ListLiveOpenVersionsParams{
			ParameterKey: p.key, ScopeKey: text(p.target.key()), EffectiveFrom: dateArg(p.from),
		})
		if err != nil {
			return prepared{}, fmt.Errorf("list live open versions: %w", err)
		}
		if len(open) > 0 {
			out.oldValue = json.RawMessage(open[len(open)-1].Value)
		}
	case store.SettingsChangeActionCorrect, store.SettingsChangeActionCancel:
		head, err := s.versionHead(ctx, q, allScope, p.key, p.versionID)
		if err != nil {
			return prepared{}, err
		}
		if err := requireFutureVersion(head, today); err != nil {
			return prepared{}, err
		}
		if p.action == store.SettingsChangeActionCorrect && !p.from.After(today) {
			return prepared{}, errDateBegun(today)
		}
		out.oldValue = json.RawMessage(head.Value)
		versionID = &p.versionID
	}
	impact, err := s.impactOf(ctx, q, allScope, p.key, p.target.level, p.target, p.from, versionID)
	if err != nil {
		return prepared{}, err
	}
	out.impact = impact
	return out, nil
}
