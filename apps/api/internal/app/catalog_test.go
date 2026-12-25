package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// catalogToday is the business date that the sync tests pass in. The sync takes it as an argument,
// so no test reads the clock.
var catalogToday = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

// resetCatalogTables empties the catalog tables, with their version rows, before and after a test.
// The catalog sync deletes keys that the registry lacks, so each test starts from an empty catalog.
// No other test of this package reads these tables.
func resetCatalogTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	clear := func() {
		t.Helper()
		for _, stmt := range []string{
			`DELETE FROM settings_parameter_versions`,
			`DELETE FROM settings_parameters`,
			`DELETE FROM workflow_steps`,
			`DELETE FROM workflow_versions`,
			`DELETE FROM workflow_processes`,
			`DELETE FROM template_versions`,
			`DELETE FROM templates`,
		} {
			if _, err := pool.Exec(context.Background(), stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
	}
	clear()
	t.Cleanup(clear)
}

// The fixture keys of N3. Each key literal stands in a Parameter literal, so the archtest of BR35
// reads the declaration.
func maxItemsParameter(schema string) settings.Parameter {
	return settings.Parameter{
		Key: settings.NewKey("test.max_items"), OwnerModule: "test", Name: "Name of test.max_items", ValueType: settings.ValueInteger,
		Unit: "items", ValueSchema: json.RawMessage(schema), Limits: json.RawMessage(`{"min":1}`),
		ScopeLevels: []settings.ScopeLevel{settings.LevelGlobal, settings.LevelDivision},
	}
}

func rateParameter(schema string) settings.Parameter {
	return settings.Parameter{
		Key: settings.NewKey("test.rate"), OwnerModule: "test", Name: "Name of test.rate", ValueType: settings.ValueInteger,
		ValueSchema: json.RawMessage(schema), ScopeLevels: []settings.ScopeLevel{settings.LevelGlobal},
	}
}

func catalogProcess(key string) settings.Process {
	return settings.Process{
		Key: key, Name: "Process " + key, ApproverPermissions: []string{"settings:approve"},
		FirstSteps: []settings.FirstStep{{ApproverPermission: "settings:approve", EscalationPermission: "company:access:all", TimeLimitHours: 72}},
	}
}

func catalogTemplate(key string) settings.Template {
	return settings.Template{
		Key: key, Name: "Template " + key, Kind: settings.TemplateNotification,
		AllowedPlaceholders: []string{"maker_name"}, FirstTitle: "Title", FirstBody: "Body for {maker_name}",
	}
}

func mustRegistry(t *testing.T, params []settings.Parameter, procs []settings.Process, tmpls []settings.Template) *settings.Registry {
	t.Helper()
	reg := settings.NewRegistry()
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range procs {
		if err := reg.AddProcess(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, tpl := range tmpls {
		if err := reg.AddTemplate(tpl); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func insertGlobalVersion(t *testing.T, pool *pgxpool.Pool, key, value string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(),
		`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		 VALUES ($1, 'global', $2::jsonb, '2026-12-01', now()) RETURNING id`, key, value).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCatalogSyncInsertsEntries(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t,
		[]settings.Parameter{maxItemsParameter(`{"type":"integer"}`), rateParameter(`{"type":"integer"}`)},
		[]settings.Process{catalogProcess("test.approval")},
		[]settings.Template{catalogTemplate("test.notice")})

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.Parameters.Inserted != 2 || got.Processes.Inserted != 1 || got.Templates.Inserted != 1 {
		t.Fatalf("result = %+v, want 2 parameters, 1 process, 1 template inserted", got)
	}
	if got.SeededWorkflowVersions != 1 || got.SeededTemplateVersions != 1 {
		t.Fatalf("seeded = %d workflow, %d template, want 1 and 1", got.SeededWorkflowVersions, got.SeededTemplateVersions)
	}
	var unit, owner string
	var schema, limits []byte
	err = pool.QueryRow(context.Background(),
		`SELECT unit, owner_module, value_schema, limits FROM settings_parameters WHERE key = 'test.max_items'`).Scan(&unit, &owner, &schema, &limits)
	if err != nil {
		t.Fatal(err)
	}
	if unit != "items" || owner != "test" || !strings.Contains(string(schema), `"integer"`) || !strings.Contains(string(limits), `"min"`) {
		t.Fatalf("stored row = %q %q %s %s", unit, owner, schema, limits)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_parameter_versions`); n != 0 {
		t.Fatalf("the sync wrote %d parameter versions, want 0 (BR2: a value is never seeded)", n)
	}
}

func TestCatalogSyncIsANoOpOnTheSecondRun(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t,
		[]settings.Parameter{maxItemsParameter(`{"type":"integer"}`)},
		[]settings.Process{catalogProcess("test.approval")},
		[]settings.Template{catalogTemplate("test.notice")})
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday.AddDate(0, 0, 5))
	if err != nil {
		t.Fatal(err)
	}

	if got.Changed() {
		t.Fatalf("second run = %+v, want no change", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_versions`); n != 1 {
		t.Fatalf("workflow versions = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM template_versions`); n != 1 {
		t.Fatalf("template versions = %d, want 1", n)
	}
}

func TestCatalogSyncUpdatesAChangedEntry(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`)}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}
	changed := maxItemsParameter(`{"type":"integer"}`)
	changed.Name = "A new name"
	second := mustRegistry(t, []settings.Parameter{changed}, nil, nil)

	got, err := SyncCatalog(context.Background(), pool, second, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.Parameters.Updated != 1 || got.Parameters.Inserted != 0 {
		t.Fatalf("result = %+v, want one parameter updated", got)
	}
	var name string
	if err := pool.QueryRow(context.Background(), `SELECT name FROM settings_parameters WHERE key = 'test.max_items'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "A new name" {
		t.Fatalf("name = %q", name)
	}
}

// A JSON key order or spacing change is not a change of the schema.
func TestCatalogSyncIgnoresJSONFormatting(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer","minimum":1}`)}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}
	second := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{ "minimum": 1, "type": "integer" }`)}, nil, nil)

	got, err := SyncCatalog(context.Background(), pool, second, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.Changed() {
		t.Fatalf("result = %+v, want no change", got)
	}
}

func TestCatalogSyncFailsWhenTheSchemaRefusesAStoredVersion(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`)}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}
	versionID := insertGlobalVersion(t, pool, "test.max_items", `50`)
	stricter := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer","maximum":10}`)}, nil, nil)

	_, err := SyncCatalog(context.Background(), pool, stricter, catalogToday)

	if err == nil {
		t.Fatal("a schema that refuses a stored version must fail the sync")
	}
	if !strings.Contains(err.Error(), "test.max_items") || !strings.Contains(err.Error(), versionID) {
		t.Fatalf("error %q must name the key and the version id", err)
	}
	var schema string
	if err := pool.QueryRow(context.Background(), `SELECT value_schema::text FROM settings_parameters WHERE key = 'test.max_items'`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(schema, "maximum") {
		t.Fatalf("the refused schema was stored: %s", schema)
	}
}

// A schema that every stored version meets is accepted.
func TestCatalogSyncAcceptsASchemaThatStoredVersionsMeet(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`)}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}
	insertGlobalVersion(t, pool, "test.max_items", `5`)
	looser := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer","maximum":10}`)}, nil, nil)

	got, err := SyncCatalog(context.Background(), pool, looser, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.Parameters.Updated != 1 {
		t.Fatalf("result = %+v, want one parameter updated", got)
	}
}

func TestCatalogSyncFailsOnRemovalOfAKeyWithVersions(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`), rateParameter(`{"type":"integer"}`)}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}
	insertGlobalVersion(t, pool, "test.rate", `3`)
	without := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`)}, nil, nil)

	_, err := SyncCatalog(context.Background(), pool, without, catalogToday)

	if err == nil || !strings.Contains(err.Error(), "test.rate") {
		t.Fatalf("err = %v, want a failure that names test.rate", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_parameters WHERE key = 'test.rate'`); n != 1 {
		t.Fatalf("the key with versions was removed")
	}
}

func TestCatalogSyncRemovesAKeyWithoutVersions(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`), rateParameter(`{"type":"integer"}`)}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}
	without := mustRegistry(t, []settings.Parameter{maxItemsParameter(`{"type":"integer"}`)}, nil, nil)

	got, err := SyncCatalog(context.Background(), pool, without, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.Parameters.Removed != 1 {
		t.Fatalf("result = %+v, want one parameter removed", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_parameters WHERE key = 'test.rate'`); n != 0 {
		t.Fatal("the key without versions stayed in the catalog")
	}
}

// A process always holds its seeded version, so the registry cannot drop it.
func TestCatalogSyncFailsOnRemovalOfAProcessWithVersions(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	first := mustRegistry(t, nil, []settings.Process{catalogProcess("test.approval")}, []settings.Template{catalogTemplate("test.notice")})
	if _, err := SyncCatalog(context.Background(), pool, first, catalogToday); err != nil {
		t.Fatal(err)
	}

	_, procErr := SyncCatalog(context.Background(), pool, mustRegistry(t, nil, nil, []settings.Template{catalogTemplate("test.notice")}), catalogToday)
	_, tmplErr := SyncCatalog(context.Background(), pool, mustRegistry(t, nil, []settings.Process{catalogProcess("test.approval")}, nil), catalogToday)

	if procErr == nil || !strings.Contains(procErr.Error(), "test.approval") {
		t.Fatalf("process removal err = %v", procErr)
	}
	if tmplErr == nil || !strings.Contains(tmplErr.Error(), "test.notice") {
		t.Fatalf("template removal err = %v", tmplErr)
	}
}

func TestCatalogSyncSeedsTheFirstVersionOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t, nil, []settings.Process{catalogProcess("test.approval")}, []settings.Template{catalogTemplate("test.notice")})
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}
	var from time.Time
	var companyID *string
	var versionID string
	err := pool.QueryRow(context.Background(), `SELECT id, effective_from, company_id FROM workflow_versions WHERE process_key = 'test.approval'`).Scan(&versionID, &from, &companyID)
	if err != nil {
		t.Fatal(err)
	}
	if !from.Equal(catalogToday) || companyID != nil {
		t.Fatalf("version = from %v company %v, want the sync date and all companies", from, companyID)
	}
	var approver, escalation string
	var hours int
	err = pool.QueryRow(context.Background(), `SELECT approver_permission, escalation_permission, time_limit_hours FROM workflow_steps WHERE version_id = $1 AND step_order = 1`, versionID).Scan(&approver, &escalation, &hours)
	if err != nil {
		t.Fatal(err)
	}
	if approver != "settings:approve" || escalation != "company:access:all" || hours != 72 {
		t.Fatalf("step = %q %q %d", approver, escalation, hours)
	}

	// An administrator cancels the seeded version; the sync must not seed a second one (N4: once).
	if _, err := pool.Exec(context.Background(), `UPDATE workflow_versions SET cancelled_at = now() WHERE id = $1`, versionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE template_versions SET cancelled_at = now()`); err != nil {
		t.Fatal(err)
	}
	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}

	if got.SeededWorkflowVersions != 0 || got.SeededTemplateVersions != 0 {
		t.Fatalf("result = %+v, want no new seed", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_versions`); n != 1 {
		t.Fatalf("workflow versions = %d, want 1", n)
	}
}

// BR2 and BR36 (AC43): production code declares no business parameter of the Settings module. The parameters
// are the three Web Push keys of module me (BR35), owned by "notification", and the twelve hr-core and import keys of
// platform/hrsettings, owned by "employee" and "organization" (plan N8). The invariants of issue #11 stay in
// code and have no entry.
func TestProductionCatalogHoldsOnlyThePushAndHRCoreParameters(t *testing.T) { // AC43, BR35
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}

	var keys []string
	for _, p := range reg.Parameters() {
		keys = append(keys, p.Key.String())
		if !slices.Contains([]string{"notification", "employee", "organization", "announcement", "calendar", "privacy-notice", "schedule", "settings", "attendance", "auth", "leave", "permohonan", "overtime"}, p.OwnerModule) {
			t.Errorf("%s: owner module = %q, want notification, employee, organization, announcement, calendar, privacy-notice, schedule, settings, attendance, auth, leave, permohonan, or overtime", p.Key, p.OwnerModule)
		}
	}
	want := []string{
		"announcement.ack_required_default", "announcement.default_display_days", "announcement.max_listed_employees",
		"announcement.max_recipients", "announcement.reminder_hour", "announcement.reminder_offsets",
		// The ten keys of attendance BR30 (T9).
		"attendance.anomaly.not_clocked_in_after_minutes", "attendance.break.fallback_allowance_minutes", "attendance.clock_in.window_before_minutes",
		"attendance.clock_out.cutoff_hours_after_end", "attendance.early_leave.tolerance_minutes",
		"attendance.evidence.retention_months", "attendance.flag.action", "attendance.gps.max_accuracy_meters",
		"attendance.late.tolerance_minutes", "attendance.request.deadline_days",
		// The three link keys (account activation AA-BR4, AA-BR13) and the two sensitive session keys of
		// platform/authsettings (session persistence SP-BR2, SP-BR3).
		"auth.link.activate_days", "auth.link.default_country_code", "auth.link.reset_minutes",
		"auth.session_absolute_days", "auth.session_idle_days",
		"calendar.import.max_file_kib", "calendar.import.max_items", "calendar.import.max_rows",
		"calendar.source_day_types", "calendar.sync.enabled", "calendar.sync.years_ahead",
		"employee.import.credential_ttl_hours", "employee.import.expiry_days", "employee.import.max_new_positions",
		"employee.import.max_rows",
		"employee.number.format", "employee.password_change.deadline_days", "employee.required_fields",
		"employee.username.self_change_interval_days",
		// The eight Cuti keys of settings/delta-time-off.md §4 (T23).
		"leave.adjust_import.max_rows", "leave.annual.carry_over_max_days", "leave.annual.days", "leave.annual.eligible",
		"leave.annual.expiry_months", "leave.annual.period_months", "leave.comp.expiry_days", "leave.type.max_days_per_request",
		"master_data.import.max_rows",
		"name_tidy.rules",
		"notification.push_content_mode", "notification.push_ttl_seconds", "notification.push_types", "notification.quiet_hours",
		"organization.assignment.backdate_max_days", "organization.assignment.priority",
		"organization.contract.expiry_window_days", "organization.contract.fixed_term_max_years",
		// The six Lembur and three Permohonan keys (T23).
		"overtime.eligible", "overtime.holiday_work.full_day_min_percent", "overtime.holiday_work.half_day_min_percent",
		"overtime.max_minutes_per_day", "overtime.max_minutes_per_week", "overtime.realization.delay_minutes",
		"permohonan.attachment.from_day", "permohonan.backdate.max_work_days", "permohonan.expire_after_days",
		"privacy_notice.ack_grace_days", "privacy_notice.material_categories",
		// The schedule keys of platform/plannedwork (plan N5, T57).
		"schedule.break.min_continuous_minutes", "schedule.conflict.rules",
		"schedule.cycle.max_weeks", "schedule.flexible.limits",
		"schedule.import.max_file_bytes", "schedule.import.max_rows", "schedule.pattern.default_break",
		"schedule.rest.min_hours_between_shifts", "schedule.rest.weekly_days_off",
		"schedule.rest.weekly_window_days", "schedule.roster.bulk_max_periods", "schedule.roster.correction_max_days",
		"schedule.roster.period_days", "schedule.roster.start_weekday", "schedule.work_mode.by_arrangement",
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("production catalog keys = %v, want %v", keys, want)
	}
}

// A9, AC77: the production sync seeds the first value of the list of types and of the TTL, and none for the
// sensitive content mode. A second run writes nothing.
func TestProductionCatalogSyncSeedsThePushFirstValues(t *testing.T) { // A9, AC77
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	// Three push values (types, TTL, and the quiet hours value that is off), six hr-core values (plan N8), five calendar and privacy-notice values (T9,
	// and the source day type map of calendar BR23), six announcement values, the three calendar import caps (T51),
	// fifteen schedule values (plan N5, T57, and the two import caps of T44), the Data Master import row cap
	// (settings BR43), six employee-import values, and the ten attendance values (BR30, T9).
	// The country code of the account links adds one (AA-BR13). The two link lifetimes are sensitive and seed nothing.
	// The name tidy-up rules add one (BR71).
	// The three time off keys that are not sensitive add three (T23): the adjustment import cap, the expire window,
	// and the realization delay. The other fourteen time off keys are sensitive and seed nothing.
	if got.SeededParameterVersions != 60 {
		t.Fatalf("seeded parameter versions = %d, want 60 (types, TTL, quiet hours, six hr-core keys, five calendar and privacy-notice keys, six announcement keys, three import caps, fifteen schedule keys, the Data Master import row cap, six employee import keys, ten attendance keys, the link country code, the name tidy-up rules, and three time off keys)", got.SeededParameterVersions)
	}
	var rowCap string
	if err := pool.QueryRow(context.Background(),
		`SELECT value::text FROM settings_parameter_versions WHERE parameter_key = 'master_data.import.max_rows' AND scope_level = 'global'`).Scan(&rowCap); err != nil || rowCap != "1000" {
		t.Fatalf("master_data.import.max_rows first value = %q (%v), want 1000 (BR43)", rowCap, err)
	}
	for key, want := range map[string]string{
		"notification.push_types":        `{"types": ["GENERAL"]}`,
		"notification.push_ttl_seconds":  `86400`,
		"notification.push_content_mode": "",
	} {
		var value *string
		err := pool.QueryRow(context.Background(),
			`SELECT value::text FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_level = 'global'`, key).Scan(&value)
		if want == "" {
			if err == nil {
				t.Fatalf("%s has a version, want none (sensitive)", key)
			}
			continue
		}
		if err != nil || value == nil || *value != want {
			t.Fatalf("%s first value = %v (%v), want %s", key, value, err, want)
		}
	}
	if second, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil || second.Changed() {
		t.Fatalf("second run = %+v, %v; want no change", second, err)
	}
}

// AC52, BR35: a maker who proposes a value of a push parameter for the scope of one company is refused,
// through the real route and the real catalog. The global scope level is the only one that the keys allow.
func TestAMakerCannotProposeACompanyScopeValueOfAPushParameter(t *testing.T) { // AC52
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}
	dbtest.ResetAccessData(t, pool)
	dbtest.SeedBase(t, pool, []string{"settings:manage"})
	dbtest.SeedRefreshToken(t, pool, "rt-maker", "acc", "famaker", time.Hour, false)
	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := tokens.EncryptAccess(
		auth.AccessClaims{Sub: "acc", Role: "r", Perms: []string{"settings:manage"}, Email: "acc@example.test", Fid: "famaker"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	h := testHandler(t, nil)

	for _, c := range []struct{ key, value string }{
		{"notification.push_types", `{"types":["GENERAL"]}`},
		{"notification.push_ttl_seconds", `3600`},
		{"notification.push_content_mode", `"full"`},
		{"notification.quiet_hours", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`}, // AC87
	} {
		body := `{"scope_level":"company","scope_id":"11111111-1111-4111-8111-111111111111","value":` + c.value +
			`,"effective_from":"2027-06-01","reason":"Uji cakupan perusahaan","idempotency_key":"22222222-2222-4222-8222-222222222222"}`
		req := httptest.NewRequest(http.MethodPost, "/api/app/settings/parameters/"+c.key+"/versions", strings.NewReader(body))
		req.Header.Set("X-BFF-Secret", testSecret)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 422: %s", c.key, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "scope_level") {
			t.Fatalf("%s: the error does not name scope_level: %s", c.key, rec.Body.String())
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_parameter_versions WHERE scope_level = 'company'`); n != 0 {
		t.Fatalf("company versions = %d, want none", n)
	}
}

// N4: the seeded workflow of settings.change_approval has one step, so a sensitive change can be approved.
func TestProductionCatalogSeedsTheChangeApprovalWorkflow(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	// Each module with an approval flow seeds its own first version; a new module must not break this test.
	for _, process := range []string{"settings.change_approval", "calendar.change_approval", "privacy_notice.publication"} {
		if n := countRows(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key = $1 AND company_id IS NULL AND effective_from = $2`, process, catalogToday); n != 1 {
			t.Fatalf("seeded versions of %s = %d, want 1 (result %+v)", process, n, got)
		}
	}
	var approver, escalation string
	var hours int
	err = pool.QueryRow(context.Background(), `
		SELECT s.approver_permission, s.escalation_permission, s.time_limit_hours
		FROM workflow_versions v JOIN workflow_steps s ON s.version_id = v.id
		WHERE v.process_key = 'settings.change_approval' AND v.company_id IS NULL AND v.effective_from = $1`, catalogToday).Scan(&approver, &escalation, &hours)
	if err != nil {
		t.Fatal(err)
	}
	if approver != "settings:approve" || escalation != "company:access:all" || hours != 72 {
		t.Fatalf("step = %q %q %d", approver, escalation, hours)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_steps s JOIN workflow_versions v ON v.id = s.version_id WHERE v.process_key = 'settings.change_approval'`); n != 1 {
		t.Fatalf("steps = %d, want 1", n)
	}
	if second, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil || second.Changed() {
		t.Fatalf("second run = %+v, %v; want no change", second, err)
	}
}

// N5, S06, S19: the preview routes of the Data Master imports carry a file above the 1 MiB default, so each is an
// exact literal in uploadPaths. DefaultBodyLimit compares with slices.Contains, so a pattern would not match.
func TestUploadPathsHoldTheTenImportPreviewPaths(t *testing.T) { // N5
	lists := []string{"companies", "locations", "location-types", "employee-types", "work-arrangements", "assignment-types", "status-change-reasons"}
	var want []string
	for _, list := range lists {
		want = append(want, "/api/app/settings/master-data/import/"+list+"/preview")
	}
	want = append(want,
		"/api/app/organization/contract-types/import/preview",
		"/api/app/rbac/divisions/import/preview",
		"/api/app/rbac/positions/import/preview")

	for _, path := range want {
		if !slices.Contains(uploadPaths, path) {
			t.Errorf("uploadPaths lacks %s", path)
		}
		if strings.ContainsAny(path, "{}*") {
			t.Errorf("%s is a pattern; uploadPaths needs a literal path", path)
		}
	}
	for _, path := range []string{"/api/app/me/photo", "/api/app/me/signature"} {
		if !slices.Contains(uploadPaths, path) {
			t.Errorf("uploadPaths lost %s", path)
		}
	}
}

// firstValueParameter is a non-sensitive parameter with a first value (DECISION A12).
func firstValueParameter() settings.Parameter {
	return settings.Parameter{
		Key: settings.NewKey("test.first_ttl"), OwnerModule: "test", Name: "Name of test.first_ttl", ValueType: settings.ValueInteger,
		Unit: "seconds", ValueSchema: json.RawMessage(`{"type":"integer","minimum":60}`), FirstValue: json.RawMessage(`86400`),
		ScopeLevels: []settings.ScopeLevel{settings.LevelGlobal},
	}
}

func TestCatalogSyncSeedsTheFirstValueOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t, []settings.Parameter{firstValueParameter()}, nil, nil)

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.SeededParameterVersions != 1 || !got.Changed() {
		t.Fatalf("result = %+v, want one seeded parameter version", got)
	}
	var value string
	var from time.Time
	var level string
	var company, location, division, position, employeeType *string
	err = pool.QueryRow(context.Background(),
		`SELECT value::text, effective_from, scope_level::text, company_id, location_id, division_id, position_id, employee_type_id
		 FROM settings_parameter_versions WHERE parameter_key = 'test.first_ttl' AND cancelled_at IS NULL`).
		Scan(&value, &from, &level, &company, &location, &division, &position, &employeeType)
	if err != nil {
		t.Fatal(err)
	}
	if value != "86400" || !from.Equal(catalogToday) || level != "global" ||
		company != nil || location != nil || division != nil || position != nil || employeeType != nil {
		t.Fatalf("version = value %s from %v level %s, want 86400 from the sync day at the global level", value, from, level)
	}

	// A second sync on a later day changes nothing (the seed runs once).
	again, err := SyncCatalog(context.Background(), pool, reg, catalogToday.AddDate(0, 0, 3))
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed() {
		t.Fatalf("second run = %+v, want no change", again)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_parameter_versions`); n != 1 {
		t.Fatalf("parameter versions = %d, want 1", n)
	}
}

func TestCatalogSyncKeepsAnExistingVersionOverTheFirstValue(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	plain := firstValueParameter()
	plain.FirstValue = nil
	if _, err := SyncCatalog(context.Background(), pool, mustRegistry(t, []settings.Parameter{plain}, nil, nil), catalogToday); err != nil {
		t.Fatal(err)
	}
	insertGlobalVersion(t, pool, "test.first_ttl", `120`)

	got, err := SyncCatalog(context.Background(), pool, mustRegistry(t, []settings.Parameter{firstValueParameter()}, nil, nil), catalogToday.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}

	if got.SeededParameterVersions != 0 {
		t.Fatalf("result = %+v, want no seed for a key with a version", got)
	}
	var value string
	if err := pool.QueryRow(context.Background(), `SELECT value::text FROM settings_parameter_versions WHERE parameter_key = 'test.first_ttl'`).Scan(&value); err != nil {
		t.Fatalf("exactly one version must remain: %v", err)
	}
	if value != "120" {
		t.Fatalf("value = %s, want the stored 120", value)
	}
}

// A cancelled version still counts as a version: an administrator who cancelled it is not overruled.
func TestCatalogSyncDoesNotSeedAgainAfterACancelledVersion(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t, []settings.Parameter{firstValueParameter()}, nil, nil)
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE settings_parameter_versions SET cancelled_at = now()`); err != nil {
		t.Fatal(err)
	}

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}

	if got.SeededParameterVersions != 0 {
		t.Fatalf("result = %+v, want no second seed", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM settings_parameter_versions`); n != 1 {
		t.Fatalf("parameter versions = %d, want 1", n)
	}
}

func TestProductionCatalogRegistersTheFiveTimeOffProcesses(t *testing.T) {
	reg, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]settings.Process{}
	for _, p := range reg.Processes() {
		got[p.Key] = p
	}

	// The HR key of each process is the HR step key, never the queue key (delta-time-off.md, "HR step keys").
	for key, hrKey := range map[string]string{
		"permohonan.time_off": "permohonan:hr-step:approve", "permohonan.day_change": "permohonan:hr-step:approve",
		"permohonan.attendance": "permohonan:hr-step:approve", "overtime.order": "overtime:hr-step:approve",
		"overtime.order_rest_day": "overtime:hr-step:approve",
	} {
		p, ok := got[key]
		if !ok {
			t.Fatalf("process %q is not registered", key)
		}
		if !p.AllowsAtasan || len(p.FirstSteps) != 0 || !slices.Equal(p.ApproverPermissions, []string{hrKey}) {
			t.Fatalf("process %q = %+v, want AllowsAtasan, no first steps, and the HR key list [%s]", key, p, hrKey)
		}
	}
	if got["settings.change_approval"].AllowsAtasan {
		t.Fatal("a maker-checker process must not allow ATASAN")
	}
}

// atasanProcess is a process that allows ATASAN and has no first steps (plan N5, T89).
func atasanProcess(key string) settings.Process {
	return settings.Process{
		Key: key, Name: "Process " + key, ApproverPermissions: []string{"permohonan:hr-step:approve"}, AllowsAtasan: true,
	}
}

func TestCatalogSyncWritesAnAtasanProcessWithNoVersion(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t, nil, []settings.Process{atasanProcess("test.atasan"), catalogProcess("test.plain")}, nil)

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday)
	if err != nil {
		t.Fatal(err)
	}

	if got.Processes.Inserted != 2 || got.SeededWorkflowVersions != 1 {
		t.Fatalf("result = %+v, want 2 processes and only the plain one seeded", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_processes WHERE key = 'test.atasan' AND allows_atasan`); n != 1 {
		t.Fatalf("atasan process rows with allows_atasan = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_processes WHERE key = 'test.plain' AND NOT allows_atasan`); n != 1 {
		t.Fatalf("plain process rows with allows_atasan false = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key = 'test.atasan'`); n != 0 {
		t.Fatalf("atasan process versions = %d, want none", n)
	}
}

func TestCatalogSyncOfAnAtasanProcessIsANoOpOnTheSecondRun(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t, nil, []settings.Process{atasanProcess("test.atasan")}, nil)
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}

	if got.Changed() {
		t.Fatalf("second sync = %+v, want no change", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key = 'test.atasan'`); n != 0 {
		t.Fatalf("versions = %d, want none", n)
	}
}

// A registered process that already holds a version is never a removal candidate, with or without first steps.
func TestCatalogSyncKeepsAnAtasanProcessThatHoldsAVersion(t *testing.T) {
	pool := dbtest.Pool(t)
	resetCatalogTables(t, pool)
	reg := mustRegistry(t, nil, []settings.Process{atasanProcess("test.atasan")}, nil)
	if _, err := SyncCatalog(context.Background(), pool, reg, catalogToday); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO workflow_versions (process_key, effective_from, updated_at) VALUES ('test.atasan', '2026-12-22', now())`); err != nil {
		t.Fatal(err)
	}

	got, err := SyncCatalog(context.Background(), pool, reg, catalogToday.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}

	if got.Changed() {
		t.Fatalf("sync = %+v, want no change", got)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_versions WHERE process_key = 'test.atasan'`); n != 1 {
		t.Fatalf("versions = %d, want the one stored version", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM workflow_processes WHERE key = 'test.atasan'`); n != 1 {
		t.Fatalf("process rows = %d, want 1", n)
	}
}
