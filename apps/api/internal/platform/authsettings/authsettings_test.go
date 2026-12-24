package authsettings_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func catalog(t *testing.T) map[string]settings.Parameter {
	t.Helper()
	reg := settings.NewRegistry()
	if err := authsettings.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	got := map[string]settings.Parameter{}
	for _, p := range reg.Parameters() {
		got[p.Key.String()] = p
	}
	return got
}

// AA-BR4, AA-BR13: the two lifetimes are global only and sensitive with no first value; the country code is global only,
// not sensitive, and seeds "62".
func TestRegisterCatalogHoldsTheThreeLinkKeys(t *testing.T) {
	got := catalog(t)
	for _, key := range []string{"auth.link.activate_days", "auth.link.reset_minutes"} {
		p, ok := got[key]
		if !ok {
			t.Fatalf("key %s is missing", key)
		}
		if !p.Sensitive || len(p.FirstValue) != 0 || len(p.ScopeLevels) != 1 || p.ScopeLevels[0] != settings.LevelGlobal {
			t.Fatalf("%s: sensitive = %v, first value = %q, scopes = %v; want sensitive, none, global only",
				key, p.Sensitive, p.FirstValue, p.ScopeLevels)
		}
	}
	p, ok := got["auth.link.default_country_code"]
	if !ok {
		t.Fatal("key auth.link.default_country_code is missing")
	}
	if p.Sensitive || string(p.FirstValue) != `"62"` || len(p.ScopeLevels) != 1 || p.ScopeLevels[0] != settings.LevelGlobal {
		t.Fatalf("country code: sensitive = %v, first value = %q, scopes = %v; want not sensitive, \"62\", global only",
			p.Sensitive, p.FirstValue, p.ScopeLevels)
	}
}

// The link defaults sit inside their limits, and the reader clamps a value outside them.
func TestLinkDefaultsSitInsideTheLimits(t *testing.T) {
	if authsettings.DefaultLinkActivateDays < authsettings.MinLinkActivateDays || authsettings.DefaultLinkActivateDays > authsettings.MaxLinkActivateDays {
		t.Fatalf("activate default %d is outside [%d, %d]", authsettings.DefaultLinkActivateDays, authsettings.MinLinkActivateDays, authsettings.MaxLinkActivateDays)
	}
	if authsettings.DefaultLinkResetMinutes < authsettings.MinLinkResetMinutes || authsettings.DefaultLinkResetMinutes > authsettings.MaxLinkResetMinutes {
		t.Fatalf("reset default %d is outside [%d, %d]", authsettings.DefaultLinkResetMinutes, authsettings.MinLinkResetMinutes, authsettings.MaxLinkResetMinutes)
	}
}

// With no reader, the code defaults apply: 7 days, 60 minutes, country code 62 (AA-AC3).
func TestReadLinkSettingsWithoutReaderGivesTheDefaults(t *testing.T) {
	got, err := authsettings.ReadLinkSettings(context.Background(), nil, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Activate() != 7*24*time.Hour || got.Reset() != time.Hour || got.DefaultCountryCode != "62" {
		t.Fatalf("settings = %+v, want 7 days, 60 minutes, 62", got)
	}
}

// SP-BR2, SP-BR3: the catalog holds the two keys, each global only and sensitive, with no first value
// (a sensitive key cannot have one; the code default applies until the first approved version).
func TestRegisterCatalogHoldsTheTwoSessionKeys(t *testing.T) {
	got := catalog(t)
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
