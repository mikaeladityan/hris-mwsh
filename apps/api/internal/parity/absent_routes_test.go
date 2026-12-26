package parity

import (
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"
)

// The routes that must not exist (QA toqa-r1-s1-F5, P-AB12, O-AB10). A parity test shows that the mux and the contract agree,
// but a route that nobody wrote proves nothing by itself. These tests fail when someone adds the route:
//  1. The mutating operations of permohonan and overtime are a closed list. A route that sets a status by itself is a new
//     entry, so the list fails.
//  2. A request to each forbidden path answers the 404 NOT_FOUND of the router, for every method, with a system token.

// permohonanMutations are the exact mutating operations of permohonan. Each one runs a rule of the module (create, cancel, decide).
var permohonanMutations = []string{
	"POST /api/app/permohonan/inbox/overtime-orders/{id}/decisions",
	"POST /api/app/permohonan/me/requests",
	"POST /api/app/permohonan/me/requests/preview",
	"POST /api/app/permohonan/me/requests/{id}/cancel",
	"POST /api/app/permohonan/me/requests/{id}/cancellations",
	"POST /api/app/permohonan/requests",
	"POST /api/app/permohonan/requests/preview",
	"POST /api/app/permohonan/requests/{id}/decisions",
}

// overtimeMutations are the exact mutating operations of overtime.
var overtimeMutations = []string{
	"POST /api/app/overtime/holiday-work/{id}/decisions",
	"POST /api/app/overtime/me/orders/{id}/accept",
	"POST /api/app/overtime/me/orders/{id}/decline",
	"POST /api/app/overtime/orders",
	"POST /api/app/overtime/orders/preview",
	"POST /api/app/overtime/orders/{id}/cancel",
	"POST /api/app/overtime/realizations/{id}/verifications",
}

// overtimeReads are the exact GET operations of overtime (toqa-r2 s1-F2). Each one reads the rows of the module for a
// screen. A new GET route, such as one that returns the active order windows of any employee, exposes a port (O-AB10):
// it is a new entry here, so the list fails until a review accepts it.
var overtimeReads = []string{
	"GET /api/app/overtime/holiday-work",
	"GET /api/app/overtime/lookups/employees",
	"GET /api/app/overtime/me/orders",
	"GET /api/app/overtime/me/orders/{id}",
	"GET /api/app/overtime/orders",
	"GET /api/app/overtime/orders/{id}",
	"GET /api/app/overtime/realizations",
	"GET /api/app/overtime/realizations/{id}",
}

// inModule is true for the base path of the module and for every path below it. The base path itself counts (s0-F2): a
// new `GET /api/app/overtime` must not escape the list.
func inModule(path, base string) bool {
	return path == base || strings.HasPrefix(path, base+"/")
}

func readOperations(t *testing.T, prefix string) []string {
	t.Helper()
	var out []string
	for _, op := range operations(t) {
		if inModule(op.Path, prefix) && op.Method == http.MethodGet {
			out = append(out, op.String())
		}
	}
	sort.Strings(out)
	return out
}

// O-AB10: the GET operations of overtime are a closed list, so a new read route fails this test.
func TestOvertimeReadRoutesAreAClosedList_OAB10(t *testing.T) {
	if !sort.StringsAreSorted(overtimeReads) {
		t.Fatal("the expected list is not sorted")
	}
	got := readOperations(t, "/api/app/overtime")
	if !slices.Equal(got, overtimeReads) {
		t.Fatalf("GET operations of overtime changed:\n got %q\nwant %q\nA new read route needs a review against O-AB10 (no route exposes a port) before it enters this list.", got, overtimeReads)
	}
}

// O-AB10, toqa-r3 s1-F2: the routes that the router registers under the overtime base path are exactly the approved
// operations. The scan reads the registrations in the source, so a route that was added to the router alone (with a path
// outside every fixed probe list) fails here, and so does a route that is added to the contract and the router together.
func TestOvertimeRegisteredRoutesAreTheApprovedOperations_OAB10(t *testing.T) {
	approved := map[string]bool{}
	for _, entry := range append(slices.Clone(overtimeReads), overtimeMutations...) {
		approved[shape(entry)] = true
	}
	found := 0
	for pattern, file := range routePatterns(t) {
		_, path, ok := strings.Cut(pattern, " ")
		if !ok || !inModule(path, "/api/app/overtime") {
			continue
		}
		found++
		if !approved[pattern] {
			t.Errorf("route %q is registered in %s and is not an approved overtime operation (O-AB10)", pattern, file)
		}
	}
	if found != len(approved) {
		t.Errorf("found %d overtime routes in the source, want the %d approved operations", found, len(approved))
	}
}

// O-AB10: the base path of the module, with and without a trailing slash, answers the 404 of the router for every
// method, unless the contract has the operation. The probe list comes from the contract: the module paths that the
// contract lists are skipped, and the base path is probed.
func TestOvertimeBasePathAnswers404_OAB10(t *testing.T) {
	ops := operations(t)
	r := newRig(t)
	for _, path := range []string{"/api/app/overtime", "/api/app/overtime/"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			if covered(ops, method, path) {
				t.Errorf("%s %s is an operation of the contract", method, path)
				continue
			}
			rec := r.send(method, path, testSecret, r.userToken(true))
			if body := readError(t, rec); rec.Code != http.StatusNotFound || body.Code != "NOT_FOUND" {
				t.Errorf("%s %s = %d %+v, want 404 NOT_FOUND", method, path, rec.Code, body)
			}
		}
	}
}

func mutatingOperations(t *testing.T, prefix string) []string {
	t.Helper()
	var out []string
	for _, op := range operations(t) {
		if inModule(op.Path, prefix) && op.Method != http.MethodGet {
			out = append(out, op.String())
		}
	}
	sort.Strings(out)
	return out
}

// P-AB12: no permohonan route sets a status, an applier result, or a day claim by itself.
// O-AB10: overtime has no route that exposes a port (the active order windows, the effective punches).
func TestTimeOffMutatingRoutesAreAClosedList_PAB12_OAB10(t *testing.T) {
	for _, c := range []struct {
		name, prefix string
		want         []string
	}{
		{"permohonan", "/api/app/permohonan", permohonanMutations},
		{"overtime", "/api/app/overtime", overtimeMutations},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !sort.StringsAreSorted(c.want) {
				t.Fatal("the expected list is not sorted")
			}
			got := mutatingOperations(t, c.prefix)
			if !slices.Equal(got, c.want) {
				t.Fatalf("mutating operations of %s changed:\n got %v\nwant %v\nA new route needs a review against P-AB12 and O-AB10 before it enters this list.", c.name, got, c.want)
			}
		})
	}
}

func TestTimeOffForbiddenRoutesAnswer404_PAB12_OAB10(t *testing.T) {
	forbidden := []string{
		// P-AB12: a route that sets a status or runs an applier directly.
		"/api/app/permohonan/requests/x/status",
		"/api/app/permohonan/requests/x/apply",
		"/api/app/permohonan/requests/x/applier",
		"/api/app/permohonan/me/requests/x/status",
		"/api/app/permohonan/me/requests/x/approve",
		// O-AB10: a route that reads a port for any employee.
		"/api/app/overtime/active-windows",
		"/api/app/overtime/windows",
		"/api/app/overtime/orders/x/windows",
		"/api/app/overtime/employees/x/windows",
		"/api/app/overtime/effective-punches",
		"/api/app/overtime/punches",
	}
	ops := operations(t)
	r := newRig(t)
	for _, path := range forbidden {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			if covered(ops, method, path) {
				t.Errorf("%s %s is an operation of the contract", method, path)
				continue
			}
			rec := r.send(method, path, testSecret, r.userToken(true))
			if body := readError(t, rec); rec.Code != http.StatusNotFound || body.Code != "NOT_FOUND" {
				t.Errorf("%s %s = %d %+v, want 404 NOT_FOUND", method, path, rec.Code, body)
			}
		}
	}
}
