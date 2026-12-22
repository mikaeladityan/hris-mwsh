package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// workflowLockNamespace is the first key of the lock on a workflow process (D14). The scope lock of a
// parameter uses 7_303_002; this is the next free number of the module.
const workflowLockNamespace int32 = 7_303_003

// onePendingPerScope is the partial unique index of data.md: one open change per target and scope.
const onePendingPerScope = "settings_changes_one_pending_per_scope"

// Decisions that a notification names.
const (
	decisionApproved = "disetujui"
	decisionRejected = "ditolak"
	decisionExpired  = "kedaluwarsa"
)

// workflowStepPayload is one step of a workflow version inside a change payload.
type workflowStepPayload struct {
	ApproverPermission   string  `json:"approver_permission"`
	EscalationPermission string  `json:"escalation_permission"`
	Condition            *string `json:"condition"`
	TimeLimitHours       int     `json:"time_limit_hours"`
}

// changePayload is what a change holds until its approval: the proposed value or steps, and the
// value or steps that it replaces (the checker sees both).
type changePayload struct {
	Value    json.RawMessage       `json:"value,omitempty"`
	OldValue json.RawMessage       `json:"old_value,omitempty"`
	Steps    []workflowStepPayload `json:"steps,omitempty"`
	OldSteps []workflowStepPayload `json:"old_steps,omitempty"`
}

// prepared is the part of a change that the target computes under its lock.
type prepared struct {
	impact   contract.ResponseSettingsImpact
	oldValue json.RawMessage
	oldSteps []workflowStepPayload
}

// newChange is a change before it is stored. `lockKey` is the first lock of every writer of the target
// (D14). `prepare` runs under that lock: it checks the dates of the target and reads what the change
// replaces.
type newChange struct {
	targetType       store.SettingsTargetType
	targetKey        string
	subject          string
	targetVersionID  string
	action           store.SettingsChangeAction
	scope            scopeTarget
	governingCompany string
	from             time.Time
	reason           string
	payload          changePayload
	lockNamespace    int32
	lockKey          string
	prepare          func(ctx context.Context, q *store.Queries, today time.Time) (prepared, error)
}

func changeLink(id string) string { return "/system-settings/approvals/" + id }

// stepPlan is one step of a change as it is stored at submit.
type stepPlan struct {
	row     store.ListWorkflowStepsRow
	skipped bool
}

// changeFacts is what a step condition may look at.
type changeFacts struct {
	targetType store.SettingsTargetType
	targetKey  string
	level      store.SettingsScopeLevel
}

// changeConditions holds the step conditions by name (BR21). A process lists the names it allows in
// `workflow_processes.conditions`. The settings approval process allows none, so no entry exists yet.
// A name that this registry does not know never skips its step: the stricter reading.
var changeConditions = map[string]func(changeFacts) bool{}

func conditionHolds(name pgtype.Text, facts changeFacts) bool {
	if !name.Valid {
		return true
	}
	if fn, ok := changeConditions[name.String]; ok {
		return fn(facts)
	}
	return true
}

// planSteps copies the steps of the workflow version and skips the steps whose condition is false (BR21).
// A change keeps at least one step.
func planSteps(rows []store.ListWorkflowStepsRow, facts changeFacts) ([]stepPlan, error) {
	plan := make([]stepPlan, len(rows))
	live := 0
	for i, row := range rows {
		skipped := !conditionHolds(row.Condition, facts)
		plan[i] = stepPlan{row: row, skipped: skipped}
		if !skipped {
			live++
		}
	}
	if live == 0 {
		return nil, invalid("invalid_value", "Alur persetujuan tidak memiliki langkah yang berlaku untuk perubahan ini", "steps")
	}
	return plan, nil
}

// subjectText is the text that the notifications name the change by.
func subjectText(nc newChange) string { return nc.subject }

// renderTemplate replaces each `{name}` by its value. A name that the vars do not hold stays as it is.
func renderTemplate(text string, vars map[string]string) string {
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// notifyTemplate writes one notification per account from the template version that is effective on
// the date (BR25). A missing template version is an error: the catalog sync seeds one per key.
func (s *Service) notifyTemplate(ctx context.Context, tx pgx.Tx, q *store.Queries, key string, accountIDs []string,
	vars map[string]string, link string, today time.Time) error {
	if len(accountIDs) == 0 {
		return nil
	}
	tpl, err := effectiveTemplate(ctx, q, key, today)
	if err != nil {
		return err
	}
	title := truncateRunes(renderTemplate(tpl.Title, vars), 200)
	return notify.Insert(ctx, tx, accountIDs, title, renderTemplate(tpl.Body, vars), link)
}

// effectiveTemplate loads the notification template text that is in force on the business day.
func effectiveTemplate(ctx context.Context, q *store.Queries, key string, today time.Time) (store.GetEffectiveTemplateVersionRow, error) {
	tpl, err := q.GetEffectiveTemplateVersion(ctx, store.GetEffectiveTemplateVersionParams{TemplateKey: key, OnDate: dateArg(today)})
	if isNoRows(err) {
		return tpl, fmt.Errorf("notify: template %q has no effective version", key)
	}
	if err != nil {
		return tpl, fmt.Errorf("notify: get template %q: %w", key, err)
	}
	return tpl, nil
}

// notifyHolders tells the holders of a step that a change waits for them (BR25). The maker is left out.
func (s *Service) notifyHolders(ctx context.Context, tx pgx.Tx, q *store.Queries, changeID, makerID, company, permission, subject string, today time.Time) error {
	ids, err := q.ListStepHolders(ctx, store.ListStepHoldersParams{
		ExcludeID: makerID, Permission: permission, AllKey: rbac.CompanyAccessAll, CompanyID: optionalText(company),
	})
	if err != nil {
		return fmt.Errorf("list step holders: %w", err)
	}
	name, err := q.GetAccountName(ctx, makerID)
	if err != nil {
		return fmt.Errorf("get maker name: %w", err)
	}
	return s.notifyTemplate(ctx, tx, q, TemplateChangePending, ids,
		map[string]string{"maker_name": name, "subject": subject}, changeLink(changeID), today)
}

// notifyMaker tells the maker the outcome of the change (BR25).
func (s *Service) notifyMaker(ctx context.Context, tx pgx.Tx, q *store.Queries, row store.ListChangesRow, checkerName, decision string, today time.Time) error {
	return s.notifyTemplate(ctx, tx, q, TemplateChangeDecided, []string{row.MakerID},
		map[string]string{"checker_name": checkerName, "subject": row.TargetName, "decision": decision}, changeLink(row.ID), today)
}

// workflowFor returns the workflow version that governs a change of the company, and its steps (BR22).
func (s *Service) workflowFor(ctx context.Context, q *store.Queries, company string, today time.Time) (string, []store.ListWorkflowStepsRow, error) {
	version, err := q.GetEffectiveWorkflowVersion(ctx, store.GetEffectiveWorkflowVersionParams{
		ProcessKey: ProcessChangeApproval, OnDate: dateArg(today), CompanyID: optionalText(company),
	})
	if isNoRows(err) {
		return "", nil, conflict("Alur persetujuan belum tersedia untuk tanggal ini")
	}
	if err != nil {
		return "", nil, fmt.Errorf("get effective workflow version: %w", err)
	}
	steps, err := q.ListWorkflowSteps(ctx, version.ID)
	if err != nil {
		return "", nil, fmt.Errorf("list workflow steps: %w", err)
	}
	if len(steps) == 0 {
		return "", nil, conflict("Alur persetujuan tidak memiliki langkah")
	}
	return version.ID, steps, nil
}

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
		company, location, division, position, employeeType := nc.scope.params()
		id, err := q.InsertChange(ctx, store.InsertChangeParams{
			TargetType: nc.targetType, TargetKey: nc.targetKey, TargetVersionID: optionalText(nc.targetVersionID),
			Action: nc.action, ScopeLevel: nc.scope.level, CompanyID: company, LocationID: location, DivisionID: division,
			PositionID: position, EmployeeTypeID: employeeType, EffectiveFrom: dateArg(nc.from), WorkflowVersionID: workflowID,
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
				ChangeID: id, StepOrder: p.row.StepOrder, ApproverPermission: p.row.ApproverPermission,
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
		if err := s.logActivity(ctx, tx, activity.Create, `Perubahan "`+nc.targetKey+`" diajukan untuk persetujuan`); err != nil {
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
	return s.notifyHolders(ctx, tx, q, changeID, makerID, company, step.ApproverPermission, subject, today)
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

// ---- Reading changes ----------------------------------------------------------------------------------

// listChangesParams builds the parameters that every read of a change shares.
func listChangesParams(user auth.User, scope companyScope) store.ListChangesParams {
	perms := user.Perms
	if perms == nil {
		perms = []string{}
	}
	return store.ListChangesParams{
		UserID: user.ID, IsSystem: user.IsSystem, Perms: perms, ScopeAll: scope.all, CompanyIds: scope.ids,
		RowLimit: 1, RowOffset: 0,
	}
}

// loadChangeRow reads one change; a change at a company outside the scope of the actor is not found (BR26, AC46).
func (s *Service) loadChangeRow(ctx context.Context, q *store.Queries, scope companyScope, user auth.User, id string) (store.ListChangesRow, error) {
	params := listChangesParams(user, scope)
	params.ChangeID = text(id)
	rows, err := q.ListChanges(ctx, params)
	if err != nil {
		return store.ListChangesRow{}, fmt.Errorf("list changes: %w", err)
	}
	if len(rows) == 0 {
		return store.ListChangesRow{}, notFound("Perubahan tidak ditemukan")
	}
	return rows[0], nil
}

func actorRef(id, name string) contract.SettingsActorRef {
	return contract.SettingsActorRef{Id: id, Name: name}
}

func tsOrNil(t pgtype.Timestamptz) *jsontime.Time {
	if !t.Valid {
		return nil
	}
	v := jsontime.Time(t.Time)
	return &v
}

func scopeOfChange(r store.ListChangesRow) contract.SettingsScope {
	out := contract.SettingsScope{Level: contract.SettingsScopeLevel(r.ScopeLevel), Name: r.ScopeName}
	if r.ScopeID != "" {
		id := r.ScopeID
		out.Id = &id
	}
	if r.CompanyName != "" {
		name := r.CompanyName
		out.CompanyName = &name
	}
	return out
}

func toChange(r store.ListChangesRow) contract.ResponseSettingsChange {
	return contract.ResponseSettingsChange{
		Id: r.ID, TargetType: contract.SettingsTargetType(r.TargetType), TargetKey: r.TargetKey, TargetName: r.TargetName,
		Action: contract.SettingsChangeAction(r.Action), Status: contract.SettingsChangeStatus(r.Status),
		Scope: scopeOfChange(r), EffectiveFrom: openapi_types.Date{Time: dayOf(r.EffectiveFrom.Time)},
		CurrentStep: int(r.CurrentStep), StepCount: int(r.StepCount), StepDueAt: tsOrNil(r.StepDueAt),
		Maker: actorRef(r.MakerID, r.MakerName), SubmittedAt: jsontime.Time(r.SubmittedAt.Time), DecidedAt: tsOrNil(r.DecidedAt),
	}
}

func (s *Service) loadChangeResponse(ctx context.Context, q *store.Queries, scope companyScope, user auth.User, id string) (contract.ResponseSettingsChange, error) {
	row, err := s.loadChangeRow(ctx, q, scope, user, id)
	if err != nil {
		return contract.ResponseSettingsChange{}, err
	}
	return toChange(row), nil
}

// canDecide reports whether the user may decide the current step (BR15, BR37, ADR 0035). The API
// checks it again on every decision.
func canDecide(user auth.User, scope companyScope, row store.ListChangesRow, step store.ListChangeStepsRow) bool {
	if user.Act != nil || row.Status != store.SettingsChangeStatusPending || step.Status != store.SettingsStepStatusWaiting {
		return false
	}
	return row.MakerID != user.ID && holdsStep(user, scope, row.RowCompanyID, step)
}

// holdsStep applies the approver rule of a step: the key of the step (after the time limit, the escalation
// key too) and the company in scope. A change at a scope not bound to one company also needs
// `company:access:all`.
func holdsStep(user auth.User, scope companyScope, companyID string, step store.ListChangeStepsRow) bool {
	allowed := rbac.HasPerm(user, step.ApproverPermission) || (step.EscalatedAt.Valid && rbac.HasPerm(user, step.EscalationPermission))
	if !allowed {
		return false
	}
	if companyID == "" {
		return rbac.HasPerm(user, rbac.CompanyAccessAll)
	}
	return scope.all || slices.Contains(scope.ids, companyID)
}

func workflowStepValues(steps []workflowStepPayload) []contract.ResponseSettingsWorkflowStep {
	out := make([]contract.ResponseSettingsWorkflowStep, len(steps))
	for i, st := range steps {
		out[i] = contract.ResponseSettingsWorkflowStep{
			Order: i + 1, ApproverPermission: st.ApproverPermission, EscalationPermission: st.EscalationPermission,
			Condition: st.Condition, TimeLimitHours: st.TimeLimitHours,
		}
	}
	return out
}

// proposed returns the new and the old value of a change for the detail view.
func proposed(r store.ListChangesRow, payload changePayload) (newValue, oldValue any) {
	if r.TargetType == store.SettingsTargetTypeWorkflow {
		if len(payload.OldSteps) > 0 {
			oldValue = workflowStepValues(payload.OldSteps)
		}
		return workflowStepValues(payload.Steps), oldValue
	}
	if len(payload.OldValue) > 0 {
		oldValue = payload.OldValue
	}
	if len(payload.Value) > 0 {
		newValue = payload.Value
	}
	return newValue, oldValue
}

func toStep(st store.ListChangeStepsRow) contract.ResponseSettingsChangeStep {
	out := contract.ResponseSettingsChangeStep{
		Order: int(st.StepOrder), ApproverPermission: st.ApproverPermission, EscalationPermission: st.EscalationPermission,
		Condition: textPtr(st.Condition), TimeLimitHours: int(st.TimeLimitHours), Status: contract.SettingsStepStatus(st.Status),
		DecidedAt: tsOrNil(st.DecidedAt), DueAt: tsOrNil(st.DueAt), Note: textPtr(st.Note),
	}
	if st.DecidedBy.Valid {
		ref := actorRef(st.DecidedBy.String, st.DecidedByName)
		out.DecidedBy = &ref
	}
	return out
}

// loadDetail builds the detail view of a change for the user.
func (s *Service) loadDetail(ctx context.Context, q *store.Queries, scope companyScope, user auth.User, id string) (contract.ResponseSettingsChangeDetail, error) {
	row, err := s.loadChangeRow(ctx, q, scope, user, id)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	return s.detailOf(ctx, q, scope, user, row)
}

func (s *Service) detailOf(ctx context.Context, q *store.Queries, scope companyScope, user auth.User, row store.ListChangesRow) (contract.ResponseSettingsChangeDetail, error) {
	steps, err := q.ListChangeSteps(ctx, row.ID)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, fmt.Errorf("list change steps: %w", err)
	}
	var payload changePayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return contract.ResponseSettingsChangeDetail{}, fmt.Errorf("decode payload: %w", err)
	}
	var impact contract.ResponseSettingsImpact
	if err := json.Unmarshal(row.Impact, &impact); err != nil {
		return contract.ResponseSettingsChangeDetail{}, fmt.Errorf("decode impact: %w", err)
	}
	if impact.AffectedVersions == nil {
		impact.AffectedVersions = []impactVersion{}
	}
	head := toChange(row)
	newValue, oldValue := proposed(row, payload)
	out := contract.ResponseSettingsChangeDetail{
		Id: head.Id, TargetType: head.TargetType, TargetKey: head.TargetKey, TargetName: head.TargetName,
		Action: head.Action, Status: head.Status, Scope: head.Scope, EffectiveFrom: head.EffectiveFrom,
		CurrentStep: head.CurrentStep, StepCount: head.StepCount, StepDueAt: head.StepDueAt,
		Maker: head.Maker, SubmittedAt: head.SubmittedAt, DecidedAt: head.DecidedAt,
		Reason: row.Reason, Impact: impact, NewValue: newValue, OldValue: oldValue,
		Steps: make([]contract.ResponseSettingsChangeStep, 0, len(steps)),
	}
	for _, st := range steps {
		if st.Status == store.SettingsStepStatusSkipped {
			continue
		}
		out.Steps = append(out.Steps, toStep(st))
		if st.StepOrder == row.CurrentStep && canDecide(user, scope, row, st) {
			out.CanDecide = true
		}
	}
	return out, nil
}

// changeListQuery is the validated query of the worklist.
type changeListQuery struct {
	Page, Take   int32
	StatusGroup  *string
	AssignedToMe bool
	MadeByMe     bool
	Echo         contract.QueryEcho
}

// ListChanges returns the worklist (BR26). `assigned_to_me` needs `settings:approve` and `made_by_me`
// needs `settings:manage`: a reader with only `settings:read` gets 403 for those filters.
func (s *Service) ListChanges(ctx context.Context, in changeListQuery) (contract.ResponseSettingsChangeList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsChangeList{}, err
	}
	if in.AssignedToMe && !rbac.HasPerm(user, rbac.SettingsApprove) {
		return contract.ResponseSettingsChangeList{}, httpx.Forbidden("Filter ini memerlukan hak persetujuan", "")
	}
	if in.MadeByMe && !rbac.HasPerm(user, rbac.SettingsManage) {
		return contract.ResponseSettingsChangeList{}, httpx.Forbidden("Filter ini memerlukan hak pengelolaan", "")
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsChangeList{}, err
	}
	q := store.New(s.pool)
	params := listChangesParams(user, scope)
	params.StatusGroup = textArg(in.StatusGroup)
	if in.AssignedToMe {
		params.AssignedToMe = pgtype.Bool{Bool: true, Valid: true}
	}
	if in.MadeByMe {
		params.MadeByMe = pgtype.Bool{Bool: true, Valid: true}
	}
	params.RowLimit, params.RowOffset = in.Take, offsetOf(in.Page, in.Take)
	rows, err := q.ListChanges(ctx, params)
	if err != nil {
		return contract.ResponseSettingsChangeList{}, fmt.Errorf("list changes: %w", err)
	}
	total, err := q.CountChanges(ctx, store.CountChangesParams{
		StatusGroup: params.StatusGroup, MadeByMe: params.MadeByMe, UserID: user.ID, AssignedToMe: params.AssignedToMe,
		ScopeAll: scope.all, CompanyIds: scope.ids, IsSystem: user.IsSystem, Perms: params.Perms,
	})
	if err != nil {
		return contract.ResponseSettingsChangeList{}, fmt.Errorf("count changes: %w", err)
	}
	items := make([]contract.ResponseSettingsChange, len(rows))
	for i, row := range rows {
		items[i] = toChange(row)
	}
	return contract.ResponseSettingsChangeList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

// GetChange returns one change with its steps (BR26: 404 outside the company scope).
func (s *Service) GetChange(ctx context.Context, id string) (contract.ResponseSettingsChangeDetail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	return s.loadDetail(ctx, store.New(s.pool), scope, user, id)
}

// ---- Deciding ------------------------------------------------------------------------------------------

// decideInput is the body of an approve or a reject. The password never enters the request hash.
type decideInput struct {
	Password       *string
	Note           *string
	IdempotencyKey string
}

func errActAsBlocked() *httpx.AppError {
	return httpx.Forbidden("Aksi ini tidak tersedia saat act-as", "ACT_AS_BLOCKED")
}

func errChangeExpired() *httpx.AppError {
	return httpx.Conflict("Tanggal mulai perubahan sudah berjalan; perubahan kedaluwarsa", "CHANGE_EXPIRED", nil)
}

// Approve approves the current step of a change (BR15 to BR18). The last step applies the change.
func (s *Service) Approve(ctx context.Context, id string, in decideInput) (contract.ResponseSettingsChangeDetail, error) {
	return s.decide(ctx, id, true, in)
}

// Reject rejects a change at its current step (BR15, BR17).
func (s *Service) Reject(ctx context.Context, id string, in decideInput) (contract.ResponseSettingsChangeDetail, error) {
	return s.decide(ctx, id, false, in)
}

func (s *Service) decide(ctx context.Context, id string, approve bool, in decideInput) (contract.ResponseSettingsChangeDetail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	// A decision starts no approval during act-as (BR37). The route guard refuses it first; this is the second line.
	if user.Act != nil {
		return contract.ResponseSettingsChangeDetail{}, errActAsBlocked()
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	operation := "change.reject:" + id
	if approve {
		operation = "change.approve:" + id
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, operation, struct {
		Note *string `json:"note"`
	}{in.Note})
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	q := store.New(s.pool)
	if replay, err := req.peek(ctx, q); err != nil || replay != nil {
		if err != nil {
			return contract.ResponseSettingsChangeDetail{}, err
		}
		return s.loadDetail(ctx, q, scope, user, replay.resultID)
	}

	row, err := s.loadChangeRow(ctx, q, scope, user, id)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	step, err := s.currentStep(ctx, q, row)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	if err := checkDecidable(user, scope, row, step); err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	note, err := cleanNote(in.Note)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	if approve {
		// The password check is slow by design (argon2id); it runs before the transaction and its locks.
		if err := s.checkPassword(ctx, q, user.ID, in.Password); err != nil {
			return contract.ResponseSettingsChangeDetail{}, err
		}
	}

	var out contract.ResponseSettingsChangeDetail
	expired := false
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			out, err = s.loadDetail(ctx, q, scope, user, replay.resultID)
			return err
		}
		checkerName, err := q.GetAccountName(ctx, user.ID)
		if err != nil {
			return fmt.Errorf("get checker name: %w", err)
		}
		today, err := s.businessToday(ctx, q)
		if err != nil {
			return err
		}
		if approve {
			// Lock order (D14): the target lock first, then the change row inside DecideChangeStep.
			if err := s.lockChangeTarget(ctx, q, row); err != nil {
				return err
			}
			if !dayOf(row.EffectiveFrom.Time).After(today) {
				// BR18: the start date began, so the change expires. The expiry commits; the call then answers 409.
				n, err := q.FinishChange(ctx, store.FinishChangeParams{ID: row.ID, Status: store.SettingsChangeStatusExpired})
				if err != nil {
					return fmt.Errorf("expire change: %w", err)
				}
				if n == 0 {
					return conflict("Perubahan sudah diputuskan")
				}
				expired = true
				// S02: the expiry changes state, so it writes the activity log in the same transaction.
				if err := s.logActivity(ctx, tx, activity.Update, `Perubahan "`+row.TargetKey+`" kedaluwarsa saat diputuskan (`+row.ID+`)`); err != nil {
					return err
				}
				return s.notifyMaker(ctx, tx, q, row, "Sistem", decisionExpired, today)
			}
		}
		status := store.SettingsStepStatusApproved
		if !approve {
			status = store.SettingsStepStatusRejected
		}
		n, err := q.DecideChangeStep(ctx, store.DecideChangeStepParams{
			Status: status, DecidedBy: text(user.ID), Note: optionalText(note), ChangeID: row.ID, StepOrder: row.CurrentStep,
		})
		if err != nil {
			return fmt.Errorf("decide change step: %w", err)
		}
		if n == 0 {
			return conflict("Perubahan sudah diputuskan")
		}
		if !approve {
			if err := s.finishChange(ctx, q, row.ID, store.SettingsChangeStatusRejected); err != nil {
				return err
			}
			if err := s.notifyMaker(ctx, tx, q, row, checkerName, decisionRejected, today); err != nil {
				return err
			}
			return s.finishDecision(ctx, tx, q, req, scope, user, row, "ditolak", &out)
		}

		steps, err := q.ListChangeSteps(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("list change steps: %w", err)
		}
		next := slices.IndexFunc(steps, func(st store.ListChangeStepsRow) bool {
			return st.StepOrder > row.CurrentStep && st.Status == store.SettingsStepStatusWaiting
		})
		if next >= 0 {
			nextStep := steps[next]
			n, err := q.AdvanceChange(ctx, store.AdvanceChangeParams{ID: row.ID, CurrentStep: nextStep.StepOrder})
			if err != nil {
				return fmt.Errorf("advance change: %w", err)
			}
			if n == 0 {
				return conflict("Perubahan sudah diputuskan")
			}
			err = s.startStep(ctx, tx, q, row.ID, store.ListWorkflowStepsRow{
				StepOrder: nextStep.StepOrder, ApproverPermission: nextStep.ApproverPermission,
				EscalationPermission: nextStep.EscalationPermission, Condition: nextStep.Condition, TimeLimitHours: nextStep.TimeLimitHours,
			}, row.MakerID, row.RowCompanyID, row.TargetName, today)
			if err != nil {
				return err
			}
			return s.finishDecision(ctx, tx, q, req, scope, user, row, "disetujui pada langkah "+strconv.Itoa(int(row.CurrentStep)), &out)
		}

		who := historyWho{
			makerID: row.MakerID, makerEmail: row.MakerEmail, checkerID: user.ID, checkerEmail: user.Email, changeID: row.ID,
		}
		if err := s.applyChange(ctx, q, row, who); err != nil {
			return err
		}
		if err := s.finishChange(ctx, q, row.ID, store.SettingsChangeStatusApproved); err != nil {
			return err
		}
		if err := s.notifyMaker(ctx, tx, q, row, checkerName, decisionApproved, today); err != nil {
			return err
		}
		return s.finishDecision(ctx, tx, q, req, scope, user, row, "disetujui", &out)
	})
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	if expired {
		return contract.ResponseSettingsChangeDetail{}, errChangeExpired()
	}
	return out, nil
}

// finishDecision stores the idempotent result, writes the activity log, and loads the response.
func (s *Service) finishDecision(ctx context.Context, tx pgx.Tx, q *store.Queries, req request, scope companyScope, user auth.User,
	row store.ListChangesRow, what string, out *contract.ResponseSettingsChangeDetail) error {
	if err := req.finish(ctx, q, resultChange, row.ID); err != nil {
		return err
	}
	if err := s.logActivity(ctx, tx, activity.Update, `Perubahan "`+row.TargetKey+`" `+what); err != nil {
		return err
	}
	detail, err := s.loadDetail(ctx, q, scope, user, row.ID)
	if err != nil {
		return err
	}
	*out = detail
	return nil
}

func (s *Service) finishChange(ctx context.Context, q *store.Queries, id string, status store.SettingsChangeStatus) error {
	n, err := q.FinishChange(ctx, store.FinishChangeParams{ID: id, Status: status})
	if err != nil {
		return fmt.Errorf("finish change: %w", err)
	}
	if n == 0 {
		return conflict("Perubahan sudah diputuskan")
	}
	return nil
}

// currentStep reads the waiting step that a decision targets. A change that is not pending has none.
func (s *Service) currentStep(ctx context.Context, q *store.Queries, row store.ListChangesRow) (store.ListChangeStepsRow, error) {
	if row.Status == store.SettingsChangeStatusExpired {
		return store.ListChangeStepsRow{}, errChangeExpired()
	}
	if row.Status != store.SettingsChangeStatusPending {
		return store.ListChangeStepsRow{}, conflict("Perubahan sudah diputuskan")
	}
	steps, err := q.ListChangeSteps(ctx, row.ID)
	if err != nil {
		return store.ListChangeStepsRow{}, fmt.Errorf("list change steps: %w", err)
	}
	i := slices.IndexFunc(steps, func(st store.ListChangeStepsRow) bool { return st.StepOrder == row.CurrentStep })
	if i < 0 || steps[i].Status != store.SettingsStepStatusWaiting {
		return store.ListChangeStepsRow{}, conflict("Perubahan sudah diputuskan")
	}
	return steps[i], nil
}

// checkDecidable refuses the maker (BR15) and an account that does not hold the step (403).
func checkDecidable(user auth.User, scope companyScope, row store.ListChangesRow, step store.ListChangeStepsRow) error {
	if row.MakerID == user.ID {
		return httpx.Forbidden("Pembuat perubahan tidak dapat memutuskan perubahannya sendiri", "")
	}
	if !holdsStep(user, scope, row.RowCompanyID, step) {
		return httpx.Forbidden("Anda tidak berwenang memutuskan langkah ini", "")
	}
	return nil
}

func cleanNote(raw *string) (string, error) {
	if raw == nil {
		return "", nil
	}
	note := strings.TrimSpace(*raw)
	if utf8.RuneCountInString(note) > 500 {
		return "", invalid("too_big", "Catatan maksimal 500 karakter", "note")
	}
	return note, nil
}

// checkPassword verifies the password of the checker again before an approval (BR16). A wrong password
// answers 401 and the session stays. A missing password is a validation error.
func (s *Service) checkPassword(ctx context.Context, q *store.Queries, accountID string, password *string) error {
	if password == nil || *password == "" {
		return invalid("required", "Kata sandi wajib diisi", "password")
	}
	hash, err := q.GetAccountPassword(ctx, accountID)
	if err != nil {
		return fmt.Errorf("get account password: %w", err)
	}
	valid, _ := auth.VerifyPassword(hash, *password)
	if !valid {
		return httpx.Unauthorized("Kata sandi salah", "")
	}
	return nil
}

// lockChangeTarget takes the target lock of an approval (D14, flow.md → Lock order).
func (s *Service) lockChangeTarget(ctx context.Context, q *store.Queries, row store.ListChangesRow) error {
	switch row.TargetType {
	case store.SettingsTargetTypeParameter:
		target := scopeTarget{level: row.ScopeLevel, id: row.ScopeID}
		return lockScope(ctx, q, scopeLockNamespace, row.TargetKey+"|"+target.key())
	case store.SettingsTargetTypeWorkflow, store.SettingsTargetTypeTemplate:
		return lockScope(ctx, q, workflowLockNamespace, row.TargetKey)
	}
	return fmt.Errorf("lock change target: unknown type %q", row.TargetType)
}

// applyChange makes the change real in the transaction of the last approval (BR14).
func (s *Service) applyChange(ctx context.Context, q *store.Queries, row store.ListChangesRow, who historyWho) error {
	var payload changePayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	switch row.TargetType {
	case store.SettingsTargetTypeParameter:
		from := dayOf(row.EffectiveFrom.Time)
		target := scopeTarget{level: row.ScopeLevel, id: row.ScopeID}
		switch row.Action {
		case store.SettingsChangeActionCreate:
			_, err := s.insertVersion(ctx, q, row.TargetKey, target, payload.Value, from, row.Reason, who)
			return err
		case store.SettingsChangeActionCorrect:
			return s.correctVersion(ctx, q, row.TargetKey, row.TargetVersionID.String, payload.Value, from, row.Reason, who)
		case store.SettingsChangeActionCancel:
			return s.cancelVersion(ctx, q, row.TargetKey, row.TargetVersionID.String, row.Reason, who)
		}
	case store.SettingsTargetTypeWorkflow:
		return s.applyWorkflow(ctx, q, row, payload, who)
	case store.SettingsTargetTypeTemplate:
		return s.applyTemplate(ctx, q, row, payload, who)
	}
	return fmt.Errorf("apply change: no applier for %s %s", row.TargetType, row.Action)
}
