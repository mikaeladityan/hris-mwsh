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

// BR35: the catalog holds the three push keys of data.md, and nothing else.
func TestRegisterCatalogDeclaresTheThreePushKeys(t *testing.T) { // BR35
	got := pushCatalog(t)

	if len(got) != 3 {
		t.Fatalf("catalog has %d parameters, want 3", len(got))
	}
	for _, key := range []string{"notification.push_types", "notification.push_content_mode", "notification.push_ttl_seconds"} {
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
