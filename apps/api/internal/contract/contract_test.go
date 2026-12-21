package contract_test

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func build(t *testing.T, pkg string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", "build", pkg)
	cmd.Dir = "../.."
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

// AC13: a handler whose response type does not match the contract fails to build.
func TestMismatchedHandlerDoesNotBuild(t *testing.T) {
	out, err := build(t, "./internal/contract/testdata/mismatch")
	if err == nil {
		t.Fatal("a handler with the wrong response type built")
	}
	if !strings.Contains(out, "AuthLogin") {
		t.Fatalf("the build failed, but not on AuthLogin:\n%s", out)
	}
}

// Positive control: the same handler with the contract type builds, so the failure above is the type.
func TestMatchingHandlerBuilds(t *testing.T) {
	if out, err := build(t, "./internal/contract/testdata/match"); err != nil {
		t.Fatalf("matching handler failed to build:\n%s", out)
	}
}

// S2-F5 (T23): the request lists carry a maxItems bound in the contract. The validator refuses a longer
// list with 422 before any handler runs; the handler guards of T16 stay as defense in depth.
func TestRequestListsCarryMaxItems(t *testing.T) {
	doc, err := contract.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	// The role permission cap equals the number of catalog keys (permissions.yaml, as generated).
	for name, want := range map[string]struct {
		schema, field string
		max           uint64
	}{
		"RequestRolePermission": {"RequestRolePermission", "permissions", uint64(len(rbac.Keys))},
		"RequestPositionOrder":  {"RequestPositionOrder", "ids", 500},
	} {
		ref := doc.Components.Schemas[want.schema]
		if ref == nil {
			t.Fatalf("%s is missing", name)
		}
		field := ref.Value.Properties[want.field]
		if field == nil || field.Value.MaxItems == nil || *field.Value.MaxItems != want.max {
			t.Errorf("%s.%s has no maxItems %d", name, want.field, want.max)
		}
	}
}
