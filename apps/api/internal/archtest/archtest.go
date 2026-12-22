// Package archtest checks the dependency direction of the Go module (ADR 0031 §3, ADR 0005 in Go
// form). It reads the import graph from `go list`, so it needs no parser. golangci-lint depguard
// enforces the same direction in the editor and in CI; this check also covers the cross-module rule,
// which depguard cannot express, and the no-HTTP-framework rule (AC12).
package archtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Package is one package of the module with its imports.
type Package struct {
	ImportPath string
	// Imports are the direct imports, test imports included.
	Imports []string
	// Deps are all transitive dependencies (from `go list -deps`).
	Deps []string
}

// Violation names a broken rule.
type Violation struct {
	Rule string
	From string
	To   string
}

func (v Violation) String() string { return fmt.Sprintf("%s: %s -> %s", v.Rule, v.From, v.To) }

// Rule names.
const (
	RulePlatformNeverImportsModules = "platform-never-imports-modules"
	RuleModuleNeverImportsModule    = "module-never-imports-module"
	RuleStoreIsLowestLayer          = "store-is-lowest-layer"
	RuleNothingImportsCmd           = "nothing-imports-cmd"
	RuleNoHTTPFramework             = "no-http-framework"
	// ADR 0038: sub-packages of a module.
	RuleSubpackageImportsCoreAndStoreOnly = "subpackage-imports-core-and-store-only"
	RuleSubpackageIsPrivateToModule       = "subpackage-is-private-to-module"
)

// frameworkPrefixes lists HTTP frameworks and routers outside net/http (BR11, AC12).
var frameworkPrefixes = []string{
	"github.com/gin-gonic/gin",
	"github.com/labstack/echo",
	"github.com/go-chi/chi",
	"github.com/gofiber/fiber",
	"github.com/gorilla/mux",
	"github.com/julienschmidt/httprouter",
	"github.com/beego/beego",
	"github.com/astaxie/beego",
	"github.com/revel/revel",
	"github.com/valyala/fasthttp",
	"github.com/emicklei/go-restful",
	"github.com/uptrace/bunrouter",
	"github.com/dimfeld/httptreemux",
	"github.com/go-martini/martini",
	"github.com/kataras/iris",
	"github.com/zeromicro/go-zero",
	"github.com/cloudwego/hertz",
	"goa.design/goa",
}

// IsFramework reports whether an import path is an HTTP framework or router outside net/http.
func IsFramework(path string) bool { return isFramework(path) }

func isFramework(path string) bool {
	for _, p := range frameworkPrefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// moduleOf returns the module name of an import path under internal/modules, or "".
// "x/internal/modules/user/store" has the module "user".
func moduleOf(modulePath, importPath string) string {
	prefix := modulePath + "/internal/modules/"
	if !strings.HasPrefix(importPath, prefix) {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(importPath, prefix), "/")
	return name
}

// subOf returns the module and the sub-package name of an import path under internal/modules.
// "x/internal/modules/employee/importer/x" has the module "employee" and the sub-package "importer".
// The module root and an empty path give the sub-package "".
func subOf(modulePath, importPath string) (module, sub string) {
	module = moduleOf(modulePath, importPath)
	if module == "" {
		return "", ""
	}
	rest := strings.TrimPrefix(importPath, modulePath+"/internal/modules/"+module)
	rest = strings.TrimPrefix(rest, "/")
	sub, _, _ = strings.Cut(rest, "/")
	return module, sub
}

// isSharedSub reports the sub-packages that every other sub-package of a module may import (ADR 0038).
func isSharedSub(sub string) bool { return sub == "core" || sub == "store" }

func isStore(modulePath, importPath string) bool {
	rest := strings.TrimPrefix(importPath, modulePath+"/internal/modules/")
	return strings.HasSuffix(rest, "/store")
}

func under(modulePath, importPath, dir string) bool {
	full := modulePath + "/" + dir
	return importPath == full || strings.HasPrefix(importPath, full+"/")
}

// Check returns every violation in pkgs. A package under a testdata tree is a lint fixture and is skipped.
func Check(modulePath string, pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if strings.Contains(p.ImportPath, "/testdata/") {
			continue
		}
		fromModule := moduleOf(modulePath, p.ImportPath)
		fromPlatform := under(modulePath, p.ImportPath, "internal/platform") || under(modulePath, p.ImportPath, "internal/contract")

		for _, imp := range p.Imports {
			toModule := moduleOf(modulePath, imp)
			switch {
			case fromPlatform && toModule != "":
				out = append(out, Violation{RulePlatformNeverImportsModules, p.ImportPath, imp})
			case fromPlatform && imp == modulePath+"/internal/modules":
				out = append(out, Violation{RulePlatformNeverImportsModules, p.ImportPath, imp})
			case fromModule != "" && toModule != "" && toModule != fromModule:
				out = append(out, Violation{RuleModuleNeverImportsModule, p.ImportPath, imp})
			}
			// A store sits under its service: it imports no non-store package of its own module.
			if fromModule != "" && isStore(modulePath, p.ImportPath) && toModule == fromModule && !isStore(modulePath, imp) {
				out = append(out, Violation{RuleStoreIsLowestLayer, p.ImportPath, imp})
			}
			out = append(out, subpackageViolations(modulePath, p.ImportPath, imp)...)
			if (fromPlatform || fromModule != "") && under(modulePath, imp, "cmd") {
				out = append(out, Violation{RuleNothingImportsCmd, p.ImportPath, imp})
			}
		}

		seen := map[string]bool{}
		for _, dep := range append(append([]string{}, p.Imports...), p.Deps...) {
			if isFramework(dep) && !seen[dep] {
				seen[dep] = true
				out = append(out, Violation{RuleNoHTTPFramework, p.ImportPath, dep})
			}
		}
	}
	return out
}

// subpackageViolations applies the two sub-package rules of ADR 0038 to one import.
func subpackageViolations(modulePath, from, imp string) []Violation {
	fromModule, fromSub := subOf(modulePath, from)
	toModule, toSub := subOf(modulePath, imp)
	if toModule == "" {
		return nil
	}
	var out []Violation
	// A sub-package imports only the shared core and store of its module: not the root, not a sibling.
	// A store has its own rule, store-is-lowest-layer.
	if fromModule == toModule && fromSub != "" && fromSub != "store" && toSub != fromSub && !isSharedSub(toSub) {
		out = append(out, Violation{RuleSubpackageImportsCoreAndStoreOnly, from, imp})
	}
	// Outside its module, only store is importable. The rule module-never-imports-module already
	// flags another module; this rule also covers internal/app, cmd, and platform.
	if fromModule != toModule && toSub != "" && toSub != "store" {
		out = append(out, Violation{RuleSubpackageIsPrivateToModule, from, imp})
	}
	return out
}

type listed struct {
	ImportPath   string
	Imports      []string
	TestImports  []string
	XTestImports []string
	Deps         []string
}

// ListPackages runs `go list -json ./...` in dir. Each entry carries its direct imports (test
// imports included) and all transitive dependencies (the Deps field).
func ListPackages(dir string) ([]Package, error) {
	cmd := exec.CommandContext(context.Background(), "go", "list", "-json", "-e", "./...")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("archtest: go list: %w: %s", err, stderr.String())
	}
	var pkgs []Package
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var l listed
		if err := dec.Decode(&l); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("archtest: decode go list: %w", err)
		}
		imports := append(append(append([]string{}, l.Imports...), l.TestImports...), l.XTestImports...)
		pkgs = append(pkgs, Package{ImportPath: l.ImportPath, Imports: imports, Deps: l.Deps})
	}
	return pkgs, nil
}
