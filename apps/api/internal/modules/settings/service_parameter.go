package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// parameterListQuery is the validated query of the catalog list.
type parameterListQuery struct {
	Page, Take  int32
	Search      *string
	OwnerModule *string
	Sensitive   *bool
	Echo        contract.QueryEcho
}

// versionListQuery is the validated query of the version list.
type versionListQuery struct {
	Page, Take int32
	ScopeLevel *string
	ScopeID    *string
	Status     *string
	Echo       contract.QueryEcho
}

// historyListQuery is the validated query of the history list.
type historyListQuery struct {
	Page, Take int32
	TargetType *string
	TargetKey  *string
	Echo       contract.QueryEcho
}

// scopeTargetQuery is the validated query of the scope target list.
type scopeTargetQuery struct {
	Page, Take int32
	Level      string
	Search     *string
	Echo       contract.QueryEcho
}

// impactInput is the query of the impact preview.
type impactInput struct {
	ScopeLevel string
	ScopeID    *string
	From       string
	VersionID  *string
}

func toParameter(r store.ListParametersRow) (contract.ResponseSettingsParameter, error) {
	limits := contract.SettingsLimits{}
	if len(r.Limits) > 0 {
		if err := json.Unmarshal(r.Limits, &limits); err != nil {
			return contract.ResponseSettingsParameter{}, fmt.Errorf("limits of %q: %w", r.Key, err)
		}
	}
	levels := make([]contract.SettingsScopeLevel, len(r.ScopeLevels))
	for i, l := range r.ScopeLevels {
		levels[i] = contract.SettingsScopeLevel(l)
	}
	return contract.ResponseSettingsParameter{
		Key: r.Key, Name: r.Name, Description: textPtr(r.Description), OwnerModule: r.OwnerModule,
		ValueType: contract.SettingsValueType(r.ValueType), Unit: textPtr(r.Unit), Limits: limits,
		Sensitive: r.Sensitive, ScopeLevels: levels,
	}, nil
}

// ListParameters lists the catalog (BR1). It is read-only: no route writes the catalog (BR2).
func (s *Service) ListParameters(ctx context.Context, in parameterListQuery) (contract.ResponseSettingsParameterList, error) {
	q := store.New(s.pool)
	rows, err := q.ListParameters(ctx, store.ListParametersParams{
		Search: textArg(in.Search), OwnerModule: textArg(in.OwnerModule), Sensitive: boolArg(in.Sensitive),
		RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsParameterList{}, fmt.Errorf("list parameters: %w", err)
	}
	total, err := q.CountParameters(ctx, store.CountParametersParams{
		Search: textArg(in.Search), OwnerModule: textArg(in.OwnerModule), Sensitive: boolArg(in.Sensitive),
	})
	if err != nil {
		return contract.ResponseSettingsParameterList{}, fmt.Errorf("count parameters: %w", err)
	}
	items := make([]contract.ResponseSettingsParameter, len(rows))
	for i, row := range rows {
		if items[i], err = toParameter(row); err != nil {
			return contract.ResponseSettingsParameterList{}, err
		}
	}
	return contract.ResponseSettingsParameterList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

// GetParameter reads one entry with its schema and the earliest start date of a new version (BR9).
func (s *Service) GetParameter(ctx context.Context, key string) (contract.ResponseSettingsParameterDetail, error) {
	q := store.New(s.pool)
	p, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return contract.ResponseSettingsParameterDetail{}, err
	}
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsParameterDetail{}, err
	}
	base, err := toParameter(store.ListParametersRow{
		Key: p.Key, OwnerModule: p.OwnerModule, Name: p.Name, Description: p.Description, ValueType: p.ValueType,
		Unit: p.Unit, Limits: p.Limits, Sensitive: p.Sensitive, ScopeLevels: p.ScopeLevels,
	})
	if err != nil {
		return contract.ResponseSettingsParameterDetail{}, err
	}
	schema := map[string]any{}
	if err := json.Unmarshal(p.ValueSchema, &schema); err != nil {
		return contract.ResponseSettingsParameterDetail{}, fmt.Errorf("value schema of %q: %w", key, err)
	}
	return contract.ResponseSettingsParameterDetail{
		Key: base.Key, Name: base.Name, Description: base.Description, OwnerModule: base.OwnerModule, ValueType: base.ValueType,
		Unit: base.Unit, Limits: base.Limits, Sensitive: base.Sensitive, ScopeLevels: base.ScopeLevels,
		ValueSchema:           schema,
		EarliestEffectiveFrom: openapi_types.Date{Time: today.AddDate(0, 0, 1)},
	}, nil
}

// ListVersions lists the versions of one entry. A version at the company or location scope of another
// company is left out (BR26); a version at a scope not bound to one company is shown to every reader.
func (s *Service) ListVersions(ctx context.Context, key string, in versionListQuery) (contract.ResponseSettingsVersionList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsVersionList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsVersionList{}, err
	}
	q := store.New(s.pool)
	if _, err := s.loadParameter(ctx, q, key); err != nil {
		return contract.ResponseSettingsVersionList{}, err
	}
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return contract.ResponseSettingsVersionList{}, err
	}
	var level store.NullSettingsScopeLevel
	if in.ScopeLevel != nil {
		level = store.NullSettingsScopeLevel{SettingsScopeLevel: store.SettingsScopeLevel(*in.ScopeLevel), Valid: true}
	}
	rows, err := q.ListVersions(ctx, store.ListVersionsParams{
		ParameterKey: key, ScopeLevel: level, ScopeID: textArg(in.ScopeID), Status: textArg(in.Status), Today: dateArg(today),
		ScopeAll: scope.all, CompanyIds: scope.ids, RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsVersionList{}, fmt.Errorf("list versions: %w", err)
	}
	total, err := q.CountVersions(ctx, store.CountVersionsParams{
		ParameterKey: key, ScopeLevel: level, ScopeID: textArg(in.ScopeID), Status: textArg(in.Status), Today: dateArg(today),
		ScopeAll: scope.all, CompanyIds: scope.ids,
	})
	if err != nil {
		return contract.ResponseSettingsVersionList{}, fmt.Errorf("count versions: %w", err)
	}
	items := make([]contract.ResponseSettingsVersion, len(rows))
	for i, row := range rows {
		items[i] = toVersion(row)
	}
	return contract.ResponseSettingsVersionList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

func rawOrNil(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return json.RawMessage(b)
}

func toHistory(r store.ListHistoryRow) contract.ResponseSettingsHistory {
	out := contract.ResponseSettingsHistory{
		Id: r.ID, ChangeId: textPtr(r.ChangeID), TargetType: contract.SettingsTargetType(r.TargetType), TargetKey: r.TargetKey,
		VersionId: textPtr(r.VersionID), Action: contract.SettingsChangeAction(r.Action),
		Scope:    contract.SettingsScope{Level: contract.SettingsScopeLevel(r.ScopeLevel), Name: r.ScopeLabel},
		OldValue: rawOrNil(r.OldValue), NewValue: rawOrNil(r.NewValue),
		EffectiveFrom: dateOrNil(r.EffectiveFrom), EffectiveTo: dateOrNil(r.EffectiveTo), Reason: r.Reason,
		Maker:     contract.SettingsHistoryActor{Id: r.MakerID, Name: r.MakerName, Email: r.MakerEmail},
		CreatedAt: jsontime.Time(r.CreatedAt.Time),
	}
	if r.ScopeID != "" {
		id := r.ScopeID
		out.Scope.Id = &id
	}
	if r.CompanyName != "" {
		name := r.CompanyName
		out.Scope.CompanyName = &name
	}
	if r.CheckerID.Valid {
		out.Checker = &contract.SettingsHistoryActor{Id: r.CheckerID.String, Name: r.CheckerName, Email: r.CheckerEmail.String}
		decided := jsontime.Time(r.CreatedAt.Time)
		out.DecidedAt = &decided
	}
	return out
}

// ListHistory lists the change history, newest first (BR19). No other call touches a history row (BR20).
func (s *Service) ListHistory(ctx context.Context, in historyListQuery) (contract.ResponseSettingsHistoryList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsHistoryList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsHistoryList{}, err
	}
	var targetType store.NullSettingsTargetType
	if in.TargetType != nil {
		targetType = store.NullSettingsTargetType{SettingsTargetType: store.SettingsTargetType(*in.TargetType), Valid: true}
	}
	q := store.New(s.pool)
	rows, err := q.ListHistory(ctx, store.ListHistoryParams{
		TargetType: targetType, TargetKey: textArg(in.TargetKey), ScopeAll: scope.all, CompanyIds: scope.ids,
		RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsHistoryList{}, fmt.Errorf("list history: %w", err)
	}
	total, err := q.CountHistory(ctx, store.CountHistoryParams{
		TargetType: targetType, TargetKey: textArg(in.TargetKey), ScopeAll: scope.all, CompanyIds: scope.ids,
	})
	if err != nil {
		return contract.ResponseSettingsHistoryList{}, fmt.Errorf("count history: %w", err)
	}
	items := make([]contract.ResponseSettingsHistory, len(rows))
	for i, row := range rows {
		items[i] = toHistory(row)
	}
	return contract.ResponseSettingsHistoryList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

// ListScopeTargets lists the targets of one scope level (BR26). The `global` level has no target and
// answers 422. An employee follows the company scope of the actor, as a location does.
func (s *Service) ListScopeTargets(ctx context.Context, in scopeTargetQuery) (contract.ResponseSettingsScopeTargetList, error) {
	switch store.SettingsScopeLevel(in.Level) {
	case store.SettingsScopeLevelCompany, store.SettingsScopeLevelLocation, store.SettingsScopeLevelDivision,
		store.SettingsScopeLevelPosition, store.SettingsScopeLevelEmployeeType,
		store.SettingsScopeLevelLeaveType, store.SettingsScopeLevelEmployee:
	default:
		return contract.ResponseSettingsScopeTargetList{}, invalid("invalid_value", "Tingkat cakupan ini tidak memiliki target", "level")
	}
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsScopeTargetList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsScopeTargetList{}, err
	}
	q := store.New(s.pool)
	rows, err := q.ListScopeTargets(ctx, store.ListScopeTargetsParams{
		Level: in.Level, ScopeAll: scope.all, CompanyIds: scope.ids, Search: textArg(in.Search),
		RowLimit: in.Take, RowOffset: offsetOf(in.Page, in.Take),
	})
	if err != nil {
		return contract.ResponseSettingsScopeTargetList{}, fmt.Errorf("list scope targets: %w", err)
	}
	total, err := q.CountScopeTargets(ctx, store.CountScopeTargetsParams{
		Level: in.Level, ScopeAll: scope.all, CompanyIds: scope.ids, Search: textArg(in.Search),
	})
	if err != nil {
		return contract.ResponseSettingsScopeTargetList{}, fmt.Errorf("count scope targets: %w", err)
	}
	items := make([]contract.ResponseSettingsScopeTarget, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseSettingsScopeTarget{Id: row.ID, Name: row.Name, CompanyName: textPtr(row.CompanyName)}
	}
	return contract.ResponseSettingsScopeTargetList{Items: items, Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo}, nil
}

type impactVersion = struct {
	Change        contract.ResponseSettingsImpactAffectedVersionsChange `json:"change"`
	EffectiveFrom contract.SettingsDate                                 `json:"effective_from"`
	EffectiveTo   *contract.SettingsDate                                `json:"effective_to"`
	Value         contract.SettingsValue                                `json:"value"`
	VersionId     contract.Guid                                         `json:"version_id"`
}

// Impact previews a change before submit (BR33): the versions that it ends or replaces and, for a
// division or position scope, the number of accounts in the scope. A location or company scope has no
// count: it needs the Employee record module (Q25, AC40). The same scope rules as a write apply.
func (s *Service) Impact(ctx context.Context, key string, in impactInput) (contract.ResponseSettingsImpact, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	level, err := checkLevel(param, in.ScopeLevel, in.ScopeID)
	if err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	if err := requireWriteScope(user, level); err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	target, err := s.resolveTarget(ctx, q, scope, level, in.ScopeID)
	if err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return contract.ResponseSettingsImpact{}, err
	}
	return s.impactOf(ctx, q, scope, key, level, target, from, in.VersionID)
}

// impactOf computes the impact preview of a change at one scope. A pending change stores it as a
// snapshot at submit, so the checker sees what the maker saw (BR33).
func (s *Service) impactOf(ctx context.Context, q *store.Queries, scope companyScope, key string,
	level store.SettingsScopeLevel, target scopeTarget, from time.Time, versionID *string) (contract.ResponseSettingsImpact, error) {
	out := contract.ResponseSettingsImpact{AffectedVersions: []impactVersion{}}
	switch level {
	case store.SettingsScopeLevelDivision:
		n, err := q.CountAccountsInDivision(ctx, target.id)
		if err != nil {
			return contract.ResponseSettingsImpact{}, fmt.Errorf("count accounts in division: %w", err)
		}
		count := int(n)
		out.AccountCount = &count
	case store.SettingsScopeLevelPosition:
		n, err := q.CountAccountsWithPosition(ctx, target.id)
		if err != nil {
			return contract.ResponseSettingsImpact{}, fmt.Errorf("count accounts with position: %w", err)
		}
		count := int(n)
		out.AccountCount = &count
	case store.SettingsScopeLevelCompany, store.SettingsScopeLevelLocation, store.SettingsScopeLevelEmployeeType:
		count, err := s.countEmployees(ctx, q, level, target.id)
		if err != nil {
			return contract.ResponseSettingsImpact{}, err
		}
		out.EmployeeCount = &count
	}

	if versionID != nil {
		head, err := s.versionHead(ctx, q, scope, key, *versionID)
		if err != nil {
			return contract.ResponseSettingsImpact{}, err
		}
		if head.ScopeKey.String != target.key() {
			return contract.ResponseSettingsImpact{}, notFound("Versi tidak ditemukan")
		}
		out.AffectedVersions = append(out.AffectedVersions, affected(head.ID, head.Value, head.EffectiveFrom, head.EffectiveTo, "replaced"))
		return out, nil
	}
	open, err := q.ListLiveOpenVersions(ctx, store.ListLiveOpenVersionsParams{
		ParameterKey: key, ScopeKey: text(target.key()), EffectiveFrom: dateArg(from),
	})
	if err != nil {
		return contract.ResponseSettingsImpact{}, fmt.Errorf("list live open versions: %w", err)
	}
	for _, v := range open {
		out.AffectedVersions = append(out.AffectedVersions, affected(v.ID, v.Value, v.EffectiveFrom, v.EffectiveTo, "ended"))
	}
	return out, nil
}

// countEmployees counts the employees in a company, at a location, or of an employee type. A location and
// an employee type read the effective assignment on the business date (organization BR26). A CANCELLED
// employee is not counted (employee BR1). The preview shows the number of today, not of the start date:
// the placement of a later date is not known yet.
func (s *Service) countEmployees(ctx context.Context, q *store.Queries, level store.SettingsScopeLevel, id string) (int, error) {
	var n int32
	var err error
	switch level {
	case store.SettingsScopeLevelCompany:
		n, err = q.CountEmployeesInCompany(ctx, id)
	default:
		var today time.Time
		if today, err = s.businessToday(ctx, q); err != nil {
			return 0, err
		}
		if level == store.SettingsScopeLevelLocation {
			n, err = q.CountEmployeesAtLocation(ctx, store.CountEmployeesAtLocationParams{LocationID: id, BusinessDate: dateArg(today)})
		} else {
			n, err = q.CountEmployeesOfType(ctx, store.CountEmployeesOfTypeParams{EmployeeTypeID: id, BusinessDate: dateArg(today)})
		}
	}
	if err != nil {
		return 0, fmt.Errorf("count employees at %s: %w", level, err)
	}
	return int(n), nil
}

func affected(id string, value []byte, from, to pgtype.Date, change string) impactVersion {
	return impactVersion{
		Change: contract.ResponseSettingsImpactAffectedVersionsChange(change), VersionId: id,
		EffectiveFrom: openapi_types.Date{Time: dayOf(from.Time)}, EffectiveTo: dateOrNil(to), Value: json.RawMessage(value),
	}
}
