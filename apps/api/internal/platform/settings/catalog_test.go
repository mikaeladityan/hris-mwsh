package settings_test

import (
	"encoding/json"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func TestNewKeyAcceptsTheCatalogFormat(t *testing.T) {
	for _, name := range []string{"test.max_items", "auth.login.attempt_max", "a1.b2"} {
		if got := settings.NewKey(name).String(); got != name {
			t.Fatalf("String() = %q, want %q", got, name)
		}
	}
}

// The format is the CHECK of settings_parameters.key (data.md). A bad literal fails at start-up.
func TestNewKeyPanicsOnABadFormat(t *testing.T) {
	for _, name := range []string{"", "nodot", "Test.upper", "test.", ".test", "test..x", "1test.x", "test.x-y", "test x.y"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("NewKey(%q) did not panic", name)
				}
			}()
			settings.NewKey(name)
		}()
	}
}

func validParameter(name string) settings.Parameter {
	return settings.Parameter{
		Key: settings.NewKey(name), OwnerModule: "test", Name: "Name", ValueType: settings.ValueInteger,
		ValueSchema: json.RawMessage(`{"type":"integer"}`),
		ScopeLevels: []settings.ScopeLevel{settings.LevelGlobal},
	}
}

func TestRegistryRefusesADuplicateKey(t *testing.T) {
	reg := settings.NewRegistry()
	if err := reg.AddParameter(validParameter("test.one")); err != nil {
		t.Fatal(err)
	}
	if err := reg.AddParameter(validParameter("test.one")); err == nil {
		t.Fatal("a second entry with the same key must fail")
	}
}

func TestRegistryRefusesAnIncompleteParameter(t *testing.T) {
	noKey := validParameter("test.one")
	noKey.Key = settings.Key{}
	noLevels := validParameter("test.two")
	noLevels.ScopeLevels = nil
	noSchema := validParameter("test.three")
	noSchema.ValueSchema = nil
	badType := validParameter("test.four")
	badType.ValueType = "money"
	badLevel := validParameter("test.five")
	badLevel.ScopeLevels = []settings.ScopeLevel{"galaxy"}
	for name, p := range map[string]settings.Parameter{"no key": noKey, "no levels": noLevels, "no schema": noSchema, "bad type": badType, "bad level": badLevel} {
		if err := settings.NewRegistry().AddParameter(p); err == nil {
			t.Fatalf("%s: AddParameter must fail", name)
		}
	}
}

func TestRegistryListsParametersInKeyOrder(t *testing.T) {
	reg := settings.NewRegistry()
	for _, name := range []string{"test.c", "test.a", "test.b"} {
		if err := reg.AddParameter(validParameter(name)); err != nil {
			t.Fatal(err)
		}
	}
	got := reg.Parameters()
	if len(got) != 3 || got[0].Key.String() != "test.a" || got[1].Key.String() != "test.b" || got[2].Key.String() != "test.c" {
		t.Fatalf("order = %v", got)
	}
}

func TestRegistryAddsProcessesAndTemplates(t *testing.T) {
	reg := settings.NewRegistry()
	proc := settings.Process{Key: "test.approval", Name: "Approval", ApproverPermissions: []string{"settings:approve"}}
	if err := reg.AddProcess(proc); err != nil {
		t.Fatal(err)
	}
	if err := reg.AddProcess(proc); err == nil {
		t.Fatal("a duplicate process must fail")
	}
	tpl := settings.Template{Key: "test.submitted", Name: "Submitted", Kind: settings.TemplateNotification, AllowedPlaceholders: []string{"target"}}
	if err := reg.AddTemplate(tpl); err != nil {
		t.Fatal(err)
	}
	if err := reg.AddTemplate(tpl); err == nil {
		t.Fatal("a duplicate template must fail")
	}
	if len(reg.Processes()) != 1 || len(reg.Templates()) != 1 {
		t.Fatalf("processes = %d, templates = %d", len(reg.Processes()), len(reg.Templates()))
	}
}
