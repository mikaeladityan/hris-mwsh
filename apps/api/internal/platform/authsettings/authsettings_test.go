package authsettings_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// SP-BR2, SP-BR3: the catalog holds the two keys, each global only and sensitive, with no first value
// (a sensitive key cannot have one; the code default applies until the first approved version).
func TestRegisterCatalogHoldsTheTwoSessionKeys(t *testing.T) {
	reg := settings.NewRegistry()
	if err := authsettings.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	got := map[string]settings.Parameter{}
	for _, p := range reg.Parameters() {
		got[p.Key.String()] = p
	}
	if len(got) != 2 {
		t.Fatalf("parameters = %d, want 2", len(got))
	}
	for _, key := range []string{"auth.session_idle_days", "auth.session_absolute_days"} {
		p, ok := got[key]
		if !ok {
			t.Fatalf("key %s is missing", key)
		}
		if !p.Sensitive || len(p.FirstValue) != 0 || len(p.ScopeLevels) != 1 || p.ScopeLevels[0] != settings.LevelGlobal {
			t.Fatalf("%s: sensitive = %v, first value = %q, scopes = %v; want sensitive, none, global only",
				key, p.Sensitive, p.FirstValue, p.ScopeLevels)
		}
	}
}

// The defaults sit inside the limits of their own key, and the idle default does not exceed the absolute default.
func TestDefaultsSitInsideTheLimits(t *testing.T) {
	if authsettings.DefaultIdleDays < authsettings.MinIdleDays || authsettings.DefaultIdleDays > authsettings.DefaultAbsoluteDays {
		t.Fatalf("idle default %d is outside [%d, absolute default %d]", authsettings.DefaultIdleDays, authsettings.MinIdleDays, authsettings.DefaultAbsoluteDays)
	}
	if authsettings.DefaultAbsoluteDays < authsettings.MinAbsoluteDays || authsettings.DefaultAbsoluteDays > authsettings.MaxAbsoluteDays {
		t.Fatalf("absolute default %d is outside [%d, %d]", authsettings.DefaultAbsoluteDays, authsettings.MinAbsoluteDays, authsettings.MaxAbsoluteDays)
	}
}
