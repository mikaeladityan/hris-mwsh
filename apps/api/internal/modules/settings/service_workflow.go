package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Limits of a workflow version (data.md, BR21).
const (
	maxWorkflowSteps = 10
	maxTimeLimit     = 720
)

// workflowInput is the body of a workflow version. The idempotency key is outside the hash.
type workflowInput struct {
	CompanyID      *string               `json:"company_id"`
	From           string                `json:"effective_from"`
	Reason         string                `json:"reason"`
	Steps          []workflowStepPayload `json:"steps"`
	IdempotencyKey string                `json:"-"`
}

// checkWorkflowSteps validates the steps against the process (BR21): the approver key is one that the
// process allows, the escalation key is a known key, a condition is one that the process lists.
func checkWorkflowSteps(proc store.GetWorkflowProcessRow, steps []workflowStepPayload) error {
	if len(steps) < 1 || len(steps) > maxWorkflowSteps {
		return invalid("invalid_value", "Alur harus memiliki 1 sampai 10 langkah", "steps")
	}
	for i, st := range steps {
		path := []any{"steps", i}
		if err := checkApprover(proc, st, path); err != nil {
			return err
		}
		if !slices.Contains(rbac.Keys, st.EscalationPermission) {
			return invalid("invalid_value", "Hak eskalasi tidak dikenal", append(path, "escalation_permission")...)
		}
		if st.Condition != nil && !slices.Contains(proc.Conditions, *st.Condition) {
			return invalid("invalid_value", "Kondisi tidak diizinkan untuk proses ini", append(path, "condition")...)
		}
		if st.TimeLimitHours < 1 || st.TimeLimitHours > maxTimeLimit {
			return invalid("invalid_value", "Batas waktu harus 1 sampai 720 jam", append(path, "time_limit_hours")...)
		}
	}
	return nil
}

// checkApprover applies the step kind rules (amendment A3): a PERMISSION step needs a key that the process
// lists; an ATASAN step has a null key and needs a process with `allows_atasan`.
func checkApprover(proc store.GetWorkflowProcessRow, st workflowStepPayload, path []any) error {
	keyPath := append(slices.Clone(path), "approver_permission")
	switch contract.WorkflowApproverKind(st.kind()) {
	case contract.WorkflowApproverKindPERMISSION:
		if st.ApproverPermission == nil || *st.ApproverPermission == "" {
			return invalid("invalid_value", "Langkah dengan hak akses harus memiliki aturan penyetuju", keyPath...)
		}
		if !slices.Contains(proc.ApproverPermissions, *st.ApproverPermission) {
			return invalid("invalid_value", "Aturan penyetuju tidak diizinkan untuk proses ini", keyPath...)
		}
	case contract.WorkflowApproverKindATASAN:
		if st.ApproverPermission != nil {
			return invalid("invalid_value", "Langkah atasan tidak memakai aturan penyetuju", keyPath...)
		}
		if !proc.AllowsAtasan {
			return invalid("invalid_value", "Proses ini tidak mengizinkan langkah atasan", append(slices.Clone(path), "approver_kind")...)
		}
	default:
		return invalid("invalid_value", "Jenis penyetuju tidak dikenal", append(slices.Clone(path), "approver_kind")...)
	}
	return nil
}

func stepsOf(rows []store.GetEffectiveWorkflowStepsRow) []workflowStepPayload {
	out := make([]workflowStepPayload, len(rows))
	for i, r := range rows {
		out[i] = workflowStepPayload{
			ApproverKind: r.ApproverKind, ApproverPermission: textPtr(r.ApproverPermission), EscalationPermission: r.EscalationPermission,
			Condition: textPtr(r.Condition), TimeLimitHours: int(r.TimeLimitHours),
		}
	}
	return out
}

// CreateWorkflowVersion submits a new workflow version for one company, or for all companies with
// `company:access:all`. The result is always a pending change (Q28, BR14, BR22, AB5).
func (s *Service) CreateWorkflowVersion(ctx context.Context, key string, in workflowInput) (contract.ResponseSettingsChange, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if user.Act != nil {
		return contract.ResponseSettingsChange{}, errActAsBlocked()
	}
	q := store.New(s.pool)
	proc, err := q.GetWorkflowProcess(ctx, key)
	if isNoRows(err) {
		return contract.ResponseSettingsChange{}, notFound("Proses alur tidak ditemukan")
	}
	if err != nil {
		return contract.ResponseSettingsChange{}, fmt.Errorf("get workflow process: %w", err)
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "workflow.create:"+key, in)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if replay, err := req.peek(ctx, q); err != nil || replay != nil {
		if err != nil {
			return contract.ResponseSettingsChange{}, err
		}
		return s.loadChangeResponse(ctx, q, scope, user, replay.resultID)
	}

	target := scopeTarget{level: store.SettingsScopeLevelGlobal}
	company := ""
	if in.CompanyID == nil {
		// BR27, AC48: an all-companies version changes the approval of every company.
		if err := requireAllCompanies(user, "Hanya pemegang akses semua perusahaan yang dapat mengajukan alur untuk semua perusahaan"); err != nil {
			return contract.ResponseSettingsChange{}, err
		}
	} else {
		company = *in.CompanyID
		if _, err := q.GetCompany(ctx, store.GetCompanyParams{ID: company, ScopeAll: scope.all, CompanyIds: scope.ids}); isNoRows(err) {
			return contract.ResponseSettingsChange{}, notFound("Perusahaan tidak ditemukan")
		} else if err != nil {
			return contract.ResponseSettingsChange{}, fmt.Errorf("get company: %w", err)
		}
		target = scopeTarget{level: store.SettingsScopeLevelCompany, id: company}
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	if err := checkWorkflowSteps(proc, in.Steps); err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	companyKey := "*"
	if company != "" {
		companyKey = company
	}
	nc := newChange{
		targetType: store.SettingsTargetTypeWorkflow, targetKey: key, subject: proc.Name, action: store.SettingsChangeActionCreate,
		scope: target, governingCompany: company, from: from, reason: reason, payload: changePayload{Steps: in.Steps},
		lockNamespace: workflowLockNamespace, lockKey: key,
		prepare: func(ctx context.Context, q *store.Queries, today time.Time) (prepared, error) {
			if !from.After(today) {
				return prepared{}, errDateBegun(today)
			}
			old, err := q.GetEffectiveWorkflowSteps(ctx, store.GetEffectiveWorkflowStepsParams{
				ProcessKey: key, CompanyKey: text(companyKey), OnDate: dateArg(today),
			})
			if err != nil {
				return prepared{}, fmt.Errorf("get effective workflow steps: %w", err)
			}
			return prepared{impact: contract.ResponseSettingsImpact{AffectedVersions: []impactVersion{}}, oldSteps: stepsOf(old)}, nil
		},
	}
	return s.submit(ctx, user, scope, req, nc)
}

// applyWorkflow adds the workflow version of an approved change and ends the open-ended version of the
// same company key (BR21, BR22). The caller holds the workflow lock.
func (s *Service) applyWorkflow(ctx context.Context, q *store.Queries, row store.ListChangesRow, payload changePayload, who historyWho) error {
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return err
	}
	from := dayOf(row.EffectiveFrom.Time)
	if !from.After(today) {
		return errDateBegun(today)
	}
	target := scopeTarget{level: row.ScopeLevel, id: row.ScopeID}
	var company pgtype.Text
	companyKey, label := "*", "Semua perusahaan"
	if row.ScopeLevel == store.SettingsScopeLevelCompany {
		company, companyKey, label = text(row.ScopeID), row.ScopeID, row.ScopeName
	}
	if err := q.CloseOpenWorkflowVersion(ctx, store.CloseOpenWorkflowVersionParams{
		ProcessKey: row.TargetKey, CompanyKey: text(companyKey), EffectiveFrom: dateArg(from),
	}); err != nil {
		return mapVersionWrite(fmt.Errorf("close open workflow version: %w", err))
	}
	id, err := q.InsertWorkflowVersion(ctx, store.InsertWorkflowVersionParams{
		ProcessKey: row.TargetKey, CompanyID: company, EffectiveFrom: dateArg(from),
	})
	if err != nil {
		return mapVersionWrite(fmt.Errorf("insert workflow version: %w", err))
	}
	for i, st := range payload.Steps {
		if err := q.InsertWorkflowStep(ctx, store.InsertWorkflowStepParams{
			VersionID: id, StepOrder: int32(i + 1), ApproverKind: st.kind(), ApproverPermission: textPtrArg(st.ApproverPermission),
			EscalationPermission: st.EscalationPermission, Condition: optionalText(deref(st.Condition)),
			TimeLimitHours: int32(st.TimeLimitHours), //nolint:gosec // checkWorkflowSteps bounded it to 1..720
		}); err != nil {
			return fmt.Errorf("insert workflow step: %w", err)
		}
	}
	oldSteps, err := json.Marshal(payload.OldSteps)
	if err != nil {
		return fmt.Errorf("marshal old steps: %w", err)
	}
	newSteps, err := json.Marshal(payload.Steps)
	if err != nil {
		return fmt.Errorf("marshal new steps: %w", err)
	}
	return writeHistory(ctx, q, historyEntry{
		targetType: store.SettingsTargetTypeWorkflow, key: row.TargetKey, action: store.SettingsChangeActionCreate, versionID: id,
		level: row.ScopeLevel, scopeKey: target.key(), label: label, oldValue: oldSteps, newValue: newSteps,
		from: dateArg(from), reason: row.Reason, who: who,
	})
}

// ---- Reading workflows ---------------------------------------------------------------------------------

type workflowCurrent = struct {
	EffectiveFrom contract.SettingsDate `json:"effective_from"`
	Id            contract.Guid         `json:"id"`
	StepCount     int                   `json:"step_count"`
}

func currentOf(r store.ListWorkflowProcessesRow) *workflowCurrent {
	if r.CurrentVersionID == "" {
		return nil
	}
	return &workflowCurrent{
		EffectiveFrom: openapi_types.Date{Time: dayOf(r.CurrentFrom.Time)}, Id: r.CurrentVersionID, StepCount: int(r.CurrentStepCount),
	}
}

// workflowListQuery is the validated query of the process list.
type workflowListQuery struct {
	Page, Take int32
	Search     *string
	Echo       contract.QueryEcho
}

// ListWorkflows lists the workflow processes with their current all-companies version.
func (s *Service) ListWorkflows(ctx context.Context, in workflowListQuery) (contract.ResponseSettingsWorkflowList, error) {
	q := store.New(s.pool)
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsWorkflowList{}, err
	}
	rows, err := q.ListWorkflowProcesses(ctx, store.ListWorkflowProcessesParams{
		Today: dateArg(today), Search: textArg(in.Search), RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsWorkflowList{}, fmt.Errorf("list workflow processes: %w", err)
	}
	total, err := q.CountWorkflowProcesses(ctx, textArg(in.Search))
	if err != nil {
		return contract.ResponseSettingsWorkflowList{}, fmt.Errorf("count workflow processes: %w", err)
	}
	items := make([]contract.ResponseSettingsWorkflow, len(rows))
	for i, r := range rows {
		items[i] = contract.ResponseSettingsWorkflow{Key: r.Key, Name: r.Name, CurrentVersion: currentOf(store.ListWorkflowProcessesRow(r)), HasPendingChange: r.HasPendingChange}
	}
	return contract.ResponseSettingsWorkflowList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

// GetWorkflow returns one process with the keys and conditions that its steps may use (BR21).
func (s *Service) GetWorkflow(ctx context.Context, key string) (contract.ResponseSettingsWorkflowDetail, error) {
	q := store.New(s.pool)
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsWorkflowDetail{}, err
	}
	rows, err := q.ListWorkflowProcesses(ctx, store.ListWorkflowProcessesParams{
		Today: dateArg(today), ProcessKey: text(key), RowLimit: 1,
	})
	if err != nil {
		return contract.ResponseSettingsWorkflowDetail{}, fmt.Errorf("list workflow processes: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseSettingsWorkflowDetail{}, notFound("Proses alur tidak ditemukan")
	}
	proc, err := q.GetWorkflowProcess(ctx, key)
	if err != nil {
		return contract.ResponseSettingsWorkflowDetail{}, fmt.Errorf("get workflow process: %w", err)
	}
	r := rows[0]
	out := contract.ResponseSettingsWorkflowDetail{
		Key: r.Key, Name: r.Name, ApproverPermissions: proc.ApproverPermissions, Conditions: proc.Conditions,
		HasPendingChange: r.HasPendingChange, EarliestEffectiveFrom: openapi_types.Date{Time: today.AddDate(0, 0, 1)},
	}
	if cur := currentOf(store.ListWorkflowProcessesRow(r)); cur != nil {
		out.CurrentVersion = cur
	}
	return out, nil
}

func toWorkflowVersion(r store.ListWorkflowVersionsRow) contract.ResponseSettingsWorkflowVersion {
	out := contract.ResponseSettingsWorkflowVersion{
		Id: r.ID, ProcessKey: r.ProcessKey, Status: contract.SettingsVersionStatus(r.Status),
		EffectiveFrom: openapi_types.Date{Time: dayOf(r.EffectiveFrom.Time)}, EffectiveTo: dateOrNil(r.EffectiveTo),
	}
	if r.CompanyID != "" {
		out.Company = &contract.SettingsCompanyRef{Id: r.CompanyID, Code: r.CompanyCode, Name: r.CompanyName}
	}
	if r.MakerID != "" {
		ref := actorRef(r.MakerID, r.MakerName)
		out.CreatedBy = &ref
	}
	return out
}

// workflowVersionQuery is the validated query of the version list.
type workflowVersionQuery struct {
	Page, Take int32
	CompanyID  *string
	Echo       contract.QueryEcho
}

func (s *Service) requireProcess(ctx context.Context, q *store.Queries, key string) error {
	if _, err := q.GetWorkflowProcess(ctx, key); isNoRows(err) {
		return notFound("Proses alur tidak ditemukan")
	} else if err != nil {
		return fmt.Errorf("get workflow process: %w", err)
	}
	return nil
}

// ListWorkflowVersions lists the versions of a process: the all-companies ones and those of the
// companies in the scope of the actor (BR26).
func (s *Service) ListWorkflowVersions(ctx context.Context, key string, in workflowVersionQuery) (contract.ResponseSettingsWorkflowVersionList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionList{}, err
	}
	q := store.New(s.pool)
	if err := s.requireProcess(ctx, q, key); err != nil {
		return contract.ResponseSettingsWorkflowVersionList{}, err
	}
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionList{}, err
	}
	rows, err := q.ListWorkflowVersions(ctx, store.ListWorkflowVersionsParams{
		Today: dateArg(today), ProcessKey: key, CompanyID: textArg(in.CompanyID), ScopeAll: scope.all, CompanyIds: scope.ids,
		RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionList{}, fmt.Errorf("list workflow versions: %w", err)
	}
	total, err := q.CountWorkflowVersions(ctx, store.CountWorkflowVersionsParams{
		ProcessKey: key, CompanyID: textArg(in.CompanyID), ScopeAll: scope.all, CompanyIds: scope.ids,
	})
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionList{}, fmt.Errorf("count workflow versions: %w", err)
	}
	items := make([]contract.ResponseSettingsWorkflowVersion, len(rows))
	for i, r := range rows {
		items[i] = toWorkflowVersion(r)
	}
	return contract.ResponseSettingsWorkflowVersionList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

// GetWorkflowVersion returns one version with its steps. A version of a company outside the scope is not found.
func (s *Service) GetWorkflowVersion(ctx context.Context, key, id string) (contract.ResponseSettingsWorkflowVersionDetail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionDetail{}, err
	}
	return s.workflowVersionDetail(ctx, user, key, id)
}

func (s *Service) workflowVersionDetail(ctx context.Context, user auth.User, key, id string) (contract.ResponseSettingsWorkflowVersionDetail, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionDetail{}, err
	}
	q := store.New(s.pool)
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionDetail{}, err
	}
	rows, err := q.ListWorkflowVersions(ctx, store.ListWorkflowVersionsParams{
		Today: dateArg(today), ProcessKey: key, VersionID: text(id), ScopeAll: scope.all, CompanyIds: scope.ids, RowLimit: 1,
	})
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionDetail{}, fmt.Errorf("list workflow versions: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseSettingsWorkflowVersionDetail{}, notFound("Versi alur tidak ditemukan")
	}
	steps, err := q.ListWorkflowSteps(ctx, id)
	if err != nil {
		return contract.ResponseSettingsWorkflowVersionDetail{}, fmt.Errorf("list workflow steps: %w", err)
	}
	head := toWorkflowVersion(rows[0])
	out := contract.ResponseSettingsWorkflowVersionDetail{
		Id: head.Id, ProcessKey: head.ProcessKey, Company: head.Company, CreatedBy: head.CreatedBy, Status: head.Status,
		EffectiveFrom: head.EffectiveFrom, EffectiveTo: head.EffectiveTo, PendingChangeId: head.PendingChangeId,
		Steps: make([]contract.ResponseSettingsWorkflowStep, len(steps)),
	}
	for i, st := range steps {
		kind := contract.WorkflowApproverKind(st.ApproverKind)
		out.Steps[i] = contract.ResponseSettingsWorkflowStep{
			Order: int(st.StepOrder), ApproverKind: &kind, ApproverPermission: textPtr(st.ApproverPermission), EscalationPermission: st.EscalationPermission,
			Condition: textPtr(st.Condition), TimeLimitHours: int(st.TimeLimitHours),
		}
	}
	return out, nil
}
