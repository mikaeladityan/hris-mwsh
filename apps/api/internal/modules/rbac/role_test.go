package rbac_test

import (
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from apps/api/src/test/rbac/role.route.test.ts and role.service.test.ts.

const roleBase = "/api/app/rbac/roles"

func roleEndpoints() []endpoint {
	return []endpoint{
		{"GET", roleBase, nil},
		{"GET", roleBase + "/" + missingID, nil},
		{"POST", roleBase, map[string]any{"division_id": missingID, "position_id": missingID}},
		{"PUT", roleBase + "/" + missingID + "/permissions", map[string]any{"permissions": []string{}}},
		{"DELETE", roleBase + "/" + missingID, nil},
	}
}

// manager is an account whose Role holds system:role:manage and activity_log:read, in the database and in the token.
func (e *env) manager() (token, roleID string) {
	e.t.Helper()
	perms := []string{rbac.SystemRoleManage, rbac.ActivityLogRead, rbac.CompanyAccessAll}
	f := e.fixture("manager", fixtureOptions{perms: perms})
	id := e.account("manager@test.local", "ACTIVE", f.RoleID, "Manager")
	return e.token(id, perms, false), f.RoleID
}

func TestRoleRoutesAuth(t *testing.T) {
	e := newEnv(t)
	noPerm := e.staff()
	for _, ep := range roleEndpoints() {
		wantError(t, e.do(ep.method, ep.path, "", ep.body), 401, "UnauthorizedError", "UNAUTHORIZED")
		wantError(t, e.do(ep.method, ep.path, noPerm, ep.body), 403, "ForbiddenError", "FORBIDDEN")
	}
}

func TestRoleAssignOnlyReadsWithoutAccountData(t *testing.T) {
	e := newEnv(t)
	assignOnly := e.staff(rbac.SystemAccountAssign, rbac.CompanyAccessAll)
	f := e.fixture("read", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	e.account("read@test.local", "ACTIVE", f.RoleID, "Reader")

	rec := e.do("GET", roleBase+"?division_id="+f.DivisionID, assignOnly, nil)
	wantStatus(t, rec, 200)
	var list contract.ResponseRoleList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].AccountCount != 1 {
		t.Fatalf("list = %+v", list)
	}
	rec = e.do("GET", roleBase+"/"+f.RoleID, assignOnly, nil)
	wantStatus(t, rec, 200)
	body := rec.Body.String()
	if strings.Contains(body, "@test.local") || strings.Contains(body, `"email"`) {
		t.Fatalf("a Role response holds Account data: %s", body)
	}
	for _, ep := range roleEndpoints() {
		if ep.method != "GET" {
			wantError(t, e.do(ep.method, ep.path, assignOnly, ep.body), 403, "ForbiddenError", "FORBIDDEN")
		}
	}
}

func TestRoleCreate(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	division := e.division("Keuangan", "keuangan", "", false)
	rank := 20_000
	position := e.position("Kepala", "kepala", &rank, false)

	rec := e.do("POST", roleBase, manager, map[string]any{"division_id": division, "position_id": position})
	wantStatus(t, rec, 201)
	var created contract.ResponseRole
	strictData(t, rec, &created)
	if created.Slug != "keuangan-kepala" || created.Name != "Keuangan · Kepala" || len(created.Permissions) != 0 ||
		created.AccountCount != 0 || created.Division.Id != division || created.Position.Id != position || created.Position.IsSystem {
		t.Fatalf("created = %+v", created)
	}
	if got := e.lastActivity(); got.Activity != "CREATE" || got.Description != `Jabatan "Keuangan · Kepala" dibuat (keuangan-kepala)` {
		t.Fatalf("activity = %+v", got)
	}
	// 409 for the same pair.
	wantError(t, e.do("POST", roleBase, manager, map[string]any{"division_id": division, "position_id": position}), 409, "ConflictError", "CONFLICT")
	// 403 for a system Position.
	system := queryString(t, e.pool, `SELECT id FROM positions WHERE slug = 'superadmin'`)
	wantError(t, e.do("POST", roleBase, manager, map[string]any{"division_id": division, "position_id": system}), 403, "ForbiddenError", "FORBIDDEN")
	// 422 for a bad id.
	wantStatus(t, e.do("POST", roleBase, manager, map[string]any{"division_id": "x", "position_id": position}), 422)
}

func TestRoleCreateNotFound(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	division := e.division("Keuangan", "keuangan", "", false)
	rank := 20_000
	position := e.position("Kepala", "kepala", &rank, false)
	hidden := e.division("Hidden", "hidden", "", true)
	for _, body := range []map[string]any{
		{"division_id": hidden, "position_id": position},
		{"division_id": missingID, "position_id": position},
		{"division_id": division, "position_id": missingID},
	} {
		wantError(t, e.do("POST", roleBase, manager, body), 404, "NotFoundError", "NOT_FOUND")
	}
}

func TestRoleCreateSlugSuffix(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	division := e.division("Slug Div", "slug", "", false)
	other := e.division("Other Div", "other", "", false)
	rank := 20_001
	position := e.position("Slug Pos", "slugpos", &rank, false)
	// A Role of another pair already holds the slug "slug-slugpos".
	e.role(other, position, "slug-slugpos", nil)
	rec := e.do("POST", roleBase, manager, map[string]any{"division_id": division, "position_id": position})
	wantStatus(t, rec, 201)
	if got := str(data(t, rec), "slug"); got != "slug-slugpos-2" {
		t.Fatalf("slug = %q", got)
	}
}

func TestRoleCreateWaitsBehindDivisionDelete(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	doomed := e.division("Doomed", "doomed", "", false)
	rank := 20_000
	position := e.position("Kepala", "kepala", &rank, false)

	// A Division delete holds the tree lock and removes the row; the create must wait, then answer 404, not an FK error.
	release := e.holdTx(func(exec func(string, ...any)) {
		exec(`SELECT pg_advisory_xact_lock($1::bigint)`, lockDivisionTree)
		exec(`DELETE FROM divisions WHERE id = $1`, doomed)
	})
	pending := e.sendAsync("POST", roleBase, manager, map[string]any{"division_id": doomed, "position_id": position})
	wantPending(t, pending)
	release()
	wantError(t, await(t, pending), 404, "NotFoundError", "NOT_FOUND")
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM roles WHERE division_id = $1`, doomed); got != 0 {
		t.Fatal("a Role was written for a deleted Division")
	}
}

func TestRoleList(t *testing.T) {
	e := newEnv(t)
	a := e.fixture("alpha", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	e.fixture("beta", fixtureOptions{})
	e.account("alpha@test.local", "ACTIVE", a.RoleID, "A")

	rec := e.do("GET", roleBase+"?division_id="+a.DivisionID, e.superToken, nil)
	wantStatus(t, rec, 200)
	got := items(t, rec)
	if len(got) != 1 || str(got[0], "id") != a.RoleID || got[0]["account_count"] != float64(1) {
		t.Fatalf("items = %v", got)
	}
	// search matches the Position name, the Division name, and the slug.
	for _, search := range []string{"alpha%20posisi", "ALPHA%20DIVISI", "alpha"} {
		rec = e.do("GET", roleBase+"?search="+search, e.superToken, nil)
		if got := items(t, rec); len(got) != 1 || str(got[0], "id") != a.RoleID {
			t.Fatalf("search %q = %v", search, got)
		}
	}
	rec = e.do("GET", roleBase+"?position_id="+a.PositionID, e.superToken, nil)
	if got := items(t, rec); len(got) != 1 {
		t.Fatalf("position filter = %v", got)
	}
	if d := data(t, e.do("GET", roleBase, e.superToken, nil)); d["page"] != float64(1) || d["take"] != float64(20) {
		t.Fatalf("defaults = %v", d)
	}
	wantStatus(t, e.do("GET", roleBase+"?page=21&take=500", e.superToken, nil), 422)

	rec = e.do("GET", roleBase+"/"+a.RoleID, e.superToken, nil)
	wantStatus(t, rec, 200)
	var one contract.ResponseRole
	strictData(t, rec, &one)
	if one.AccountCount != 1 {
		t.Fatalf("role = %+v", one)
	}
	wantError(t, e.do("GET", roleBase+"/"+missingID, e.superToken, nil), 404, "NotFoundError", "NOT_FOUND")
}

func putPermissions(e *env, token, roleID string, keys []string) (code int, body map[string]any) {
	rec := e.do("PUT", roleBase+"/"+roleID+"/permissions", token, map[string]any{"permissions": keys})
	return rec.Code, decode(e.t, rec)
}

func TestRolePermissionsRejectsInvalidKeys(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	target := e.fixture("put", fixtureOptions{perms: []string{rbac.MasterUserRead}})

	// AC17: a key that is not in the catalog (a removed legacy key) answers 422 and nothing is saved. The key is one
	// that never existed in permissions.yaml, so a later catalog change cannot turn it valid (T14 made leave:balance:read valid).
	const removedKey = "legacy:module:removed"
	rec := e.do("PUT", roleBase+"/"+target.RoleID+"/permissions", e.superToken, map[string]any{"permissions": []string{removedKey}})
	wantMessageContains(t, wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR"), "Permission key tidak valid: "+removedKey)
	if got := queryString(t, e.pool, `SELECT array_to_string(permissions, ',') FROM roles WHERE id = $1`, target.RoleID); got != rbac.MasterUserRead {
		t.Fatalf("permissions = %q, nothing may be saved", got)
	}
	if code, _ := putPermissions(e, manager, target.RoleID, []string{"x:y:z"}); code != 422 {
		t.Fatalf("unknown key = %d", code)
	}
}

func TestRolePermissionsProtectedRoles(t *testing.T) {
	e := newEnv(t)
	system := queryString(t, e.pool, `SELECT id FROM roles WHERE slug = 'superadmin'`)
	wantMessageContains(t, wantError(t, e.do("PUT", roleBase+"/"+system+"/permissions", e.superToken,
		map[string]any{"permissions": []string{}}), 422, "ValidationError", "VALIDATION_ERROR"), "akses penuh otomatis")

	// The developer Role is protected by its slug, also when its Position is not system.
	developer := queryString(t, e.pool, `SELECT id FROM roles WHERE slug = 'developer'`)
	plain := e.fixture("perm-dev", fixtureOptions{})
	mustExec(t, e.pool, `UPDATE roles SET position_id = $2 WHERE id = $1`, developer, plain.PositionID)
	wantStatus(t, e.do("PUT", roleBase+"/"+developer+"/permissions", e.superToken, map[string]any{"permissions": []string{rbac.ActivityLogRead}}), 422)
	if got := queryInt(t, e.pool, `SELECT cardinality(permissions) FROM roles WHERE id = $1`, developer); got != 0 {
		t.Fatalf("developer permissions = %d", got)
	}
	wantStatus(t, e.do("DELETE", roleBase+"/"+developer, e.superToken, nil), 403)
}

func TestRolePermissionsDelegation(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	target := e.fixture("deleg", fixtureOptions{perms: []string{rbac.MasterUserRead}})

	// 403 for a key the actor lacks.
	code, body := putPermissions(e, manager, target.RoleID, []string{rbac.MasterUserRead, rbac.UserCreate})
	if code != 403 {
		t.Fatalf("status = %d", code)
	}
	wantMessageContains(t, body, "user:create")

	// A held key may be added; any key may be removed.
	rec := e.do("PUT", roleBase+"/"+target.RoleID+"/permissions", manager,
		map[string]any{"permissions": []string{rbac.MasterUserRead, rbac.ActivityLogRead}})
	wantStatus(t, rec, 200)
	var updated contract.ResponseRole
	strictData(t, rec, &updated)
	if strings.Join(updated.Permissions, ",") != rbac.MasterUserRead+","+rbac.ActivityLogRead {
		t.Fatalf("permissions = %v", updated.Permissions)
	}
	if got := e.lastActivity(); got.Activity != "UPDATE" || got.Description != `Hak akses jabatan "deleg Divisi · deleg Posisi" diperbarui (2 key)` {
		t.Fatalf("activity = %+v", got)
	}
	rec = e.do("PUT", roleBase+"/"+target.RoleID+"/permissions", manager, map[string]any{"permissions": []string{rbac.ActivityLogRead}})
	wantStatus(t, rec, 200)
}

func TestRolePermissionsReAddOfAnUnheldKeyFails(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	target := e.fixture("readd", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	code, body := putPermissions(e, manager, target.RoleID, []string{rbac.ActivityLogRead, rbac.MasterUserRead})
	if code != 403 {
		t.Fatalf("status = %d", code)
	}
	wantMessageContains(t, body, rbac.MasterUserRead)
	if got := queryString(t, e.pool, `SELECT array_to_string(permissions, ',') FROM roles WHERE id = $1`, target.RoleID); got != rbac.ActivityLogRead {
		t.Fatalf("permissions = %q", got)
	}
}

func TestRolePermissionsSystemActorAddsAnyKeyAndDropsDuplicates(t *testing.T) {
	e := newEnv(t)
	target := e.fixture("sys", fixtureOptions{})
	rec := e.do("PUT", roleBase+"/"+target.RoleID+"/permissions", e.superToken,
		map[string]any{"permissions": []string{rbac.UserCreate, rbac.UserCreate}})
	wantStatus(t, rec, 200)
	if perms := data(t, rec)["permissions"].([]any); len(perms) != 1 || perms[0] != rbac.UserCreate {
		t.Fatalf("permissions = %v", perms)
	}
	wantError(t, e.do("PUT", roleBase+"/"+missingID+"/permissions", e.superToken, map[string]any{"permissions": []string{}}), 404, "NotFoundError", "NOT_FOUND")
}

func TestRolePermissionsStaleToken(t *testing.T) {
	e := newEnv(t)
	manager, managerRole := e.manager()
	target := e.fixture("stale", fixtureOptions{})
	// The key is revoked from the actor's Role in the database; the token still holds it.
	mustExec(t, e.pool, `UPDATE roles SET permissions = ARRAY['system:role:manage'] WHERE id = $1`, managerRole)
	code, _ := putPermissions(e, manager, target.RoleID, []string{rbac.ActivityLogRead})
	if code != 403 {
		t.Fatalf("status = %d, want 403", code)
	}
	if got := queryInt(t, e.pool, `SELECT cardinality(permissions) FROM roles WHERE id = $1`, target.RoleID); got != 0 {
		t.Fatalf("permissions = %d", got)
	}
}

func TestRolePermissionsBodyLimit(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	target := e.fixture("big", fixtureOptions{})
	keys := make([]string, 5_000)
	for i := range keys {
		keys[i] = rbac.ActivityLogRead
	}
	wantError(t, e.do("PUT", roleBase+"/"+target.RoleID+"/permissions", manager, map[string]any{"permissions": keys}), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE")
	if got := queryInt(t, e.pool, `SELECT cardinality(permissions) FROM roles WHERE id = $1`, target.RoleID); got != 0 {
		t.Fatalf("permissions = %d", got)
	}
}

func TestRoleDelete(t *testing.T) {
	e := newEnv(t)
	manager, _ := e.manager()
	used := e.fixture("del-used", fixtureOptions{})
	e.account("del-used@test.local", "ACTIVE", used.RoleID, "x")
	wantError(t, e.do("DELETE", roleBase+"/"+used.RoleID, manager, nil), 409, "ConflictError", "CONFLICT")

	developer := queryString(t, e.pool, `SELECT id FROM roles WHERE slug = 'developer'`)
	wantError(t, e.do("DELETE", roleBase+"/"+developer, e.superToken, nil), 403, "ForbiddenError", "FORBIDDEN")

	free := e.fixture("del-free", fixtureOptions{})
	rec := e.do("DELETE", roleBase+"/"+free.RoleID, manager, nil)
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "message"); got != "Jabatan berhasil dihapus" {
		t.Fatalf("message = %q", got)
	}
	if got := e.lastActivity(); got.Activity != "DELETE" || got.Description != `Jabatan "del-free Divisi · del-free Posisi" dihapus` {
		t.Fatalf("activity = %+v", got)
	}
	wantError(t, e.do("DELETE", roleBase+"/"+free.RoleID, manager, nil), 404, "NotFoundError", "NOT_FOUND")
}

// S2-F5: more keys than the registry holds cannot be valid. The handler refuses the body before it
// loops over the keys, with the validator error shape. The contract has no maxItems (T23, ARC).
func TestRolePermissionsRefusesMoreKeysThanTheRegistryBeforeAnyWork(t *testing.T) {
	e := newEnv(t)
	target := e.fixture("many", fixtureOptions{perms: []string{rbac.MasterUserRead}})
	keys := make([]string, len(rbac.Keys)+1)
	for i := range keys {
		keys[i] = rbac.MasterUserRead
	}

	code, body := putPermissions(e, e.superToken, target.RoleID, keys)

	if code != 422 || body["error"] != "ValidationError" || body["code"] != "VALIDATION_ERROR" {
		t.Fatalf("got %d %v", code, body)
	}
	details, _ := body["details"].([]any)
	if len(details) != 1 || details[0].(map[string]any)["code"] != "too_big" {
		t.Fatalf("details = %v", body["details"])
	}
	if got := queryString(t, e.pool, `SELECT array_to_string(permissions, ',') FROM roles WHERE id = $1`, target.RoleID); got != rbac.MasterUserRead {
		t.Fatalf("permissions = %q, nothing may be saved", got)
	}
	// The registry size itself is still accepted.
	if code, _ := putPermissions(e, e.superToken, target.RoleID, append([]string(nil), rbac.Keys...)); code != 200 {
		t.Fatalf("a list of exactly the registry size = %d", code)
	}
}
