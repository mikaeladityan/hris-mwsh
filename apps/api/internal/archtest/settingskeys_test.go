package archtest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
)

func fixture(name string) string { return filepath.Join("testdata", "settingskeys", name) }

// AC42: a module reads `test.unknown` and no catalog declares it. The check fails and names the key.
func TestSettingsKeysFailsAndNamesAnUndeclaredKey(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys(fixture("unknown"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 {
		t.Fatalf("violations = %+v, want one", vs)
	}
	v := vs[0]
	if v.Rule != archtest.RuleSettingsKeyDeclared || v.To != "test.unknown" || !strings.HasSuffix(strings.Split(v.From, ":")[0], "module.go") {
		t.Fatalf("violation = %+v", v)
	}
	if !strings.Contains(v.String(), "test.unknown") {
		t.Fatalf("String() must name the key: %q", v.String())
	}
}

// A key that the catalog declares, inline or through an identifier, passes.
func TestSettingsKeysAcceptsDeclaredKeys(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys(fixture("clean"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

// A key built from a variable cannot be checked, so it is a violation.
func TestSettingsKeysRefusesANonLiteralKey(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys(fixture("dynamic"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Rule != archtest.RuleSettingsKeyDeclared || !strings.Contains(vs[0].To, "literal") {
		t.Fatalf("violations = %+v", vs)
	}
}

// A variable name that two packages share must not let one package declare the key of the other.
func TestSettingsKeysResolvesVariablesPerPackage(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys(fixture("samename"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].To != "test.undeclared" {
		t.Fatalf("violations = %+v, want one for test.undeclared", vs)
	}
}

// A package that imports platform/settings under another name is checked too: the rule matches the import
// path, not the name. The fixture declares two keys (a variable and an inline call) and reads a third.
func TestSettingsKeysSeesTheImportUnderAnyName(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys(fixture("alias"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].To != "test.alias_missing" {
		t.Fatalf("violations = %+v, want one for test.alias_missing", vs)
	}
}

func TestSettingsKeysReportsAMissingRoot(t *testing.T) {
	if _, err := archtest.CheckSettingsKeys(fixture("absent")); err == nil {
		t.Fatal("a missing root must be an error")
	}
}

// BR35: every key that the real module reads exists in a catalog. The walk skips testdata trees.
func TestRealModuleDeclaresEveryReadSettingsKey(t *testing.T) {
	vs, err := archtest.CheckSettingsKeys("../..")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}
