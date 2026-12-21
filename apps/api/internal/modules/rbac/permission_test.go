package rbac_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from apps/api/src/test/rbac/permission.route.test.ts and rbac-access.route.test.ts.

const permPath = "/api/app/rbac/permissions"

func TestPermissionList(t *testing.T) {
	e := newEnv(t)
	rec := e.do("GET", permPath, e.superToken, nil)
	wantStatus(t, rec, 200)
	var items []contract.ResponsePermissionItem
	strictData(t, rec, &items)
	// One item per registry key, in catalog order, each with its level and prerequisites.
	if len(items) != len(rbac.Catalog) {
		t.Fatalf("%d items, want %d", len(items), len(rbac.Catalog))
	}
	for i, entry := range rbac.Catalog {
		if items[i].Key != entry.Key || items[i].Module != entry.Group || items[i].Description != entry.Description {
			t.Fatalf("item %d = %+v, want %+v", i, items[i], entry)
		}
		if items[i].Level == nil || string(*items[i].Level) != entry.Level || items[i].DependsOn == nil {
			t.Fatalf("item %d level or depends_on is missing: %+v", i, items[i])
		}
	}
	byKey := map[string]contract.ResponsePermissionItem{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	read := byKey[rbac.ActivityLogRead]
	if read.Module != "activityLog" || string(*read.Level) != "view" || len(*read.DependsOn) != 0 {
		t.Fatalf("activity_log:read = %+v", read)
	}
	clean := byKey[rbac.ActivityLogClean]
	if string(*clean.Level) != "full" || len(*clean.DependsOn) != 1 || (*clean.DependsOn)[0] != rbac.ActivityLogRead {
		t.Fatalf("activity_log:clean = %+v", clean)
	}
}

func TestPermissionListAuth(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.do("GET", permPath, "", nil), 401, "UnauthorizedError", "UNAUTHORIZED")
	wantError(t, e.do("GET", permPath, e.staff(), nil), 403, "ForbiddenError", "FORBIDDEN")
	// Each RBAC read key alone opens it.
	for _, key := range []string{rbac.SystemDivisionManage, rbac.SystemPositionManage, rbac.SystemRoleManage, rbac.SystemAccountAssign} {
		wantStatus(t, e.do("GET", permPath, e.staff(key), nil), 200)
	}
}

// Spec §10, Review Focus 4: a holder of system:account:assign alone opens the org chart read-only and
// may assign, but no structure mutation passes.
func TestAccountAssignHolderReadsEverythingAndMutatesNothing(t *testing.T) {
	e := newEnv(t)
	token := e.staff(rbac.SystemAccountAssign)
	for _, path := range []string{"/divisions/tree", "/divisions", "/positions", "/roles", "/permissions", "/accounts"} {
		wantStatus(t, e.do("GET", "/api/app/rbac"+path, token, nil), 200)
	}
	mutations := []endpoint{
		{"POST", "/divisions", map[string]any{"name": "x"}},
		{"PATCH", "/divisions/" + missingID, map[string]any{"name": "x"}},
		{"PATCH", "/divisions/" + missingID + "/visibility?action=hide", nil},
		{"DELETE", "/divisions/" + missingID + "/hard", nil},
		{"POST", "/positions", map[string]any{"name": "x"}},
		{"PATCH", "/positions/" + missingID, map[string]any{"name": "x"}},
		{"PUT", "/positions/order", map[string]any{"ids": []string{missingID}}},
		{"DELETE", "/positions/" + missingID, nil},
		{"POST", "/roles", map[string]any{"division_id": missingID, "position_id": missingID}},
		{"PUT", "/roles/" + missingID + "/permissions", map[string]any{"permissions": []string{}}},
		{"DELETE", "/roles/" + missingID, nil},
	}
	for _, m := range mutations {
		rec := e.do(m.method, "/api/app/rbac"+m.path, token, m.body)
		if rec.Code != 403 {
			t.Fatalf("%s %s = %d, want 403", m.method, m.path, rec.Code)
		}
	}
}

// A route name outside the registered patterns is not served, whatever the method.
func TestUnregisteredMethodIsNotFound(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.do("DELETE", divBase, e.superToken, nil), 404, "Not Found", "NOT_FOUND")
	wantError(t, e.do("PUT", roleBase+"/"+missingID, e.superToken, nil), 404, "Not Found", "NOT_FOUND")
}
