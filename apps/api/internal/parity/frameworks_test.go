package parity

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/archtest"
)

// AC12, BR11: no HTTP framework is compiled into any package of this module, test packages included.
//
// The check reads the compiled dependency graph (`go list -deps -test`), not `go list -m all`. The
// module graph names gorilla/mux and julienschmidt/httprouter as test or pruned dependencies of
// kin-openapi and prometheus; no package imports them (T14 unit 1, finding 6).
func TestNoHTTPFrameworkIsCompiled(t *testing.T) {
	listing := goList(t, "-deps", "-test", "-f", "{{.ImportPath}}", "./...")

	if found := frameworkPackages(listing); len(found) != 0 {
		t.Fatalf("HTTP framework packages are compiled into the module: %v", found)
	}

	// Positive control: the listing holds the standard router base and a dependency of the module.
	for _, want := range []string{"net/http", "github.com/getkin/kin-openapi/openapi3"} {
		if !contains(listing, want) {
			t.Fatalf("the listing has no %s: it does not read the dependency graph", want)
		}
	}
}

// The check names a framework package, whatever its version suffix or sub-package.
func TestFrameworkPackagesNamesEachFramework(t *testing.T) {
	listing := []string{
		"net/http",
		"github.com/gin-gonic/gin",
		"github.com/labstack/echo/v4/middleware",
		"github.com/gofiber/fiber/v2",
		"github.com/go-chi/chi/v5",
		"github.com/gorilla/mux",
		"github.com/julienschmidt/httprouter",
		"github.com/beego/beego/v2/server/web",
		"github.com/kataras/iris/v12",
		"github.com/cloudwego/hertz/pkg/app",
		"github.com/go-chi/chimera", // not the chi framework: same prefix text, other module
		"github.com/getkin/kin-openapi/openapi3",
	}

	got := frameworkPackages(listing)

	if len(got) != 9 {
		t.Fatalf("found %v, want the 9 framework packages", got)
	}
	for _, p := range got {
		if p == "github.com/go-chi/chimera" || p == "net/http" {
			t.Fatalf("%s is not an HTTP framework", p)
		}
	}
}

// frameworkPackages returns the packages of a `go list` listing that are an HTTP framework, with the
// framework list of internal/archtest. goList splits "pkg [pkg.test]" into two words: the first is the package.
func frameworkPackages(listing []string) []string {
	var out []string
	for _, p := range listing {
		if archtest.IsFramework(p) {
			out = append(out, p)
		}
	}
	return out
}

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "go", append([]string{"list"}, args...)...)
	cmd.Dir = "../.." // the module root: apps/api
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v: %s", err, stderr.String())
	}
	return strings.Fields(string(out))
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
