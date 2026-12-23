package rbac_test

import (
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The company scope world of the rbac read routes (docs/modules/rbac/README.md → Acceptance criteria). The scoped
// administrator `hr` holds the list {X}. The default actor of companySetup holds the all-companies key and plays `group`.
//
//	u-a {X}, u-b {Y}, u-ab {X, Y}, u-none (empty list), dev (Role slug "developer", list {X}),
//	u-all (Role with the all key, list {X}), u-sys (system Position, list {X})
type scopeWorld struct {
	*companySetup
	hrToken, hrID                       string
	uA, uB, uAB, uNone, dev, uAll, uSys string
	visibleToHR, hiddenFromHR, unknown  []string
}

func newScopeWorld(t *testing.T) *scopeWorld {
	t.Helper()
	w := &scopeWorld{companySetup: newCompanySetup(t), unknown: nil}
	e := w.e
	w.hrToken, w.hrID = w.scopedActor(w.x)
	w.uA = w.target(w.plain.RoleID)
	w.uB = w.target(w.plain.RoleID)
	w.uAB = w.target(w.plain.RoleID)
	w.uNone = w.target(w.plain.RoleID)
	w.link(w.uA, w.x)
	w.link(w.uB, w.y)
	w.link(w.uAB, w.x, w.y)

	devDivision := e.division("Dev Div", "scope-dev-div", "", false)
	devRank := 20_000
	devPosition := e.position("Dev Pos", "scope-dev-pos", &devRank, false)
	// The slug "developer" is unique and newEnv already inserted that Role, so move it under a plain Position:
	// the developer rule must hold by slug, not by a system Position.
	devRole := queryString(t, e.pool, `UPDATE roles SET division_id = $1, position_id = $2 WHERE slug = 'developer' RETURNING id`, devDivision, devPosition)
	w.dev = w.target(devRole)
	w.uAll = w.target(e.fixture("scope-all", fixtureOptions{perms: []string{platformrbac.CompanyAccessAll}}).RoleID)
	w.uSys = w.target(e.fixture("scope-sys", fixtureOptions{system: true}).RoleID)
	w.link(w.dev, w.x)
	w.link(w.uAll, w.x)
	w.link(w.uSys, w.x)

	w.visibleToHR = []string{w.hrID, w.uA, w.uAB}
	w.hiddenFromHR = []string{w.uB, w.uNone, w.dev, w.uAll, w.uSys, w.targetID, w.actorID}
	return w
}

// listAs sends GET /rbac/accounts and returns the ids of the rows, the total, and the rows by id.
func (w *scopeWorld) listAs(token string) (ids []string, total int, rows map[string]map[string]any) {
	w.e.t.Helper()
	rec := w.e.do("GET", accountBase+"?take=100", token, nil)
	wantStatus(w.e.t, rec, 200)
	rows = map[string]map[string]any{}
	for _, row := range items(w.e.t, rec) {
		id := str(row, "id")
		ids = append(ids, id)
		rows[id] = row
	}
	return ids, int(data(w.e.t, rec)["total"].(float64)), rows
}

func contains(ids []string, id string) bool { return slices.Contains(ids, id) }

// AC-R2: Given `hr` with {X}, when it calls GET /rbac/accounts, then `u-a` appears; `u-b`, `u-none`, `dev`, the
// all-key account, and the system account are absent, and `total` counts only the visible rows.
func TestACR2_TheAccountListShowsOnlyTheAccountsInsideTheScope(t *testing.T) {
	w := newScopeWorld(t)

	ids, total, _ := w.listAs(w.hrToken)

	for _, id := range w.visibleToHR {
		if !contains(ids, id) {
			t.Fatalf("visible account %s is missing from %v", id, ids)
		}
	}
	for _, id := range w.hiddenFromHR {
		if contains(ids, id) {
			t.Fatalf("hidden account %s is in the list", id)
		}
	}
	if total != len(w.visibleToHR) || len(ids) != len(w.visibleToHR) {
		t.Fatalf("total = %d, rows = %d, want %d", total, len(ids), len(w.visibleToHR))
	}
}

// AC-R2 (AB-R3): a search and a role filter never reveal a hidden account, and `total` follows the filter.
func TestACR2_ASearchAndARoleFilterStayInsideTheScope(t *testing.T) {
	w := newScopeWorld(t)

	rec := w.e.do("GET", accountBase+"?take=100&role_id="+w.plain.RoleID, w.hrToken, nil)

	wantStatus(t, rec, 200)
	got := items(t, rec)
	var ids []string
	for _, row := range got {
		ids = append(ids, str(row, "id"))
	}
	slices.Sort(ids)
	want := []string{w.uA, w.uAB}
	slices.Sort(want)
	if !slices.Equal(ids, want) || data(t, rec)["total"].(float64) != 2 {
		t.Fatalf("rows = %v, total = %v, want %v and 2", ids, data(t, rec)["total"], want)
	}
}

// AC-R2: the all-companies actor sees every account except a developer account; a system actor sees it too.
func TestACR2_TheAllScopeActorSeesEveryAccountAndOnlyASystemActorSeesTheDeveloper(t *testing.T) {
	w := newScopeWorld(t)

	groupIDs, groupTotal, _ := w.listAs(w.assign)
	superIDs, _, _ := w.listAs(w.e.superToken)

	for _, id := range []string{w.uA, w.uB, w.uAB, w.uNone, w.uAll, w.uSys} {
		if !contains(groupIDs, id) {
			t.Fatalf("group does not see %s", id)
		}
	}
	if contains(groupIDs, w.dev) {
		t.Fatal("a non-system actor sees the developer account")
	}
	if !contains(superIDs, w.dev) {
		t.Fatal("a system actor does not see the developer account")
	}
	if groupTotal != len(groupIDs) {
		t.Fatalf("group total = %d, rows = %d", groupTotal, len(groupIDs))
	}
}

// AC-R10: Given `u-ab` with {X, Y}, when `hr` (scope {X}) lists, then its `company_access.count` is 1; when the
// all-companies actor lists, then it is 2.
func TestACR10_CompanyCountHoldsTheActorScopeOnly(t *testing.T) {
	w := newScopeWorld(t)

	_, _, hrRows := w.listAs(w.hrToken)
	_, _, groupRows := w.listAs(w.assign)

	count := func(rows map[string]map[string]any, id string) float64 {
		return rows[id]["company_access"].(map[string]any)["count"].(float64)
	}
	if got := count(hrRows, w.uAB); got != 1 {
		t.Fatalf("hr count of u-ab = %v, want 1", got)
	}
	if got := count(groupRows, w.uAB); got != 2 {
		t.Fatalf("group count of u-ab = %v, want 2", got)
	}
}

// AC-R3 (AB-R4): Given `hr`, when it calls GET and PUT /rbac/accounts/{u-b}/companies, then each answers 404, equal to
// an unknown id. An account with an empty list answers the same. Nothing changes.
func TestACR3_TheCompanyRoutesAnswer404ForAHiddenAccountLikeAnUnknownId(t *testing.T) {
	w := newScopeWorld(t)
	body := map[string]any{"company_ids": []string{w.x}, "idempotency_key": keyA}

	for _, hidden := range []string{w.uB, w.uNone, w.dev} {
		path := accountBase + "/" + hidden + "/companies"
		unknown := accountBase + "/" + missingID + "/companies"
		for _, method := range []string{"GET", "PUT"} {
			var payload any
			if method == "PUT" {
				payload = body
			}
			got := wantError(t, w.e.do(method, path, w.hrToken, payload), 404, "NotFoundError", "NOT_FOUND")
			want := wantError(t, w.e.do(method, unknown, w.hrToken, payload), 404, "NotFoundError", "NOT_FOUND")
			if got["message"] != want["message"] {
				t.Fatalf("%s %s message %v differs from an unknown id %v", method, hidden, got["message"], want["message"])
			}
		}
	}
	if got := w.linked(w.uB); !sameIDs(got, w.y) {
		t.Fatalf("the list of u-b changed: %v", got)
	}
	if got := w.linked(w.uNone); len(got) != 0 {
		t.Fatalf("the list of u-none changed: %v", got)
	}
}

// AC-R1 (AB-R4): Given `hr`, when it replaces the list of `u-a` with {X, Y}, then 404 and the list stays; with {X},
// then 200.
func TestACR1_AReplaceOutsideTheScopeAnswers404AndAnInsideReplaceWorks(t *testing.T) {
	w := newScopeWorld(t)
	path := accountBase + "/" + w.uA + "/companies"

	wantError(t, w.e.do("PUT", path, w.hrToken, map[string]any{"company_ids": []string{w.x, w.y}, "idempotency_key": keyA}), 404, "NotFoundError", "NOT_FOUND")
	if got := w.linked(w.uA); !sameIDs(got, w.x) {
		t.Fatalf("the list changed: %v", got)
	}
	wantStatus(t, w.e.do("PUT", path, w.hrToken, map[string]any{"company_ids": []string{w.x}, "idempotency_key": keyB}), 200)
}

// BR-R2: PATCH /rbac/accounts/{id}/role keeps the account scope: a hidden account answers 404 and keeps its Role.
func TestBRR2_AssigningARoleToAHiddenAccountAnswers404(t *testing.T) {
	w := newScopeWorld(t)

	wantError(t, w.e.do("PATCH", accountBase+"/"+w.uB+"/role", w.hrToken, map[string]any{"role_id": w.start.RoleID}), 404, "NotFoundError", "NOT_FOUND")

	if got := w.roleOf(w.uB); got != w.plain.RoleID {
		t.Fatalf("the Role of u-b = %s, want unchanged", got)
	}
	wantStatus(t, w.e.do("PATCH", accountBase+"/"+w.uA+"/role", w.hrToken, map[string]any{"role_id": w.start.RoleID}), 200)
	if got := w.roleOf(w.uA); got != w.start.RoleID {
		t.Fatalf("the Role of u-a = %s, want the new Role", got)
	}
}

// AC-R4 (AB-R1): Given a Role held by `u-a`, `u-b`, `u-ab`, `u-none`, and the default target, when `hr` lists roles,
// then `account_count` is 2 (`u-a`, `u-ab`); when the all-companies actor lists, then it is 5. The detail and the
// Division tree agree.
func TestACR4_RoleAndDivisionCountsHoldTheActorScopeOnly(t *testing.T) {
	w := newScopeWorld(t)
	w.assertPlainRoleHoldsFive()
	listPath := roleBase + "?division_id=" + w.plain.DivisionID

	hrRow := items(t, w.e.do("GET", listPath, w.hrToken, nil))
	groupRow := items(t, w.e.do("GET", listPath, w.assign, nil))

	if len(hrRow) != 1 || hrRow[0]["account_count"] != float64(2) {
		t.Fatalf("hr list = %v, want account_count 2", hrRow)
	}
	if len(groupRow) != 1 || groupRow[0]["account_count"] != float64(5) {
		t.Fatalf("group list = %v, want account_count 5", groupRow)
	}
	var one contract.ResponseRole
	strictData(t, w.e.do("GET", roleBase+"/"+w.plain.RoleID, w.hrToken, nil), &one)
	if one.AccountCount != 2 {
		t.Fatalf("hr detail account_count = %d, want 2", one.AccountCount)
	}
	strictData(t, w.e.do("GET", roleBase+"/"+w.plain.RoleID, w.assign, nil), &one)
	if one.AccountCount != 5 {
		t.Fatalf("group detail account_count = %d, want 5", one.AccountCount)
	}
	if got := treeCount(t, w, w.hrToken, w.plain.RoleID); got != 2 {
		t.Fatalf("hr tree count = %d, want 2", got)
	}
	if got := treeCount(t, w, w.assign, w.plain.RoleID); got != 5 {
		t.Fatalf("group tree count = %d, want 5", got)
	}
}

// assertPlainRoleHoldsFive checks the world: the Role `plain` holds the default target, u-a, u-b, u-ab, and u-none.
func (w *scopeWorld) assertPlainRoleHoldsFive() {
	w.e.t.Helper()
	if n := queryInt(w.e.t, w.e.pool, `SELECT count(*)::int FROM accounts WHERE role_id = $1`, w.plain.RoleID); n != 5 {
		w.e.t.Fatalf("accounts of the plain Role = %d, want 5", n)
	}
}

func treeCount(t *testing.T, w *scopeWorld, token, roleID string) int {
	t.Helper()
	var nodes []contract.ResponseDivisionTreeNode
	strictData(t, w.e.do("GET", divBase+"/tree", token, nil), &nodes)
	var find func(list []contract.ResponseDivisionTreeNode) int
	find = func(list []contract.ResponseDivisionTreeNode) int {
		for _, n := range list {
			for _, r := range n.Roles {
				if r.Id == roleID {
					return r.AccountCount
				}
			}
			if got := find(n.Children); got >= 0 {
				return got
			}
		}
		return -1
	}
	return find(nodes)
}

// AC-R8 (BR-R5): Given a Role used by `u-b` only, when the all-companies actor deletes it, then the answer is the
// "in use" conflict and the count in the message is 1.
func TestACR8_TheDeleteGuardCountsTheRealAccounts(t *testing.T) {
	w := newScopeWorld(t)
	only := w.e.fixture("only-b", fixtureOptions{perms: []string{platformrbac.ActivityLogRead}})
	inUse := w.target(only.RoleID)
	w.link(inUse, w.y)
	manager := w.e.staff(platformrbac.SystemRoleManage, platformrbac.CompanyAccessAll)

	rec := w.e.do("DELETE", roleBase+"/"+only.RoleID, manager, nil)

	wantMessageContains(t, wantError(t, rec, 409, "ConflictError", "CONFLICT"), "Jabatan masih dipakai oleh 1 akun")
}

// AC-R9, T02: no token answers 401; a token without system:account:assign answers 403 on every account route.
func TestACR9_TheAccountRoutesAnswer401AndWithoutTheKey403(t *testing.T) {
	w := newScopeWorld(t)
	routes := []struct {
		method, path string
		body         any
	}{
		{"GET", accountBase, nil},
		{"GET", accountBase + "/" + w.uA + "/companies", nil},
		{"PUT", accountBase + "/" + w.uA + "/companies", map[string]any{"company_ids": []string{w.x}, "idempotency_key": keyA}},
		{"PATCH", accountBase + "/" + w.uA + "/role", map[string]any{"role_id": w.start.RoleID}},
	}
	for _, r := range routes {
		wantError(t, w.e.do(r.method, r.path, "", r.body), 401, "UnauthorizedError", "UNAUTHORIZED")
		wantError(t, w.e.do(r.method, r.path, w.e.staff(platformrbac.CompanyAccessAll), r.body), 403, "ForbiddenError", "FORBIDDEN")
	}
}
