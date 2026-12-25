package settings_test

import (
	"encoding/json"
	"errors"
	"strings"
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

// Time off amendment: the level leave_type (enum settings_scope_level) is a valid level of a catalog entry.
func TestRegistryAcceptsTheLeaveTypeScopeLevel(t *testing.T) {
	p := validParameter("test.leave_level")
	p.ScopeLevels = []settings.ScopeLevel{settings.LevelGlobal, settings.LevelLeaveType}

	if err := settings.NewRegistry().AddParameter(p); err != nil {
		t.Fatalf("AddParameter with leave_type: %v", err)
	}
	if settings.LevelLeaveType != "leave_type" {
		t.Fatalf("LevelLeaveType = %q, want leave_type", settings.LevelLeaveType)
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

func TestRegistryAcceptsAnAtasanProcessWithNoFirstSteps(t *testing.T) {
	reg := settings.NewRegistry()
	p := validProcess("test.atasan")
	p.FirstSteps = nil
	p.AllowsAtasan = true

	if err := reg.AddProcess(p); err != nil {
		t.Fatal(err)
	}

	if got := reg.Processes(); len(got) != 1 || !got[0].AllowsAtasan {
		t.Fatalf("processes = %+v", got)
	}
}

func TestRegistryAddsProcessesAndTemplates(t *testing.T) {
	reg := settings.NewRegistry()
	proc := validProcess("test.approval")
	if err := reg.AddProcess(proc); err != nil {
		t.Fatal(err)
	}
	if err := reg.AddProcess(proc); err == nil {
		t.Fatal("a duplicate process must fail")
	}
	tpl := validTemplate("test.submitted")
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

func validProcess(key string) settings.Process {
	return settings.Process{
		Key: key, Name: "Approval", ApproverPermissions: []string{"settings:approve"},
		FirstSteps: []settings.FirstStep{{ApproverPermission: "settings:approve", EscalationPermission: "company:access:all", TimeLimitHours: 72}},
	}
}

func validTemplate(key string) settings.Template {
	return settings.Template{
		Key: key, Name: "Submitted", Kind: settings.TemplateNotification, AllowedPlaceholders: []string{"target"},
		FirstTitle: "Title", FirstBody: "Body {target}",
	}
}

// towire-r1-s13-F1: a process that allows ATASAN needs no first step, so the message for too many steps names the upper
// bound only, and the message for a missing first step is kept for a process without ATASAN.
func TestRegistryMessagesNameTheRuleThatFailed(t *testing.T) {
	tooMany := validProcess("test.approval")
	tooMany.AllowsAtasan = true
	tooMany.FirstSteps = make([]settings.FirstStep, 11)
	for i := range tooMany.FirstSteps {
		tooMany.FirstSteps[i] = validProcess("x.y").FirstSteps[0]
	}
	err := settings.NewRegistry().AddProcess(tooMany)
	if err == nil || !strings.Contains(err.Error(), "at most 10 are allowed") || strings.Contains(err.Error(), "needs 1 to") {
		t.Fatalf("eleven steps with ATASAN: error = %v, want the upper bound and no minimum", err)
	}

	noSteps := validProcess("test.approval")
	noSteps.FirstSteps = nil
	err = settings.NewRegistry().AddProcess(noSteps)
	if err == nil || !strings.Contains(err.Error(), "needs 1 to 10 first steps") {
		t.Fatalf("no steps without ATASAN: error = %v, want the minimum of one step", err)
	}
}

// The first version is written by the catalog sync into tables with CHECKs (data.md): the registry
// refuses what those CHECKs would refuse, so a bad entry fails at start-up and not in the migration.
func TestRegistryRefusesAFirstVersionThatTheTablesRefuse(t *testing.T) {
	step := func(mutate func(*settings.FirstStep)) settings.Process {
		p := validProcess("test.approval")
		s := p.FirstSteps[0]
		mutate(&s)
		p.FirstSteps = []settings.FirstStep{s}
		return p
	}
	tooMany := validProcess("test.approval")
	tooMany.FirstSteps = make([]settings.FirstStep, 11)
	for i := range tooMany.FirstSteps {
		tooMany.FirstSteps[i] = validProcess("x.y").FirstSteps[0]
	}
	noSteps := validProcess("test.approval")
	noSteps.FirstSteps = nil
	atasanTooMany := tooMany
	atasanTooMany.AllowsAtasan = true
	for name, p := range map[string]settings.Process{
		"no steps":      noSteps,
		"atasan eleven": atasanTooMany,
		"eleven steps":  tooMany,
		"no approver":   step(func(s *settings.FirstStep) { s.ApproverPermission = "" }),
		"no escalation": step(func(s *settings.FirstStep) { s.EscalationPermission = "" }),
		"zero hours":    step(func(s *settings.FirstStep) { s.TimeLimitHours = 0 }),
		"721 hours":     step(func(s *settings.FirstStep) { s.TimeLimitHours = 721 }),
	} {
		if err := settings.NewRegistry().AddProcess(p); err == nil {
			t.Fatalf("%s: AddProcess must fail", name)
		}
	}

	noTitle := validTemplate("test.submitted")
	noTitle.FirstTitle = ""
	longTitle := validTemplate("test.submitted")
	longTitle.FirstTitle = strings.Repeat("a", 201)
	noBody := validTemplate("test.submitted")
	noBody.FirstBody = ""
	longBody := validTemplate("test.submitted")
	longBody.FirstBody = strings.Repeat("a", 2001)
	for name, tpl := range map[string]settings.Template{"no title": noTitle, "long title": longTitle, "no body": noBody, "long body": longBody} {
		if err := settings.NewRegistry().AddTemplate(tpl); err == nil {
			t.Fatalf("%s: AddTemplate must fail", name)
		}
	}
}

// DECISION A12 (Web Push): a non-sensitive parameter may carry a first value.
func TestRegistryAcceptsAFirstValueThatMeetsTheSchema(t *testing.T) {
	p := validParameter("test.first")
	p.FirstValue = json.RawMessage(`86400`)
	reg := settings.NewRegistry()
	if err := reg.AddParameter(p); err != nil {
		t.Fatalf("AddParameter: %v", err)
	}
	if got := string(reg.Parameters()[0].FirstValue); got != `86400` {
		t.Fatalf("FirstValue = %q, want it kept", got)
	}
}

// DECISION A12: a sensitive key needs approval (Settings BR14), so a first value would be a bypass.
func TestRegistryRefusesAFirstValueOnASensitiveKey(t *testing.T) {
	p := validParameter("test.secret")
	p.Sensitive = true
	p.FirstValue = json.RawMessage(`5`)
	err := settings.NewRegistry().AddParameter(p)
	if err == nil || !strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("AddParameter err = %v, want a refusal that names a sensitive key", err)
	}
}

func TestRegistryRefusesAFirstValueThatBreaksTheSchema(t *testing.T) {
	notInteger := validParameter("test.one")
	notInteger.FirstValue = json.RawMessage(`"text"`)
	notJSON := validParameter("test.two")
	notJSON.FirstValue = json.RawMessage(`{broken`)
	for name, p := range map[string]settings.Parameter{"schema mismatch": notInteger, "not JSON": notJSON} {
		if err := settings.NewRegistry().AddParameter(p); err == nil {
			t.Fatalf("%s: AddParameter must fail", name)
		}
	}
}

func TestRegistryAcceptsAParameterWithoutAFirstValue(t *testing.T) {
	sensitive := validParameter("test.secret")
	sensitive.Sensitive = true
	if err := settings.NewRegistry().AddParameter(sensitive); err != nil {
		t.Fatalf("a sensitive key without a first value must stay valid: %v", err)
	}
}

func refuseOdd(value json.RawMessage) error {
	if string(value)[len(value)-1]%2 == 1 {
		return errors.New("odd")
	}
	return nil
}

func TestRegistryRefusesAFirstValueThatFailsTheCheck(t *testing.T) {
	p := validParameter("test.one")
	p.Check = refuseOdd
	p.FirstValue = json.RawMessage(`3`)
	if err := settings.NewRegistry().AddParameter(p); err == nil {
		t.Fatal("AddParameter must refuse a first value that the Check refuses")
	}
	p.FirstValue = json.RawMessage(`4`)
	if err := settings.NewRegistry().AddParameter(p); err != nil {
		t.Fatalf("a first value that passes the Check must stay valid: %v", err)
	}
}

func TestRegistryCheckForReturnsTheHookOfTheKey(t *testing.T) {
	reg := settings.NewRegistry()
	withCheck := validParameter("test.one")
	withCheck.Check = refuseOdd
	if err := reg.AddParameter(withCheck); err != nil {
		t.Fatal(err)
	}
	if err := reg.AddParameter(validParameter("test.two")); err != nil {
		t.Fatal(err)
	}
	if check := reg.CheckFor("test.one"); check == nil || check(json.RawMessage(`3`)) == nil {
		t.Fatal("CheckFor(test.one) must return the hook that refuses 3")
	}
	if reg.CheckFor("test.two") != nil || reg.CheckFor("test.missing") != nil {
		t.Fatal("a key without a hook, or an unknown key, must give nil")
	}
	var nilReg *settings.Registry
	if nilReg.CheckFor("test.one") != nil {
		t.Fatal("a nil registry must give nil")
	}
}
