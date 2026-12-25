package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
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
// A payload stored before amendment A3 has no kind: it is a PERMISSION step.
type workflowStepPayload struct {
	ApproverKind         string  `json:"approver_kind,omitempty"`
	ApproverPermission   *string `json:"approver_permission"`
	EscalationPermission string  `json:"escalation_permission"`
	Condition            *string `json:"condition"`
	TimeLimitHours       int     `json:"time_limit_hours"`
}

// kind is the approver kind of the step; an empty kind is PERMISSION.
func (p workflowStepPayload) kind() string {
	if p.ApproverKind == "" {
		return string(contract.WorkflowApproverKindPERMISSION)
	}
	return p.ApproverKind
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
	// A nil pusher writes the rows only: the process has no VAPID keys or no River client (BR42).
	return s.pusher.InsertAndPush(ctx, tx, today, accountIDs, title, renderTemplate(tpl.Body, vars), link)
}

// WithPusher sets the pusher that adds a push job to each notification (BR34). It returns the service.
// A nil pusher is valid: the notifications are written and no push work exists.
func (s *Service) WithPusher(p *notify.Pusher) *Service {
	s.pusher = p
	return s
}

// WithCatalog sets the in-code registry that gives the Check hook of a key. It returns the service.
// A nil registry is valid: the value schema is then the only rule.
func (s *Service) WithCatalog(c *platformsettings.Registry) *Service {
	s.catalog = c
	return s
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
		kind := contract.WorkflowApproverKind(st.kind())
		out[i] = contract.ResponseSettingsWorkflowStep{
			Order: i + 1, ApproverKind: &kind, ApproverPermission: st.ApproverPermission, EscalationPermission: st.EscalationPermission,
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
		Order: int(st.StepOrder), ApproverPermission: &st.ApproverPermission, EscalationPermission: st.EscalationPermission,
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
