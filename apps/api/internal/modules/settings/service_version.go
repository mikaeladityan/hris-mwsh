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

// errSensitiveNotReady answers a write that needs a pending change. The pending change, its workflow,
// and its approval come with the approval task; until then no sensitive value is saved.
func errSensitiveNotReady() *httpx.AppError {
	return conflict("Parameter sensitif memerlukan persetujuan, dan alur persetujuan belum tersedia")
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

// checkLevel refuses a level that the entry does not allow, the `employee` level that no version can
// use yet, and a scope id that does not fit the level (BR4).
func checkLevel(p store.GetParameterRow, level string, scopeID *string) (store.SettingsScopeLevel, error) {
	l := store.SettingsScopeLevel(level)
	if !slices.Contains(p.ScopeLevels, level) || l == store.SettingsScopeLevelEmployee {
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

func (t scopeTarget) params() (company, location, division, position, employeeType pgtype.Text) {
	id := text(t.id)
	switch t.level {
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
	}
	return company, location, division, position, employeeType
}

// validateValue checks the value against the JSON Schema of the entry (BR3, AB6). The value comes from
// a decoder with UseNumber, so a number keeps its exact text.
func validateValue(key string, schema []byte, value any) error {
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
		// The pending change of a version comes with the approval task.
		PendingChangeId: nil,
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

// replayVersion returns the first result of a replayed request, or nil when the key is new.
func (s *Service) replayVersion(ctx context.Context, q *store.Queries, scope companyScope, req request, key string) (*contract.ResponseSettingsVersion, error) {
	replay, err := req.peek(ctx, q)
	if err != nil || replay == nil {
		return nil, err
	}
	row, err := s.loadVersion(ctx, q, scope, key, replay.resultID)
	if isNoRows(err) {
		return nil, errReplayGone()
	}
	if err != nil {
		return nil, err
	}
	out := toVersion(row)
	return &out, nil
}

// writeHistory appends the change history row of a version write (BR19, BR37). During act-as the
// maker is the target and `actor_email` names the real actor.
func writeHistory(ctx context.Context, q *store.Queries, user auth.User, key string, action store.SettingsChangeAction,
	versionID string, level store.SettingsScopeLevel, scopeKey, label string, oldValue, newValue []byte,
	from, to pgtype.Date, reason string) error {
	var actor pgtype.Text
	if user.Act != nil {
		actor = text(user.Act.Email)
	}
	err := q.InsertSettingsHistory(ctx, store.InsertSettingsHistoryParams{
		TargetType: store.SettingsTargetTypeParameter, TargetKey: key, VersionID: text(versionID),
		Action: action, ScopeLevel: level, ScopeKey: scopeKey, ScopeLabel: label,
		OldValue: oldValue, NewValue: newValue, EffectiveFrom: from, EffectiveTo: to, Reason: reason,
		MakerID: user.ID, MakerEmail: user.Email, ActorEmail: actor,
	})
	if err != nil {
		return fmt.Errorf("insert settings history: %w", err)
	}
	return nil
}

// CreateVersion adds a version at one scope (BR8 to BR10, BR13, BR19). A sensitive entry needs a pending change.
func (s *Service) CreateVersion(ctx context.Context, key string, in versionInput) (contract.ResponseSettingsVersion, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := blockActAsSensitive(user, param); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.create:"+key, in)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if replay, err := s.replayVersion(ctx, q, scope, req, key); err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return contract.ResponseSettingsVersion{}, err
	}

	level, err := checkLevel(param, in.ScopeLevel, in.ScopeID)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := requireWriteScope(user, level); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	target, err := s.resolveTarget(ctx, q, scope, level, in.ScopeID)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := validateValue(key, param.ValueSchema, in.Value); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if param.Sensitive {
		return contract.ResponseSettingsVersion{}, errSensitiveNotReady()
	}
	value, err := json.Marshal(in.Value)
	if err != nil {
		return contract.ResponseSettingsVersion{}, fmt.Errorf("marshal value: %w", err)
	}

	var out contract.ResponseSettingsVersion
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			row, err := s.loadVersion(ctx, q, scope, key, replay.resultID)
			if isNoRows(err) {
				return errReplayGone()
			}
			if err != nil {
				return err
			}
			out = toVersion(row)
			return nil
		}
		if err := q.LockParameterScope(ctx, store.LockParameterScopeParams{Namespace: scopeLockNamespace, LockKey: key + "|" + target.key()}); err != nil {
			return fmt.Errorf("lock parameter scope: %w", err)
		}
		today, err := s.businessToday(ctx, q)
		if err != nil {
			return err
		}
		if !from.After(today) {
			return errDateBegun(today)
		}
		if _, err := q.CloseOpenVersion(ctx, store.CloseOpenVersionParams{
			ParameterKey: key, ScopeKey: text(target.key()), EffectiveFrom: dateArg(from),
		}); err != nil && !isNoRows(err) {
			return mapVersionWrite(fmt.Errorf("close open version: %w", err))
		}
		company, location, division, position, employeeType := target.params()
		id, err := q.InsertParameterVersion(ctx, store.InsertParameterVersionParams{
			ParameterKey: key, ScopeLevel: level, CompanyID: company, LocationID: location, DivisionID: division,
			PositionID: position, EmployeeTypeID: employeeType, Value: value, EffectiveFrom: dateArg(from),
		})
		if err != nil {
			return mapVersionWrite(fmt.Errorf("insert version: %w", err))
		}
		if err := req.finish(ctx, q, resultVersion, id); err != nil {
			return err
		}
		row, err := s.loadVersion(ctx, q, scope, key, id)
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		if err := writeHistory(ctx, q, user, key, store.SettingsChangeActionCreate, id, level, target.key(), row.ScopeName,
			nil, value, dateArg(from), pgtype.Date{}, reason); err != nil {
			return err
		}
		out = toVersion(row)
		return s.logActivity(ctx, tx, activity.Create, `Versi parameter "`+key+`" dibuat untuk cakupan `+row.ScopeName)
	})
	return out, err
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
func (s *Service) CorrectVersion(ctx context.Context, key, versionID string, in versionInput) (contract.ResponseSettingsVersion, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := blockActAsSensitive(user, param); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.correct:"+key+":"+versionID, in)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if replay, err := s.replayVersion(ctx, q, scope, req, key); err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return contract.ResponseSettingsVersion{}, err
	}

	head, err := s.versionHead(ctx, q, scope, key, versionID)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if in.ScopeLevel != string(head.ScopeLevel) || deref(in.ScopeID) != head.ScopeID {
		return contract.ResponseSettingsVersion{}, invalid("invalid_value", "Cakupan versi tidak dapat diubah", "scope_level")
	}
	if err := requireWriteScope(user, head.ScopeLevel); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := validateValue(key, param.ValueSchema, in.Value); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	from, err := parseDate(in.From, "effective_from")
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if param.Sensitive {
		return contract.ResponseSettingsVersion{}, errSensitiveNotReady()
	}
	value, err := json.Marshal(in.Value)
	if err != nil {
		return contract.ResponseSettingsVersion{}, fmt.Errorf("marshal value: %w", err)
	}

	var out contract.ResponseSettingsVersion
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			row, err := s.loadVersion(ctx, q, scope, key, replay.resultID)
			if isNoRows(err) {
				return errReplayGone()
			}
			if err != nil {
				return err
			}
			out = toVersion(row)
			return nil
		}
		if err := q.LockParameterScope(ctx, store.LockParameterScopeParams{Namespace: scopeLockNamespace, LockKey: key + "|" + head.ScopeKey.String}); err != nil {
			return fmt.Errorf("lock parameter scope: %w", err)
		}
		current, err := s.versionHead(ctx, q, scope, key, versionID)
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
		if err := req.finish(ctx, q, resultVersion, versionID); err != nil {
			return err
		}
		row, err := s.loadVersion(ctx, q, scope, key, versionID)
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		if err := writeHistory(ctx, q, user, key, store.SettingsChangeActionCorrect, versionID, current.ScopeLevel, current.ScopeKey.String,
			row.ScopeName, current.Value, value, dateArg(from), current.EffectiveTo, reason); err != nil {
			return err
		}
		out = toVersion(row)
		return s.logActivity(ctx, tx, activity.Update, `Versi parameter "`+key+`" diubah untuk cakupan `+row.ScopeName)
	})
	return out, err
}

// CancelVersion cancels a future version and gives the earlier version its end back (BR12, AC18). The
// earlier version is the live one that ends where the cancelled one starts; it takes the end date of
// the cancelled version, so an open-ended earlier version is open-ended again.
func (s *Service) CancelVersion(ctx context.Context, key, versionID string, in cancelInput) (contract.ResponseSettingsVersion, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	q := store.New(s.pool)
	param, err := s.loadParameter(ctx, q, key)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := blockActAsSensitive(user, param); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "version.cancel:"+key+":"+versionID, in)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if replay, err := s.replayVersion(ctx, q, scope, req, key); err != nil || replay != nil {
		if replay != nil {
			return *replay, nil
		}
		return contract.ResponseSettingsVersion{}, err
	}

	head, err := s.versionHead(ctx, q, scope, key, versionID)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if err := requireWriteScope(user, head.ScopeLevel); err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	reason, err := cleanReason(in.Reason)
	if err != nil {
		return contract.ResponseSettingsVersion{}, err
	}
	if param.Sensitive {
		return contract.ResponseSettingsVersion{}, errSensitiveNotReady()
	}

	var out contract.ResponseSettingsVersion
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			row, err := s.loadVersion(ctx, q, scope, key, replay.resultID)
			if isNoRows(err) {
				return errReplayGone()
			}
			if err != nil {
				return err
			}
			out = toVersion(row)
			return nil
		}
		if err := q.LockParameterScope(ctx, store.LockParameterScopeParams{Namespace: scopeLockNamespace, LockKey: key + "|" + head.ScopeKey.String}); err != nil {
			return fmt.Errorf("lock parameter scope: %w", err)
		}
		current, err := s.versionHead(ctx, q, scope, key, versionID)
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
		if err := req.finish(ctx, q, resultVersion, versionID); err != nil {
			return err
		}
		row, err := s.loadVersion(ctx, q, scope, key, versionID)
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		if err := writeHistory(ctx, q, user, key, store.SettingsChangeActionCancel, versionID, current.ScopeLevel, current.ScopeKey.String,
			row.ScopeName, current.Value, nil, current.EffectiveFrom, current.EffectiveTo, reason); err != nil {
			return err
		}
		out = toVersion(row)
		return s.logActivity(ctx, tx, activity.Update, `Versi parameter "`+key+`" dibatalkan untuk cakupan `+row.ScopeName)
	})
	return out, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
