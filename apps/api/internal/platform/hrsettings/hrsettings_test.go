package hrsettings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "hrsettings"))
}

// The twenty keys and their first values: the six of plan N8 (start bundle of 2026-12-22), the five of the
// calendar and privacy-notice delta (the source day type map of calendar BR23 is one of them) (settings README → Delta, calendar BR29, privacy-notice BR11 and BR21),
// and the six of the employee-import plan (T8 rework, r2 of 2026-12-23).
var wantSeeds = map[string]string{
	// The ten keys of attendance BR30 (data.md → Data rules). Each first value is the one of the README.
	"attendance.anomaly.not_clocked_in_after_minutes": `60`,
	"attendance.clock_in.window_before_minutes":       `180`,
	"attendance.late.tolerance_minutes":               `0`,
	"attendance.early_leave.tolerance_minutes":        `0`,
	"attendance.break.fallback_allowance_minutes":     `45`,
	"attendance.clock_out.cutoff_hours_after_end":     `12`,
	"attendance.request.deadline_days":                `7`,
	"attendance.evidence.retention_months":            `6`,
	"attendance.gps.max_accuracy_meters":              `50`,
	"attendance.flag.action": `{"OUT_OF_ZONE":"FLAG","STALE_LOCATION":"FLAG","IMPLAUSIBLE_TRAVEL":"FLAG","DUPLICATE_PHOTO":"FLAG",` +
		`"NEW_DEVICE":"FLAG","SHARED_DEVICE":"FLAG","NON_MOBILE_AGENT":"FLAG"}`,

	"master_data.import.max_rows":                 `1000`,
	"name_tidy.rules":                             `{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":3}`,
	"calendar.import.max_rows":                    `500`,
	"calendar.import.max_items":                   `100`,
	"calendar.import.max_file_kib":                `256`,
	"employee.import.max_rows":                    `1000`,
	"employee.import.expiry_days":                 `7`,
	"employee.import.max_new_positions":           `20`,
	"employee.import.credential_ttl_hours":        `24`,
	"employee.password_change.deadline_days":      `30`,
	"employee.username.self_change_interval_days": `90`,
	"employee.number.format":                      `{"width":4}`,
	"employee.required_fields":                    `{"fields":["birth_date","phone"]}`,
	"organization.assignment.priority":            `{"PRIMARY":1,"TEMPORARY":2,"BUSINESS_TRAVEL":3}`,
	"organization.contract.expiry_window_days":    `30`,
	"organization.assignment.backdate_max_days":   `90`,
	"organization.contract.fixed_term_max_years":  `5`,
	"calendar.source_day_types":                   `{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL","COLLECTIVE_LEAVE":"COLLECTIVE_LEAVE"}`,
	"calendar.sync.enabled":                       `true`,
	"calendar.sync.years_ahead":                   `1`,
	"privacy_notice.material_categories":          `{"codes":["NEW_DATA_CATEGORY","NEW_PURPOSE","NEW_RECIPIENT","LONGER_RETENTION","NEW_COLLECT_METHOD"]}`,
	"privacy_notice.ack_grace_days":               `0`,
}

func registry(t *testing.T) *settings.Registry {
	t.Helper()
	reg := settings.NewRegistry()
	if err := hrsettings.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	return reg
}

func compact(s string) string { return strings.NewReplacer(" ", "", "\n", "", "\t", "").Replace(s) }

// BR19, BR25: the catalog holds exactly the twenty keys, each with its seed, a global scope, and no approval flow.
// The key of r1, employee.import.retention_days, is gone (BR36 r2: no retention window).
func TestRegisterCatalogHoldsTheTwentyKeysWithTheirSeeds(t *testing.T) {
	got := map[string]settings.Parameter{}
	for _, p := range registry(t).Parameters() {
		got[p.Key.String()] = p
	}
	if len(got) != len(wantSeeds) {
		t.Fatalf("parameters = %d, want %d", len(got), len(wantSeeds))
	}
	for key, seed := range wantSeeds {
		p, ok := got[key]
		if !ok {
			t.Fatalf("key %s is missing", key)
		}
		if compact(string(p.FirstValue)) != seed {
			t.Fatalf("%s first value = %s, want %s", key, p.FirstValue, seed)
		}
		if p.Sensitive || len(p.ScopeLevels) != 1 || p.ScopeLevels[0] != settings.LevelGlobal {
			t.Fatalf("%s: sensitive = %v, scopes = %v; want global only, not sensitive", key, p.Sensitive, p.ScopeLevels)
		}
	}
}

// E-AC31, O-AC36 (BR19, BR25): the key archtest fails and names a key that the code reads while the catalog lacks it.
// The control copies the package, so the clean copy passes (positive control) and the copy without one seed key fails.
func TestE_AC31_O_AC36_TheArchtestNamesAKeyThatTheCatalogLacks(t *testing.T) {
	source, err := os.ReadFile("hrsettings.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ key, variable string }{
		{"employee.number.format", "KeyEmployeeNumberFormat"},
		{"organization.contract.expiry_window_days", "KeyContractExpiryWindowDays"},
	} {
		clean := t.TempDir()
		if err := os.WriteFile(filepath.Join(clean, "hrsettings.go"), source, 0o600); err != nil {
			t.Fatal(err)
		}
		vs, err := archtest.CheckSettingsKeys(clean)
		if err != nil || len(vs) != 0 {
			t.Fatalf("clean copy: violations = %v, err = %v; want none", vs, err)
		}

		// Remove the catalog entry of one key: its Key field now names another variable.
		entry := regexp.MustCompile(`Key:\s+` + c.variable + `,`)
		if !entry.Match(source) {
			t.Fatalf("catalog entry of %s not found", c.variable)
		}
		broken := t.TempDir()
		mutated := entry.ReplaceAll(source, []byte(`Key: KeyOrganizationAssignmentPriority,`))
		if err := os.WriteFile(filepath.Join(broken, "hrsettings.go"), mutated, 0o600); err != nil {
			t.Fatal(err)
		}
		vs, err = archtest.CheckSettingsKeys(broken)
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) != 1 || vs[0].To != c.key {
			t.Fatalf("mutated copy: violations = %v, want one that names %s", vs, c.key)
		}
	}
}

// policyFixture syncs the real catalog, so the Policy reads the seeds as a new deployment does.
func policyFixture(t *testing.T) (*hrsettings.Policy, *pgxpool.Pool) {
	t.Helper()
	pool := dbtest.Pool(t)
	clean := func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'organization.%' OR parameter_key LIKE 'employee.%'`); err != nil {
			t.Fatal(err)
		}
	}
	clean()
	t.Cleanup(clean)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), pool, reg, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	return hrsettings.NewPolicy(settings.NewReader()), pool
}

// Policy reads the seeds: priority per type code, the backdate limit N, and the fixed-term limit L.
func TestPolicyReadsTheSeededValues(t *testing.T) {
	p, pool := policyFixture(t)
	ctx := context.Background()
	on := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

	for code, want := range map[string]int32{"PRIMARY": 1, "TEMPORARY": 2, "BUSINESS_TRAVEL": 3} {
		got, ok, err := p.Priority(ctx, pool, code, on)
		if err != nil || !ok || got != want {
			t.Fatalf("priority of %s = %d, ok = %v, err = %v; want %d", code, got, ok, err, want)
		}
	}
	if _, ok, err := p.Priority(ctx, pool, "UNKNOWN_TYPE", on); err != nil || ok {
		t.Fatalf("priority of an unknown type: ok = %v, err = %v; want false, nil (BR2)", ok, err)
	}
	if got, err := p.BackdateMaxDays(ctx, pool, on); err != nil || got != 90 {
		t.Fatalf("backdate limit = %d, err = %v; want 90", got, err)
	}
	if got, err := p.FixedTermMaxYears(ctx, pool, on); err != nil || got != 5 {
		t.Fatalf("fixed-term limit = %d, err = %v; want 5", got, err)
	}
	if got, err := p.ExpiryWindowDays(ctx, pool, on); err != nil || got != 30 {
		t.Fatalf("expiry window = %d, err = %v; want 30 (BR22)", got, err)
	}
}

// Policy reads the number width and the required field list of the employee create (employee BR3, BR9).
func TestPolicyReadsTheEmployeeNumberWidthAndTheRequiredFields(t *testing.T) {
	p, pool := policyFixture(t)
	ctx := context.Background()
	on := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

	if got, err := p.NumberWidth(ctx, pool, on); err != nil || got != 4 {
		t.Fatalf("number width = %d, err = %v; want 4", got, err)
	}
	fields, err := p.RequiredFields(ctx, pool, on)
	if err != nil || strings.Join(fields, ",") != "birth_date,phone" {
		t.Fatalf("required fields = %v, err = %v; want the seed list", fields, err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'employee.%'`); err != nil {
		t.Fatal(err)
	}
	fresh := hrsettings.NewPolicy(settings.NewReader())
	if _, err := fresh.NumberWidth(ctx, pool, on); err == nil {
		t.Fatal("number width: want an error when no value exists (the code holds no default)")
	}
	if fields, err := fresh.RequiredFields(ctx, pool, on); err != nil || len(fields) != 0 {
		t.Fatalf("required fields = %v, err = %v; want none and no error", fields, err)
	}
}

// With no version, the priority is "not set" (BR2) and the two limits are errors: the code holds no default (BR25).
func TestPolicyFailsClosedWhenNoValueExists(t *testing.T) {
	_, pool := policyFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'organization.%'`); err != nil {
		t.Fatal(err)
	}
	reader := hrsettings.NewPolicy(settings.NewReader()) // a fresh reader: no cache of the seeds
	on := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

	if _, ok, err := reader.Priority(ctx, pool, "PRIMARY", on); err != nil || ok {
		t.Fatalf("priority: ok = %v, err = %v; want false, nil", ok, err)
	}
	if _, err := reader.BackdateMaxDays(ctx, pool, on); err == nil {
		t.Fatal("backdate limit: want an error when no value exists")
	}
	if _, err := reader.FixedTermMaxYears(ctx, pool, on); err == nil {
		t.Fatal("fixed-term limit: want an error when no value exists")
	}
}

// parameter returns one catalog parameter by key.
func parameter(t *testing.T, key string) settings.Parameter {
	t.Helper()
	for _, p := range registry(t).Parameters() {
		if p.Key.String() == key {
			return p
		}
	}
	t.Fatalf("key %s is missing", key)
	return settings.Parameter{}
}

func accepts(t *testing.T, p settings.Parameter, value string) bool {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(string(p.ValueSchema)))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("urn:test:schema", doc); err != nil {
		t.Fatal(err)
	}
	compiled, err := compiler.Compile("urn:test:schema")
	if err != nil {
		t.Fatal(err)
	}
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(value))
	if err != nil {
		t.Fatal(err)
	}
	return compiled.Validate(instance) == nil
}

// C-BR45, C-AC77 (Settings part): the three import caps are global integers owned by the calendar module with
// their range, and a value out of range is refused.
func TestTheCalendarImportCapsHaveTheirRange(t *testing.T) {
	for _, c := range []struct {
		key      string
		unit     string
		limits   string
		accept   []string
		refuse   []string
		firstVal string
	}{
		{"calendar.import.max_rows", "rows", `{"min":1,"max":2000}`, []string{`1`, `500`, `2000`}, []string{`0`, `2001`, `-1`, `"500"`, `1.5`}, `500`},
		{"calendar.import.max_items", "items", `{"min":1,"max":100}`, []string{`1`, `100`}, []string{`0`, `101`, `-1`, `"100"`}, `100`},
		{"calendar.import.max_file_kib", "KiB", `{"min":16,"max":2048}`, []string{`16`, `256`, `2048`}, []string{`15`, `2049`, `0`, `"256"`}, `256`},
	} {
		p := parameter(t, c.key)
		if p.OwnerModule != "calendar" || p.ValueType != settings.ValueInteger || p.Unit != c.unit || compact(string(p.Limits)) != c.limits {
			t.Fatalf("%s: owner %q type %q unit %q limits %s", c.key, p.OwnerModule, p.ValueType, p.Unit, p.Limits)
		}
		if compact(string(p.FirstValue)) != c.firstVal {
			t.Fatalf("%s first value = %s, want %s", c.key, p.FirstValue, c.firstVal)
		}
		for _, v := range c.accept {
			if !accepts(t, p, v) {
				t.Errorf("%s refuses %s, want accepted", c.key, v)
			}
		}
		for _, v := range c.refuse {
			if accepts(t, p, v) {
				t.Errorf("%s accepts %s, want refused", c.key, v)
			}
		}
	}
}

// C-BR45: the sync of the production catalog seeds the three import caps, so a reader returns the seed.
func TestTheCalendarImportCapsAreSeeded(t *testing.T) {
	pool := dbtest.Pool(t)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), pool, reg, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"calendar.import.max_rows":     "500",
		"calendar.import.max_items":    "100",
		"calendar.import.max_file_kib": "256",
	} {
		var value string
		if err := pool.QueryRow(context.Background(),
			`SELECT value::text FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_level = 'global'`, key).Scan(&value); err != nil || value != want {
			t.Fatalf("%s value = %q, err = %v; want %s", key, value, err, want)
		}
	}
}

// C-BR29, P-BR11, P-BR21: type, unit, range, owner, and the schema limits of the four new keys.
func TestTheFourNewKeysHaveTheirTypeUnitOwnerAndRange(t *testing.T) {
	enabled := parameter(t, "calendar.sync.enabled")
	years := parameter(t, "calendar.sync.years_ahead")
	material := parameter(t, "privacy_notice.material_categories")
	grace := parameter(t, "privacy_notice.ack_grace_days")

	if enabled.OwnerModule != "calendar" || enabled.ValueType != settings.ValueBoolean {
		t.Fatalf("calendar.sync.enabled: owner %q type %q, want calendar and boolean", enabled.OwnerModule, enabled.ValueType)
	}
	if years.OwnerModule != "calendar" || years.ValueType != settings.ValueInteger || years.Unit != "years" || compact(string(years.Limits)) != `{"min":0,"max":2}` {
		t.Fatalf("calendar.sync.years_ahead: owner %q type %q unit %q limits %s", years.OwnerModule, years.ValueType, years.Unit, years.Limits)
	}
	if material.OwnerModule != "privacy-notice" || material.ValueType != settings.ValueObject {
		t.Fatalf("privacy_notice.material_categories: owner %q type %q, want privacy-notice and object", material.OwnerModule, material.ValueType)
	}
	if grace.OwnerModule != "privacy-notice" || grace.ValueType != settings.ValueInteger || grace.Unit != "days" || compact(string(grace.Limits)) != `{"min":0,"max":90}` {
		t.Fatalf("privacy_notice.ack_grace_days: owner %q type %q unit %q limits %s", grace.OwnerModule, grace.ValueType, grace.Unit, grace.Limits)
	}

	for _, c := range []struct {
		p     settings.Parameter
		value string
		want  bool
	}{
		{enabled, `true`, true}, {enabled, `false`, true}, {enabled, `"yes"`, false}, {enabled, `1`, false},
		{years, `0`, true}, {years, `2`, true}, {years, `3`, false}, {years, `-1`, false},
		{grace, `0`, true}, {grace, `90`, true}, {grace, `91`, false}, {grace, `-1`, false},
		{material, `{"codes":[]}`, true}, {material, `{"codes":["NEW_PURPOSE"]}`, true},
		{material, `{"codes":["NEW_PURPOSE","NEW_PURPOSE"]}`, false}, // unique
		{material, `{"codes":"NEW_PURPOSE"}`, false}, {material, `{}`, false}, {material, `{"codes":[],"x":1}`, false},
	} {
		if got := accepts(t, c.p, c.value); got != c.want {
			t.Errorf("%s accepts %s = %v, want %v", c.p.Key, c.value, got, c.want)
		}
	}
	for _, p := range []settings.Parameter{enabled, years, material, grace} {
		if p.Sensitive {
			t.Errorf("%s is sensitive; BR14 forbids a first value on a sensitive key", p.Key)
		}
	}
}

// BR43 (AC64): the row cap of a Data Master import is an integer of rows, 1 to 5,000, owned by settings,
// not sensitive, with the global scope only. The seed (1,000) is checked in wantSeeds.
func TestMasterDataImportMaxRowsHasItsTypeUnitOwnerAndRange(t *testing.T) { // AC64, BR43
	p := parameter(t, "master_data.import.max_rows")

	if p.OwnerModule != "settings" || p.ValueType != settings.ValueInteger || p.Unit != "rows" || compact(string(p.Limits)) != `{"min":1,"max":5000}` {
		t.Fatalf("master_data.import.max_rows: owner %q type %q unit %q limits %s", p.OwnerModule, p.ValueType, p.Unit, p.Limits)
	}
	if p.Sensitive {
		t.Error("master_data.import.max_rows is sensitive; BR14 forbids a first value on a sensitive key")
	}
	for value, want := range map[string]bool{
		`1`: true, `1000`: true, `5000`: true, `0`: false, `-1`: false, `5001`: false, `1.5`: false, `"1000"`: false,
	} {
		if got := accepts(t, p, value); got != want {
			t.Errorf("master_data.import.max_rows accepts %s = %v, want %v", value, got, want)
		}
	}
}

// C-BR6, P-BR5 and the settings Delta: both processes with their first steps, approver keys, 72 hours, and escalation key.
func TestTheTwoProcessesHaveTheirFirstStepsAndEscalationKey(t *testing.T) {
	got := map[string]settings.Process{}
	for _, p := range processes(t) {
		got[p.Key] = p
	}

	calendar, ok := got["calendar.change_approval"]
	if !ok {
		t.Fatal("process calendar.change_approval is missing")
	}
	wantSteps := func(name string, p settings.Process, approvers ...string) {
		t.Helper()
		if len(p.FirstSteps) != len(approvers) {
			t.Fatalf("%s: %d first steps, want %d", name, len(p.FirstSteps), len(approvers))
		}
		for i, s := range p.FirstSteps {
			if s.ApproverPermission != approvers[i] || s.EscalationPermission != "company:access:all" || s.TimeLimitHours != 72 {
				t.Errorf("%s step %d = %+v, want approver %s, escalation company:access:all, 72 hours", name, i+1, s, approvers[i])
			}
		}
		if strings.Join(p.ApproverPermissions, ",") != strings.Join(approvers, ",") {
			t.Errorf("%s approver keys = %v, want %v", name, p.ApproverPermissions, approvers)
		}
	}
	wantSteps("calendar.change_approval", calendar, "calendar:approve")

	privacy, ok := got["privacy_notice.publication"]
	if !ok {
		t.Fatal("process privacy_notice.publication is missing")
	}
	wantSteps("privacy_notice.publication", privacy, "privacy-notice:review:security", "privacy-notice:review:legal", "privacy-notice:approve")
}

func processes(t *testing.T) []settings.Process {
	t.Helper()
	var out []settings.Process
	for _, p := range registryAll(t).Processes() {
		if strings.HasPrefix(p.Key, "calendar.") || strings.HasPrefix(p.Key, "privacy_notice.") {
			out = append(out, p)
		}
	}
	return out
}

// registryAll holds the entries that RegisterCatalog adds, including the processes and templates.
func registryAll(t *testing.T) *settings.Registry { return registry(t) }

var allowedPlaceholders = []string{"maker_name", "subject", "step_order", "decision", "checker_name"}

// Settings Delta, N13: one template per event of each module, with allowed placeholders from the existing set,
// and a first text that uses only its own allowed placeholders.
func TestTheNotificationTemplatesHaveAllowedPlaceholdersAndAFirstText(t *testing.T) {
	var got []settings.Template
	for _, tpl := range registry(t).Templates() {
		if strings.HasPrefix(tpl.Key, "calendar.") || strings.HasPrefix(tpl.Key, "privacy_notice.") {
			got = append(got, tpl)
		}
	}
	want := []string{
		"calendar.change_decided", "calendar.change_submitted", "calendar.step_escalated",
		"privacy_notice.published", "privacy_notice.rejected", "privacy_notice.step_decided",
		"privacy_notice.step_escalated", "privacy_notice.submitted",
	}
	keys := make([]string, len(got))
	for i, tpl := range got {
		keys[i] = tpl.Key
	}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("template keys = %v, want %v", keys, want)
	}

	placeholder := regexp.MustCompile(`\{([a-z_]+)\}`)
	for _, tpl := range got {
		if tpl.Kind != settings.TemplateNotification || len(tpl.AllowedPlaceholders) == 0 {
			t.Errorf("%s: kind %q, placeholders %v", tpl.Key, tpl.Kind, tpl.AllowedPlaceholders)
		}
		for _, p := range tpl.AllowedPlaceholders {
			if !contains(allowedPlaceholders, p) {
				t.Errorf("%s allows %q, which is not one of %v", tpl.Key, p, allowedPlaceholders)
			}
		}
		for _, text := range []string{tpl.FirstTitle, tpl.FirstBody} {
			for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
				if !contains(tpl.AllowedPlaceholders, m[1]) {
					t.Errorf("%s: the first text uses {%s}, which it does not allow", tpl.Key, m[1])
				}
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// The seed items of 00017 exist after test:setup, and the catalog sync seeds the processes, templates, and
// the four first values on top of them.
func TestTheSeedItemsAndTheCatalogSyncReachTheDatabase(t *testing.T) {
	_, pool := policyFixture(t)
	ctx := context.Background()
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if n := count(`SELECT count(*) FROM reference_list_items WHERE kind = 'day_type' AND active`); n != 6 {
		t.Fatalf("day_type items = %d, want 6", n)
	}
	if n := count(`SELECT count(*) FROM reference_list_items WHERE kind = 'privacy_change_category' AND active`); n != 7 {
		t.Fatalf("privacy_change_category items = %d, want 7", n)
	}
	for _, code := range []string{"HOLIDAY_NATIONAL", "COLLECTIVE_LEAVE"} {
		if n := count(`SELECT count(*) FROM reference_list_items WHERE kind = 'day_type' AND code = $1`, code); n != 1 {
			t.Fatalf("day_type %s: %d rows, want 1", code, n)
		}
	}
	if n := count(`SELECT count(*) FROM workflow_steps s JOIN workflow_versions v ON v.id = s.version_id
		WHERE v.process_key = 'privacy_notice.publication' AND v.company_id IS NULL`); n != 3 {
		t.Fatalf("privacy_notice.publication first steps = %d, want 3", n)
	}
	if n := count(`SELECT count(*) FROM workflow_steps s JOIN workflow_versions v ON v.id = s.version_id
		WHERE v.process_key = 'calendar.change_approval' AND v.company_id IS NULL`); n != 1 {
		t.Fatalf("calendar.change_approval first steps = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM template_versions WHERE template_key LIKE 'calendar.%' OR template_key LIKE 'privacy_notice.%'`); n != 8 {
		t.Fatalf("template versions = %d, want 8", n)
	}
	var value string
	if err := pool.QueryRow(ctx, `SELECT value::text FROM settings_parameter_versions WHERE parameter_key = 'calendar.sync.years_ahead'`).Scan(&value); err != nil || value != "1" {
		t.Fatalf("calendar.sync.years_ahead value = %q, err = %v; want 1", value, err)
	}
}

// C-AC32, P-AC32: no holiday day type and no category code appears in the production code of the two modules
// and their readers. The positive control: the seed migration holds them.
func TestC_AC32_P_AC32_NoDayTypeOrCategoryCodeIsInProductionCode(t *testing.T) {
	apiRoot := filepath.Join("..", "..", "..")
	codes := regexp.MustCompile(`HOLIDAY_NATIONAL|NEW_PURPOSE`)

	seed, err := os.ReadFile(filepath.Join(apiRoot, "migrations", "00017_calendar_privacy_seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// The Down section names the same codes to delete them; only the Up section seeds them.
	up, _, _ := bytes.Cut(seed, []byte("-- +goose Down"))
	if len(codes.FindAll(up, -1)) != 2 {
		t.Fatalf("positive control: the Up section of 00017 must hold HOLIDAY_NATIONAL and NEW_PURPOSE once each")
	}

	for _, dir := range []string{
		"internal/modules/calendar", "internal/modules/privacynotice",
		"internal/platform/calendar", "internal/platform/privacynotice",
	} {
		root := filepath.Join(apiRoot, dir)
		if _, err := os.Stat(root); os.IsNotExist(err) {
			continue // the module is not built yet
		}
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path) //nolint:gosec // a path under the repo's own source tree
			if err != nil {
				return err
			}
			if hit := codes.Find(src); hit != nil {
				t.Errorf("%s holds the code %s; the list comes from seed data (BR21)", path, hit)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// The bounds of settings/README.md: max_rows 1 to 2000, expiry_days 1 to 30, max_new_positions 0 to 200,
// credential_ttl_hours 1 to 72, deadline_days 1 to 365, username interval 0 to 365.
// The catalog refuses a first value outside them, so a deployment cannot start with a wrong seed, and the
// value schema that Settings uses for every later write is the same schema.
func TestImportParametersRefuseAValueOutsideTheirBounds(t *testing.T) {
	byKey := map[string]settings.Parameter{}
	for _, p := range registry(t).Parameters() {
		byKey[p.Key.String()] = p
	}
	for _, c := range []struct {
		key      string
		min, max int
	}{
		{"employee.import.max_rows", 1, 2000},
		{"employee.import.expiry_days", 1, 30},
		{"employee.import.max_new_positions", 0, 200},
		{"employee.import.credential_ttl_hours", 1, 72},
		{"employee.password_change.deadline_days", 1, 365},
		{"employee.username.self_change_interval_days", 0, 365},
	} {
		p, ok := byKey[c.key]
		if !ok {
			t.Fatalf("key %s is missing", c.key)
		}
		if compact(string(p.Limits)) != `{"min":`+strconv.Itoa(c.min)+`,"max":`+strconv.Itoa(c.max)+`}` {
			t.Fatalf("%s limits = %s, want min %d and max %d", c.key, p.Limits, c.min, c.max)
		}
		for _, value := range []int{c.min - 1, c.max + 1, -5} {
			candidate := p
			candidate.FirstValue = json.RawMessage(strconv.Itoa(value))
			if err := settings.NewRegistry().AddParameter(candidate); err == nil {
				t.Fatalf("%s: value %d accepted, want a refusal", c.key, value)
			}
		}
		for _, value := range []int{c.min, c.max} { // positive control: the bounds themselves pass
			candidate := p
			candidate.FirstValue = json.RawMessage(strconv.Itoa(value))
			if err := settings.NewRegistry().AddParameter(candidate); err != nil {
				t.Fatalf("%s: value %d refused: %v", c.key, value, err)
			}
		}
		candidate := p
		candidate.FirstValue = json.RawMessage(`"500"`) // a text value is not an integer
		if err := settings.NewRegistry().AddParameter(candidate); err == nil {
			t.Fatalf("%s: a text value was accepted", c.key)
		}
	}
}

// A second run of the catalog sync writes no second version of the six keys: the first value is written once.
func TestImportParametersGetOneVersionAndASecondSyncWritesNoMore(t *testing.T) {
	_, pool := policyFixture(t) // the fixture ran the first sync
	ctx := context.Background()
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	got, err := app.SyncCatalog(ctx, pool, reg, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.SeededParameterVersions != 0 {
		t.Fatalf("second sync seeded %d versions, want 0", got.SeededParameterVersions)
	}
	for _, key := range []string{
		"employee.import.max_rows", "employee.import.expiry_days", "employee.import.max_new_positions",
		"employee.import.credential_ttl_hours", "employee.password_change.deadline_days",
		"employee.username.self_change_interval_days",
	} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM settings_parameter_versions WHERE parameter_key = $1`, key).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("%s has %d versions after two syncs, want 1", key, n)
		}
	}
}

// BR19 pattern: the Policy reads the six numbers from Settings and holds no default. With no version, each read is an error.
func TestPolicyReadsTheImportAndDeadlineNumbersAndFailsClosed(t *testing.T) {
	p, pool := policyFixture(t)
	ctx := context.Background()
	on := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

	for _, c := range []struct {
		name string
		read func(*hrsettings.Policy) (int, error)
		want int
	}{
		{"import max rows", func(p *hrsettings.Policy) (int, error) { return p.ImportMaxRows(ctx, pool, on) }, 1000},
		{"import expiry days", func(p *hrsettings.Policy) (int, error) { return p.ImportExpiryDays(ctx, pool, on) }, 7},
		{"import max new positions", func(p *hrsettings.Policy) (int, error) { return p.ImportMaxNewPositions(ctx, pool, on) }, 20},
		{"import credential ttl hours", func(p *hrsettings.Policy) (int, error) { return p.ImportCredentialTTLHours(ctx, pool, on) }, 24},
		{"password deadline days", func(p *hrsettings.Policy) (int, error) { return p.PasswordDeadlineDays(ctx, pool, on) }, 30},
		{"username self change interval days", func(p *hrsettings.Policy) (int, error) { return p.UsernameSelfChangeIntervalDays(ctx, pool, on) }, 90},
	} {
		if got, err := c.read(p); err != nil || got != c.want {
			t.Fatalf("%s = %d, err = %v; want %d", c.name, got, err, c.want)
		}
	}

	if _, err := pool.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'employee.%'`); err != nil {
		t.Fatal(err)
	}
	fresh := hrsettings.NewPolicy(settings.NewReader())
	for _, c := range []struct {
		name string
		read func(*hrsettings.Policy) (int, error)
	}{
		{"import max rows", func(p *hrsettings.Policy) (int, error) { return p.ImportMaxRows(ctx, pool, on) }},
		{"import expiry days", func(p *hrsettings.Policy) (int, error) { return p.ImportExpiryDays(ctx, pool, on) }},
		{"import max new positions", func(p *hrsettings.Policy) (int, error) { return p.ImportMaxNewPositions(ctx, pool, on) }},
		{"import credential ttl hours", func(p *hrsettings.Policy) (int, error) { return p.ImportCredentialTTLHours(ctx, pool, on) }},
		{"password deadline days", func(p *hrsettings.Policy) (int, error) { return p.PasswordDeadlineDays(ctx, pool, on) }},
		{"username self change interval days", func(p *hrsettings.Policy) (int, error) { return p.UsernameSelfChangeIntervalDays(ctx, pool, on) }},
	} {
		if _, err := c.read(fresh); err == nil {
			t.Fatalf("%s: want an error when no value exists", c.name)
		}
	}
}

// ---- name tidy-up rules (employee BR71, BR79, AC169, AC175) ------------------------------------------

const nameTidyKey = "name_tidy.rules"

// AC169: the catalog registers name_tidy.rules with its Indonesian name and description, global level only.
func TestNameTidyRulesAreRegisteredWithTheirNameAndDescription(t *testing.T) { // AC169
	p := parameter(t, nameTidyKey)
	if p.Name != "Aturan perapian nama" {
		t.Fatalf("name = %q, want %q", p.Name, "Aturan perapian nama")
	}
	wantDescription := "Kata yang ditulis persis seperti daftar dan batas huruf kapital pendek saat nama disimpan."
	if p.Description != wantDescription {
		t.Fatalf("description = %q, want %q", p.Description, wantDescription)
	}
	if p.OwnerModule != "settings" || p.ValueType != settings.ValueObject {
		t.Fatalf("owner = %q, type = %q; want settings, object", p.OwnerModule, p.ValueType)
	}
}

// BR71, data.md: the first value and one bad value are checked against the schema. The check also shows that the
// validator accepts the pattern with \p{C}.
func TestNameTidyRulesSchemaAcceptsTheFirstValueAndRefusesBadValues(t *testing.T) {
	p := parameter(t, nameTidyKey)
	if !accepts(t, p, string(p.FirstValue)) {
		t.Fatalf("the schema refuses the first value %s", p.FirstValue)
	}
	if !accepts(t, p, `{"fixed_words":[],"short_capitals_max_letters":0}`) {
		t.Fatal("the schema refuses an empty list and a limit of 0")
	}
	words := func(n int) string {
		list := make([]string, n)
		for i := range list {
			list[i] = `"w` + strconv.Itoa(i) + `"`
		}
		return strings.Join(list, ",")
	}
	if !accepts(t, p, `{"fixed_words":[`+words(200)+`],"short_capitals_max_letters":10}`) {
		t.Fatal("the schema refuses 200 words and a limit of 10")
	}
	for name, value := range map[string]string{
		"a space":                `{"fixed_words":["dua kata"],"short_capitals_max_letters":3}`,
		"a no-break space":       "{\"fixed_words\":[\"dua\u00a0kata\"],\"short_capitals_max_letters\":3}",
		"an em space":            "{\"fixed_words\":[\"dua\u2003kata\"],\"short_capitals_max_letters\":3}",
		"a zero-width space":     "{\"fixed_words\":[\"dua\u200bkata\"],\"short_capitals_max_letters\":3}",
		"an empty word":          `{"fixed_words":[""],"short_capitals_max_letters":3}`,
		"a word of 31 letters":   `{"fixed_words":["` + strings.Repeat("a", 31) + `"],"short_capitals_max_letters":3}`,
		"201 words":              `{"fixed_words":[` + words(201) + `],"short_capitals_max_letters":3}`,
		"the same word twice":    `{"fixed_words":["de","de"],"short_capitals_max_letters":3}`,
		"a limit above 10":       `{"fixed_words":[],"short_capitals_max_letters":11}`,
		"a negative limit":       `{"fixed_words":[],"short_capitals_max_letters":-1}`,
		"a missing limit":        `{"fixed_words":[]}`,
		"a missing list":         `{"short_capitals_max_letters":3}`,
		"an extra property":      `{"fixed_words":[],"short_capitals_max_letters":3,"x":1}`,
		"a text instead of rule": `"bin"`,
	} {
		if accepts(t, p, value) {
			t.Errorf("the schema accepts %s: %s", name, value)
		}
	}
	// 30 letters is the longest word that the schema accepts.
	if !accepts(t, p, `{"fixed_words":["`+strings.Repeat("a", 30)+`"],"short_capitals_max_letters":3}`) {
		t.Fatal("the schema refuses a word of 30 letters")
	}
}

// nameTidyFixture syncs the catalog, then removes the name_tidy.rules versions, so each case writes its own.
func nameTidyFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	_, pool := policyFixture(t)
	clean := func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey); err != nil {
			t.Fatal(err)
		}
	}
	clean()
	t.Cleanup(func() {
		clean()
		// Give the next test the seed again.
		reg, err := app.NewCatalog()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := app.SyncCatalog(context.Background(), pool, reg, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	})
	return pool
}

func writeNameTidyValue(t *testing.T, pool *pgxpool.Pool, value string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', $2::jsonb, '2026-01-01', now())`, nameTidyKey, value); err != nil {
		t.Fatal(err)
	}
}

var nameTidyOn = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

// BR71, AC154, AC155, AC156: the loader builds the rules of the first value that the catalog sync wrote.
func TestNameTidyRulesLoadTheSeededFirstValue(t *testing.T) { // AC154, AC155, AC156
	// The template holds a first value that cmd/migrate wrote on the day of the migration, which is after nameTidyOn.
	// The fixture removes it; the sync below writes the first value from 2026-01-01 on, as the test name says.
	pool := nameTidyFixture(t)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), pool, reg, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	rules, err := hrsettings.NewPolicy(settings.NewReader()).NameTidyRules(context.Background(), pool, nameTidyOn)
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"a PT":           "A Pt",
		"Budi PT":        "Budi PT",
		"bin ANI":        "bin Ani",
		"bin AL":         "bin al",
		"Ahmad AL Faruq": "Ahmad AL Faruq",
	} {
		if got := nametidy.Tidy(in, rules); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", in, got, want)
		}
	}
}

// BR79: a missing value and an invalid value are errors. The code holds no default.
func TestNameTidyRulesLoaderFailsOnAMissingOrInvalidValue(t *testing.T) { // BR79
	pool := nameTidyFixture(t)
	ctx := context.Background()

	if _, err := hrsettings.NewPolicy(settings.NewReader()).NameTidyRules(ctx, pool, nameTidyOn); err == nil {
		t.Fatal("a missing value: want an error")
	} else if !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("a missing value: error = %v, want ErrNoValue inside", err)
	}

	for name, value := range map[string]string{
		"a text":              `"bin"`,
		"a missing limit":     `{"fixed_words":["bin"]}`,
		"a missing list":      `{"short_capitals_max_letters":3}`,
		"a wrong list type":   `{"fixed_words":"bin","short_capitals_max_letters":3}`,
		"a limit above 10":    `{"fixed_words":[],"short_capitals_max_letters":11}`,
		"a negative limit":    `{"fixed_words":[],"short_capitals_max_letters":-1}`,
		"a non-integer limit": `{"fixed_words":[],"short_capitals_max_letters":2.5}`,
		"a word with a space": `{"fixed_words":["dua kata"],"short_capitals_max_letters":3}`, // ntbe-r1-s10-F1
	} {
		if _, err := pool.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey); err != nil {
			t.Fatal(err)
		}
		writeNameTidyValue(t, pool, value)
		if _, err := hrsettings.NewPolicy(settings.NewReader()).NameTidyRules(ctx, pool, nameTidyOn); err == nil {
			t.Errorf("%s (%s): want an error", name, value)
		}
	}
}

// BR71: the schema type integer accepts 3.0, so the loader reads a stored 3.0 as 3 (ntbe-r1-s10-F2).
func TestNameTidyRulesLoaderReadsAWholeNumberWrittenWithAFraction(t *testing.T) {
	pool := nameTidyFixture(t)
	writeNameTidyValue(t, pool, `{"fixed_words":[],"short_capitals_max_letters":3.0}`)

	rules, err := hrsettings.NewPolicy(settings.NewReader()).NameTidyRules(context.Background(), pool, nameTidyOn)
	if err != nil {
		t.Fatal(err)
	}
	if got := nametidy.Tidy("Budi PT", rules); got != "Budi PT" {
		t.Fatalf("Tidy = %q, want Budi PT (limit 3)", got)
	}
}

// AC175: of two words with the same match key the loader keeps the first, on every read.
func TestNameTidyRulesLoaderKeepsTheFirstOfTwoWordsWithTheSameKey(t *testing.T) { // AC175
	pool := nameTidyFixture(t)
	ctx := context.Background()
	for _, c := range []struct{ value, want string }{
		{`{"fixed_words":["SE","se"],"short_capitals_max_letters":0}`, "Budi SE"},
		{`{"fixed_words":["se","SE"],"short_capitals_max_letters":0}`, "Budi se"},
	} {
		if _, err := pool.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey); err != nil {
			t.Fatal(err)
		}
		writeNameTidyValue(t, pool, c.value)
		for range 2 {
			rules, err := hrsettings.NewPolicy(settings.NewReader()).NameTidyRules(ctx, pool, nameTidyOn)
			if err != nil {
				t.Fatal(err)
			}
			if got := nametidy.Tidy("budi Se", rules); got != c.want {
				t.Fatalf("%s: Tidy = %q, want %q", c.value, got, c.want)
			}
		}
	}
}
