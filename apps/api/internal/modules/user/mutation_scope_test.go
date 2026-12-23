package user_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// scopeRoute is one route that reads or changes an account by its path id.
type scopeRoute struct {
	name, method, suffix string
	body                 any
}

// scopeRoutes lists the six routes of BR2. The status body is ACTIVE: the test account is SUSPENDED, so a change
// that slips through the scope check would show.
var scopeRoutes = []scopeRoute{
	{"GET detail", http.MethodGet, "", nil},
	{"PATCH profile", http.MethodPatch, "/profile", map[string]any{"first_name": "Changed"}},
	{"PATCH role", http.MethodPatch, "/role", map[string]any{"role_id": scopeRoleHR}},
	{"PATCH status", http.MethodPatch, "/status", map[string]any{"status": "ACTIVE"}},
	{"POST reset-password", http.MethodPost, "/reset-password", map[string]any{"password": strongPassword}},
	{"DELETE hard", http.MethodDelete, "/hard", nil},
}

// AC4, AB1: Given `hr-a`, when it sends GET, PATCH profile, PATCH role, PATCH status, reset-password, and DELETE
// hard for `u-b`, then each answers 404 NOT_FOUND with the body of an unknown id, and no row changes.
func TestAC4_EveryRouteAnswers404ForAnAccountOutsideTheScopeAndChangesNothing(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-b")
	// SUSPENDED: a hard delete that slips through the scope check would remove the row.
	e.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1`, ids["u-b"])
	token := e.adminToken(ids, "hr-a")
	unknown := gid(9999)

	for _, r := range scopeRoutes {
		t.Run(r.name, func(t *testing.T) {
			out := e.do(r.method, base+"/"+ids["u-b"]+r.suffix, token, r.body)
			missing := e.do(r.method, base+"/"+unknown+r.suffix, token, r.body)

			wantError(t, out, 404, "NotFoundError", "NOT_FOUND", "")
			wantError(t, missing, 404, "NotFoundError", "NOT_FOUND", "")
			// AC5: the same status, code, and text as an unknown id.
			if decodeMap(t, out)["message"] != decodeMap(t, missing)["message"] {
				t.Fatalf("messages differ: %v and %v", decodeMap(t, out)["message"], decodeMap(t, missing)["message"])
			}
		})
	}

	if n := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE id = $1 AND status = 'SUSPENDED' AND role_id = $2 AND password = 'x'`, ids["u-b"], scopeRoleT); n != 1 {
		t.Fatal("a refused request changed or deleted the row of u-b")
	}
	if name := queryOne[string](e, `SELECT first_name FROM users WHERE account_id = $1`, ids["u-b"]); name != "u-b" {
		t.Fatalf("first_name = %q, want u-b", name)
	}
}

// AC5, AB1: Given `hr-a`, when it reads `u-b` and then a random unknown id, then both answers have the same
// status, code, and text.
func TestAC5_ReadingAnAccountOutsideTheScopeAnswersLikeAnUnknownId(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-b", "u-none", "u-all", "sys", "dev")
	token := e.adminToken(ids, "hr-a")

	missing := e.do(http.MethodGet, base+"/"+gid(9999), token, nil)

	wantError(t, missing, 404, "NotFoundError", "NOT_FOUND", "")
	for _, key := range []string{"u-b", "u-none", "u-all", "sys", "dev"} {
		rec := e.do(http.MethodGet, base+"/"+ids[key], token, nil)
		wantError(t, rec, 404, "NotFoundError", "NOT_FOUND", "")
		if decodeMap(t, rec)["message"] != decodeMap(t, missing)["message"] {
			t.Fatalf("%s: message %v differs from the unknown id %v", key, decodeMap(t, rec)["message"], decodeMap(t, missing)["message"])
		}
	}
}

// BR1, BR10: the detail of an account inside the scope answers 200 with the two company fields; the count holds
// the companies inside the scope of the reader.
func TestTheDetailCarriesCompanyAllAndTheCountInsideTheScope(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a", "u-ab", "u-all")

	hr := data(t, e.do(http.MethodGet, base+"/"+ids["u-ab"], e.adminToken(ids, "hr-a"), nil), 200)
	group := data(t, e.do(http.MethodGet, base+"/"+ids["u-ab"], e.adminToken(ids, "group"), nil), 200)
	all := data(t, e.do(http.MethodGet, base+"/"+ids["u-all"], e.adminToken(ids, "group"), nil), 200)

	if hr["company_count"] != float64(1) || hr["company_all"] != false {
		t.Fatalf("u-ab for hr-a = %v, want company_count 1 and company_all false", hr)
	}
	if group["company_count"] != float64(2) || group["company_all"] != false {
		t.Fatalf("u-ab for group = %v, want company_count 2 and company_all false", group)
	}
	if all["company_all"] != true {
		t.Fatalf("u-all for group = %v, want company_all true", all)
	}
}

// The scope check does not block an account inside the scope: every route works for `u-a`, so the 404 of AC4 comes
// from the scope and not from another rule. The answer of a write carries the two company fields.
func TestEveryRouteWorksForAnAccountInsideTheScope(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	token := e.adminToken(ids, "hr-a")
	path := base + "/" + ids["u-a"]

	if d := data(t, e.do(http.MethodGet, path, token, nil), 200); d["company_count"] != float64(1) {
		t.Fatalf("detail = %v", d)
	}
	if d := data(t, e.do(http.MethodPatch, path+"/profile", token, map[string]any{"first_name": "Changed"}), 200); d["company_count"] != float64(1) || d["company_all"] != false {
		t.Fatalf("profile answer = %v, want the company fields", d)
	}
	wantStatus(t, e.do(http.MethodPatch, path+"/role", token, map[string]any{"role_id": scopeRoleHR}), 200)
	wantStatus(t, e.do(http.MethodPost, path+"/reset-password", token, map[string]any{"password": strongPassword}), 200)
	wantStatus(t, e.do(http.MethodPatch, path+"/status", token, map[string]any{"status": "SUSPENDED"}), 200)
	wantStatus(t, e.do(http.MethodDelete, path+"/hard", token, nil), 200)
	if n := queryOne[int](e, `SELECT count(*)::int FROM accounts WHERE id = $1`, ids["u-a"]); n != 0 {
		t.Fatal("the hard delete inside the scope left the row")
	}
}

// AC17: Given `hr-a` without the keys of the Jabatan of `u-rich` (a Role with activity_log:read), when it changes the
// Jabatan, then 403 (S2-F2) as before; given its own account, the self-change rule answers 403 as before. The same
// request for an account outside the scope answers 404, so the 403 never tells that it exists.
func TestAC17_TheRulesOfBR8StayAndTheScopeCheckComesFirst(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-rich", "u-rich-b")
	token := e.adminToken(ids, "hr-a")
	body := map[string]any{"role_id": scopeRoleT}

	wantError(t, e.do(http.MethodPatch, base+"/"+ids["u-rich"]+"/role", token, body), 403, "ForbiddenError", "FORBIDDEN", "")
	wantError(t, e.do(http.MethodPatch, base+"/"+ids["hr-a"]+"/role", token, body), 403, "ForbiddenError", "FORBIDDEN", "")
	wantError(t, e.do(http.MethodPatch, base+"/"+ids["u-rich-b"]+"/role", token, body), 404, "NotFoundError", "NOT_FOUND", "")
	if got := queryOne[string](e, `SELECT role_id FROM accounts WHERE id = $1`, ids["u-rich"]); got != scopeRoleRich {
		t.Fatalf("role of u-rich = %s, a refused change must keep %s", got, scopeRoleRich)
	}
}

// AC18 (BR8): an account that an employee owns answers 409 ACCOUNT_MANAGED_BY_EMPLOYEE on a status change, for an
// administrator inside the scope, as before. The profile edit and the password reset stay allowed (BR13 of employee).
func TestAC18_TheEmployeeOwnedRuleAnswersAsBeforeInsideTheScope(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-a")
	e.linkEmployee(ids["u-a"], "CO202601050009")
	token := e.adminToken(ids, "hr-a")

	wantError(t, e.do(http.MethodPatch, base+"/"+ids["u-a"]+"/status", token, map[string]any{"status": "SUSPENDED"}), 409, "ConflictError", "ACCOUNT_MANAGED_BY_EMPLOYEE", "")
	wantStatus(t, e.do(http.MethodPost, base+"/"+ids["u-a"]+"/reset-password", token, map[string]any{"password": strongPassword}), 200)
}

// AC20: Given no token, every user route answers 401; given a token without the key, 403; the scope check runs
// after the key check, so a missing key answers 403 also for an account outside the scope.
func TestAC20_TheKeyCheckComesBeforeTheScopeCheck(t *testing.T) {
	e := newEnv(t)
	ids := e.seedScopeWorld("hr-a", "u-b")
	readOnly := e.scopedToken(ids["hr-a"], false, rbac.UserRead)

	for _, r := range scopeRoutes[1:] { // the five write routes need a key that this token lacks
		t.Run(r.name, func(t *testing.T) {
			wantError(t, e.do(r.method, base+"/"+ids["u-b"]+r.suffix, "", r.body), 401, "UnauthorizedError", "UNAUTHORIZED", "")
			wantError(t, e.do(r.method, base+"/"+ids["u-b"]+r.suffix, readOnly, r.body), 403, "ForbiddenError", "FORBIDDEN", "")
		})
	}
}
