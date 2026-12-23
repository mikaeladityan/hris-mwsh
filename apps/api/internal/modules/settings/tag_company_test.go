package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// AC-L12 (BR-L8): a settings write that has a company scope target tags its log row with that company; a master
// record that belongs to no company stays untagged (reason for none).

// taggedLogOf is the company of the newest log row that holds the text ("<none>" for an untagged row).
func (e *env) taggedLogOf(t *testing.T, text string) string {
	t.Helper()
	return queryString(t, e.pool, `SELECT COALESCE(company_id, '<none>') FROM logging_activities
		WHERE description LIKE '%' || $1 || '%' ORDER BY id DESC LIMIT 1`, text)
}

func TestACL12_ACompanyAndALocationWriteTagTheirCompany(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	kind := e.item("location_type", "HQ", "Head Office", true)

	company := data(t, e.do("POST", base+"/companies", admin.Token, e.companyBody("TAGA", "Tag Co")))["id"].(string)
	if got := e.taggedLogOf(t, `Perusahaan "TAGA" dibuat`); got != company {
		t.Fatalf("company create row company = %q, want %q", got, company)
	}
	location := data(t, e.do("POST", base+"/locations", admin.Token, e.locationBody(company, kind, "TAGL")))["id"].(string)
	if got := e.taggedLogOf(t, `Lokasi "TAGL" dibuat`); got != company {
		t.Fatalf("location create row company = %q, want the company of the location %q", got, company)
	}
	wantStatus(t, e.do("PATCH", base+"/locations/"+location, admin.Token, map[string]any{"name": "N"}), http.StatusOK)
	if got := e.taggedLogOf(t, `Lokasi "TAGL" diubah`); got != company {
		t.Fatalf("location update row company = %q, want %q", got, company)
	}
}

func TestACL12_AReferenceListItemWriteLeavesItsRowUntagged(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	wantStatus(t, e.do("POST", base+"/reference-lists/employee_type/items", admin.Token, map[string]any{
		"code": "PKWTX", "name": "Contract", "sort_order": 1, "idempotency_key": e.newKey(),
	}), http.StatusCreated)

	if got := e.taggedLogOf(t, `"PKWTX" dibuat`); got != "<none>" {
		t.Fatalf("reference item row company = %q, want an untagged row (no company)", got)
	}
}
