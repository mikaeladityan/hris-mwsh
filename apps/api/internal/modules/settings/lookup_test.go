package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func lookupCodes(list contract.ResponseSettingsLookupList) []string {
	out := make([]string, len(list.Items))
	for i, item := range list.Items {
		out[i] = item.Code
	}
	return out
}

func wantCodes(t *testing.T, got contract.ResponseSettingsLookupList, want ...string) {
	t.Helper()
	codes := lookupCodes(got)
	if len(codes) != len(want) || got.Total != len(want) {
		t.Fatalf("codes = %v (total %d), want %v", codes, got.Total, want)
	}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("codes = %v, want %v", codes, want)
		}
	}
}

// AC38 (BR32): an account with company X only sees company X in the companies lookup. A lookup needs no key.
func TestCompaniesLookupListsOnlyTheCompaniesOfTheAccessList(t *testing.T) {
	e := newEnv(t)
	x := e.company("TX", "Company X", true)
	e.company("TY", "Company Y", true)
	scoped := e.staff()
	e.grantCompanies(scoped.ID, x)

	rec := e.do("GET", base+"/lookups/companies", scoped.Token, nil)

	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseSettingsLookupList
	strictData(t, rec, &got)
	wantCodes(t, got, "TX")
	if got.Items[0].Id != x || got.Items[0].Name != "Company X" || !got.Items[0].Active {
		t.Fatalf("item = %+v", got.Items[0])
	}
}

func TestCompaniesLookupReturnsActiveCompaniesOnly(t *testing.T) {
	e := newEnv(t)
	e.company("TA", "Active Co", true)
	e.company("TB", "Closed Co", false)
	all := e.staff(rbac.CompanyAccessAll)

	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/companies", all.Token, nil), &got)

	wantCodes(t, got, "TA")
}

func TestCompaniesLookupOfTheAllCompaniesKeyCoversACompanyCreatedAfterTheGrant(t *testing.T) {
	e := newEnv(t)
	all := e.staff(rbac.CompanyAccessAll)
	e.company("TA", "Early Co", true)
	e.company("TB", "Late Co", true)

	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/companies", all.Token, nil), &got)

	wantCodes(t, got, "TA", "TB")
}

func TestCompaniesLookupOfAnAccountWithoutAnAccessListIsEmpty(t *testing.T) {
	e := newEnv(t)
	e.company("TA", "Some Co", true)
	nobody := e.staff()

	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/companies", nobody.Token, nil), &got)

	wantCodes(t, got)
}

func TestCompaniesLookupSearchesAndPages(t *testing.T) {
	e := newEnv(t)
	e.company("A1", "Alpha", true)
	e.company("B1", "Bravo", true)
	e.company("C1", "Charlie", true)
	all := e.staff(rbac.CompanyAccessAll)

	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/companies?search=ar&take=1&page=2", all.Token, nil), &got)

	// "ar" matches Charlie only... and "Bravo" has no "ar"; "Alpha" has none. Charlie is the single match.
	if got.Total != 1 || len(got.Items) != 0 || got.Page != 2 || got.Take != 1 {
		t.Fatalf("page 2 = %+v", got)
	}
	strictData(t, e.do("GET", base+"/lookups/companies?search=ar", all.Token, nil), &got)
	wantCodes(t, got, "C1")
	wantError(t, e.do("GET", base+"/lookups/companies?take=0", all.Token, nil), http.StatusUnprocessableEntity, "")
}

func TestLocationsLookupFiltersByTheScopeAndTheCompany(t *testing.T) {
	e := newEnv(t)
	x := e.company("TX", "Company X", true)
	y := e.company("TY", "Company Y", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	e.location(x, kind, "LX", "Place X", true)
	e.location(x, kind, "LX2", "Closed X", false)
	e.location(y, kind, "LY", "Place Y", true)
	scoped := e.staff()
	e.grantCompanies(scoped.ID, x)
	all := e.staff(rbac.CompanyAccessAll)

	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/locations", scoped.Token, nil), &got)
	wantCodes(t, got, "LX")
	strictData(t, e.do("GET", base+"/lookups/locations?company_id="+y, scoped.Token, nil), &got)
	wantCodes(t, got)
	strictData(t, e.do("GET", base+"/lookups/locations", all.Token, nil), &got)
	wantCodes(t, got, "LX", "LY")
	strictData(t, e.do("GET", base+"/lookups/locations?company_id="+y, all.Token, nil), &got)
	wantCodes(t, got, "LY")
}

func TestReferenceListLookupReturnsActiveItemsInOrder(t *testing.T) {
	e := newEnv(t)
	second := e.item("employee_type", "BBB", "Second", true)
	first := e.item("employee_type", "AAA", "First", true)
	e.item("employee_type", "OFF", "Closed", false)
	e.item("location_type", "HQ", "Other kind", true)
	mustExec(t, e.pool, `UPDATE reference_list_items SET sort_order = 1 WHERE id = $1`, second)
	mustExec(t, e.pool, `UPDATE reference_list_items SET sort_order = 2 WHERE id = $1`, first)
	nobody := e.staff()

	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/reference-lists/employee_type", nobody.Token, nil), &got)

	wantCodes(t, got, "BBB", "AAA")
}

func TestReferenceListLookupAnswers404ForAnUnknownKind(t *testing.T) {
	e := newEnv(t)
	nobody := e.staff()

	wantError(t, e.do("GET", base+"/lookups/reference-lists/no_such_kind", nobody.Token, nil), http.StatusNotFound, "")
}

// BR32: a lookup returns the four lookup fields and no other column.
func TestLookupItemsCarryOnlyTheFourLookupFields(t *testing.T) {
	e := newEnv(t)
	e.company("TA", "Some Co", true)
	all := e.staff(rbac.CompanyAccessAll)

	rec := e.do("GET", base+"/lookups/companies", all.Token, nil)

	items, _ := data(t, rec)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", items)
	}
	item, _ := items[0].(map[string]any)
	if len(item) != 4 {
		t.Fatalf("item fields = %v, want id, code, name, active", item)
	}
}
