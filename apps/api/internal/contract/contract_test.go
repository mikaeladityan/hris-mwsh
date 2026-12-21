package contract_test

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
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
