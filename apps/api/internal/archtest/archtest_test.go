package archtest_test

import (
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
)

const mod = "github.com/mikaeladityan/hris-mwsh/apps/api"

func pkg(path string, imports ...string) archtest.Package {
	full := make([]string, len(imports))
	for i, imp := range imports {
		if strings.HasPrefix(imp, "internal/") || strings.HasPrefix(imp, "cmd/") {
			full[i] = mod + "/" + imp
		} else {
			full[i] = imp
		}
	}
	return archtest.Package{ImportPath: mod + "/" + path, Imports: full}
}

func rules(vs []archtest.Violation) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Rule
	}
	return strings.Join(out, ",")
}

// Each case is a graph that breaks one rule. The check must name the rule.
func TestCheckFlagsEachViolation(t *testing.T) {
	cases := []struct {
		name string
		pkgs []archtest.Package
		want string
	}{
		{"platform imports a module", []archtest.Package{pkg("internal/platform/httpx", "internal/modules/auth")}, "platform-never-imports-modules"},
		{"platform imports a module store", []archtest.Package{pkg("internal/platform/db", "internal/modules/user/store")}, "platform-never-imports-modules"},
		{"contract imports a module", []archtest.Package{pkg("internal/contract", "internal/modules/auth")}, "platform-never-imports-modules"},
		{"module imports another module", []archtest.Package{pkg("internal/modules/user", "internal/modules/rbac")}, "module-never-imports-module"},
		{"module imports another module store", []archtest.Package{pkg("internal/modules/user", "internal/modules/rbac/store")}, "module-never-imports-module"},
		{"store imports its module", []archtest.Package{pkg("internal/modules/user/store", "internal/modules/user")}, "store-is-lowest-layer"},
		{"platform imports cmd", []archtest.Package{pkg("internal/platform/config", "cmd/api")}, "nothing-imports-cmd"},
		{"module imports cmd", []archtest.Package{pkg("internal/modules/user", "cmd/migrate")}, "nothing-imports-cmd"},
		{"http framework in module", []archtest.Package{pkg("internal/modules/user", "github.com/gin-gonic/gin")}, "no-http-framework"},
		{"http framework in platform", []archtest.Package{pkg("internal/platform/httpx", "github.com/go-chi/chi/v5")}, "no-http-framework"},
		{"http framework transitive", []archtest.Package{{ImportPath: mod + "/internal/platform/httpx", Imports: nil, Deps: []string{"github.com/labstack/echo/v4"}}}, "no-http-framework"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rules(archtest.Check(mod, tc.pkgs))
			if got != tc.want {
				t.Fatalf("rules = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckAcceptsTheAllowedDirection(t *testing.T) {
	pkgs := []archtest.Package{
		pkg("cmd/api", "internal/modules/user", "internal/modules/rbac", "internal/platform/httpx"),
		pkg("internal/modules/user", "internal/platform/httpx", "internal/modules/user/store", "internal/contract"),
		pkg("internal/modules/user/store", "github.com/jackc/pgx/v5"),
		pkg("internal/modules/rbac", "internal/platform/db"),
		pkg("internal/platform/httpx", "internal/contract", "net/http"),
		pkg("internal/contract", "github.com/oapi-codegen/runtime"),
	}
	if vs := archtest.Check(mod, pkgs); len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

func TestCheckIgnoresFixtureTree(t *testing.T) {
	pkgs := []archtest.Package{pkg("internal/archtest/testdata/depguard/internal/platform/leak", "internal/modules")}
	if vs := archtest.Check(mod, pkgs); len(vs) != 0 {
		t.Fatalf("a testdata package must not count: %+v", vs)
	}
}

// AC12: the real module has no HTTP framework in its dependency list, and the layers point down.
func TestRealModuleKeepsTheLayerRules(t *testing.T) {
	pkgs, err := archtest.ListPackages("../..")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) < 5 {
		t.Fatalf("only %d packages listed: the listing is broken", len(pkgs))
	}
	if vs := archtest.Check(mod, pkgs); len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

// Positive control for the listing: the real graph does contain the net/http router base.
func TestListPackagesSeesTransitiveDeps(t *testing.T) {
	pkgs, err := archtest.ListPackages("../..")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range pkgs {
		if p.ImportPath == mod+"/internal/platform/httpx" {
			for _, d := range p.Deps {
				if d == "net/http" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("httpx has no net/http in Deps: the listing misses transitive deps")
	}
}
