package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const base = "/api/app/settings"

// masterDataRoutes is every master data route with a body that passes the request validator. The
// ids are valid GUIDs of rows that do not exist: 401 and 403 answer before any lookup.
func (e *env) masterDataRoutes() []struct {
	method, path string
	body         any
} {
	return []struct {
		method, path string
		body         any
	}{
		{"GET", base + "/companies", nil},
		{"POST", base + "/companies", map[string]any{"code": "T01", "legal_name": "Test Co", "idempotency_key": e.newKey()}},
		{"PATCH", base + "/companies/" + missingID, map[string]any{"active": true}},
		{"DELETE", base + "/companies/" + missingID, nil},
		{"GET", base + "/locations", nil},
		{"POST", base + "/locations", map[string]any{
			"company_id": missingID, "code": "L01", "name": "Test Place", "location_type_id": missingID,
			"time_zone": "Asia/Jakarta", "idempotency_key": e.newKey(),
		}},
		{"PATCH", base + "/locations/" + missingID, map[string]any{"active": true}},
		{"DELETE", base + "/locations/" + missingID, nil},
		{"GET", base + "/reference-lists/employee_type/items", nil},
		{"POST", base + "/reference-lists/employee_type/items", map[string]any{
			"code": "X01", "name": "Test Type", "sort_order": 1, "idempotency_key": e.newKey(),
		}},
		{"PATCH", base + "/reference-lists/employee_type/items/" + missingID, map[string]any{"active": true}},
		{"DELETE", base + "/reference-lists/employee_type/items/" + missingID, nil},
	}
}

func (e *env) lookupPaths() []string {
	return []string{
		base + "/lookups/companies",
		base + "/lookups/locations",
		base + "/lookups/reference-lists/employee_type",
	}
}

func TestEveryMasterDataRouteAnswers401WithoutAToken(t *testing.T) {
	e := newEnv(t)
	for _, r := range e.masterDataRoutes() {
		rec := e.do(r.method, r.path, "", r.body)
		wantError(t, rec, http.StatusUnauthorized, "")
	}
}

func TestEveryMasterDataRouteAnswers403WithoutTheKey(t *testing.T) {
	e := newEnv(t)
	// A holder of the Settings read key is no holder of the master data key.
	noKey := e.staff(rbac.SettingsRead, rbac.CompanyAccessAll)
	for _, r := range e.masterDataRoutes() {
		rec := e.do(r.method, r.path, noKey.Token, r.body)
		wantError(t, rec, http.StatusForbidden, "")
	}
}

func TestEveryLookupRouteAnswers401WithoutAToken(t *testing.T) {
	e := newEnv(t)
	for _, path := range e.lookupPaths() {
		wantError(t, e.do("GET", path, "", nil), http.StatusUnauthorized, "")
	}
}

func TestEveryLookupRouteNeedsNoPermissionKey(t *testing.T) {
	e := newEnv(t)
	nobody := e.staff()
	for _, path := range e.lookupPaths() {
		wantStatus(t, e.do("GET", path, nobody.Token, nil), http.StatusOK)
	}
}

func TestLookupRoutesAreReadOnly(t *testing.T) {
	e := newEnv(t)
	nobody := e.staff()
	for _, path := range e.lookupPaths() {
		for _, method := range []string{"POST", "PATCH", "PUT", "DELETE"} {
			rec := e.do(method, path, nobody.Token, nil)
			if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}
}
