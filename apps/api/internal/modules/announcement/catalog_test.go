package announcement_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// wantSeeds are the six keys of data.md → Settings parameters with their first values (AC42, AC55).
var wantSeeds = map[string]string{
	"announcement.ack_required_default": `true`,
	"announcement.default_display_days": `14`,
	"announcement.reminder_offsets":     `{"days":[1]}`,
	"announcement.max_recipients":       `5000`,
	"announcement.max_listed_employees": `500`,
	"announcement.reminder_hour":        `8`,
}

func catalog(t *testing.T) map[string]settings.Parameter {
	t.Helper()
	reg := settings.NewRegistry()
	if err := announcement.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	out := map[string]settings.Parameter{}
	for _, p := range reg.Parameters() {
		out[p.Key.String()] = p
	}
	return out
}

func compact(s string) string { return strings.NewReplacer(" ", "", "\n", "", "\t", "").Replace(s) }

// accepts reports whether the value passes the value schema of the parameter.
func accepts(t *testing.T, p settings.Parameter, value string) bool {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(p.ValueSchema))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("urn:test:schema", doc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("urn:test:schema")
	if err != nil {
		t.Fatal(err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(value)))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance) == nil
}

// AC42, AC55: the catalog declares the six keys, each with its first value, the global scope only, and no sensitivity.
func TestRegisterCatalogDeclaresTheSixKeys(t *testing.T) {
	got := catalog(t)
	if len(got) != len(wantSeeds) {
		t.Fatalf("parameters = %d, want %d (no key outside the announcement category)", len(got), len(wantSeeds))
	}
	for key, seed := range wantSeeds {
		p, ok := got[key]
		if !ok {
			t.Fatalf("key %s is missing", key)
		}
		if p.OwnerModule != "announcement" || p.Name == "" || p.Description == "" {
			t.Fatalf("%s: owner %q, name %q, description %q", key, p.OwnerModule, p.Name, p.Description)
		}
		if compact(string(p.FirstValue)) != seed {
			t.Fatalf("%s first value = %s, want %s", key, p.FirstValue, seed)
		}
		if p.Sensitive {
			t.Fatalf("%s must not be sensitive", key)
		}
		// A company-scope proposal has no level to use: the key is global only.
		if !slices.Equal(p.ScopeLevels, []settings.ScopeLevel{settings.LevelGlobal}) {
			t.Fatalf("%s scope levels = %v, want [global]", key, p.ScopeLevels)
		}
	}
}

// S22, AC55: the schema ceilings are the hard limits in code; HR cannot set a value beyond them.
func TestSchemasHoldTheHardLimits(t *testing.T) {
	got := catalog(t)
	cases := []struct {
		key       string
		good, bad []string
	}{
		{"announcement.max_recipients", []string{`1`, `20000`}, []string{`0`, `20001`, `1.5`, `"5"`}},
		{"announcement.max_listed_employees", []string{`1`, `1000`}, []string{`0`, `1001`, `-1`}},
		{"announcement.reminder_hour", []string{`0`, `23`}, []string{`-1`, `24`}},
		{"announcement.default_display_days", []string{`1`, `365`}, []string{`0`, `366`}},
		{"announcement.ack_required_default", []string{`true`, `false`}, []string{`1`, `"true"`, `null`}},
		{"announcement.reminder_offsets",
			[]string{`{"days":[]}`, `{"days":[0,1,2,3,30]}`},
			[]string{`{"days":[1,1]}`, `{"days":[31]}`, `{"days":[-1]}`, `{"days":[0,1,2,3,4,5]}`, `{"days":[1],"x":1}`, `{}`, `[1]`}},
	}
	for _, c := range cases {
		p := got[c.key]
		for _, v := range c.good {
			if !accepts(t, p, v) {
				t.Errorf("%s refuses %s, want accepted", c.key, v)
			}
		}
		for _, v := range c.bad {
			if accepts(t, p, v) {
				t.Errorf("%s accepts %s, want refused", c.key, v)
			}
		}
	}
}

// The three notification templates, with the placeholders that the kind allows (Settings BR24).
func TestRegisterCatalogDeclaresTheThreeTemplates(t *testing.T) {
	reg := settings.NewRegistry()
	if err := announcement.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"announcement.published_notice":          {"title", "due_date"},
		"announcement.reminder_notice":           {"title", "due_date"},
		"announcement.schedule_cancelled_notice": {"title"},
	}
	templates := reg.Templates()
	if len(templates) != len(want) {
		t.Fatalf("templates = %d, want %d", len(templates), len(want))
	}
	placeholder := regexp.MustCompile(`\{([a-z_]+)\}`)
	for _, tpl := range templates {
		allowed, ok := want[tpl.Key]
		if !ok {
			t.Fatalf("unexpected template %s", tpl.Key)
		}
		if tpl.Kind != settings.TemplateNotification || !slices.Equal(tpl.AllowedPlaceholders, allowed) {
			t.Fatalf("%s: kind %s, placeholders %v; want notification, %v", tpl.Key, tpl.Kind, tpl.AllowedPlaceholders, allowed)
		}
		for _, text := range []string{tpl.FirstTitle, tpl.FirstBody} {
			for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
				if !slices.Contains(allowed, m[1]) {
					t.Fatalf("%s uses {%s}, which the kind does not allow here", tpl.Key, m[1])
				}
			}
		}
	}
}

// The module registers into the shared catalog, and the sync on an empty database writes each first value once.
func TestSyncWritesEachFirstValueOnceAndTheReaderReturnsIt(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	clean := func() {
		mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'announcement.%'`)
	}
	clean()
	t.Cleanup(clean)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	on := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

	if _, err := app.SyncCatalog(ctx, e.pool, reg, on); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(ctx, e.pool, reg, on); err != nil {
		t.Fatal(err)
	}

	// The archtest settings-key-declared reads only string literals, so the keys come from the module constants.
	keyOf := map[string]settings.Key{
		"announcement.ack_required_default": announcement.KeyAckRequiredDefault,
		"announcement.default_display_days": announcement.KeyDefaultDisplayDays,
		"announcement.reminder_offsets":     announcement.KeyReminderOffsets,
		"announcement.max_recipients":       announcement.KeyMaxRecipients,
		"announcement.max_listed_employees": announcement.KeyMaxListedEmployees,
		"announcement.reminder_hour":        announcement.KeyReminderHour,
	}
	for key, seed := range wantSeeds {
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_parameter_versions WHERE parameter_key = $1`, key); n != 1 {
			t.Fatalf("%s has %d versions after two syncs, want 1", key, n)
		}
		got, err := settings.NewReader().Resolve(ctx, e.pool, keyOf[key], settings.Subject{}, on)
		if err != nil {
			t.Fatalf("resolve %s: %v", key, err)
		}
		if compact(string(got.Value)) != seed {
			t.Fatalf("%s resolves to %s, want %s", key, got.Value, seed)
		}
	}
	// No other Settings row of another category changed: the sync wrote nothing for a key outside the module.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_parameter_versions WHERE parameter_key LIKE 'announcement.%'`); n != len(wantSeeds) {
		t.Fatalf("announcement versions = %d, want %d", n, len(wantSeeds))
	}
}

// A reader on an empty catalog fails closed with ErrNoValue: the code holds no default (Settings BR7).
func TestReaderFailsClosedWhenNoVersionExists(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key LIKE 'announcement.%'`)

	_, err := settings.NewReader().Resolve(context.Background(), e.pool, announcement.KeyMaxRecipients, settings.Subject{},
		time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	if !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("error = %v, want ErrNoValue", err)
	}
}

// The archtest rule settings-key-declared: the clean copy passes (positive control); the copy without one catalog
// entry fails and names the key.
func TestArchtestNamesAKeyThatTheCatalogLacks(t *testing.T) {
	source, err := os.ReadFile("catalog.go")
	if err != nil {
		t.Fatal(err)
	}
	clean := t.TempDir()
	if err := os.WriteFile(filepath.Join(clean, "catalog.go"), source, 0o600); err != nil {
		t.Fatal(err)
	}
	vs, err := archtest.CheckSettingsKeys(clean)
	if err != nil || len(vs) != 0 {
		t.Fatalf("clean copy: violations = %v, err = %v; want none", vs, err)
	}

	entry := regexp.MustCompile(`Key:\s+KeyMaxRecipients,`)
	if !entry.Match(source) {
		t.Fatal("catalog entry of KeyMaxRecipients not found")
	}
	broken := t.TempDir()
	mutated := entry.ReplaceAll(source, []byte(`Key: KeyReminderHour,`))
	if err := os.WriteFile(filepath.Join(broken, "catalog.go"), mutated, 0o600); err != nil {
		t.Fatal(err)
	}
	vs, err = archtest.CheckSettingsKeys(broken)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].To != "announcement.max_recipients" {
		t.Fatalf("mutated copy: violations = %v, want one that names announcement.max_recipients", vs)
	}
}
