package rbac_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from apps/api/src/test/rbac/position.route.test.ts and position.service.test.ts.

const posBase = "/api/app/rbac/positions"

func positionMutations() []endpoint {
	return []endpoint{
		{"POST", posBase, map[string]any{"name": "x"}},
		{"PATCH", posBase + "/" + missingID, map[string]any{"name": "x"}},
		{"PUT", posBase + "/order", map[string]any{"ids": []string{missingID}}},
		{"DELETE", posBase + "/" + missingID, nil},
	}
}

func TestPositionRoutesAuth(t *testing.T) {
	e := newEnv(t)
	noPerm := e.staff()
	for _, ep := range append([]endpoint{{"GET", posBase, nil}}, positionMutations()...) {
		wantError(t, e.do(ep.method, ep.path, "", ep.body), 401, "UnauthorizedError", "UNAUTHORIZED")
		wantError(t, e.do(ep.method, ep.path, noPerm, ep.body), 403, "ForbiddenError", "FORBIDDEN")
	}
}

func TestPositionReadAndCreateKeys(t *testing.T) {
	e := newEnv(t)
	assignOnly := e.staff(rbac.SystemAccountAssign)
	roleManager := e.staffAll(rbac.SystemRoleManage)

	// account:assign reads only.
	wantStatus(t, e.do("GET", posBase, assignOnly, nil), 200)
	for _, ep := range positionMutations() {
		wantError(t, e.do(ep.method, ep.path, assignOnly, ep.body), 403, "ForbiddenError", "FORBIDDEN")
	}
	// role:manage may create (the Role form creates a Position inline) but not edit, order, or delete.
	wantStatus(t, e.do("POST", posBase, roleManager, map[string]any{"name": "By Role"}), 201)
	for _, ep := range positionMutations()[1:] {
		wantError(t, e.do(ep.method, ep.path, roleManager, ep.body), 403, "ForbiddenError", "FORBIDDEN")
	}
}

func TestPositionOrderBodyLimit(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	ids := make([]string, 3_000)
	for i := range ids {
		ids[i] = missingID
	}
	wantError(t, e.do("PUT", posBase+"/order", manager, map[string]any{"ids": ids}), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE")
	// The limit runs after the permission check: no key, no 413.
	wantStatus(t, e.do("PUT", posBase+"/order", e.staff(), map[string]any{"ids": ids}), 403)
}

func TestPositionList(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	one, two := 1, 2
	e.position("Second", "second", &two, false)
	e.position("First", "first", &one, false)

	rec := e.do("GET", posBase+"?include_system=true", manager, nil)
	wantStatus(t, rec, 200)
	var all []contract.ResponsePosition
	strictData(t, rec, &all)
	// Rank order, system Positions (rank null) last.
	var order []string
	for _, p := range all {
		order = append(order, p.Slug)
	}
	if strings.Join(order[:2], ",") != "first,second" {
		t.Fatalf("order = %v", order)
	}
	if last := all[len(all)-1]; !last.IsSystem || last.Rank != nil {
		t.Fatalf("last = %+v", last)
	}
	// System Positions are hidden unless asked.
	for _, p := range dataList(t, e.do("GET", posBase, manager, nil)) {
		if p.(map[string]any)["is_system"] == true {
			t.Fatal("a system Position is in the default list")
		}
	}
	wantStatus(t, e.do("GET", posBase+"?include_system=yes", manager, nil), 422)
	wantStatus(t, e.do("GET", posBase+"?include_system=false", manager, nil), 200)
}

func TestPositionListCountsRoles(t *testing.T) {
	e := newEnv(t)
	f := e.fixture("counted", fixtureOptions{})
	rec := e.do("GET", posBase+"?search=counted", e.superToken, nil)
	list := dataList(t, rec)
	if len(list) != 1 {
		t.Fatalf("list = %v", list)
	}
	p := list[0].(map[string]any)
	if p["id"] != f.PositionID || p["role_count"] != float64(1) {
		t.Fatalf("position = %v", p)
	}
}

func TestPositionCreate(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	rank := 7
	e.position("Existing", "existing", &rank, false)

	rec := e.do("POST", posBase, manager, map[string]any{"name": " Supervisor ", "is_cross_division": true})
	wantStatus(t, rec, 201)
	var created contract.ResponsePosition
	strictData(t, rec, &created)
	if created.Name != "Supervisor" || created.Slug != "supervisor" || created.Rank == nil || *created.Rank != 8 ||
		!created.IsCrossDivision || created.IsSystem || created.RoleCount != 0 {
		t.Fatalf("created = %+v", created)
	}
	if got := e.lastActivity(); got.Activity != "CREATE" || got.Description != `Posisi "Supervisor" dibuat (rank 8)` {
		t.Fatalf("activity = %+v", got)
	}
	// is_cross_division defaults to false.
	rec = e.do("POST", posBase, manager, map[string]any{"name": "Plain"})
	if data(t, rec)["is_cross_division"] != false {
		t.Fatalf("created = %v", data(t, rec))
	}
	wantStatus(t, e.do("POST", posBase, manager, map[string]any{"name": "  "}), 422)
	wantStatus(t, e.do("POST", posBase, manager, map[string]any{"name": "Okay", "is_cross_division": "yes"}), 422)
}

func TestPositionCreateConflictsAndSlugs(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	wantStatus(t, e.do("POST", posBase, manager, map[string]any{"name": "Lead"}), 201)
	wantError(t, e.do("POST", posBase, manager, map[string]any{"name": "LEAD"}), 409, "ConflictError", "CONFLICT")

	// Another name with the same slug gets a -2 suffix; a slug that ends with a dash is cut first.
	first := e.do("POST", posBase, manager, map[string]any{"name": "Chief"})
	second := e.do("POST", posBase, manager, map[string]any{"name": "Chief!"})
	if str(data(t, first), "slug") != "chief" || str(data(t, second), "slug") != "chief-2" {
		t.Fatalf("slugs = %v, %v", data(t, first)["slug"], data(t, second)["slug"])
	}
	first = e.do("POST", posBase, manager, map[string]any{"name": "Admin"})
	second = e.do("POST", posBase, manager, map[string]any{"name": "Admin +"})
	wantStatus(t, second, 201)
	if str(data(t, first), "slug") != "admin" || str(data(t, second), "slug") != "admin-2" {
		t.Fatalf("slugs = %v, %v", data(t, first)["slug"], data(t, second)["slug"])
	}
}

func TestPositionParallelCreatesGetDistinctRanks(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	a := e.sendAsync("POST", posBase, manager, map[string]any{"name": "Race A"})
	b := e.sendAsync("POST", posBase, manager, map[string]any{"name": "Race B"})
	ra, rb := await(t, a), await(t, b)
	wantStatus(t, ra, 201)
	wantStatus(t, rb, 201)
	got := []float64{data(t, ra)["rank"].(float64), data(t, rb)["rank"].(float64)}
	if !(got[0] == 1 && got[1] == 2) && !(got[0] == 2 && got[1] == 1) {
		t.Fatalf("ranks = %v, want 1 and 2", got)
	}
}

func TestPositionUpdate(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	created := data(t, e.do("POST", posBase, manager, map[string]any{"name": "Rename Me"}))
	id := str(created, "id")

	rec := e.do("PATCH", posBase+"/"+id, manager, map[string]any{"name": "Renamed", "is_cross_division": true})
	wantStatus(t, rec, 200)
	d := data(t, rec)
	if d["name"] != "Renamed" || d["slug"] != created["slug"] || d["is_cross_division"] != true || d["rank"] != created["rank"] {
		t.Fatalf("updated = %v", d)
	}
	if got := e.lastActivity(); got.Activity != "UPDATE" || got.Description != `Posisi "Renamed" diperbarui (lintas divisi: ya)` {
		t.Fatalf("activity = %+v", got)
	}
	// An empty body changes nothing.
	wantStatus(t, e.do("PATCH", posBase+"/"+id, manager, map[string]any{}), 200)

	system := queryString(t, e.pool, `SELECT id FROM positions WHERE slug = 'superadmin'`)
	wantError(t, e.do("PATCH", posBase+"/"+system, manager, map[string]any{"name": "Hack"}), 403, "ForbiddenError", "FORBIDDEN")
	other := data(t, e.do("POST", posBase, manager, map[string]any{"name": "Clash B"}))
	wantError(t, e.do("PATCH", posBase+"/"+id, manager, map[string]any{"name": "clash b"}), 409, "ConflictError", "CONFLICT")
	_ = other
	wantError(t, e.do("PATCH", posBase+"/"+missingID, manager, map[string]any{"name": "Ghost"}), 404, "NotFoundError", "NOT_FOUND")
	// Renaming a Position to its own name (other case) is not a clash.
	wantStatus(t, e.do("PATCH", posBase+"/"+id, manager, map[string]any{"name": "RENAMED"}), 200)
}

func TestPositionReorder(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	var ids []string
	for _, name := range []string{"Aa", "Bb", "Cc"} {
		ids = append(ids, str(data(t, e.do("POST", posBase, manager, map[string]any{"name": name})), "id"))
	}
	reversed := []string{ids[2], ids[1], ids[0]}
	rec := e.do("PUT", posBase+"/order", manager, map[string]any{"ids": reversed})
	wantStatus(t, rec, 200)
	var out []contract.ResponsePosition
	strictData(t, rec, &out)
	for i, p := range out {
		if p.Id != reversed[i] || p.Rank == nil || *p.Rank != i+1 {
			t.Fatalf("position %d = %+v", i, p)
		}
	}
	if got := e.lastActivity(); got.Activity != "UPDATE" || got.Description != "Urutan rank posisi diubah: Cc > Bb > Aa" {
		t.Fatalf("activity = %+v", got)
	}

	// 422 for duplicate ids, 409 POSITION_ORDER_STALE for another set.
	wantStatus(t, e.do("PUT", posBase+"/order", manager, map[string]any{"ids": []string{ids[0], ids[0]}}), 422)
	wantStatus(t, e.do("PUT", posBase+"/order", manager, map[string]any{"ids": []string{}}), 422)
	wantError(t, e.do("PUT", posBase+"/order", manager, map[string]any{"ids": ids[1:]}), 409, "ConflictError", "POSITION_ORDER_STALE")
	wantError(t, e.do("PUT", posBase+"/order", manager, map[string]any{"ids": append(append([]string{}, ids[1:]...), missingID)}), 409, "ConflictError", "POSITION_ORDER_STALE")
}

func TestPositionDelete(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	var ids []string
	for _, name := range []string{"Del A", "Del B", "Del C"} {
		ids = append(ids, str(data(t, e.do("POST", posBase, manager, map[string]any{"name": name})), "id"))
	}
	rec := e.do("DELETE", posBase+"/"+ids[0], manager, nil)
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "message"); got != "Posisi berhasil dihapus" {
		t.Fatalf("message = %q", got)
	}
	if got := e.lastActivity(); got.Activity != "DELETE" || got.Description != `Posisi "Del A" dihapus` {
		t.Fatalf("activity = %+v", got)
	}
	// The ranks stay 1..n after the gap.
	if got := queryString(t, e.pool, `SELECT string_agg(rank::text, ',' ORDER BY rank) FROM positions WHERE NOT is_system`); got != "1,2" {
		t.Fatalf("ranks = %q", got)
	}
	wantStatus(t, e.do("DELETE", posBase+"/"+ids[0], manager, nil), 404)
}

func TestPositionDeleteGuards(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	used := e.fixture("used", fixtureOptions{})
	wantError(t, e.do("DELETE", posBase+"/"+used.PositionID, manager, nil), 409, "ConflictError", "CONFLICT")
	system := queryString(t, e.pool, `SELECT id FROM positions WHERE slug = 'developer'`)
	wantError(t, e.do("DELETE", posBase+"/"+system, manager, nil), 403, "ForbiddenError", "FORBIDDEN")
}

// S2-F5: a position order list over 500 ids is refused before any lookup. The contract has no maxItems (T23, ARC).
func TestPositionOrderRefusesMoreThan500IDsBeforeAnyLookup(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	ids := make([]string, 501)
	for i := range ids {
		ids[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i) // distinct: the contract has uniqueItems
	}

	body := wantError(t, e.do("PUT", posBase+"/order", manager, map[string]any{"ids": ids}), 422, "ValidationError", "VALIDATION_ERROR")

	details, _ := body["details"].([]any)
	if len(details) != 1 || details[0].(map[string]any)["code"] != "too_big" {
		t.Fatalf("details = %v", body["details"])
	}
}
