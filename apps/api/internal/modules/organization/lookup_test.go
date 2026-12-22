package organization_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

const (
	divisionLookupPath = "/api/app/organization/lookups/divisions"
	positionLookupPath = "/api/app/organization/lookups/positions"
)

// namedRow inserts a division or position with a GUID id and a readable name. n makes the id unique.
func (e *env) namedDivision(n int, name, parentID string) string {
	e.t.Helper()
	id := fmt.Sprintf("00000000-0000-4000-8000-0000000d%04d", n)
	var parent *string
	if parentID != "" {
		parent = &parentID
	}
	mustExec(e.t, e.pool, `INSERT INTO divisions (id, name, slug, parent_id, updated_at) VALUES ($1::text, $2::text, $1::text, $3::text, now())`, id, name, parent)
	return id
}

func (e *env) namedPosition(n int, name string, rank *int) string {
	e.t.Helper()
	id := fmt.Sprintf("00000000-0000-4000-8000-0000000a%04d", n)
	mustExec(e.t, e.pool, `INSERT INTO positions (id, name, slug, rank, updated_at) VALUES ($1::text, $2::text, $1::text, $3::int, now())`, id, name, rank)
	return id
}

// itemKeys returns the sorted JSON keys of every item of the reply, for the field-set assertion of AB7.
func itemKeys(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var raw struct {
		Data struct {
			Items []map[string]json.RawMessage `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, item := range raw.Data.Items {
		var keys []string
		for k := range item {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out = append(out, strings.Join(keys, ","))
	}
	return out
}

// S01 and O-AC35 (BR24): both lookups answer 401 to an anonymous caller. Positive control: an active account with
// no key gets 200 on the same path.
func TestO_AC35_TheLookupsAnswer401ToAnAnonymousCallerAnd200ToAnAccountWithNoKey(t *testing.T) {
	e := newHTTPEnv(t)
	noKey := e.token("hr2")

	for _, path := range []string{divisionLookupPath, positionLookupPath} {
		wantError(t, e.do(http.MethodGet, path, "", nil), http.StatusUnauthorized, "")
		data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, path, noKey, nil), http.StatusOK)
	}
}

// O-AC35 and AB7 (BR24): the reply holds id, name, and active only. Division rows have a parent and position rows
// have a rank in the database, and neither leaves the route.
func TestO_AC35_AB7_TheLookupsLeakNoRankAndNoParent(t *testing.T) {
	e := newHTTPEnv(t)
	parent := e.namedDivision(1, "Operasional", "")
	child := e.namedDivision(2, "Gudang", parent)
	ten := 10
	e.namedPosition(1, "Manajer", &ten)
	noKey := e.token("hr2")

	// Positive control: the data exists, so a missing field is a real omission.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM divisions WHERE id = $1 AND parent_id = $2`, child, parent); n != 1 {
		t.Fatal("fixture: the child division has no parent")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM positions WHERE name = 'Manajer' AND rank = 10`); n != 1 {
		t.Fatal("fixture: the position has no rank")
	}

	for _, path := range []string{divisionLookupPath, positionLookupPath} {
		rec := e.do(http.MethodGet, path, noKey, nil)
		keys := itemKeys(t, rec)
		if len(keys) == 0 {
			t.Fatalf("%s: no items", path)
		}
		for _, got := range keys {
			if got != "active,id,name" {
				t.Fatalf("%s: item fields = %s, want active,id,name", path, got)
			}
		}
		for _, banned := range []string{"rank", "parent_id", "slug", "is_system", "is_cross_division", "permissions"} {
			if strings.Contains(rec.Body.String(), `"`+banned+`"`) {
				t.Fatalf("%s: the reply holds %q", path, banned)
			}
		}
	}
}

// The division lookup lists every division, active and soft-deleted. A deleted division is active = false.
// The list is ordered by name without case.
func TestTheDivisionLookupListsEveryDivisionWithItsActiveFlag(t *testing.T) {
	e := newHTTPEnv(t)
	e.namedDivision(1, "gudang", "")
	gone := e.namedDivision(2, "Akunting", "")
	mustExec(t, e.pool, `UPDATE divisions SET deleted_at = now() WHERE id = $1`, gone)
	// Own rows only: the base fixtures (div, div2) hold GUID names that sort after letters.
	list := data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, divisionLookupPath+"?search=a", e.token("hr2"), nil), http.StatusOK)

	var names []string
	for _, item := range list.Items {
		names = append(names, fmt.Sprintf("%s:%t", item.Name, item.Active))
	}
	if got := strings.Join(names, ","); got != "Akunting:false,gudang:true" {
		t.Fatalf("items = %s, want Akunting:false,gudang:true", got)
	}
}

// The position lookup has no soft delete, so every position is active.
func TestThePositionLookupListsEveryPositionAsActive(t *testing.T) {
	e := newHTTPEnv(t)
	e.namedPosition(1, "Staf", nil)
	e.namedPosition(2, "Direktur", ptr(1))

	list := data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, positionLookupPath+"?search=ur", e.token("hr2"), nil), http.StatusOK)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Name != "Direktur" || !list.Items[0].Active {
		t.Fatalf("list = %+v, want Direktur, active", list)
	}
}

// Search matches any part of the name without case. Paging uses take and page. The reply echoes the query. A take
// over 100 answers 422.
func TestTheLookupsFilterBySearchAndPage(t *testing.T) {
	e := newHTTPEnv(t)
	for i, name := range []string{"Tim A", "Tim B", "tim c", "Lain"} {
		e.namedDivision(10+i, name, "")
		e.namedPosition(10+i, name, nil)
	}
	noKey := e.token("hr2")

	for _, path := range []string{divisionLookupPath, positionLookupPath} {
		search := data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, path+"?search=TIM", noKey, nil), http.StatusOK)
		if search.Total != 3 || len(search.Items) != 3 || search.Query["search"] != "TIM" {
			t.Fatalf("%s: search = %+v", path, search)
		}
		page2 := data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, path+"?search=tim&take=2&page=2", noKey, nil), http.StatusOK)
		if page2.Total != 3 || len(page2.Items) != 1 || page2.Items[0].Name != "tim c" || page2.Page != 2 || page2.Take != 2 {
			t.Fatalf("%s: page 2 = %+v, want the last of three", path, page2)
		}
		wantError(t, e.do(http.MethodGet, path+"?take=101", noKey, nil), http.StatusUnprocessableEntity, "")
		wantError(t, e.do(http.MethodGet, path+"?page=0", noKey, nil), http.StatusUnprocessableEntity, "")
	}
}

// BR13 and BR24: the position lookup leaves out a position that an assignment write can never save. That is a system
// position, and a position whose every Role is protected (the developer Role, or a Role on a system position), the
// predicate rbac.IsProtectedRole. A position with no Role and a position with a normal Role stay in the list
// (positive controls). The developer Role has one slug, so only its position is hidden.
func TestThePositionLookupLeavesOutSystemAndDeveloperPositions(t *testing.T) {
	e := newHTTPEnv(t)
	system := e.namedPosition(1, "Posisi Sistem", nil)
	mustExec(t, e.pool, `UPDATE positions SET is_system = true WHERE id = $1`, system)
	developer := e.namedPosition(2, "Posisi Developer", nil)
	normal := e.namedPosition(3, "Posisi Biasa", nil)
	e.namedPosition(4, "Posisi Kosong", nil)
	mustExec(t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES ('role-system', 'role-system', $1, $2, '{}', now()),
		       ('developer', 'developer', $1, $3, '{}', now()),
		       ('normal', 'normal', $1, $4, '{}', now())`,
		divID, system, developer, normal)

	list := data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, positionLookupPath+"?search=posisi", e.token("hr2"), nil), http.StatusOK)
	var names []string
	for _, item := range list.Items {
		names = append(names, item.Name)
	}
	if got := strings.Join(names, ","); got != "Posisi Biasa,Posisi Kosong" || list.Total != 2 {
		t.Fatalf("positions = %s (total %d), want Posisi Biasa,Posisi Kosong (2)", got, list.Total)
	}
	// The positions of the account fixtures stay: a system or developer position is the only one hidden.
	all := data[contract.ResponseOrganizationLookupList](t, e.do(http.MethodGet, positionLookupPath, e.token("hr2"), nil), http.StatusOK)
	if all.Total != len(all.Items) || all.Total < 3 {
		t.Fatalf("total = %d with %d items", all.Total, len(all.Items))
	}
}

// A suspended account fails RequireActive with 403, so a lookup is not open to every token (S01).
func TestTheLookupsAnswer403ToAnAccountThatIsNotActive(t *testing.T) {
	e := newHTTPEnv(t)
	tok := e.token("hr2")
	mustExec(t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = 'hr2'`)

	for _, path := range []string{divisionLookupPath, positionLookupPath} {
		wantError(t, e.do(http.MethodGet, path, tok, nil), http.StatusForbidden, "")
	}
}

// The lookups are read-only: a write method answers 404 or 405.
func TestTheLookupsHaveNoWriteRoute(t *testing.T) {
	e := newHTTPEnv(t)
	for _, path := range []string{divisionLookupPath, positionLookupPath} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			rec := e.do(method, path, e.hrToken(), map[string]any{"name": "X"})
			if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}
}
