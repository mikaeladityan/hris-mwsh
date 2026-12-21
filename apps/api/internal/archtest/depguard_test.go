package archtest_test

import (
	"bytes"
	"errors"
	"os/exec"
	"testing"
)

// golangci-lint with the real .golangci.yml must fail on a fixture that breaks a depguard rule,
// and pass on a clean fixture. Without the fail case, a mistyped rule would pass unnoticed.
func runLint(t *testing.T, target string) (string, int) {
	t.Helper()
	cmd := exec.Command("go", "tool", "golangci-lint", "run", "--config", ".golangci.yml", target)
	cmd.Dir = "../.."
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err == nil {
		return out.String(), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.String(), ee.ExitCode()
	}
	t.Fatalf("golangci-lint did not start: %v", err)
	return "", -1
}

func TestDepguardRejectsPlatformImportingModules(t *testing.T) {
	if testing.Short() {
		t.Skip("runs golangci-lint")
	}
	out, code := runLint(t, "./internal/archtest/testdata/depguard/internal/platform/leak")
	if code == 0 {
		t.Fatalf("lint passed on a platform package that imports internal/modules:\n%s", out)
	}
	if !bytes.Contains([]byte(out), []byte("depguard")) {
		t.Fatalf("lint failed, but not by depguard (exit %d):\n%s", code, out)
	}
}

func TestDepguardRejectsStdlibLogPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("runs golangci-lint")
	}
	out, code := runLint(t, "./internal/archtest/testdata/depguard/stdlog")
	if code == 0 || !bytes.Contains([]byte(out), []byte("depguard")) {
		t.Fatalf("want a depguard failure, got exit %d:\n%s", code, out)
	}
}

func TestDepguardAcceptsCleanPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("runs golangci-lint")
	}
	out, code := runLint(t, "./internal/archtest/testdata/depguard/clean")
	if code != 0 {
		t.Fatalf("lint failed on a clean fixture (exit %d):\n%s", code, out)
	}
}
