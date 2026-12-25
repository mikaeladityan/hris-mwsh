package parity

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var paramPattern = regexp.MustCompile(`\{[^}]*\}`)

// shape is a route pattern with its parameter names removed: "GET /api/x/{id}" and "GET /api/x/{slug}" are one route.
func shape(pattern string) string { return paramPattern.ReplaceAllString(pattern, "{}") }

// matches reports whether the concrete path fits a contract path template.
func matches(template, concrete string) bool {
	t, c := strings.Split(template, "/"), strings.Split(concrete, "/")
	if len(t) != len(c) {
		return false
	}
	for i := range t {
		isParam := strings.HasPrefix(t[i], "{") && strings.HasSuffix(t[i], "}")
		if !isParam && t[i] != c[i] {
			return false
		}
	}
	return true
}

// BR1: the mux has no route that the contract lacks. The check has two halves, because a ServeMux
// cannot list its routes.
//
//  1. Runtime: a request with the BFF credential and a method that the contract does not name for a
//     path must answer the 404 of the router. A route of another method would answer 401 instead.
//  2. Source: every route pattern in internal/modules and internal/app is an operation of the contract,
//     and every operation of the contract is registered. Only GET /health is outside the contract.
func TestTheMuxHasNoRouteThatTheContractLacks(t *testing.T) {
	ops := operations(t)

	t.Run("a method the contract does not name answers 404", func(t *testing.T) {
		r := newRig(t)
		known := map[string]bool{}
		for _, op := range ops {
			known[op.String()] = true
		}
		probed := 0
		for _, op := range ops {
			if skipsRuntimeWalk(op) {
				continue
			}
			for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
				if covered(ops, method, op.concrete()) {
					continue
				}
				probed++
				rec := r.send(method, op.concrete(), testSecret, r.userToken(true))
				if body := readError(t, rec); rec.Code != http.StatusNotFound || body.Code != "NOT_FOUND" {
					t.Errorf("%s %s = %d %+v: the mux has a route that the contract lacks, want 404 NOT_FOUND", method, op.concrete(), rec.Code, body)
				}
			}
		}
		if probed < 100 {
			t.Fatalf("only %d probes: the walk is broken", probed)
		}
	})

	t.Run("the route patterns in the source are the operations of the contract", func(t *testing.T) {
		inContract := map[string]string{}
		for _, op := range ops {
			inContract[shape(op.String())] = op.String()
		}
		inSource := routePatterns(t)
		for pattern := range inSource {
			if _, ok := inContract[pattern]; !ok && pattern != "GET /health" {
				t.Errorf("route %q is registered in %s and the contract lacks it", pattern, inSource[pattern])
			}
		}

		// A pending operation is in the contract and has no route yet. The list is exact: a typo (not in the
		// contract), a duplicate, an unsorted entry, and a stale entry (already registered) each fail.
		pending := map[string]bool{}
		if !sort.StringsAreSorted(timeOffPendingOperations) {
			t.Error("timeOffPendingOperations is not sorted")
		}
		for _, entry := range timeOffPendingOperations {
			if pending[entry] {
				t.Errorf("pending operation %q is listed twice", entry)
			}
			pending[entry] = true
			op, ok := inContract[shape(entry)]
			if !ok || op != entry {
				t.Errorf("pending operation %q is not an operation of the contract (typo, or the contract changed)", entry)
				continue
			}
			if _, registered := inSource[shape(entry)]; registered {
				t.Errorf("pending operation %q is registered in the source: remove it from timeOffPendingOperations", entry)
			}
		}
		for pattern, op := range inContract {
			if _, ok := inSource[pattern]; !ok && !pending[op] {
				t.Errorf("operation %q of the contract is not registered in the source", op)
			}
		}
		if _, ok := inSource["GET /health"]; !ok {
			t.Error("GET /health is not registered: the source scan is broken")
		}
	})
}

// timeOffPendingOperations are the exact "METHOD /path" operations of the time off contract (the paths of
// permohonan, leave, and overtime) that have no route yet. The contract is locked before the handlers exist
// (plan docs/plans/2026-12-24-time-off.md, task T14 and its amendment 9), so the source half of the test above
// would fail for each of them. The list is sorted.
//
// Rule: each build task removes its operations from this list in the commit that registers the route. The test
// fails for a listed operation that is registered (a stale entry) and for a listed operation that the contract
// lacks (a typo). The list must be empty when the be-wire track ends: the checkpoint of T67 (W2) asserts that
// len(timeOffPendingOperations) == 0 (plan amendment 9), so no operation stays unregistered.
var timeOffPendingOperations = []string{
	"GET /api/app/leave/adjustment-imports",
	"GET /api/app/leave/adjustment-imports/template",
	"GET /api/app/leave/adjustment-imports/{import_id}/status",
	"GET /api/app/leave/balances",
	"GET /api/app/leave/balances/{employee_id}",
	"GET /api/app/leave/balances/{employee_id}/ledger",
	"GET /api/app/leave/lookups/employees",
	"GET /api/app/leave/me/balances",
	"GET /api/app/leave/me/ledger",
	"GET /api/app/leave/types",
	"GET /api/app/leave/types/{id}",
	"GET /api/app/overtime/holiday-work",
	"GET /api/app/overtime/lookups/employees",
	"GET /api/app/overtime/me/orders",
	"GET /api/app/overtime/me/orders/{id}",
	"GET /api/app/overtime/orders",
	"GET /api/app/overtime/orders/{id}",
	"GET /api/app/overtime/realizations",
	"GET /api/app/overtime/realizations/{id}",
	"GET /api/app/permohonan/form-options",
	"GET /api/app/permohonan/inbox",
	"GET /api/app/permohonan/inbox/overtime-orders/{id}",
	"GET /api/app/permohonan/lookups/employees",
	"GET /api/app/permohonan/me/form-options",
	"GET /api/app/permohonan/me/requests",
	"GET /api/app/permohonan/me/requests/{id}",
	"GET /api/app/permohonan/me/requests/{id}/attachments/{aid}",
	"GET /api/app/permohonan/requests",
	"GET /api/app/permohonan/requests/{id}",
	"GET /api/app/permohonan/requests/{id}/attachments/{aid}",
	"PATCH /api/app/leave/types/{id}",
	"POST /api/app/leave/adjustment-imports/execute",
	"POST /api/app/leave/adjustment-imports/preview",
	"POST /api/app/leave/balances/{employee_id}/adjustments",
	"POST /api/app/leave/types",
	"POST /api/app/leave/types/{id}/activate",
	"POST /api/app/leave/types/{id}/deactivate",
	"POST /api/app/overtime/holiday-work/{id}/decisions",
	"POST /api/app/overtime/me/orders/{id}/accept",
	"POST /api/app/overtime/me/orders/{id}/decline",
	"POST /api/app/overtime/orders",
	"POST /api/app/overtime/orders/preview",
	"POST /api/app/overtime/orders/{id}/cancel",
	"POST /api/app/overtime/realizations/{id}/verifications",
	"POST /api/app/permohonan/inbox/overtime-orders/{id}/decisions",
	"POST /api/app/permohonan/me/requests",
	"POST /api/app/permohonan/me/requests/preview",
	"POST /api/app/permohonan/me/requests/{id}/cancel",
	"POST /api/app/permohonan/me/requests/{id}/cancellations",
	"POST /api/app/permohonan/requests",
	"POST /api/app/permohonan/requests/preview",
	"POST /api/app/permohonan/requests/{id}/decisions",
}

// isTimeOffPending reports whether the operation is in timeOffPendingOperations. The tests that send a request to
// every operation of the contract (401, permission key, guards) skip such an operation, because no route answers it
// yet. The source test above checks the list itself.
func isTimeOffPending(op operation) bool {
	for _, entry := range timeOffPendingOperations {
		if entry == op.String() {
			return true
		}
	}
	return false
}

// timeOffUnmountedPrefixes are the path prefixes of the time off modules that internal/app does not mount yet.
// A track registers its routes in routes.go and removes the operations from timeOffPendingOperations, but the
// module answers 404 in the real app handler until be-wire mounts it (plan docs/plans/2026-12-24-time-off.md,
// amendment 9b). Every runtime walk skips an operation under a listed prefix; the source half does not.
// The list is sorted.
//
// Rule: be-wire removes a prefix in the commit that mounts its module (T65 leave, T66 permohonan, T67
// overtime). The checkpoint of T67 asserts that len(timeOffUnmountedPrefixes) == 0.
var timeOffUnmountedPrefixes = []string{
	"/api/app/leave/",
	"/api/app/overtime/",
	"/api/app/permohonan/",
}

// skipsRuntimeWalk reports whether the runtime walks (BFF credential excepted) skip the operation: no route
// answers it yet (pending), or its module is not mounted in the app handler yet.
func skipsRuntimeWalk(op operation) bool {
	if isTimeOffPending(op) {
		return true
	}
	for _, prefix := range timeOffUnmountedPrefixes {
		if strings.HasPrefix(op.Path, prefix) {
			return true
		}
	}
	return false
}

// A prefix that matches no operation of the contract is a typo and would skip nothing.
func TestEveryUnmountedPrefixMatchesAnOperation(t *testing.T) {
	if !sort.StringsAreSorted(timeOffUnmountedPrefixes) {
		t.Error("timeOffUnmountedPrefixes is not sorted")
	}
	ops := operations(t)
	for _, prefix := range timeOffUnmountedPrefixes {
		found := false
		for _, op := range ops {
			if strings.HasPrefix(op.Path, prefix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("prefix %q matches no operation of the contract (typo, or the contract changed)", prefix)
		}
	}
}

// covered reports whether an operation of the contract answers the method on the concrete path.
func covered(ops []operation, method, concrete string) bool {
	for _, op := range ops {
		if op.Method == method && matches(op.Path, concrete) {
			return true
		}
	}
	return false
}

// routePatterns reads the first argument of every route(...), Handle(...), and HandleFunc(...) call under
// internal/modules and internal/app. It resolves string literals, "+" joins, and package string
// constants. A pattern it cannot read fails the test, so a new way to register a route is not missed.
// The result maps the pattern (parameter names removed) to the file that registers it.
func routePatterns(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	fset := token.NewFileSet()
	for _, dir := range []string{filepath.Join("..", "modules"), filepath.Join("..", "app")} {
		var files []string
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(files)
		for _, path := range files {
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			consts := stringConsts(file)
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 || !isRegistration(call.Fun) {
					return true
				}
				pattern, ok := evalString(call.Args[0], consts)
				if !ok {
					// A call such as route(pattern, ...) inside the helper itself passes a variable.
					if _, isIdent := call.Args[0].(*ast.Ident); isIdent {
						return true
					}
					t.Errorf("%s: cannot read the route pattern at %s", path, fset.Position(call.Pos()))
					return true
				}
				if method, _, found := strings.Cut(pattern, " "); found && isMethod(method) {
					out[shape(pattern)] = path
				}
				return true
			})
		}
	}
	if len(out) < 50 {
		t.Fatalf("only %d route patterns found in the source: the scan is broken", len(out))
	}
	return out
}

func isMethod(s string) bool {
	switch s {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// isRegistration is true for route(...), x.Handle(...), and x.HandleFunc(...).
func isRegistration(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name == "route" || f.Name == "linkRoute"
	case *ast.SelectorExpr:
		return f.Sel.Name == "Handle" || f.Sel.Name == "HandleFunc"
	}
	return false
}

func stringConsts(file *ast.File) map[string]string {
	consts := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range spec.Names {
			if i < len(spec.Values) {
				if value, ok := evalString(spec.Values[i], consts); ok {
					consts[name.Name] = value
				}
			}
		}
		return true
	})
	return consts
}

func evalString(expr ast.Expr, consts map[string]string) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.Ident:
		s, ok := consts[e.Name]
		return s, ok
	case *ast.ParenExpr:
		return evalString(e.X, consts)
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, ok := evalString(e.X, consts)
		if !ok {
			return "", false
		}
		right, ok := evalString(e.Y, consts)
		return left + right, ok
	}
	return "", false
}
