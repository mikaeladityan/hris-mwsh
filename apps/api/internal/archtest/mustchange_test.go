package archtest_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// E-AC42 (BR23): while an account has the flag "must change password", RequireActive denies every /api/app
// route that is not on MustChangeAllowlist. The denial lives in RequireActive, so a route that skips it would
// let a flagged account through. Two rules keep it closed:
//
//  1. A route file of a module (every file under internal/modules except the auth module) uses
//     Guard.Authenticate and Guard.RequireActive the same number of times. A new route chain that has one and
//     not the other fails here.
//  2. A file that registers an "/api/app/" route pattern holds Guard.RequireActive.
//
// The allowlist is one list: each entry must be a route that some module file registers.

var (
	appRoutePattern = regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) /api/app/[^"]*"`)
	allowlistEntry  = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE) /api/app(/[^ ]*)?$`)
)

// guardViolations reads the non-test Go files under root and returns one line for each file that breaks a rule.
// authModule is the directory name of the module that may use Authenticate alone (the session routes).
func guardViolations(t *testing.T, root, authModule string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == authModule && filepath.Dir(path) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || filepath.Base(path) == "doc.go" {
			return nil
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the repo's own source files
		if err != nil {
			return err
		}
		src := string(raw)
		authN, active := strings.Count(src, "Guard.Authenticate"), strings.Count(src, "Guard.RequireActive")
		if authN != active {
			out = append(out, fmt.Sprintf("%s: Guard.Authenticate %d times, Guard.RequireActive %d times", path, authN, active))
		}
		if appRoutePattern.MatchString(src) && active == 0 {
			out = append(out, path+": registers an /api/app route and never chains Guard.RequireActive")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestE_AC42_EveryRouteFileChainsRequireActive(t *testing.T) {
	if got := guardViolations(t, "../modules", "auth"); len(got) > 0 {
		t.Fatalf("a route would skip the must-change-password guard (BR23):\n%s", strings.Join(got, "\n"))
	}
}

// The rule must fail on a file that breaks it: a route file that authenticates but never checks the flag.
func TestE_AC42_TheRuleFailsOnAnUnguardedRouteFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "leak"), 0o750); err != nil {
		t.Fatal(err)
	}
	bad := "package leak\n\nfunc Register() {\n\tmux.Handle(\"POST /api/app/leak\", httpx.Chain(h, d.Guard.Authenticate, d.Validate))\n}\n"
	if err := os.WriteFile(filepath.Join(root, "leak", "routes.go"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	got := guardViolations(t, root, "auth")
	if len(got) != 2 {
		t.Fatalf("violations = %v, want the count mismatch and the missing RequireActive", got)
	}
	good := strings.ReplaceAll(bad, "d.Guard.Authenticate,", "d.Guard.Authenticate, d.Guard.RequireActive,")
	if err := os.WriteFile(filepath.Join(root, "leak", "routes.go"), []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := guardViolations(t, root, "auth"); len(got) != 0 {
		t.Fatalf("a guarded file fails: %v", got)
	}
}

// Every entry of the allowlist is a real /api/app route of a module, and the list holds no duplicate.
func TestE_AC42_AllowlistNamesRealRoutes(t *testing.T) {
	var source strings.Builder
	err := filepath.WalkDir("../modules", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // the repo's own source files
		if err != nil {
			return err
		}
		source.Write(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, entry := range middleware.MustChangeAllowlist {
		if !allowlistEntry.MatchString(entry) {
			t.Errorf("allowlist entry %q is not a METHOD /api/app/... pattern", entry)
		}
		if seen[entry] {
			t.Errorf("allowlist entry %q is listed twice", entry)
		}
		seen[entry] = true
		if !strings.Contains(source.String(), `"`+entry+`"`) {
			t.Errorf("allowlist entry %q is no registered route", entry)
		}
	}
	if !slices.Contains(middleware.MustChangeAllowlist, "PATCH /api/app/me/password") {
		t.Error("the allowlist lost the change-password route: a flagged account could never clear the flag")
	}
}
