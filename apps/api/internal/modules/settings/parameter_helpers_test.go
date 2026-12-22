package settings_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Fixture parameters live only in test files (plan N3, AC43). They are written with SQL, as the
// catalog sync would write them, so the production catalog stays free of any business entry.
const (
	maxItemsKey = "test.max_items"
	rateKey     = "test.rate"
)

// jakarta is the business zone of the fixed clocks.
var jakarta = mustZone("Asia/Jakarta")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// clockAt returns a service clock that always reads the given Jakarta wall time.
func clockAt(year int, month time.Month, day, hour, minute int) func() time.Time {
	at := time.Date(year, month, day, hour, minute, 0, 0, jakarta)
	return func() time.Time { return at }
}

// parameter inserts a fixture catalog entry and returns its key.
func (e *env) parameter(key, valueType, schema, limits string, sensitive bool, levels ...string) string {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO settings_parameters (key, owner_module, name, description, value_type, unit, value_schema, limits, sensitive, scope_levels, updated_at)
		VALUES ($1::varchar, 'test', 'Fixture '||$1::text, 'A fixture entry', $2::settings_value_type, 'item', $3::jsonb, $4::jsonb, $5, $6::settings_scope_level[], now())`,
		key, valueType, schema, limits, sensitive, levels)
	return key
}

// maxItems registers test.max_items: integer 1 to 10, not sensitive, levels global, company, location, division (AC1).
func (e *env) maxItems() string {
	e.t.Helper()
	return e.parameter(maxItemsKey, "integer", `{"type":"integer","minimum":1,"maximum":10}`, `{"minimum":1,"maximum":10}`, false,
		"global", "company", "location", "division")
}

// rate registers test.rate: sensitive decimal at the global level.
func (e *env) rate() string {
	e.t.Helper()
	return e.parameter(rateKey, "decimal", `{"type":"number","minimum":0,"maximum":100}`, `{"minimum":0,"maximum":100}`, true, "global")
}

// maker is an account that may write at every scope.
func (e *env) maker() actor {
	return e.staff(rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)
}

// companyMaker may read and write only for the companies on its access list.
func (e *env) companyMaker(companyIDs ...string) actor {
	e.t.Helper()
	a := e.staff(rbac.SettingsRead, rbac.SettingsManage)
	e.grantCompanies(a.ID, companyIDs...)
	return a
}

// locationIn inserts an active location of the company in the time zone.
func (e *env) locationIn(companyID, typeID, code, zone string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, active, updated_at)
		VALUES ($1, $2, $2, $3, $4, true, now()) RETURNING id`, companyID, code, typeID, zone)
}

// division inserts a division under the parent ("" for a root) and returns its id.
func (e *env) division(name, parentID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO divisions (id, name, slug, parent_id, updated_at)
		VALUES (gen_random_uuid()::text, $1, $1, $2, now()) RETURNING id`, name, nullIfEmpty(parentID))
}

// position inserts a position and returns its id.
func (e *env) position(name string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, $1, $1, NULL, false, now()) RETURNING id`, name)
}

// accountIn inserts an account whose Jabatan sits in the division with the position (BR33).
func (e *env) accountIn(divisionID, positionID string) {
	e.t.Helper()
	role := queryString(e.t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'r-'||gen_random_uuid()::text, $1, $2, '{}'::text[], now())
		ON CONFLICT (division_id, position_id) DO UPDATE SET updated_at = now() RETURNING id`, divisionID, positionID)
	email := "count" + strconv.FormatInt(e.seq.Add(1), 10) + "@test.local"
	mustExec(e.t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, $1, 'x', 'ACTIVE'::"STATUS", $2, now())`, email, role)
}

// version inserts a version with SQL (a fixture, not a write through the API) and returns its id.
// A "" to means open-ended; a "" scopeColumn means the global level.
func (e *env) version(key, level, scopeColumn, scopeID, value, from, to string) string {
	e.t.Helper()
	cols := `parameter_key, scope_level, value, effective_from, effective_to, updated_at`
	vals := `$1, $2::settings_scope_level, $3::jsonb, $4::date, $5::date, now()`
	args := []any{key, level, value, from, nullIfEmpty(to)}
	if scopeColumn != "" {
		cols += ", " + scopeColumn
		vals += ", $6"
		args = append(args, scopeID)
	}
	return queryString(e.t, e.pool, `INSERT INTO settings_parameter_versions (`+cols+`) VALUES (`+vals+`) RETURNING id`, args...)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// versionBody is the body of a create or a correct.
func (e *env) versionBody(level string, scopeID any, value any, from, reason string) map[string]any {
	return map[string]any{
		"scope_level": level, "scope_id": scopeID, "value": value, "effective_from": from,
		"reason": reason, "idempotency_key": e.newKey(),
	}
}

func versionsPath(key string) string { return "/api/app/settings/parameters/" + key + "/versions" }

// create posts a version and returns the recorder.
func (e *env) create(a actor, key string, body map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, versionsPath(key), a.Token, body)
}

// created posts a version, checks 201, and returns the decoded version.
func (e *env) created(a actor, key string, body map[string]any) contract.ResponseSettingsVersion {
	e.t.Helper()
	rec := e.create(a, key, body)
	wantStatus(e.t, rec, http.StatusCreated)
	var v contract.ResponseSettingsVersion
	strictData(e.t, rec, &v)
	return v
}

// versionRow is a stored version as the database holds it.
type versionRow struct {
	ID         string
	From       string
	To         string // "" when open-ended
	Cancelled  bool
	Value      string
	ScopeKey   string
	ScopeLevel string
}

const versionColumns = `id, effective_from::text, coalesce(effective_to::text, ''), cancelled_at IS NOT NULL, value::text, scope_key, scope_level::text`

func (e *env) versionRowByID(id string) versionRow {
	e.t.Helper()
	var r versionRow
	err := e.pool.QueryRow(context.Background(), `SELECT `+versionColumns+` FROM settings_parameter_versions WHERE id = $1`, id).
		Scan(&r.ID, &r.From, &r.To, &r.Cancelled, &r.Value, &r.ScopeKey, &r.ScopeLevel)
	if err != nil {
		e.t.Fatalf("version %s: %v", id, err)
	}
	return r
}

func (e *env) versionCount(key string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM settings_parameter_versions WHERE parameter_key = $1`, key)
}

func (e *env) revision() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT revision::int FROM settings_revision WHERE id = 1`)
}

// historyOf counts the history rows of a version.
func (e *env) historyOf(versionID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM settings_history WHERE version_id = $1`, versionID)
}

// actAsToken starts an act-as session of the actor on a new target account that holds the keys, and
// returns the token that the BFF would send. The guard reads the target's keys from the database.
func (e *env) actAsToken(actorAccount actor, name string, perms ...string) (token, targetID, targetEmail string) {
	e.t.Helper()
	div := e.division("div-"+name, "")
	pos := e.position("pos-" + name)
	role := queryString(e.t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4::text[], now()) RETURNING id`, "role-"+name, div, pos, perms)
	targetEmail = name + "@test.local"
	targetID = queryString(e.t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, $1, 'x', 'ACTIVE'::"STATUS", $2, now()) RETURNING id`, targetEmail, role)
	mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES (gen_random_uuid()::text, $1, 'Target', now())`, targetID)

	session, _, err := e.actAs.Start(context.Background(), actorAccount.ID, targetID, time.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	family := strings.ReplaceAll(actorAccount.ID, "-", "")
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: targetID, Role: "r", Perms: perms, Email: targetEmail, Fid: family,
		Act: &auth.ActClaim{Sub: actorAccount.ID, Email: actorAccount.Email, SID: session.SID},
	}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok, targetID, targetEmail
}
