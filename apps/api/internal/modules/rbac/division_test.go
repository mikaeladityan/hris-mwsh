package rbac_test

import (
	"net/url"
	"sort"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from apps/api/src/test/rbac/division.route.test.ts and division.service.test.ts.

const divBase = "/api/app/rbac/divisions"

type endpoint struct {
	method, path string
	body         any
}

func divisionEndpoints() []endpoint {
	return []endpoint{
		{"GET", divBase, nil},
		{"GET", divBase + "/tree", nil},
		{"GET", divBase + "/" + missingID, nil},
		{"POST", divBase, map[string]any{"name": "x"}},
		{"PATCH", divBase + "/" + missingID, map[string]any{"name": "x"}},
		{"PATCH", divBase + "/" + missingID + "/visibility?action=hide", nil},
		{"DELETE", divBase + "/" + missingID + "/hard", nil},
	}
}

func TestDivisionRoutesAuth(t *testing.T) {
	e := newEnv(t)
	noPerm := e.staff()
	assignOnly := e.staff(rbac.SystemAccountAssign)
	for _, ep := range divisionEndpoints() {
		wantError(t, e.do(ep.method, ep.path, "", ep.body), 401, "UnauthorizedError", "UNAUTHORIZED")
		wantError(t, e.do(ep.method, ep.path, noPerm, ep.body), 403, "ForbiddenError", "FORBIDDEN")
	}

	// account:assign alone reads (200) but cannot mutate (403).
	wantStatus(t, e.do("GET", divBase+"/tree", assignOnly, nil), 200)
	wantStatus(t, e.do("GET", divBase, assignOnly, nil), 200)
	for _, ep := range divisionEndpoints() {
		if ep.method != "GET" {
			wantError(t, e.do(ep.method, ep.path, assignOnly, ep.body), 403, "ForbiddenError", "FORBIDDEN")
		}
	}
}

func TestDivisionEveryRBACReadKeyReads(t *testing.T) {
	e := newEnv(t)
	for _, key := range []string{rbac.SystemDivisionManage, rbac.SystemPositionManage, rbac.SystemRoleManage, rbac.SystemAccountAssign} {
		wantStatus(t, e.do("GET", divBase, e.staff(key), nil), 200)
	}
	wantError(t, e.do("GET", divBase, e.staff(rbac.UserRead), nil), 403, "ForbiddenError", "FORBIDDEN")
}

func TestDivisionValidationComesAfterPermission(t *testing.T) {
	e := newEnv(t)
	// A caller without the key gets 403 even for an invalid body: the validator never runs before 403.
	wantStatus(t, e.do("POST", divBase, e.staff(), map[string]any{"name": ""}), 403)
	wantStatus(t, e.do("POST", divBase, e.superToken, map[string]any{"name": ""}), 422)
	wantStatus(t, e.do("POST", divBase, e.superToken, map[string]any{"name": "   "}), 422)
	wantStatus(t, e.do("POST", divBase, e.superToken, map[string]any{"name": "+++"}), 422)
	wantStatus(t, e.do("POST", divBase, e.superToken, "{not json"), 400)
	wantStatus(t, e.do("GET", divBase+"/not-a-guid", e.superToken, nil), 422)
}

func TestDivisionCreate(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)

	rec := e.do("POST", divBase, manager, map[string]any{"name": "  Finance  "})
	wantStatus(t, rec, 201)
	var created contract.ResponseDivision
	strictData(t, rec, &created)
	if created.Name != "Finance" || created.Slug != "finance" || created.ParentId != nil || created.DeletedAt != nil {
		t.Fatalf("created = %+v", created)
	}
	if got := e.lastActivity(); got.Activity != "CREATE" || got.Description != `Divisi "Finance" dibuat` {
		t.Fatalf("activity = %+v", got)
	}

	// A sub-division under a visible parent; the log names the parent.
	rec = e.do("POST", divBase, manager, map[string]any{"name": "Ops Unit", "parent_id": created.Id})
	wantStatus(t, rec, 201)
	if got := str(data(t, rec), "parent_id"); got != created.Id {
		t.Fatalf("parent_id = %q, want %q", got, created.Id)
	}
	if got := e.lastActivity().Description; got != `Divisi "Ops Unit" dibuat di bawah `+created.Id {
		t.Fatalf("description = %q", got)
	}

	wantStatus(t, e.do("POST", divBase, manager, map[string]any{"name": "Bad", "parent_id": "x"}), 422)
	wantError(t, e.do("POST", divBase, manager, map[string]any{"name": "Missing", "parent_id": missingID}), 404, "NotFoundError", "NOT_FOUND")
}

func TestDivisionCreateHiddenParentAndSiblingClash(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	hiddenParent := e.division("Hidden Parent", "hidden-parent", "", true)
	wantStatus(t, e.do("POST", divBase, manager, map[string]any{"name": "Under Hidden", "parent_id": hiddenParent}), 404)

	parent := e.division("Sib Parent", "sib-parent", "", false)
	e.division("HR", "hr", parent, false)
	wantError(t, e.do("POST", divBase, manager, map[string]any{"name": "hr", "parent_id": parent}), 409, "ConflictError", "CONFLICT")
	// A hidden sibling counts.
	e.division("Hidden Sib", "hidden-sib", parent, true)
	wantStatus(t, e.do("POST", divBase, manager, map[string]any{"name": "HIDDEN SIB", "parent_id": parent}), 409)
}

func TestDivisionSameNameUnderAnotherParentGetsSuffix(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	a := e.division("Branch A", "branch-a", "", false)
	b := e.division("Branch B", "branch-b", "", false)
	first := e.do("POST", divBase, manager, map[string]any{"name": "Keuangan", "parent_id": a})
	second := e.do("POST", divBase, manager, map[string]any{"name": "Keuangan", "parent_id": b})
	wantStatus(t, first, 201)
	wantStatus(t, second, 201)
	if got := str(data(t, first), "slug"); got != "keuangan" {
		t.Fatalf("first slug = %q", got)
	}
	if got := str(data(t, second), "slug"); got != "keuangan-2" {
		t.Fatalf("second slug = %q", got)
	}
}

func TestDivisionList(t *testing.T) {
	e := newEnv(t)
	parent := e.division("List Parent", "list-parent", "", false)
	visible := e.division("List Visible", "list-visible", parent, false)
	hidden := e.division("List Hidden", "list-hidden", parent, true)

	rec := e.do("GET", divBase+"?parent_id="+parent+"&take=50", e.superToken, nil)
	wantStatus(t, rec, 200)
	var list contract.ResponseDivisionList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].Id != visible || list.Total != 1 || list.Page != 1 || list.Take != 50 {
		t.Fatalf("list = %+v", list)
	}
	if list.Query["parent_id"] != parent || list.Query["visibility"] != "active" {
		t.Fatalf("query echo = %v", list.Query)
	}
	wantStatus(t, e.do("GET", divBase+"/"+hidden, e.superToken, nil), 404)
	rec = e.do("GET", divBase+"/"+visible, e.superToken, nil)
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "parent_id"); got != parent {
		t.Fatalf("parent_id = %q", got)
	}

	// The defaults: page 1, take 20.
	rec = e.do("GET", divBase, e.superToken, nil)
	if d := data(t, rec); d["page"] != float64(1) || d["take"] != float64(20) {
		t.Fatalf("defaults = %v", d)
	}
	// The list window: page × take over 10 000 is a 422 on `page`.
	wantStatus(t, e.do("GET", divBase+"?page=21&take=500", e.superToken, nil), 422)
	wantStatus(t, e.do("GET", divBase+"?take=501", e.superToken, nil), 422)
	wantStatus(t, e.do("GET", divBase+"?page=0", e.superToken, nil), 422)
}

func TestDivisionListVisibility(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	assignOnly := e.staff(rbac.SystemAccountAssign)
	parent := e.division("Vis Parent", "vis-parent", "", false)
	visible := e.division("Vis Visible", "vis-visible", parent, false)
	hidden := e.division("Vis Hidden", "vis-hidden", parent, true)

	ids := func(visibility, token string) (int, []string) {
		rec := e.do("GET", divBase+"?parent_id="+parent+"&visibility="+visibility, token, nil)
		if rec.Code != 200 {
			return rec.Code, nil
		}
		var out []string
		for _, it := range items(t, rec) {
			out = append(out, str(it, "id"))
		}
		sort.Strings(out)
		return rec.Code, out
	}
	if code, got := ids("hidden", manager); code != 200 || len(got) != 1 || got[0] != hidden {
		t.Fatalf("hidden = %d %v", code, got)
	}
	want := []string{hidden, visible}
	sort.Strings(want)
	if code, got := ids("all", manager); code != 200 || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("all = %d %v", code, got)
	}
	if code, got := ids("active", assignOnly); code != 200 || len(got) != 1 || got[0] != visible {
		t.Fatalf("active = %d %v", code, got)
	}
	// hidden and all need system:division:manage (#114); a system account passes.
	for _, visibility := range []string{"hidden", "all"} {
		rec := e.do("GET", divBase+"?visibility="+visibility, assignOnly, nil)
		wantError(t, rec, 403, "ForbiddenError", "DIVISION_HIDDEN_FORBIDDEN")
		if code, _ := ids(visibility, e.superToken); code != 200 {
			t.Fatalf("system %s = %d", visibility, code)
		}
	}
	wantStatus(t, e.do("GET", divBase+"?visibility=deleted", manager, nil), 422)

	rec := e.do("GET", divBase+"?parent_id="+parent+"&visibility=hidden", manager, nil)
	if got := items(t, rec)[0]["deleted_at"]; got == nil {
		t.Fatal("a hidden Division has deleted_at")
	}
}

func TestDivisionListSearchIsLiteral(t *testing.T) {
	e := newEnv(t)
	e.division("100% Sales", "sales-100", "", false)
	e.division("Keuangan", "keuangan", "", false)
	rec := e.do("GET", divBase+"?search="+url.QueryEscape("%"), e.superToken, nil)
	list := items(t, rec)
	if len(list) != 1 || str(list[0], "name") != "100% Sales" {
		t.Fatalf("search %% = %v", list)
	}
	rec = e.do("GET", divBase+"?search=KEUANGAN", e.superToken, nil)
	if list := items(t, rec); len(list) != 1 {
		t.Fatalf("case-insensitive search = %v", list)
	}
}

func TestDivisionUpdate(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	a := e.division("Move A", "move-a", "", false)
	b := e.division("Move B", "move-b", "", false)

	rec := e.do("PATCH", divBase+"/"+b, manager, map[string]any{"parent_id": a})
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "parent_id"); got != a {
		t.Fatalf("parent_id = %q", got)
	}
	if got := e.lastActivity(); got.Activity != "UPDATE" || got.Description != `Divisi "Move B" diperbarui (induk: `+a+`)` {
		t.Fatalf("activity = %+v", got)
	}
	// Back to the root with an explicit null.
	rec = e.do("PATCH", divBase+"/"+b, manager, map[string]any{"parent_id": nil})
	wantStatus(t, rec, 200)
	if data(t, rec)["parent_id"] != nil {
		t.Fatalf("parent_id = %v, want null", data(t, rec)["parent_id"])
	}
	if got := e.lastActivity().Description; got != `Divisi "Move B" diperbarui (induk: puncak)` {
		t.Fatalf("description = %q", got)
	}
	// An absent parent_id keeps the parent; the slug never changes.
	rec = e.do("PATCH", divBase+"/"+b, manager, map[string]any{"name": "Renamed B"})
	wantStatus(t, rec, 200)
	if d := data(t, rec); str(d, "name") != "Renamed B" || str(d, "slug") != "move-b" {
		t.Fatalf("renamed = %v", d)
	}
	wantStatus(t, e.do("PATCH", divBase+"/"+missingID, manager, map[string]any{"name": "Ghost"}), 404)
}

func TestDivisionUpdateCycle(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	a := e.division("Cycle A", "cycle-a", "", false)
	b := e.division("Cycle B", "cycle-b", a, false)
	c := e.division("Cycle C", "cycle-c", b, false)
	for _, target := range []string{a, c} {
		rec := e.do("PATCH", divBase+"/"+a, manager, map[string]any{"parent_id": target})
		wantError(t, rec, 409, "ConflictError", "DIVISION_CYCLE")
	}
	if got := queryString(t, e.pool, `SELECT COALESCE(parent_id, 'null') FROM divisions WHERE id = $1`, a); got != "null" {
		t.Fatalf("parent of A = %q, want null", got)
	}
}

func TestDivisionUpdateNewParentMustBeVisible(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	div := e.division("Move Hidden", "move-hidden", "", false)
	hidden := e.division("Hidden Target", "hidden-target", "", true)
	wantStatus(t, e.do("PATCH", divBase+"/"+div, manager, map[string]any{"parent_id": hidden}), 404)
	wantStatus(t, e.do("PATCH", divBase+"/"+div, manager, map[string]any{"parent_id": missingID}), 404)
}

func TestDivisionSystemDivisionCannotMove(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	system := queryString(t, e.pool, `SELECT id FROM divisions WHERE slug = 'system'`)
	target := e.division("System Target", "system-target", "", false)
	wantStatus(t, e.do("PATCH", divBase+"/"+system, manager, map[string]any{"parent_id": target}), 409)
	if got := queryString(t, e.pool, `SELECT COALESCE(parent_id, 'null') FROM divisions WHERE id = $1`, system); got != "null" {
		t.Fatalf("System parent = %q", got)
	}
}

func TestDivisionUpdateSiblingNameClash(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	p := e.division("Clash Parent", "clash-parent", "", false)
	e.division("Clash", "clash-in-p", p, false)
	other := e.division("Clash", "clash-root", "", false)
	wantStatus(t, e.do("PATCH", divBase+"/"+other, manager, map[string]any{"parent_id": p}), 409)
}

func TestDivisionParallelMovesFormNoCycle(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	a := e.division("Par A", "par-a", "", false)
	b := e.division("Par B", "par-b", a, false)
	c := e.division("Par C", "par-c", "", false)
	d := e.division("Par D", "par-d", c, false)

	first := e.sendAsync("PATCH", divBase+"/"+a, manager, map[string]any{"parent_id": d})
	second := e.sendAsync("PATCH", divBase+"/"+c, manager, map[string]any{"parent_id": b})
	r1, r2 := await(t, first), await(t, second)
	codes := []int{r1.Code, r2.Code}
	sort.Ints(codes)
	if codes[0] != 200 || codes[1] != 409 {
		t.Fatalf("statuses = %v, want [200 409]", codes)
	}
	loser := r1
	if r2.Code == 409 {
		loser = r2
	}
	wantError(t, loser, 409, "ConflictError", "DIVISION_CYCLE")

	// Walk every parent chain: no cycle in the database.
	parentOf := map[string]string{}
	for _, id := range []string{a, b, c, d} {
		parentOf[id] = queryString(t, e.pool, `SELECT COALESCE(parent_id, '') FROM divisions WHERE id = $1`, id)
	}
	for start := range parentOf {
		current, steps := start, 0
		for current != "" {
			current = parentOf[current]
			if steps++; steps >= 10 {
				t.Fatalf("cycle through %s: %v", start, parentOf)
			}
		}
	}
}

func TestDivisionVisibility(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	div := e.division("Route Vis", "route-vis", "", false)

	rec := e.do("PATCH", divBase+"/"+div+"/visibility?action=hide", manager, nil)
	wantStatus(t, rec, 200)
	var result contract.MessageResult
	strictData(t, rec, &result)
	if result.Message != "Divisi berhasil disembunyikan" {
		t.Fatalf("message = %q", result.Message)
	}
	if got := e.lastActivity(); got.Activity != "DELETE" || got.Description != `Divisi "Route Vis" disembunyikan` {
		t.Fatalf("hide activity = %+v", got)
	}
	wantStatus(t, e.do("GET", divBase+"/"+div, e.superToken, nil), 404)
	wantError(t, e.do("PATCH", divBase+"/"+div+"/visibility?action=hide", manager, nil), 409, "ConflictError", "CONFLICT")

	rec = e.do("PATCH", divBase+"/"+div+"/visibility?action=show", manager, nil)
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "message"); got != "Divisi berhasil ditampilkan kembali" {
		t.Fatalf("message = %q", got)
	}
	if got := e.lastActivity(); got.Activity != "UPDATE" || got.Description != `Divisi "Route Vis" ditampilkan kembali` {
		t.Fatalf("show activity = %+v", got)
	}
	wantStatus(t, e.do("PATCH", divBase+"/"+div+"/visibility?action=show", manager, nil), 409)
	wantStatus(t, e.do("PATCH", divBase+"/"+div+"/visibility?action=nope", manager, nil), 422)
	wantStatus(t, e.do("PATCH", divBase+"/"+div+"/visibility", manager, nil), 422)
	wantStatus(t, e.do("PATCH", divBase+"/"+missingID+"/visibility?action=hide", manager, nil), 404)
}

func TestDivisionHideNeedsEmptyDivision(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	parent := e.division("Hide Parent", "hide-parent", "", false)
	e.division("Hide Child", "hide-child", parent, false)
	body := wantError(t, e.do("PATCH", divBase+"/"+parent+"/visibility?action=hide", manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "sub-divisi")

	withAccount := e.division("Hide Account", "hide-account", "", false)
	f := e.fixture("hideacc", fixtureOptions{division: withAccount})
	e.account("hideacc@test.local", "ACTIVE", f.RoleID, "x")
	body = wantError(t, e.do("PATCH", divBase+"/"+withAccount+"/visibility?action=hide", manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "akun")
}

func TestDivisionShowNeedsVisibleParent(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)
	parent := e.division("Show Parent", "show-parent", "", false)
	child := e.division("Show Child", "show-child", parent, false)
	wantStatus(t, e.do("PATCH", divBase+"/"+child+"/visibility?action=hide", manager, nil), 200)
	wantStatus(t, e.do("PATCH", divBase+"/"+parent+"/visibility?action=hide", manager, nil), 200)
	body := wantError(t, e.do("PATCH", divBase+"/"+child+"/visibility?action=show", manager, nil), 409, "ConflictError", "CONFLICT")
	wantMessageContains(t, body, "divisi induk")
	wantStatus(t, e.do("PATCH", divBase+"/"+parent+"/visibility?action=show", manager, nil), 200)
	wantStatus(t, e.do("PATCH", divBase+"/"+child+"/visibility?action=show", manager, nil), 200)
}

func TestDivisionSystemDivisionCannotBeHiddenOrDeleted(t *testing.T) {
	e := newEnv(t)
	system := queryString(t, e.pool, `SELECT id FROM divisions WHERE slug = 'system'`)
	wantStatus(t, e.do("PATCH", divBase+"/"+system+"/visibility?action=hide", e.superToken, nil), 409)
	wantStatus(t, e.do("DELETE", divBase+"/"+system+"/hard", e.superToken, nil), 409)
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM divisions WHERE id = $1 AND deleted_at IS NULL`, system); got != 1 {
		t.Fatal("the System Division changed")
	}
}

func TestDivisionHardDelete(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)

	parent := e.division("Del Parent", "del-parent", "", false)
	e.division("Del Child", "del-child", parent, true) // a hidden child still blocks
	wantStatus(t, e.do("DELETE", divBase+"/"+parent+"/hard", manager, nil), 409)

	withRole := e.division("Del Role", "del-role", "", false)
	e.fixture("delrole", fixtureOptions{division: withRole})
	wantStatus(t, e.do("DELETE", divBase+"/"+withRole+"/hard", manager, nil), 409)

	empty := e.division("Del Empty", "del-empty", "", false)
	rec := e.do("DELETE", divBase+"/"+empty+"/hard", manager, nil)
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "message"); got != "Divisi berhasil dihapus permanen" {
		t.Fatalf("message = %q", got)
	}
	if got := e.lastActivity(); got.Activity != "DELETE" || got.Description != `Divisi "Del Empty" dihapus permanen` {
		t.Fatalf("activity = %+v", got)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM divisions WHERE id = $1`, empty); got != 0 {
		t.Fatal("the Division is still there")
	}
	wantStatus(t, e.do("DELETE", divBase+"/"+empty+"/hard", manager, nil), 404)
}

func TestDivisionTree(t *testing.T) {
	e := newEnv(t)
	root := e.division("Tree Root", "tree-root", "", false)
	unit := e.division("Tree Unit", "tree-unit", root, false)
	hidden := e.division("Tree Hidden", "tree-hidden", unit, true)
	f := e.fixture("tree", fixtureOptions{division: unit, perms: []string{rbac.ActivityLogRead}})
	e.account("tree-a@test.local", "ACTIVE", f.RoleID, "a")
	e.account("tree-b@test.local", "ACTIVE", f.RoleID, "b")

	rec := e.do("GET", divBase+"/tree", e.superToken, nil)
	wantStatus(t, rec, 200)
	var nodes []contract.ResponseDivisionTreeNode
	strictData(t, rec, &nodes)

	var rootNode, unitNode *contract.ResponseDivisionTreeNode
	for i := range nodes {
		if nodes[i].Id == root {
			rootNode = &nodes[i]
		}
		if nodes[i].Id == hidden {
			t.Fatal("a hidden Division is in the tree")
		}
	}
	if rootNode == nil || rootNode.ParentId != nil || len(rootNode.Children) != 1 {
		t.Fatalf("root node = %+v", rootNode)
	}
	unitNode = &rootNode.Children[0]
	if unitNode.Id != unit || len(unitNode.Children) != 0 || len(unitNode.Roles) != 1 {
		t.Fatalf("unit node = %+v", unitNode)
	}
	role := unitNode.Roles[0]
	if role.Id != f.RoleID || role.Slug != "tree" || role.Name != "Tree Unit · tree Posisi" || role.AccountCount != 2 ||
		role.Position.Id != f.PositionID || role.Position.IsSystem {
		t.Fatalf("role = %+v", role)
	}
	// The System Division is a root with its system Roles first.
	var system *contract.ResponseDivisionTreeNode
	for i := range nodes {
		if nodes[i].Slug == "system" {
			system = &nodes[i]
		}
	}
	if system == nil || len(system.Roles) != 2 {
		t.Fatalf("system node = %+v", system)
	}
}
