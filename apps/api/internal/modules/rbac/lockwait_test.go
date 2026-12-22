package rbac_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Ported from apps/api/src/test/rbac/lock-wait.service.test.ts: the real handler must wait for a lock
// that another transaction holds. Each test fails when the service stops taking that lock.

func TestLockWaitUpdateRolePermissionsWaitsOnRbacGrant(t *testing.T) {
	e := newEnv(t)
	role := e.fixture("grant", fixtureOptions{perms: []string{rbac.ActivityLogRead}})
	release := e.holdLock(lockRbacGrant)
	pending := e.sendAsync("PUT", roleBase+"/"+role.RoleID+"/permissions", e.superToken,
		map[string]any{"permissions": []string{rbac.ActivityLogRead, rbac.MasterUserRead}})
	wantPending(t, pending)
	release()
	rec := await(t, pending)
	wantStatus(t, rec, 200)
	if perms := data(t, rec)["permissions"].([]any); len(perms) != 2 {
		t.Fatalf("permissions = %v", perms)
	}
}

func TestLockWaitHideDivisionWaitsOnRbacGrant(t *testing.T) {
	e := newEnv(t)
	division := e.division("Hide Grant", "hide-grant", "", false)
	release := e.holdLock(lockRbacGrant)
	pending := e.sendAsync("PATCH", divBase+"/"+division+"/visibility?action=hide", e.superToken, nil)
	wantPending(t, pending)
	release()
	wantStatus(t, await(t, pending), 200)
}

func TestLockWaitHideDivisionWaitsOnDivisionTree(t *testing.T) {
	e := newEnv(t)
	division := e.division("Hide Tree", "hide-tree", "", false)
	release := e.holdLock(lockDivisionTree)
	pending := e.sendAsync("PATCH", divBase+"/"+division+"/visibility?action=hide", e.superToken, nil)
	wantPending(t, pending)
	release()
	wantStatus(t, await(t, pending), 200)
}

func TestLockWaitCreateRoleWaitsOnDivisionTree(t *testing.T) {
	e := newEnv(t)
	division := e.division("Keuangan", "keuangan", "", false)
	rank := 30_001
	position := e.position("Kepala", "kepala", &rank, false)
	release := e.holdLock(lockDivisionTree)
	pending := e.sendAsync("POST", roleBase, e.superToken, map[string]any{"division_id": division, "position_id": position})
	wantPending(t, pending)
	release()
	rec := await(t, pending)
	wantStatus(t, rec, 201)
	if got := str(data(t, rec), "slug"); got != "keuangan-kepala" {
		t.Fatalf("slug = %q", got)
	}
}

func TestLockWaitCreateRoleWaitsOnPositionOrder(t *testing.T) {
	e := newEnv(t)
	division := e.division("Keuangan", "keuangan", "", false)
	rank := 30_002
	position := e.position("Staf", "staf", &rank, false)
	release := e.holdLock(lockPositionOrder)
	pending := e.sendAsync("POST", roleBase, e.superToken, map[string]any{"division_id": division, "position_id": position})
	wantPending(t, pending)
	release()
	wantStatus(t, await(t, pending), 201)
}

func TestLockWaitPositionWritesWaitOnPositionOrder(t *testing.T) {
	e := newEnv(t)
	rank := 1
	position := e.position("Waiter", "waiter", &rank, false)
	cases := []struct {
		name         string
		method, path string
		body         any
		status       int
	}{
		// Reorder runs before create: its id list must be the whole non-system set.
		{"update", "PATCH", posBase + "/" + position, map[string]any{"name": "Waiter 2"}, 200},
		{"reorder", "PUT", posBase + "/order", map[string]any{"ids": []string{position}}, 200},
		{"create", "POST", posBase, map[string]any{"name": "New One"}, 201},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := e.withT(t)
			release := e.holdLock(lockPositionOrder)
			pending := e.sendAsync(tc.method, tc.path, e.superToken, tc.body)
			wantPending(t, pending)
			release()
			wantStatus(t, await(t, pending), tc.status)
		})
	}
	t.Run("delete", func(t *testing.T) {
		e := e.withT(t)
		release := e.holdLock(lockPositionOrder)
		pending := e.sendAsync("DELETE", posBase+"/"+position, e.superToken, nil)
		wantPending(t, pending)
		release()
		wantStatus(t, await(t, pending), 200)
	})
}

func TestLockWaitDivisionWritesWaitOnDivisionTree(t *testing.T) {
	e := newEnv(t)
	division := e.division("Tree Waiter", "tree-waiter", "", false)
	cases := []struct {
		name         string
		method, path string
		body         any
		status       int
	}{
		{"create", "POST", divBase, map[string]any{"name": "New Division"}, 201},
		{"update", "PATCH", divBase + "/" + division, map[string]any{"name": "Tree Waiter 2"}, 200},
		{"hard delete", "DELETE", divBase + "/" + division + "/hard", nil, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := e.withT(t)
			release := e.holdLock(lockDivisionTree)
			pending := e.sendAsync(tc.method, tc.path, e.superToken, tc.body)
			wantPending(t, pending)
			release()
			wantStatus(t, await(t, pending), tc.status)
		})
	}
}

func TestLockWaitDeleteRoleWaitsOnRbacGrant(t *testing.T) {
	e := newEnv(t)
	role := e.fixture("del-wait", fixtureOptions{})
	release := e.holdLock(lockRbacGrant)
	pending := e.sendAsync("DELETE", roleBase+"/"+role.RoleID, e.superToken, nil)
	wantPending(t, pending)
	release()
	wantStatus(t, await(t, pending), 200)
}
