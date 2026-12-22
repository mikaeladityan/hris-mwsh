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

// ADR 0038 rule (a): a sub-package imports only core and store of its module.
func TestSubpackageImportsCoreAndStoreOnly(t *testing.T) {
	const sub = "internal/modules/employee/importer"
	bad := []struct {
		name string
		pkgs []archtest.Package
	}{
		{"sub-package imports the module root", []archtest.Package{pkg(sub, "internal/modules/employee")}},
		{"sub-package imports a sibling", []archtest.Package{pkg(sub, "internal/modules/employee/exporter")}},
		{"core imports a sibling", []archtest.Package{pkg("internal/modules/employee/core", "internal/modules/employee/importer")}},
		{"core imports a sub-package", []archtest.Package{pkg("internal/modules/employee/core", sub)}},
		{"core imports the module root", []archtest.Package{pkg("internal/modules/employee/core", "internal/modules/employee")}},
		{"nested core package imports a sub-package", []archtest.Package{pkg("internal/modules/employee/core/policy", sub)}},
		{"nested package imports the module root", []archtest.Package{pkg(sub+"/parse", "internal/modules/employee")}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules(archtest.Check(mod, tc.pkgs)); got != "subpackage-imports-core-and-store-only" {
				t.Fatalf("rules = %q, want the sub-package rule", got)
			}
		})
	}
	// Positive control: core, store, own nested package, platform, and contract are allowed. The root may
	// import every sub-package of its own module.
	ok := []archtest.Package{
		pkg(sub, "internal/modules/employee/core", "internal/modules/employee/store", sub+"/parse", "internal/platform/httpx", "internal/contract"),
		pkg(sub+"/parse", sub),
		pkg("internal/modules/employee/core", "internal/modules/employee/store"),
		pkg("internal/modules/employee", sub, "internal/modules/employee/core", "internal/modules/employee/store"),
	}
	if vs := archtest.Check(mod, ok); len(vs) != 0 {
		t.Fatalf("violations = %+v", vs)
	}
}

// ADR 0038 rule (b): no package outside the module imports a sub-package. Another module is flagged
// by both rules; app, cmd, and platform are flagged by the new rule alone. store stays importable.
func TestSubpackageIsPrivateToModule(t *testing.T) {
	const sub = "internal/modules/employee/importer"
	cases := []struct {
		name string
		pkgs []archtest.Package
		want string
	}{
		{"app imports a sub-package", []archtest.Package{pkg("internal/app", sub)}, "subpackage-is-private-to-module"},
		{"cmd imports a sub-package", []archtest.Package{pkg("cmd/worker", sub)}, "subpackage-is-private-to-module"},
		{"another module imports a sub-package", []archtest.Package{pkg("internal/modules/user", sub)}, "module-never-imports-module,subpackage-is-private-to-module"},
		{"platform imports a sub-package", []archtest.Package{pkg("internal/platform/httpx", sub)}, "platform-never-imports-modules,subpackage-is-private-to-module"},
		{"app imports core", []archtest.Package{pkg("internal/app", "internal/modules/employee/core")}, "subpackage-is-private-to-module"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules(archtest.Check(mod, tc.pkgs)); got != tc.want {
				t.Fatalf("rules = %q, want %q", got, tc.want)
			}
		})
	}
	// Positive control: app and cmd may import a module root and a store.
	ok := []archtest.Package{
		pkg("internal/app", "internal/modules/employee", "internal/modules/employee/store"),
		pkg("cmd/worker", "internal/modules/employee"),
	}
	if vs := archtest.Check(mod, ok); len(vs) != 0 {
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
