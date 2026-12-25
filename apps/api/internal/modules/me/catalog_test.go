package me

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func pushCatalog(t *testing.T) map[string]platformsettings.Parameter {
	t.Helper()
	reg := platformsettings.NewRegistry()
	if err := RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	out := map[string]platformsettings.Parameter{}
	for _, p := range reg.Parameters() {
		out[p.Key.String()] = p
	}
	return out
}

// accepts reports whether the value passes the value schema of the parameter.
func accepts(t *testing.T, p platformsettings.Parameter, value string) bool {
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

// BR35, BR49: the catalog holds the three push keys and the quiet hours key of data.md, and nothing else.
func TestRegisterCatalogDeclaresThePushKeysAndQuietHours(t *testing.T) { // BR35, BR49
	got := pushCatalog(t)

	if len(got) != 4 {
		t.Fatalf("catalog has %d parameters, want 4", len(got))
	}
	for _, key := range []string{"notification.push_types", "notification.push_content_mode", "notification.push_ttl_seconds", "notification.quiet_hours"} {
		p, ok := got[key]
		if !ok {
			t.Fatalf("key %s is missing", key)
		}
		if p.OwnerModule != "notification" || p.Name == "" || p.Description == "" {
			t.Fatalf("%s: owner %q, name %q, description %q", key, p.OwnerModule, p.Name, p.Description)
		}
	}
}

// AC52, BR35: each push key has the global scope level only, so a company-scope value has no level to use.
func TestPushKeysHaveOnlyTheGlobalScopeLevel(t *testing.T) { // AC52
	for key, p := range pushCatalog(t) {
		if !slices.Equal(p.ScopeLevels, []platformsettings.ScopeLevel{platformsettings.LevelGlobal}) {
			t.Fatalf("%s: scope levels = %v, want [global]", key, p.ScopeLevels)
		}
	}
}

// A9, AC77, BR14: the list of types and the TTL have a first value; the content mode is sensitive and has none.
func TestPushKeysFirstValuesAndSensitivity(t *testing.T) { // A9, AC77
	got := pushCatalog(t)

	types := got[notify.KeyPushTypes.String()]
	if string(types.FirstValue) != `{"types":["GENERAL"]}` || types.Sensitive {
		t.Fatalf("push_types: first value %s, sensitive %v", types.FirstValue, types.Sensitive)
	}
	ttl := got[notify.KeyPushTTLSeconds.String()]
	if string(ttl.FirstValue) != "86400" || ttl.Sensitive || ttl.Unit != "seconds" {
		t.Fatalf("push_ttl_seconds: first value %s, sensitive %v, unit %q", ttl.FirstValue, ttl.Sensitive, ttl.Unit)
	}
	mode := got[notify.KeyPushContentMode.String()]
	if len(mode.FirstValue) != 0 || !mode.Sensitive {
		t.Fatalf("push_content_mode: first value %q, sensitive %v; want none and sensitive", mode.FirstValue, mode.Sensitive)
	}
}

// data.md → Settings values: the schemas.
func TestPushKeySchemasAcceptAndRefuseTheDocumentedValues(t *testing.T) {
	got := pushCatalog(t)
	for _, c := range []struct {
		key    string
		value  string
		accept bool
	}{
		{"notification.push_types", `{"types":["GENERAL"]}`, true},
		{"notification.push_types", `{"types":[]}`, true}, // an empty list turns push off
		{"notification.push_types", `{"types":["GENERAL","GENERAL"]}`, false},
		{"notification.push_types", `{"types":["OTHER"]}`, false},
		{"notification.push_types", `{"types":"GENERAL"}`, false},
		{"notification.push_types", `{}`, false},
		{"notification.push_types", `{"types":[],"extra":1}`, false},
		{"notification.push_content_mode", `"generic"`, true},
		{"notification.push_content_mode", `"full"`, true},
		{"notification.push_content_mode", `"verbose"`, false},
		{"notification.push_ttl_seconds", `60`, true},
		{"notification.push_ttl_seconds", `2419200`, true},
		{"notification.push_ttl_seconds", `59`, false},
		{"notification.push_ttl_seconds", `2419201`, false},
		{"notification.push_ttl_seconds", `"86400"`, false},
	} {
		if got2 := accepts(t, got[c.key], c.value); got2 != c.accept {
			t.Errorf("%s accepts %s = %v, want %v", c.key, c.value, got2, c.accept)
		}
	}
}

// BR49: the Go constant and the catalog entry name the same key.
func TestKeyQuietHoursIsTheCatalogKey(t *testing.T) { // BR49
	if notify.KeyQuietHours.String() != "notification.quiet_hours" {
		t.Fatalf("KeyQuietHours = %q, want notification.quiet_hours", notify.KeyQuietHours.String())
	}
	if _, ok := pushCatalog(t)[notify.KeyQuietHours.String()]; !ok {
		t.Fatal("the catalog has no entry for KeyQuietHours")
	}
}

// AC85, AC87, BR2, BR10, BR13: the quiet hours entry is global, not sensitive, and its first value is off.
func TestQuietHoursEntryIsGlobalNotSensitiveAndFirstValueIsOff(t *testing.T) { // AC85, AC87
	p := pushCatalog(t)[notify.KeyQuietHours.String()]

	if !slices.Equal(p.ScopeLevels, []platformsettings.ScopeLevel{platformsettings.LevelGlobal}) {
		t.Fatalf("scope levels = %v, want [global]", p.ScopeLevels)
	}
	if p.Sensitive || p.OwnerModule != "notification" || p.ValueType != platformsettings.ValueObject {
		t.Fatalf("sensitive %v, owner %q, type %v", p.Sensitive, p.OwnerModule, p.ValueType)
	}
	var first struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(p.FirstValue, &first); err != nil || first.Enabled {
		t.Fatalf("first value %s (%v), want enabled false", p.FirstValue, err)
	}
	if !accepts(t, p, string(p.FirstValue)) {
		t.Fatalf("first value %s fails the schema", p.FirstValue)
	}
	if p.Check == nil {
		t.Fatal("the entry has no Check hook")
	}
	if err := p.Check(p.FirstValue); err != nil {
		t.Fatalf("first value fails Check: %v", err)
	}
}

// data.md: the quiet hours schema and the Check hook (AC88, AC95).
func TestQuietHoursSchemaAndCheckAcceptAndRefuse(t *testing.T) { // AC88, AC95
	p := pushCatalog(t)[notify.KeyQuietHours.String()]
	for _, c := range []struct {
		name        string
		value       string
		schemaOK    bool
		checkOK     bool
		checkNeeded bool // the value passes the schema, so Check decides
	}{
		{"valid window", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`, true, true, true},
		{"UTC", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"UTC"}`, true, true, true},
		{"EST5EDT", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"EST5EDT"}`, true, true, true},
		{"GMT", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"GMT"}`, true, true, true},
		{"equal times", `{"enabled":true,"start":"22:00","end":"22:00","time_zone":"UTC"}`, true, false, true},
		{"Local", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Local"}`, true, false, true},
		{"unloadable zone", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Mars/Base"}`, true, false, true},
		{"24:00", `{"enabled":true,"start":"24:00","end":"06:00","time_zone":"UTC"}`, false, false, false},
		{"short time", `{"enabled":true,"start":"6:5","end":"06:00","time_zone":"UTC"}`, false, false, false},
		{"missing property", `{"enabled":true,"start":"22:00","end":"06:00"}`, false, false, false},
		{"extra property", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"UTC","extra":1}`, false, false, false},
		{"enabled is text", `{"enabled":"yes","start":"22:00","end":"06:00","time_zone":"UTC"}`, false, false, false},
		{"zone breaks the pattern", `{"enabled":true,"start":"22:00","end":"06:00","time_zone":"Asia//Jakarta"}`, false, false, false},
	} {
		if got := accepts(t, p, c.value); got != c.schemaOK {
			t.Errorf("%s: schema accepts = %v, want %v", c.name, got, c.schemaOK)
		}
		if c.checkNeeded {
			if err := p.Check(json.RawMessage(c.value)); (err == nil) != c.checkOK {
				t.Errorf("%s: Check error = %v, want ok %v", c.name, err, c.checkOK)
			}
		}
	}
}

// The first values pass their own schemas, and the limits match the schema bounds.
func TestPushKeyFirstValuesPassTheirSchemas(t *testing.T) {
	for key, p := range pushCatalog(t) {
		if len(p.FirstValue) > 0 && !accepts(t, p, string(p.FirstValue)) {
			t.Errorf("%s: first value %s fails its schema", key, p.FirstValue)
		}
	}
	ttl := pushCatalog(t)[notify.KeyPushTTLSeconds.String()]
	var limits struct{ Min, Max int }
	if err := json.Unmarshal(ttl.Limits, &limits); err != nil || limits.Min != 60 || limits.Max != 2419200 {
		t.Fatalf("limits = %s (%v), want min 60 and max 2419200", ttl.Limits, err)
	}
}
