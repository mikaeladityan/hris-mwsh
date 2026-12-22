package rbac_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// writeRoute is one write route of Division, Position, or Role, with fresh state for each call.
type writeRoute struct {
	name    string
	key     string // the manage key of the route
	success int
	// build creates the state that the route needs and returns the method, path, and body.
	build func(e *env, n int) (method, path string, body any)
}

// writeRoutes lists every write route that BR-R4 guards: Division, Position, Role, and Role permissions.
var writeRoutes = []writeRoute{
	{"POST division", rbac.SystemDivisionManage, 201, func(e *env, n int) (string, string, any) {
		return "POST", divBase, map[string]any{"name": "Guard Division " + strconv.Itoa(n)}
	}},
	{"PATCH division", rbac.SystemDivisionManage, 200, func(e *env, n int) (string, string, any) {
		id := e.division("Guard Rename "+strconv.Itoa(n), "guard-rename-"+strconv.Itoa(n), "", false)
		return "PATCH", divBase + "/" + id, map[string]any{"name": "Guard Renamed " + strconv.Itoa(n)}
	}},
	{"PATCH division visibility", rbac.SystemDivisionManage, 200, func(e *env, n int) (string, string, any) {
		id := e.division("Guard Hide "+strconv.Itoa(n), "guard-hide-"+strconv.Itoa(n), "", false)
		return "PATCH", divBase + "/" + id + "/visibility?action=hide", nil
	}},
	{"DELETE division hard", rbac.SystemDivisionManage, 200, func(e *env, n int) (string, string, any) {
		id := e.division("Guard Delete "+strconv.Itoa(n), "guard-delete-"+strconv.Itoa(n), "", false)
		return "DELETE", divBase + "/" + id + "/hard", nil
	}},
	{"POST position", rbac.SystemPositionManage, 201, func(e *env, n int) (string, string, any) {
		return "POST", posBase, map[string]any{"name": "Guard Position " + strconv.Itoa(n)}
	}},
	{"PATCH position", rbac.SystemPositionManage, 200, func(e *env, n int) (string, string, any) {
		rank := 30_000 + n
		id := e.position("Guard Pos "+strconv.Itoa(n), "guard-pos-"+strconv.Itoa(n), &rank, false)
		return "PATCH", posBase + "/" + id, map[string]any{"name": "Guard Pos Renamed " + strconv.Itoa(n)}
	}},
	{"PUT position order", rbac.SystemPositionManage, 200, func(e *env, n int) (string, string, any) {
		rank := 31_000 + n
		id := e.position("Guard Order "+strconv.Itoa(n), "guard-order-"+strconv.Itoa(n), &rank, false)
		return "PUT", posBase + "/order", map[string]any{"ids": []string{id}}
	}},
	{"DELETE position", rbac.SystemPositionManage, 200, func(e *env, n int) (string, string, any) {
		rank := 32_000 + n
		id := e.position("Guard Del Pos "+strconv.Itoa(n), "guard-del-pos-"+strconv.Itoa(n), &rank, false)
		return "DELETE", posBase + "/" + id, nil
	}},
	{"POST role", rbac.SystemRoleManage, 201, func(e *env, n int) (string, string, any) {
		division := e.division("Guard Role Div "+strconv.Itoa(n), "guard-role-div-"+strconv.Itoa(n), "", false)
		rank := 33_000 + n
		position := e.position("Guard Role Pos "+strconv.Itoa(n), "guard-role-pos-"+strconv.Itoa(n), &rank, false)
		return "POST", roleBase, map[string]any{"division_id": division, "position_id": position}
	}},
	{"PUT role permissions", rbac.SystemRoleManage, 200, func(e *env, n int) (string, string, any) {
		f := e.fixture("guardperm"+strconv.Itoa(n), fixtureOptions{})
		return "PUT", roleBase + "/" + f.RoleID + "/permissions", map[string]any{"permissions": []string{rbac.ActivityLogRead}}
	}},
	{"DELETE role", rbac.SystemRoleManage, 200, func(e *env, n int) (string, string, any) {
		f := e.fixture("guarddel"+strconv.Itoa(n), fixtureOptions{})
		return "DELETE", roleBase + "/" + f.RoleID, nil
	}},
}

// tableCounts is a snapshot of the global RBAC rows, for the "nothing changed" check.
func tableCounts(e *env) []int {
	return []int{
		queryInt(e.t, e.pool, `SELECT count(*)::int FROM divisions`),
		queryInt(e.t, e.pool, `SELECT count(*)::int FROM positions`),
		queryInt(e.t, e.pool, `SELECT count(*)::int FROM roles`),
		queryInt(e.t, e.pool, `SELECT count(*)::int FROM divisions WHERE deleted_at IS NOT NULL`),
		queryInt(e.t, e.pool, `SELECT coalesce(sum(cardinality(permissions)), 0)::int FROM roles`),
	}
}

// AC-R5, AC-R6, AB-R2: Given a holder of a manage key without company:access:all, when it calls each write route of
// Division, Position, Role, and Role permissions, then each answers 403 and nothing changes. Given the same manage key
// with the all-companies key, then each answers 2xx.
func TestACR5_ACR6_EveryGlobalWriteNeedsTheAllCompaniesKey(t *testing.T) {
	for i, route := range writeRoutes {
		t.Run(route.name, func(t *testing.T) {
			e := newEnv(t)
			withoutAll := e.staff(route.key)
			withAll := e.staffAll(route.key)
			method, path, body := route.build(e, i)
			before := tableCounts(e)
			names := queryString(t, e.pool, `SELECT coalesce(string_agg(name, ',' ORDER BY id), '') FROM (SELECT id, name FROM divisions UNION ALL SELECT id, name FROM positions) x`)

			wantError(t, e.do(method, path, withoutAll, body), 403, "ForbiddenError", "FORBIDDEN")

			if after := tableCounts(e); !slices.Equal(before, after) {
				t.Fatalf("a refused request changed the rows: %v -> %v", before, after)
			}
			if got := queryString(t, e.pool, `SELECT coalesce(string_agg(name, ',' ORDER BY id), '') FROM (SELECT id, name FROM divisions UNION ALL SELECT id, name FROM positions) x`); got != names {
				t.Fatalf("a refused request renamed a row: %q -> %q", names, got)
			}
			wantStatus(t, e.do(method, path, withAll, body), route.success)
		})
	}
}

// AC-R5 (AB-R2): Given `hr-a` holds system:role:manage and not the all-companies key, when it sends PUT
// /rbac/roles/{id}/permissions, then 403 and the keys stay; given an actor with the all key, then 200.
func TestACR5_ARoleManagerWithoutTheAllKeyCannotChangeTheKeysOfARole(t *testing.T) {
	e := newEnv(t)
	f := e.fixture("shared", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	path := roleBase + "/" + f.RoleID + "/permissions"
	body := map[string]any{"permissions": []string{rbac.ActivityLogRead, rbac.MasterUserRead}}
	hr := e.staff(rbac.SystemRoleManage, rbac.ActivityLogRead, rbac.MasterUserRead)

	wantError(t, e.do("PUT", path, hr, body), 403, "ForbiddenError", "FORBIDDEN")

	if got := queryInt(e.t, e.pool, `SELECT cardinality(permissions)::int FROM roles WHERE id = $1`, f.RoleID); got != 1 {
		t.Fatalf("keys of the Role = %d, want 1", got)
	}
	group := e.staffAll(rbac.SystemRoleManage, rbac.ActivityLogRead, rbac.MasterUserRead)
	wantStatus(t, e.do("PUT", path, group, body), 200)
	if got := queryInt(e.t, e.pool, `SELECT cardinality(permissions)::int FROM roles WHERE id = $1`, f.RoleID); got != 2 {
		t.Fatalf("keys of the Role = %d, want 2", got)
	}
}

// AC-R5: the first key still decides before the second: a token with only the all key answers 403 on a write route,
// and no token answers 401.
func TestACR5_TheManageKeyAloneIsNotEnoughAndTheAllKeyAloneIsNotEnough(t *testing.T) {
	e := newEnv(t)
	method, path, body := writeRoutes[0].build(e, 100)

	wantError(t, e.do(method, path, "", body), 401, "UnauthorizedError", "UNAUTHORIZED")
	wantError(t, e.do(method, path, e.staff(rbac.CompanyAccessAll), body), 403, "ForbiddenError", "FORBIDDEN")
	wantError(t, e.do(method, path, e.staff(rbac.SystemDivisionManage), body), 403, "ForbiddenError", "FORBIDDEN")
}

// AC-R7: Given `hr-a` holds system:account:assign and not the all-companies key, when it assigns an assignable Role to
// `u-a`, then 200 as before. The company access list route stays open too.
func TestACR7_AssignStaysOpenWithoutTheAllKey(t *testing.T) {
	w := newScopeWorld(t)

	wantStatus(t, w.e.do("PATCH", accountBase+"/"+w.uA+"/role", w.hrToken, map[string]any{"role_id": w.start.RoleID}), 200)
	if got := w.roleOf(w.uA); got != w.start.RoleID {
		t.Fatalf("the Role of u-a = %s, want the new Role", got)
	}
	wantStatus(t, w.e.do("GET", accountBase+"/"+w.uA+"/companies", w.hrToken, nil), 200)
}
