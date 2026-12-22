package hrsettings_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "hrsettings"))
}

// The six keys and their first values (plan N8, start bundle of 2026-12-22).
var wantSeeds = map[string]string{
	"employee.number.format":                     `{"width":4}`,
	"employee.required_fields":                   `{"fields":["birth_date","phone","personal_email"]}`,
	"organization.assignment.priority":           `{"PRIMARY":1,"TEMPORARY":2,"BUSINESS_TRAVEL":3}`,
	"organization.contract.expiry_window_days":   `30`,
	"organization.assignment.backdate_max_days":  `90`,
	"organization.contract.fixed_term_max_years": `5`,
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

// BR19, BR25: the catalog holds exactly the six keys, each with its seed, a global scope, and no approval flow.
func TestRegisterCatalogHoldsTheSixKeysWithTheirSeeds(t *testing.T) {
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
	if err != nil || strings.Join(fields, ",") != "birth_date,phone,personal_email" {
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
