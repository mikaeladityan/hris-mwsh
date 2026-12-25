package settings

import (
	"bytes"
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
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// scopeLockNamespace is the first key of the parameter scope lock (D14). The request lock of
// idempotency.go uses 7_303_001; this is the next free number.
const scopeLockNamespace int32 = 7_303_002

const (
	pgExclusionViolation = "23P01"
	pgCheckViolation     = "23514"
)

const dateLayout = "2006-01-02"

const reasonMax = 500

// versionInput is the body of a create or a correct. From is `YYYY-MM-DD`. Value follows the schema of
// the entry. The idempotency key is outside the hash (idempotency.go).
type versionInput struct {
	ScopeLevel     string  `json:"scope_level"`
	ScopeID        *string `json:"scope_id"`
	Value          any     `json:"value"`
	From           string  `json:"effective_from"`
	Reason         string  `json:"reason"`
	IdempotencyKey string  `json:"-"`
}

// cancelInput is the body of a cancel.
type cancelInput struct {
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"-"`
}

func (s *Service) loadParameter(ctx context.Context, q *store.Queries, key string) (store.GetParameterRow, error) {
	row, err := q.GetParameter(ctx, key)
	if isNoRows(err) {
		return store.GetParameterRow{}, notFound("Parameter tidak ditemukan")
	}
	if err != nil {
		return store.GetParameterRow{}, fmt.Errorf("get parameter: %w", err)
	}
	return row, nil
}

// versionOutcome is the result of a version write: the version when the entry is not sensitive (201 or
// 200), or the pending change when it is (202, BR14).
type versionOutcome struct {
	Version *contract.ResponseSettingsVersion
	Change  *contract.ResponseSettingsChange
}

// blockActAsSensitive refuses a write that starts an approval during act-as (BR37, AC49).
func blockActAsSensitive(user auth.User, p store.GetParameterRow) error {
	if user.Act != nil && p.Sensitive {
		return httpx.Forbidden("Aksi ini tidak tersedia saat act-as", "ACT_AS_BLOCKED")
	}
	return nil
}

// scopeTarget is the resolved scope of a write: the level and the id of its target.
type scopeTarget struct {
	level store.SettingsScopeLevel
	id    string // "" for the global level
}

// key is the scope key of the table: the generated column `scope_key` has the same form.
func (t scopeTarget) key() string {
	if t.level == store.SettingsScopeLevelGlobal {
		return "global"
	}
	return string(t.level) + ":" + t.id
}

// boundToCompany reports whether a value at the level belongs to one company (flow.md → Scope write rule).
func boundToCompany(level store.SettingsScopeLevel) bool {
	switch level {
	case store.SettingsScopeLevelCompany, store.SettingsScopeLevelLocation, store.SettingsScopeLevelEmployee:
		return true
	}
	return false
}

// checkLevel refuses a level that the entry does not allow and a scope id that does not fit the level (BR4).
func checkLevel(p store.GetParameterRow, level string, scopeID *string) (store.SettingsScopeLevel, error) {
	l := store.SettingsScopeLevel(level)
	if !slices.Contains(p.ScopeLevels, level) {
		return "", invalid("invalid_value", "Tingkat cakupan tidak diizinkan untuk parameter ini", "scope_level")
	}
	switch {
	case l == store.SettingsScopeLevelGlobal && scopeID != nil:
		return "", invalid("invalid_value", "Cakupan global tidak memiliki target", "scope_id")
	case l != store.SettingsScopeLevelGlobal && scopeID == nil:
		return "", invalid("required", "Target cakupan wajib diisi", "scope_id")
	}
	return l, nil
}

// requireWriteScope applies the scope write rule: a value at a scope not bound to one company needs
// `company:access:all` (BR27, AC33, AC44).
func requireWriteScope(user auth.User, level store.SettingsScopeLevel) error {
	if !boundToCompany(level) && !rbac.HasPerm(user, rbac.CompanyAccessAll) {
		return httpx.Forbidden("Hanya pemegang akses semua perusahaan yang dapat mengubah nilai pada cakupan ini", "")
	}
	return nil
}

// resolveTarget finds the target of a scope. A target outside the company scope of the actor, or a
// missing one, answers 404 (BR26, AC32).
func (s *Service) resolveTarget(ctx context.Context, q *store.Queries, scope companyScope, level store.SettingsScopeLevel, scopeID *string) (scopeTarget, error) {
	if level == store.SettingsScopeLevelGlobal {
		return scopeTarget{level: level}, nil
	}
	id := *scopeID
	var err error
	switch level {
	case store.SettingsScopeLevelCompany:
		_, err = q.GetCompany(ctx, store.GetCompanyParams{ID: id, ScopeAll: scope.all, CompanyIds: scope.ids})
	case store.SettingsScopeLevelLocation:
		_, err = q.GetLocation(ctx, store.GetLocationParams{ID: id, ScopeAll: scope.all, CompanyIds: scope.ids})
	case store.SettingsScopeLevelDivision:
		_, err = q.GetDivisionTarget(ctx, id)
	case store.SettingsScopeLevelPosition:
		_, err = q.GetPositionTarget(ctx, id)
	case store.SettingsScopeLevelEmployeeType:
		var item store.ReferenceListItem
		item, err = q.GetReferenceItem(ctx, store.GetReferenceItemParams{Kind: "employee_type", ID: id})
		if err == nil && !item.Active {
			return scopeTarget{}, invalid("invalid_value", "Tipe karyawan tidak aktif", "scope_id")
		}
	case store.SettingsScopeLevelLeaveType:
		// A leave type is an item of the list `leave_type`. It is not bound to one company (delta §2).
		var item store.ReferenceListItem
		item, err = q.GetReferenceItem(ctx, store.GetReferenceItemParams{Kind: "leave_type", ID: id})
		if err == nil && !item.Active {
			return scopeTarget{}, invalid("invalid_value", "Jenis cuti tidak aktif", "scope_id")
		}
	case store.SettingsScopeLevelEmployee:
		// An employee is bound to its company: one outside the access list of the actor is not found (BR26).
		_, err = q.GetEmployeeTarget(ctx, store.GetEmployeeTargetParams{ID: id, ScopeAll: scope.all, CompanyIds: scope.ids})
	default:
		return scopeTarget{}, invalid("invalid_value", "Tingkat cakupan tidak dikenal", "scope_level")
	}
	if isNoRows(err) {
		return scopeTarget{}, notFound("Target cakupan tidak ditemukan")
	}
	if err != nil {
		return scopeTarget{}, fmt.Errorf("resolve scope target: %w", err)
	}
	return scopeTarget{level: level, id: id}, nil
}

func (t scopeTarget) params() (company, location, division, position, employeeType, employee, leaveType pgtype.Text) {
	id := text(t.id)
	switch t.level {
	case store.SettingsScopeLevelLeaveType:
		leaveType = id
	case store.SettingsScopeLevelCompany:
		company = id
	case store.SettingsScopeLevelLocation:
		location = id
	case store.SettingsScopeLevelDivision:
		division = id
	case store.SettingsScopeLevelPosition:
		position = id
	case store.SettingsScopeLevelEmployeeType:
		employeeType = id
	case store.SettingsScopeLevelEmployee:
		employee = id
	}
	return company, location, division, position, employeeType, employee, leaveType
}

// validateValue checks the value against the JSON Schema of the entry (BR3, AB6). The value comes from
// a decoder with UseNumber, so a number keeps its exact text. When the registry holds a Check hook for
// the key, the hook runs after the schema passed; a refusal gives the same 422 on `value`.
func (s *Service) validateValue(key string, schema []byte, value any) error {
	if err := validateSchema(key, schema, value); err != nil {
		return err
	}
	check := s.catalog.CheckFor(key)
	if check == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return invalid("invalid_value", "Nilai tidak sesuai dengan aturan parameter ini", "value")
	}
	if err := check(raw); err != nil {
		return invalid("invalid_value", "Nilai tidak sesuai dengan aturan parameter ini", "value")
	}
	return nil
}

// validateSchema runs the JSON Schema of the entry.
func validateSchema(key string, schema []byte, value any) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return fmt.Errorf("value schema of %q is not JSON: %w", key, err)
	}
	compiler := jsonschema.NewCompiler()
	const resource = "urn:settings:value-schema"
	if err := compiler.AddResource(resource, doc); err != nil {
		return fmt.Errorf("value schema of %q: %w", key, err)
	}
	compiled, err := compiler.Compile(resource)
	if err != nil {
		return fmt.Errorf("value schema of %q does not compile: %w", key, err)
	}
	if err := compiled.Validate(value); err != nil {
		return invalid("invalid_value", "Nilai tidak sesuai dengan aturan parameter ini", "value")
	}
	return nil
}

// cleanReason trims the reason and refuses an empty or over-long one (BR19, AC26).
func cleanReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	switch {
	case reason == "":
		return "", invalid("too_small", "Alasan wajib diisi", "reason")
	case utf8.RuneCountInString(reason) > reasonMax:
		return "", invalid("too_big", "Alasan maksimal 500 karakter", "reason")
	}
	return reason, nil
}

func parseDate(raw, path string) (time.Time, error) {
	t, err := time.Parse(dateLayout, raw)
	if err != nil {
		return time.Time{}, invalid("invalid_date", "Tanggal tidak valid", path)
	}
	return t, nil
}

// dayOf is the calendar date of t as a UTC midnight, the form that every date comparison uses.
func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func dateArg(t time.Time) pgtype.Date { return pgtype.Date{Time: dayOf(t), Valid: true} }

func dateOrNil(d pgtype.Date) *openapi_types.Date {
	if !d.Valid {
		return nil
	}
	return &openapi_types.Date{Time: dayOf(d.Time)}
}

// businessToday is the latest local date over the active locations, each in its own zone; with no
// active location, the date in the business zone of the environment (BR9, flow.md).
func (s *Service) businessToday(ctx context.Context, q *store.Queries) (time.Time, error) {
	now := s.now()
	row, err := q.MaxLocalToday(ctx, pgtype.Timestamptz{Time: now, Valid: true})
	if err != nil {
		return time.Time{}, fmt.Errorf("max local today: %w", err)
	}
	if row.Valid {
		return dayOf(row.Time), nil
	}
	return dayOf(now.In(s.zone)), nil
}

func errDateBegun(today time.Time) *httpx.AppError {
	return invalid("date_begun", "Tanggal mulai sudah berjalan di salah satu lokasi aktif. Pilih tanggal setelah "+today.Format(dateLayout), "effective_from")
}

func errVersionBegun() *httpx.AppError {
	return conflict("Versi sudah berjalan atau dibatalkan dan tidak dapat diubah; ajukan versi baru")
}

// mapVersionWrite turns a constraint error of a version write into a client error. An overlap that the
// service did not resolve is a conflict (BR8); a bad date pair is a validation error.
func mapVersionWrite(err error) error {
	switch db.ErrorCode(err) {
	case pgExclusionViolation:
		return conflict("Periode versi bertumpuk dengan versi lain pada cakupan yang sama")
	case pgCheckViolation:
		return invalid("invalid_date", "Tanggal berakhir harus setelah tanggal mulai", "effective_from")
	}
	return err
}

func toVersion(r store.ListVersionsRow) contract.ResponseSettingsVersion {
	out := contract.ResponseSettingsVersion{
		Id: r.ID, ParameterKey: r.ParameterKey, Value: json.RawMessage(r.Value),
		EffectiveFrom: openapi_types.Date{Time: dayOf(r.EffectiveFrom.Time)}, EffectiveTo: dateOrNil(r.EffectiveTo),
		Status:    contract.SettingsVersionStatus(r.Status),
		CreatedAt: jsontime.Time(r.CreatedAt.Time), UpdatedAt: jsontime.Time(r.UpdatedAt.Time),
		Scope: contract.SettingsScope{Level: contract.SettingsScopeLevel(r.ScopeLevel), Name: r.ScopeName},
	}
	if r.PendingChangeID != "" {
		id := r.PendingChangeID
		out.PendingChangeId = &id
	}
	if r.ScopeID != "" {
		id := r.ScopeID
		out.Scope.Id = &id
	}
	if r.CompanyName != "" {
		name := r.CompanyName
		out.Scope.CompanyName = &name
	}
	if r.MakerID != "" {
		out.CreatedBy = &contract.SettingsActorRef{Id: r.MakerID, Name: r.MakerName}
	}
	return out
}

// loadVersion reads one version of the key, left out when its company is outside the scope (BR26).
func (s *Service) loadVersion(ctx context.Context, q *store.Queries, scope companyScope, key, id string) (store.ListVersionsRow, error) {
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return store.ListVersionsRow{}, err
	}
	rows, err := q.ListVersions(ctx, store.ListVersionsParams{
		ParameterKey: key, VersionID: text(id), Today: dateArg(today),
		ScopeAll: scope.all, CompanyIds: scope.ids, RowLimit: 1, RowOffset: 0,
	})
	if err != nil {
		return store.ListVersionsRow{}, fmt.Errorf("list versions: %w", err)
	}
	if len(rows) == 0 {
		return store.ListVersionsRow{}, pgx.ErrNoRows
	}
	return rows[0], nil
}

// replayOutcome returns the first result of a replayed request, or nil when the key is new. A sensitive
// write stored a change; any other write stored a version.
func (s *Service) replayOutcome(ctx context.Context, q *store.Queries, scope companyScope, user auth.User, req request, key string) (*versionOutcome, error) {
	replay, err := req.peek(ctx, q)
	if err != nil || replay == nil {
		return nil, err
	}
	return s.outcomeOf(ctx, q, scope, user, replay, key)
}

// outcomeOf loads the stored result of a request as a response.
func (s *Service) outcomeOf(ctx context.Context, q *store.Queries, scope companyScope, user auth.User, replay *replayed, key string) (*versionOutcome, error) {
	if replay.resultType == resultChange {
		change, err := s.loadChangeResponse(ctx, q, scope, user, replay.resultID)
		if err != nil {
			return nil, err
		}
		return &versionOutcome{Change: &change}, nil
	}
	row, err := s.loadVersion(ctx, q, scope, key, replay.resultID)
	if isNoRows(err) {
		return nil, errReplayGone()
	}
	if err != nil {
		return nil, err
	}
	out := toVersion(row)
	return &versionOutcome{Version: &out}, nil
}

// historyWho names the accounts of a history row. A direct write has a maker only. An approval names the
// maker of the change and the checker (BR19). During act-as the maker is the target and `actor` is the
// real actor (BR37).
type historyWho struct {
	makerID, makerEmail     string
	checkerID, checkerEmail string
	actorEmail              string
	changeID                string
}

func directWho(user auth.User) historyWho {
	who := historyWho{makerID: user.ID, makerEmail: user.Email}
	if user.Act != nil {
		who.actorEmail = user.Act.Email
	}
	return who
}

// historyEntry is one row of the change history.
type historyEntry struct {
	targetType         store.SettingsTargetType
	key                string
	action             store.SettingsChangeAction
	versionID          string
	level              store.SettingsScopeLevel
	scopeKey, label    string
	oldValue, newValue []byte
	from, to           pgtype.Date
	reason             string
	who                historyWho
}

func optionalText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return text(s)
}

// writeHistory appends the change history row of a write (BR19, BR37).
func writeHistory(ctx context.Context, q *store.Queries, h historyEntry) error {
	err := q.InsertSettingsHistory(ctx, store.InsertSettingsHistoryParams{
		ChangeID: optionalText(h.who.changeID), TargetType: h.targetType, TargetKey: h.key, VersionID: optionalText(h.versionID),
		Action: h.action, ScopeLevel: h.level, ScopeKey: h.scopeKey, ScopeLabel: h.label,
		OldValue: h.oldValue, NewValue: h.newValue, EffectiveFrom: h.from, EffectiveTo: h.to, Reason: h.reason,
		MakerID: h.who.makerID, MakerEmail: h.who.makerEmail,
		CheckerID: optionalText(h.who.checkerID), CheckerEmail: optionalText(h.who.checkerEmail),
		ActorEmail: optionalText(h.who.actorEmail),
	})
	if err != nil {
		return fmt.Errorf("insert settings history: %w", err)
	}
	return nil
}

// allScope is the scope of a writer that the caller already checked: the apply step of an approval.
var allScope = companyScope{all: true, ids: []string{}}

// lockScope takes the first lock of every writer of a version at one scope (D14, flow.md → Lock order).
func lockScope(ctx context.Context, q *store.Queries, namespace int32, lockKey string) error {
	if err := q.LockParameterScope(ctx, store.LockParameterScopeParams{Namespace: namespace, LockKey: lockKey}); err != nil {
		return fmt.Errorf("lock parameter scope: %w", err)
	}
	return nil
}

// insertVersion adds a version at the scope and ends the open-ended one (BR10). The caller holds the
// scope lock. It returns the id of the new version.
func (s *Service) insertVersion(ctx context.Context, q *store.Queries, key string, target scopeTarget, value []byte,
	from time.Time, reason string, who historyWho) (string, error) {
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return "", err
	}
	if !from.After(today) {
		return "", errDateBegun(today)
	}
	if err := lockPair(ctx, q, key); err != nil {
		return "", err
	}
	if _, err := q.CloseOpenVersion(ctx, store.CloseOpenVersionParams{
		ParameterKey: key, ScopeKey: text(target.key()), EffectiveFrom: dateArg(from),
	}); err != nil && !isNoRows(err) {
		return "", mapVersionWrite(fmt.Errorf("close open version: %w", err))
	}
	company, location, division, position, employeeType, employee, leaveType := target.params()
	id, err := q.InsertParameterVersion(ctx, store.InsertParameterVersionParams{
		ParameterKey: key, ScopeLevel: target.level, CompanyID: company, LocationID: location, DivisionID: division,
		PositionID: position, EmployeeTypeID: employeeType, EmployeeID: employee, LeaveTypeID: leaveType,
		Value: value, EffectiveFrom: dateArg(from),
	})
	if err != nil {
		return "", mapVersionWrite(fmt.Errorf("insert version: %w", err))
	}
	if err := checkPair(ctx, q, key, from); err != nil {
		return "", err
	}
	row, err := s.loadVersion(ctx, q, allScope, key, id)
	if err != nil {
		return "", fmt.Errorf("load version: %w", err)
	}
	err = writeHistory(ctx, q, historyEntry{
		targetType: store.SettingsTargetTypeParameter, key: key, action: store.SettingsChangeActionCreate, versionID: id,
		level: target.level, scopeKey: target.key(), label: row.ScopeName, newValue: value,
		from: dateArg(from), reason: reason, who: who,
	})
	return id, err
}

// correctVersion changes the value or the start date of a future version (BR12). The caller holds the
// scope lock. The earlier version shrinks or grows with it so the two never overlap.
func (s *Service) correctVersion(ctx context.Context, q *store.Queries, key, versionID string, value []byte,
	from time.Time, reason string, who historyWho) error {
	current, err := s.versionHead(ctx, q, allScope, key, versionID)
	if err != nil {
		return err
	}
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return err
	}
	if err := requireFutureVersion(current, today); err != nil {
		return err
	}
	if !from.After(today) {
		return errDateBegun(today)
	}
	if err := lockPair(ctx, q, key); err != nil {
		return err
	}
	previous, err := q.FindPreviousVersion(ctx, store.FindPreviousVersionParams{
		ParameterKey: key, ScopeKey: current.ScopeKey, ID: versionID, Boundary: current.EffectiveFrom,
	})
	hasPrevious := err == nil
	if err != nil && !isNoRows(err) {
		return fmt.Errorf("find previous version: %w", err)
	}
	oldFrom := dayOf(current.EffectiveFrom.Time)
	body := store.UpdateVersionBodyParams{ID: versionID, Value: value, EffectiveFrom: dateArg(from)}
	switch {
	case hasPrevious && from.Before(oldFrom):
		if !from.After(dayOf(previous.EffectiveFrom.Time)) {
			return errDateBegun(dayOf(previous.EffectiveFrom.Time))
		}
		// The earlier version shrinks first, so the two never overlap.
		if err := q.SetVersionEnd(ctx, store.SetVersionEndParams{ID: previous.ID, EffectiveTo: dateArg(from)}); err != nil {
			return mapVersionWrite(fmt.Errorf("set version end: %w", err))
		}
		if err := q.UpdateVersionBody(ctx, body); err != nil {
			return mapVersionWrite(fmt.Errorf("update version: %w", err))
		}
	case hasPrevious && from.After(oldFrom):
		if err := q.UpdateVersionBody(ctx, body); err != nil {
			return mapVersionWrite(fmt.Errorf("update version: %w", err))
		}
		if err := q.SetVersionEnd(ctx, store.SetVersionEndParams{ID: previous.ID, EffectiveTo: dateArg(from)}); err != nil {
			return mapVersionWrite(fmt.Errorf("set version end: %w", err))
		}
	default:
		if err := q.UpdateVersionBody(ctx, body); err != nil {
			return mapVersionWrite(fmt.Errorf("update version: %w", err))
		}
	}
	if err := checkPair(ctx, q, key, earlierDay(oldFrom, from)); err != nil {
		return err
	}
	row, err := s.loadVersion(ctx, q, allScope, key, versionID)
	if err != nil {
		return fmt.Errorf("load version: %w", err)
	}
	return writeHistory(ctx, q, historyEntry{
		targetType: store.SettingsTargetTypeParameter, key: key, action: store.SettingsChangeActionCorrect, versionID: versionID,
		level: current.ScopeLevel, scopeKey: current.ScopeKey.String, label: row.ScopeName,
		oldValue: current.Value, newValue: value, from: dateArg(from), to: current.EffectiveTo, reason: reason, who: who,
	})
}

// cancelVersion cancels a future version and gives the earlier version its end back (BR12, AC18). The
// caller holds the scope lock.
func (s *Service) cancelVersion(ctx context.Context, q *store.Queries, key, versionID, reason string, who historyWho) error {
	current, err := s.versionHead(ctx, q, allScope, key, versionID)
	if err != nil {
		return err
	}
	today, err := s.businessToday(ctx, q)
	if err != nil {
		return err
	}
	if err := requireFutureVersion(current, today); err != nil {
		return err
	}
	if err := lockPair(ctx, q, key); err != nil {
		return err
	}
	previous, err := q.FindPreviousVersion(ctx, store.FindPreviousVersionParams{
		ParameterKey: key, ScopeKey: current.ScopeKey, ID: versionID, Boundary: current.EffectiveFrom,
	})
	hasPrevious := err == nil
	if err != nil && !isNoRows(err) {
		return fmt.Errorf("find previous version: %w", err)
	}
	if err := q.CancelVersion(ctx, versionID); err != nil {
		return fmt.Errorf("cancel version: %w", err)
	}
	if hasPrevious {
		if err := q.SetVersionEnd(ctx, store.SetVersionEndParams{ID: previous.ID, EffectiveTo: current.EffectiveTo}); err != nil {
			return mapVersionWrite(fmt.Errorf("set version end: %w", err))
		}
	}
	if err := checkPair(ctx, q, key, current.EffectiveFrom.Time); err != nil {
		return err
	}
	row, err := s.loadVersion(ctx, q, allScope, key, versionID)
	if err != nil {
		return fmt.Errorf("load version: %w", err)
	}
	return writeHistory(ctx, q, historyEntry{
		targetType: store.SettingsTargetTypeParameter, key: key, action: store.SettingsChangeActionCancel, versionID: versionID,
		level: current.ScopeLevel, scopeKey: current.ScopeKey.String, label: row.ScopeName,
		oldValue: current.Value, from: current.EffectiveFrom, to: current.EffectiveTo, reason: reason, who: who,
	})
}

// CreateVersion adds a version at one scope (BR8 to BR10, BR13, BR19). A sensitive entry needs a pending change.
func (s *Service) CreateVersion(ctx context.Context, key string, in versionInput) (versionOutcome, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return versionOutcome{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := blockActAsSensitive(user, param); err != nil {
		return versionOutcome{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return versionOutcome{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.create:"+key, in)
	if err != nil {
		return versionOutcome{}, err
	}
	if replay, err := s.replayOutcome(ctx, q, scope, user, req, key); err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return versionOutcome{}, err
	}

	level, err := checkLevel(param, in.ScopeLevel, in.ScopeID)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := requireWriteScope(user, level); err != nil {
		return versionOutcome{}, err
	}
	target, err := s.resolveTarget(ctx, q, scope, level, in.ScopeID)
	if err != nil {
		return versionOutcome{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := s.validateValue(key, param.ValueSchema, in.Value); err != nil {
		return versionOutcome{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return versionOutcome{}, err
	}
	value, err := json.Marshal(in.Value)
	if err != nil {
		return versionOutcome{}, fmt.Errorf("marshal value: %w", err)
	}
	if param.Sensitive {
		return s.submitParameterChange(ctx, user, scope, param, req, paramChange{
			key: key, action: store.SettingsChangeActionCreate, target: target, value: value, from: from, reason: reason,
		})
	}

	var out *versionOutcome
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			out, err = s.outcomeOf(ctx, q, scope, user, replay, key)
			return err
		}
		if err := lockScope(ctx, q, scopeLockNamespace, key+"|"+target.key()); err != nil {
			return err
		}
		id, err := s.insertVersion(ctx, q, key, target, value, from, reason, directWho(user))
		if err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultVersion, id); err != nil {
			return err
		}
		row, err := s.loadVersion(ctx, q, scope, key, id)
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		version := toVersion(row)
		out = &versionOutcome{Version: &version}
		return s.logActivityFor(ctx, tx, row.RowCompanyID, activity.Create, `Versi parameter "`+key+`" dibuat untuk cakupan `+row.ScopeName)
	})
	if err != nil {
		return versionOutcome{}, err
	}
	return *out, nil
}

// versionHead reads the facts of a version and applies the company scope to it (404, BR26).
func (s *Service) versionHead(ctx context.Context, q *store.Queries, scope companyScope, key, id string) (store.GetVersionHeadRow, error) {
	head, err := q.GetVersionHead(ctx, store.GetVersionHeadParams{ID: id, ParameterKey: key})
	if isNoRows(err) {
		return store.GetVersionHeadRow{}, notFound("Versi tidak ditemukan")
	}
	if err != nil {
		return store.GetVersionHeadRow{}, fmt.Errorf("get version head: %w", err)
	}
	if head.RowCompanyID != "" && !scope.all && !slices.Contains(scope.ids, head.RowCompanyID) {
		return store.GetVersionHeadRow{}, notFound("Versi tidak ditemukan")
	}
	return head, nil
}

// requireFutureVersion refuses a version that began or that a cancel already closed (BR11, AC17).
func requireFutureVersion(head store.GetVersionHeadRow, today time.Time) error {
	if head.Cancelled || !head.EffectiveFrom.Time.After(today) {
		return errVersionBegun()
	}
	return nil
}

// CorrectVersion changes the value or the start date of a future version (BR12). The scope cannot change.
func (s *Service) CorrectVersion(ctx context.Context, key, versionID string, in versionInput) (versionOutcome, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return versionOutcome{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := blockActAsSensitive(user, param); err != nil {
		return versionOutcome{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return versionOutcome{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.correct:"+key+":"+versionID, in)
	if err != nil {
		return versionOutcome{}, err
	}
	if replay, err := s.replayOutcome(ctx, q, scope, user, req, key); err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return versionOutcome{}, err
	}

	head, err := s.versionHead(ctx, q, scope, key, versionID)
	if err != nil {
		return versionOutcome{}, err
	}
	if in.ScopeLevel != string(head.ScopeLevel) || deref(in.ScopeID) != head.ScopeID {
		return versionOutcome{}, invalid("invalid_value", "Cakupan versi tidak dapat diubah", "scope_level")
	}
	if err := requireWriteScope(user, head.ScopeLevel); err != nil {
		return versionOutcome{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := s.validateValue(key, param.ValueSchema, in.Value); err != nil {
		return versionOutcome{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return versionOutcome{}, err
	}
	value, err := json.Marshal(in.Value)
	if err != nil {
		return versionOutcome{}, fmt.Errorf("marshal value: %w", err)
	}
	if param.Sensitive {
		return s.submitParameterChange(ctx, user, scope, param, req, paramChange{
			key: key, action: store.SettingsChangeActionCorrect, target: scopeTarget{level: head.ScopeLevel, id: head.ScopeID},
			versionID: versionID, value: value, from: from, reason: reason,
		})
	}

	var out *versionOutcome
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			out, err = s.outcomeOf(ctx, q, scope, user, replay, key)
			return err
		}
		if err := lockScope(ctx, q, scopeLockNamespace, key+"|"+head.ScopeKey.String); err != nil {
			return err
		}
		if err := s.correctVersion(ctx, q, key, versionID, value, from, reason, directWho(user)); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultVersion, versionID); err != nil {
			return err
		}
		row, err := s.loadVersion(ctx, q, scope, key, versionID)
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		version := toVersion(row)
		out = &versionOutcome{Version: &version}
		return s.logActivityFor(ctx, tx, row.RowCompanyID, activity.Update, `Versi parameter "`+key+`" diubah untuk cakupan `+row.ScopeName)
	})
	if err != nil {
		return versionOutcome{}, err
	}
	return *out, nil
}

// CancelVersion cancels a future version and gives the earlier version its end back (BR12, AC18). The
// earlier version is the live one that ends where the cancelled one starts; it takes the end date of
// the cancelled version, so an open-ended earlier version is open-ended again.
func (s *Service) CancelVersion(ctx context.Context, key, versionID string, in cancelInput) (versionOutcome, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return versionOutcome{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := blockActAsSensitive(user, param); err != nil {
		return versionOutcome{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return versionOutcome{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.cancel:"+key+":"+versionID, in)
	if err != nil {
		return versionOutcome{}, err
	}
	if replay, err := s.replayOutcome(ctx, q, scope, user, req, key); err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return versionOutcome{}, err
	}

	head, err := s.versionHead(ctx, q, scope, key, versionID)
	if err != nil {
		return versionOutcome{}, err
	}
	if err := requireWriteScope(user, head.ScopeLevel); err != nil {
		return versionOutcome{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return versionOutcome{}, err
	}
	if param.Sensitive {
		return s.submitParameterChange(ctx, user, scope, param, req, paramChange{
			key: key, action: store.SettingsChangeActionCancel, target: scopeTarget{level: head.ScopeLevel, id: head.ScopeID},
			versionID: versionID, from: dayOf(head.EffectiveFrom.Time), reason: reason,
		})
	}

	var out *versionOutcome
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			out, err = s.outcomeOf(ctx, q, scope, user, replay, key)
			return err
		}
		if err := lockScope(ctx, q, scopeLockNamespace, key+"|"+head.ScopeKey.String); err != nil {
			return err
		}
		if err := s.cancelVersion(ctx, q, key, versionID, reason, directWho(user)); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultVersion, versionID); err != nil {
			return err
		}
		row, err := s.loadVersion(ctx, q, scope, key, versionID)
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		version := toVersion(row)
		out = &versionOutcome{Version: &version}
		return s.logActivityFor(ctx, tx, row.RowCompanyID, activity.Update, `Versi parameter "`+key+`" dibatalkan untuk cakupan `+row.ScopeName)
	})
	if err != nil {
		return versionOutcome{}, err
	}
	return *out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
