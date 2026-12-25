package settings_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (e *env) companyBody(code, name string) map[string]any {
	return map[string]any{"code": code, "legal_name": name, "idempotency_key": e.newKey()}
}

func (e *env) locationBody(companyID, typeID, code string) map[string]any {
	return map[string]any{
		"company_id": companyID, "code": code, "name": "Place " + code, "location_type_id": typeID,
		"time_zone": "Asia/Jakarta", "idempotency_key": e.newKey(),
	}
}

// ---- Companies ------------------------------------------------------------------------------------

// AC33 (BR27): a company is created only with the all-companies key.
func TestCreateCompanyWithoutTheAllCompaniesKeyAnswers403(t *testing.T) {
	e := newEnv(t)
	manager := e.staff(rbac.MasterDataManage)

	rec := e.do("POST", base+"/companies", manager.Token, e.companyBody("T01", "Test Co"))

	wantError(t, rec, http.StatusForbidden, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM companies`); n != 0 {
		t.Fatalf("companies = %d, want 0", n)
	}
}

func TestCreateCompanyWithTheAllCompaniesKey(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	rec := e.do("POST", base+"/companies", admin.Token, e.companyBody("T01", "  Test Co  "))

	wantStatus(t, rec, http.StatusCreated)
	var got contract.ResponseSettingsCompany
	strictData(t, rec, &got)
	if got.Code != "T01" || got.LegalName != "Test Co" || !got.Active {
		t.Fatalf("company = %+v", got)
	}
	if got.UpdatedBy == nil || *got.UpdatedBy != admin.Email {
		t.Fatalf("updated_by = %v, want %s", got.UpdatedBy, admin.Email)
	}
}

func TestCreateCompanyAnswers409ForADuplicateCode(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	e.company("T01", "First", true)

	rec := e.do("POST", base+"/companies", admin.Token, e.companyBody("T01", "Second"))

	wantError(t, rec, http.StatusConflict, "")
}

func TestCreateCompanyAnswers422ForABlankName(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	wantError(t, e.do("POST", base+"/companies", admin.Token, e.companyBody("T01", "   ")), http.StatusUnprocessableEntity, "")
	wantError(t, e.do("POST", base+"/companies", admin.Token, e.companyBody("bad code", "Name")), http.StatusUnprocessableEntity, "")
}

func TestCompanyListLeavesOutACompanyOutsideTheScope(t *testing.T) {
	e := newEnv(t)
	x := e.company("TX", "Company X", true)
	e.company("TY", "Company Y", true)
	scoped := e.staff(rbac.MasterDataManage)
	e.grantCompanies(scoped.ID, x)

	rec := e.do("GET", base+"/companies", scoped.Token, nil)

	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseSettingsCompanyList
	strictData(t, rec, &got)
	if len(got.Items) != 1 || got.Items[0].Code != "TX" || got.Total != 1 {
		t.Fatalf("list = %+v", got)
	}
}

func TestCompanyListOfAnAccountWithoutAnAccessListIsEmpty(t *testing.T) {
	e := newEnv(t)
	e.company("TX", "Company X", true)
	nobody := e.staff(rbac.MasterDataManage)

	rec := e.do("GET", base+"/companies", nobody.Token, nil)

	var got contract.ResponseSettingsCompanyList
	strictData(t, rec, &got)
	if len(got.Items) != 0 || got.Total != 0 {
		t.Fatalf("list = %+v", got)
	}
}

func TestCompanyListFiltersAndPages(t *testing.T) {
	e := newEnv(t)
	e.company("A1", "Alpha", true)
	e.company("B1", "Bravo", false)
	e.company("C1", "Charlie", true)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	rec := e.do("GET", base+"/companies?active=true&take=1&page=2", admin.Token, nil)

	var got contract.ResponseSettingsCompanyList
	strictData(t, rec, &got)
	if len(got.Items) != 1 || got.Items[0].Code != "C1" || got.Total != 2 || got.Page != 2 || got.Take != 1 {
		t.Fatalf("list = %+v", got)
	}
	rec = e.do("GET", base+"/companies?search=brav", admin.Token, nil)
	strictData(t, rec, &got)
	if len(got.Items) != 1 || got.Items[0].Code != "B1" {
		t.Fatalf("search list = %+v", got)
	}
	wantError(t, e.do("GET", base+"/companies?page=300&take=100", admin.Token, nil), http.StatusUnprocessableEntity, "")
}

func TestUpdateCompanyChangesTheNameAndTheActiveFlagOnly(t *testing.T) {
	e := newEnv(t)
	id := e.company("T01", "Old Name", true)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	rec := e.do("PATCH", base+"/companies/"+id, admin.Token, map[string]any{"legal_name": "New Name", "active": false})

	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseSettingsCompany
	strictData(t, rec, &got)
	if got.LegalName != "New Name" || got.Active || got.Code != "T01" {
		t.Fatalf("company = %+v", got)
	}
	wantError(t, e.do("PATCH", base+"/companies/"+id, admin.Token, map[string]any{}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do("PATCH", base+"/companies/"+missingID, admin.Token, map[string]any{"active": true}), http.StatusNotFound, "")
}

func TestDeleteCompanyNeedsTheAllCompaniesKey(t *testing.T) {
	e := newEnv(t)
	id := e.company("T01", "Unused", true)
	manager := e.staff(rbac.MasterDataManage)

	wantError(t, e.do("DELETE", base+"/companies/"+id, manager.Token, nil), http.StatusForbidden, "")

	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	wantStatus(t, e.do("DELETE", base+"/companies/"+id, admin.Token, nil), http.StatusNoContent)
	wantError(t, e.do("DELETE", base+"/companies/"+id, admin.Token, nil), http.StatusNotFound, "")
}

// BR31: a company that a location uses is deactivated, never deleted.
func TestDeleteCompanyThatALocationUsesAnswers409(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Used", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	e.location(company, kind, "L01", "Place", true)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	wantError(t, e.do("DELETE", base+"/companies/"+company, admin.Token, nil), http.StatusConflict, "")
	wantStatus(t, e.do("PATCH", base+"/companies/"+company, admin.Token, map[string]any{"active": false}), http.StatusOK)
}

// ---- Locations ------------------------------------------------------------------------------------

func TestCreateLocation(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	actor := e.staff(rbac.MasterDataManage)
	e.grantCompanies(actor.ID, company)

	rec := e.do("POST", base+"/locations", actor.Token, e.locationBody(company, kind, "L01"))

	wantStatus(t, rec, http.StatusCreated)
	var got contract.ResponseSettingsLocation
	strictData(t, rec, &got)
	if got.Code != "L01" || got.Company.Id != company || got.LocationType.Id != kind || got.TimeZone != "Asia/Jakarta" || !got.Active {
		t.Fatalf("location = %+v", got)
	}
}

// AC166 (employee BR70): a company legal name and a location name are not tidied. They are stored as typed, after
// the trim.
func TestAC166_ACompanyLegalNameAndALocationNameAreStoredAsTyped(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	wantStatus(t, e.do("POST", base+"/companies", admin.Token, e.companyBody("T66", "  pt maju JAYA ")), http.StatusCreated)
	company := queryString(t, e.pool, `SELECT id FROM companies WHERE code = 'T66'`)
	kind := e.item("location_type", "HQ", "Head Office", true)
	body := e.locationBody(company, kind, "L66")
	body["name"] = "kantor pusat"

	wantStatus(t, e.do("POST", base+"/locations", admin.Token, body), http.StatusCreated)

	if got := queryString(t, e.pool, `SELECT legal_name FROM companies WHERE code = 'T66'`); got != "pt maju JAYA" {
		t.Fatalf("legal name = %q, want pt maju JAYA", got)
	}
	if got := queryString(t, e.pool, `SELECT name FROM locations WHERE code = 'L66'`); got != "kantor pusat" {
		t.Fatalf("location name = %q, want kantor pusat", got)
	}
}

// AC35 (BR29): a location needs a time zone.
func TestCreateLocationWithoutATimeZoneAnswers422(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	actor := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.locationBody(company, kind, "L01")
	delete(body, "time_zone")

	wantError(t, e.do("POST", base+"/locations", actor.Token, body), http.StatusUnprocessableEntity, "")
}

func TestCreateLocationWithAnUnknownTimeZoneAnswers422(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	actor := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	body := e.locationBody(company, kind, "L01")
	body["time_zone"] = "Mars/Base"

	rec := e.do("POST", base+"/locations", actor.Token, body)

	wantError(t, rec, http.StatusUnprocessableEntity, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM locations`); n != 0 {
		t.Fatalf("locations = %d, want 0", n)
	}
}

func TestCreateLocationWithAnInactiveOrForeignTypeAnswers422(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	inactive := e.item("location_type", "OLD", "Old Type", false)
	wrongKind := e.item("employee_type", "PKWT", "Contract", true)
	actor := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	wantError(t, e.do("POST", base+"/locations", actor.Token, e.locationBody(company, inactive, "L01")), http.StatusUnprocessableEntity, "")
	wantError(t, e.do("POST", base+"/locations", actor.Token, e.locationBody(company, wrongKind, "L02")), http.StatusUnprocessableEntity, "")
	wantError(t, e.do("POST", base+"/locations", actor.Token, e.locationBody(company, missingID, "L03")), http.StatusUnprocessableEntity, "")
}

func TestCreateLocationAnswers409ForADuplicateCodeInTheCompany(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	other := e.company("T02", "Other Co", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	e.location(company, kind, "L01", "First", true)
	actor := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	wantError(t, e.do("POST", base+"/locations", actor.Token, e.locationBody(company, kind, "L01")), http.StatusConflict, "")
	wantStatus(t, e.do("POST", base+"/locations", actor.Token, e.locationBody(other, kind, "L01")), http.StatusCreated)
}

// AC45 (BR26): a location of a company outside the scope is left out and every write answers 404.
func TestLocationOfACompanyOutsideTheScopeIsInvisibleAndUntouchable(t *testing.T) {
	e := newEnv(t)
	x := e.company("TX", "Company X", true)
	y := e.company("TY", "Company Y", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	e.location(x, kind, "LX", "In scope", true)
	outside := e.location(y, kind, "LY", "Out of scope", true)
	actor := e.staff(rbac.MasterDataManage)
	e.grantCompanies(actor.ID, x)

	rec := e.do("GET", base+"/locations", actor.Token, nil)
	var list contract.ResponseSettingsLocationList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].Code != "LX" || list.Total != 1 {
		t.Fatalf("list = %+v", list)
	}
	rec = e.do("GET", base+"/locations?company_id="+y, actor.Token, nil)
	strictData(t, rec, &list)
	if len(list.Items) != 0 {
		t.Fatalf("filter on the outside company = %+v", list)
	}

	wantError(t, e.do("PATCH", base+"/locations/"+outside, actor.Token, map[string]any{"name": "Changed"}), http.StatusNotFound, "")
	wantError(t, e.do("DELETE", base+"/locations/"+outside, actor.Token, nil), http.StatusNotFound, "")
	wantError(t, e.do("POST", base+"/locations", actor.Token, e.locationBody(y, kind, "LNEW")), http.StatusNotFound, "")

	if name := queryString(t, e.pool, `SELECT name FROM locations WHERE id = $1`, outside); name != "Out of scope" {
		t.Fatalf("name = %q, the write must not apply", name)
	}
}

func TestUpdateLocation(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	hq := e.item("location_type", "HQ", "Head Office", true)
	branch := e.item("location_type", "BR", "Branch", true)
	id := e.location(company, hq, "L01", "Old", true)
	actor := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	rec := e.do("PATCH", base+"/locations/"+id, actor.Token, map[string]any{
		"name": "New", "location_type_id": branch, "time_zone": "Asia/Makassar", "active": false,
	})

	wantStatus(t, rec, http.StatusOK)
	var got contract.ResponseSettingsLocation
	strictData(t, rec, &got)
	if got.Name != "New" || got.LocationType.Id != branch || got.TimeZone != "Asia/Makassar" || got.Active || got.Code != "L01" {
		t.Fatalf("location = %+v", got)
	}
	wantError(t, e.do("PATCH", base+"/locations/"+id, actor.Token, map[string]any{"time_zone": "Mars/Base"}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do("PATCH", base+"/locations/"+id, actor.Token, map[string]any{"location_type_id": missingID}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do("PATCH", base+"/locations/"+missingID, actor.Token, map[string]any{"active": true}), http.StatusNotFound, "")
}

// AC37 (BR31): a location that a version uses is not deleted; deactivate works.
func TestDeleteLocationThatAVersionUsesAnswers409AndDeactivateSucceeds(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	used := e.location(company, kind, "L01", "Used", true)
	unused := e.location(company, kind, "L02", "Unused", true)
	e.useLocation(used)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)

	wantError(t, e.do("DELETE", base+"/locations/"+used, admin.Token, nil), http.StatusConflict, "")
	wantStatus(t, e.do("PATCH", base+"/locations/"+used, admin.Token, map[string]any{"active": false}), http.StatusOK)
	wantStatus(t, e.do("DELETE", base+"/locations/"+unused, admin.Token, nil), http.StatusNoContent)
}

// ---- Reference lists ------------------------------------------------------------------------------

func TestCreateReferenceItem(t *testing.T) {
	e := newEnv(t)
	actor := e.staff(rbac.MasterDataManage)

	rec := e.do("POST", base+"/reference-lists/employee_type/items", actor.Token, map[string]any{
		"code": "PKWT", "name": "Contract", "sort_order": 20, "idempotency_key": e.newKey(),
	})

	wantStatus(t, rec, http.StatusCreated)
	var got contract.ResponseSettingsReferenceItem
	strictData(t, rec, &got)
	if got.Kind != "employee_type" || got.Code != "PKWT" || got.SortOrder != 20 || !got.Active {
		t.Fatalf("item = %+v", got)
	}
}

// AC36 (BR30): a code is unique in its list kind.
func TestCreateReferenceItemWithADuplicateCodeAnswers409(t *testing.T) {
	e := newEnv(t)
	e.item("employee_type", "PKWT", "Contract", true)
	actor := e.staff(rbac.MasterDataManage)
	body := func() map[string]any {
		return map[string]any{"code": "PKWT", "name": "Other", "sort_order": 1, "idempotency_key": e.newKey()}
	}

	wantError(t, e.do("POST", base+"/reference-lists/employee_type/items", actor.Token, body()), http.StatusConflict, "")
	// The same code in another list kind is a different item.
	wantStatus(t, e.do("POST", base+"/reference-lists/location_type/items", actor.Token, body()), http.StatusCreated)
}

func TestReferenceItemRoutesAnswer404ForAnUnknownKind(t *testing.T) {
	e := newEnv(t)
	actor := e.staff(rbac.MasterDataManage)
	path := base + "/reference-lists/no_such_kind/items"

	wantError(t, e.do("GET", path, actor.Token, nil), http.StatusNotFound, "")
	wantError(t, e.do("POST", path, actor.Token, map[string]any{
		"code": "X", "name": "X", "sort_order": 1, "idempotency_key": e.newKey(),
	}), http.StatusNotFound, "")
	wantError(t, e.do("PATCH", path+"/"+missingID, actor.Token, map[string]any{"active": true}), http.StatusNotFound, "")
	wantError(t, e.do("DELETE", path+"/"+missingID, actor.Token, nil), http.StatusNotFound, "")
}

func TestListUpdateAndDeleteReferenceItems(t *testing.T) {
	e := newEnv(t)
	a := e.item("employee_type", "AAA", "Alpha", true)
	e.item("employee_type", "BBB", "Bravo", false)
	e.item("location_type", "CCC", "Other kind", true)
	actor := e.staff(rbac.MasterDataManage)
	path := base + "/reference-lists/employee_type/items"

	rec := e.do("GET", path, actor.Token, nil)
	var list contract.ResponseSettingsReferenceItemList
	strictData(t, rec, &list)
	if len(list.Items) != 2 || list.Items[0].Code != "AAA" || list.Total != 2 {
		t.Fatalf("list = %+v", list)
	}
	rec = e.do("GET", path+"?active=false", actor.Token, nil)
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].Code != "BBB" {
		t.Fatalf("inactive list = %+v", list)
	}

	rec = e.do("PATCH", path+"/"+a, actor.Token, map[string]any{"name": "Renamed", "sort_order": 5, "active": false})
	wantStatus(t, rec, http.StatusOK)
	var item contract.ResponseSettingsReferenceItem
	strictData(t, rec, &item)
	if item.Name != "Renamed" || item.SortOrder != 5 || item.Active || item.Code != "AAA" {
		t.Fatalf("item = %+v", item)
	}
	// An item of another kind is not found under this kind.
	other := queryString(t, e.pool, `SELECT id FROM reference_list_items WHERE code = 'CCC'`)
	wantError(t, e.do("PATCH", path+"/"+other, actor.Token, map[string]any{"active": false}), http.StatusNotFound, "")
	wantError(t, e.do("DELETE", path+"/"+other, actor.Token, nil), http.StatusNotFound, "")

	wantStatus(t, e.do("DELETE", path+"/"+a, actor.Token, nil), http.StatusNoContent)
}

// BR31: an item that a location uses is deactivated, never deleted.
func TestDeleteReferenceItemThatALocationUsesAnswers409(t *testing.T) {
	e := newEnv(t)
	company := e.company("T01", "Test Co", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	e.location(company, kind, "L01", "Place", true)
	actor := e.staff(rbac.MasterDataManage)

	wantError(t, e.do("DELETE", base+"/reference-lists/location_type/items/"+kind, actor.Token, nil), http.StatusConflict, "")
	wantStatus(t, e.do("PATCH", base+"/reference-lists/location_type/items/"+kind, actor.Token, map[string]any{"active": false}), http.StatusOK)
}

// ---- Activity log (S02) ---------------------------------------------------------------------------

func TestEveryMasterDataWriteWritesTheActivityLog(t *testing.T) {
	e := newEnv(t)
	admin := e.staff(rbac.MasterDataManage, rbac.CompanyAccessAll)
	kind := e.item("location_type", "HQ", "Head Office", true)

	company := data(t, e.do("POST", base+"/companies", admin.Token, e.companyBody("T01", "Test Co")))["id"].(string)
	wantStatus(t, e.do("PATCH", base+"/companies/"+company, admin.Token, map[string]any{"active": true}), http.StatusOK)
	location := data(t, e.do("POST", base+"/locations", admin.Token, e.locationBody(company, kind, "L01")))["id"].(string)
	wantStatus(t, e.do("PATCH", base+"/locations/"+location, admin.Token, map[string]any{"name": "N"}), http.StatusOK)
	wantStatus(t, e.do("DELETE", base+"/locations/"+location, admin.Token, nil), http.StatusNoContent)
	item := data(t, e.do("POST", base+"/reference-lists/employee_type/items", admin.Token, map[string]any{
		"code": "PKWT", "name": "Contract", "sort_order": 1, "idempotency_key": e.newKey(),
	}))["id"].(string)
	wantStatus(t, e.do("PATCH", base+"/reference-lists/employee_type/items/"+item, admin.Token, map[string]any{"active": false}), http.StatusOK)
	wantStatus(t, e.do("DELETE", base+"/reference-lists/employee_type/items/"+item, admin.Token, nil), http.StatusNoContent)
	wantStatus(t, e.do("DELETE", base+"/companies/"+company, admin.Token, nil), http.StatusNoContent)

	log := e.activityLog()
	want := []string{"CREATE", "UPDATE", "CREATE", "UPDATE", "DELETE", "CREATE", "UPDATE", "DELETE", "DELETE"}
	if len(log) != len(want) {
		t.Fatalf("activity log = %v, want %d rows", log, len(want))
	}
	for i, line := range log {
		if !strings.HasPrefix(line, want[i]+" ") {
			t.Fatalf("log[%d] = %q, want activity %s", i, line, want[i])
		}
	}
}

func TestAFailedWriteWritesNoActivityLog(t *testing.T) {
	e := newEnv(t)
	manager := e.staff(rbac.MasterDataManage)

	wantError(t, e.do("POST", base+"/companies", manager.Token, e.companyBody("T01", "Test Co")), http.StatusForbidden, "")
	wantError(t, e.do("PATCH", base+"/companies/"+missingID, manager.Token, map[string]any{"active": true}), http.StatusNotFound, "")

	if log := e.activityLog(); len(log) != 0 {
		t.Fatalf("activity log = %v, want none", log)
	}
}
