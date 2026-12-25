package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Plan T81 (CI probe C3), settings delta-time-off §3: the generic write routes of a reference list item refuse a
// kind that a module owns (`reference_list_kinds.managed_by_module`) with 409 MANAGED_BY_MODULE. The routes are
// create (POST), update (PATCH name or sort order), activate and deactivate (PATCH active), and delete.

const managedCode = "MANAGED_BY_MODULE"

// managedLeaveTypeItem registers the kind leave_type as managed and inserts one active item of it.
func (e *env) managedLeaveTypeItem() string {
	e.t.Helper()
	id := e.leaveTypeItem("SAKIT", "Sakit", true)
	mustExec(e.t, e.pool, `UPDATE reference_list_kinds SET managed_by_module = true WHERE kind = 'leave_type'`)
	return id
}

func TestReferenceItemCreateManaged409(t *testing.T) {
	e := newEnv(t)
	e.managedLeaveTypeItem()
	actor := e.staff(rbac.MasterDataManage)

	rec := e.do("POST", base+"/reference-lists/leave_type/items", actor.Token, map[string]any{
		"code": "BARU", "name": "Baru", "sort_order": 1, "idempotency_key": e.newKey(),
	})

	wantError(t, rec, http.StatusConflict, managedCode)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'leave_type' AND code = 'BARU'`); n != 0 {
		t.Fatalf("items with the refused code = %d, want 0", n)
	}
	if log := e.activityLog(); len(log) != 0 {
		t.Fatalf("activity log = %v, want none", log)
	}
}

func TestReferenceItemUpdateManaged409(t *testing.T) {
	e := newEnv(t)
	id := e.managedLeaveTypeItem()
	actor := e.staff(rbac.MasterDataManage)

	rec := e.do("PATCH", base+"/reference-lists/leave_type/items/"+id, actor.Token, map[string]any{"name": "Diubah", "sort_order": 7})

	wantError(t, rec, http.StatusConflict, managedCode)
	if name := queryString(t, e.pool, `SELECT name FROM reference_list_items WHERE id = $1`, id); name != "Sakit" {
		t.Fatalf("name = %q, want Sakit (unchanged)", name)
	}
}

func TestReferenceItemActivateManaged409(t *testing.T) {
	e := newEnv(t)
	id := e.managedLeaveTypeItem()
	mustExec(t, e.pool, `UPDATE reference_list_items SET active = false WHERE id = $1`, id)
	actor := e.staff(rbac.MasterDataManage)

	rec := e.do("PATCH", base+"/reference-lists/leave_type/items/"+id, actor.Token, map[string]any{"active": true})

	wantError(t, rec, http.StatusConflict, managedCode)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM reference_list_items WHERE id = $1 AND NOT active`, id); n != 1 {
		t.Fatal("the item became active, want it unchanged")
	}
}

func TestReferenceItemDeactivateManaged409(t *testing.T) {
	e := newEnv(t)
	id := e.managedLeaveTypeItem()
	actor := e.staff(rbac.MasterDataManage)

	rec := e.do("PATCH", base+"/reference-lists/leave_type/items/"+id, actor.Token, map[string]any{"active": false})

	wantError(t, rec, http.StatusConflict, managedCode)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM reference_list_items WHERE id = $1 AND active`, id); n != 1 {
		t.Fatal("the item became inactive, want it unchanged")
	}
}

// Delete is the fifth write route of the generic list. The kind owner decides when an item goes away.
func TestReferenceItemDeleteManaged409(t *testing.T) {
	e := newEnv(t)
	id := e.managedLeaveTypeItem()
	actor := e.staff(rbac.MasterDataManage)

	wantError(t, e.do("DELETE", base+"/reference-lists/leave_type/items/"+id, actor.Token, nil), http.StatusConflict, managedCode)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM reference_list_items WHERE id = $1`, id); n != 1 {
		t.Fatal("the item was deleted, want it kept")
	}
}

// QA BB105 (settings delta §3): every generic write of the managed kind answers 409 in one run, a PATCH that mixes
// fields included, and none of them changes the stored row or writes the activity log. The control below it shows
// the same bodies succeed for a generic kind, so the refusal comes from the managed flag and nothing else.
func TestReferenceManagedKindRefusesEveryWrite_BB105(t *testing.T) {
	e := newEnv(t)
	id := e.managedLeaveTypeItem()
	actor := e.staff(rbac.MasterDataManage)
	path := base + "/reference-lists/leave_type/items"
	snapshot := func() string {
		return queryString(t, e.pool, `SELECT code || '|' || name || '|' || sort_order || '|' || active || '|' || updated_at::text FROM reference_list_items WHERE id = $1`, id)
	}
	before := snapshot()

	cases := []struct {
		name, method, url string
		body              map[string]any
	}{
		{"create", "POST", path, map[string]any{"code": "BARU", "name": "Baru", "sort_order": 1, "idempotency_key": e.newKey()}},
		{"update name", "PATCH", path + "/" + id, map[string]any{"name": "Diubah"}},
		{"update sort order", "PATCH", path + "/" + id, map[string]any{"sort_order": 9}},
		{"deactivate", "PATCH", path + "/" + id, map[string]any{"active": false}},
		{"activate", "PATCH", path + "/" + id, map[string]any{"active": true}},
		{"update and deactivate", "PATCH", path + "/" + id, map[string]any{"name": "Diubah", "active": false}},
		{"delete", "DELETE", path + "/" + id, nil},
	}
	for _, c := range cases {
		wantError(t, e.do(c.method, c.url, actor.Token, c.body), http.StatusConflict, managedCode)
		if got := snapshot(); got != before {
			t.Fatalf("%s changed the row: %q, want %q", c.name, got, before)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM reference_list_items WHERE kind = 'leave_type'`); n != 1 {
		t.Fatalf("leave_type items = %d, want the one seeded item", n)
	}
	if log := e.activityLog(); len(log) != 0 {
		t.Fatalf("activity log = %v, want none", log)
	}
}

// A kind that no module owns keeps all four routes, 401 without a token, and 403 without the key.
func TestReferenceItemGenericKindUnchanged(t *testing.T) {
	e := newEnv(t)
	actor := e.staff(rbac.MasterDataManage)
	path := base + "/reference-lists/employee_type/items"

	rec := e.do("POST", path, actor.Token, map[string]any{"code": "PKWT", "name": "Contract", "sort_order": 3, "idempotency_key": e.newKey()})
	wantStatus(t, rec, http.StatusCreated)
	var created contract.ResponseSettingsReferenceItem
	strictData(t, rec, &created)
	if created.Kind != "employee_type" || created.Code != "PKWT" || created.SortOrder != 3 || !created.Active {
		t.Fatalf("created = %+v", created)
	}

	rec = e.do("PATCH", path+"/"+created.Id, actor.Token, map[string]any{"name": "Kontrak", "sort_order": 4})
	wantStatus(t, rec, http.StatusOK)
	var updated contract.ResponseSettingsReferenceItem
	strictData(t, rec, &updated)
	if updated.Name != "Kontrak" || updated.SortOrder != 4 || !updated.Active || updated.Code != "PKWT" {
		t.Fatalf("updated = %+v", updated)
	}

	rec = e.do("PATCH", path+"/"+created.Id, actor.Token, map[string]any{"active": false})
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &updated)
	if updated.Active {
		t.Fatalf("deactivated item is still active: %+v", updated)
	}

	rec = e.do("PATCH", path+"/"+created.Id, actor.Token, map[string]any{"active": true})
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &updated)
	if !updated.Active {
		t.Fatalf("activated item is inactive: %+v", updated)
	}

	wantStatus(t, e.do("DELETE", path+"/"+created.Id, actor.Token, nil), http.StatusNoContent)

	wantError(t, e.do("POST", path, "", map[string]any{"code": "X", "name": "X", "sort_order": 1, "idempotency_key": e.newKey()}), http.StatusUnauthorized, "")
	noKey := e.staff()
	wantError(t, e.do("POST", path, noKey.Token, map[string]any{"code": "X", "name": "X", "sort_order": 1, "idempotency_key": e.newKey()}), http.StatusForbidden, "")
	wantError(t, e.do("PATCH", path+"/"+missingID, noKey.Token, map[string]any{"active": true}), http.StatusForbidden, "")
}
