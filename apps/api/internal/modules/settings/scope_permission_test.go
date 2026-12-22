package settings_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// allLevels registers a not sensitive integer entry that allows every level a version can use.
func (e *env) allLevels(key string) string {
	e.t.Helper()
	return e.parameter(key, "integer", `{"type":"integer","minimum":1,"maximum":10}`, `{"minimum":1,"maximum":10}`, false,
		"global", "company", "location", "division", "position", "employee_type")
}

func (e *env) changeCount(key string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE target_key = $1`, key)
}

// ---- AC32: reads and writes at a location of another company -------------------------------------------------

func TestAnActorOfCompanyXGets404ForTheImpactAndTheVersionsOfALocationOfCompanyY(t *testing.T) { // AC32
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	companyX := e.company("CX", "Company X", true)
	companyY := e.company("CY", "Company Y", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	locationY := e.locationIn(companyY, typeID, "LY", "Asia/Jakarta")
	a := e.companyMaker(companyX)
	versionY := e.version(key, "location", "location_id", locationY, "4", "2027-06-01", "")

	// The impact preview.
	wantError(t, e.do(http.MethodGet, impactPath(key, "location", locationY, "2027-07-01"), a.Token, nil), http.StatusNotFound, "NOT_FOUND")

	// A write on the version id: correct and cancel.
	put := e.do(http.MethodPut, versionsPath(key)+"/"+versionY, a.Token, e.versionBody("location", locationY, 6, "2027-06-01", "Cross company"))
	wantError(t, put, http.StatusNotFound, "NOT_FOUND")
	cancel := e.do(http.MethodPost, versionsPath(key)+"/"+versionY+"/cancel", a.Token, map[string]any{"reason": "Cross company", "idempotency_key": e.newKey()})
	wantError(t, cancel, http.StatusNotFound, "NOT_FOUND")
	if v := e.versionRowByID(versionY); v.Value != "4" || v.Cancelled {
		t.Fatalf("the version of company Y changed: %+v", v)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d history rows, want 0", n)
	}

	// The list leaves the row out (kept from the existing AC32 test).
	list := e.do(http.MethodGet, versionsPath(key)+"?scope_level=location&scope_id="+locationY, a.Token, nil)
	wantStatus(t, list, http.StatusOK)
	if items := data(t, list)["items"].([]any); len(items) != 0 {
		t.Fatalf("list shows %d versions of another company, want 0", len(items))
	}
}

// ---- AC44: a sensitive division value -------------------------------------------------------------------------

func TestAnActorWithoutTheAllCompaniesKeyCannotSubmitASensitiveDivisionValue(t *testing.T) { // AC44
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.sensitive(rateKey, "global", "division")
	division := e.division("Sensitive Division", "")
	a := e.staff(rbac.SettingsRead, rbac.SettingsManage)

	wantError(t, e.create(a, key, e.versionBody("division", division, 5.5, "2027-04-01", "Division")), http.StatusForbidden, "FORBIDDEN")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
	if n := e.changeCount(key); n != 0 {
		t.Fatalf("%d settings_changes rows, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d history rows, want 0", n)
	}
}

// ---- BR27: the other levels and the correct and cancel of a future version -----------------------------------

func TestAnActorWithoutTheAllCompaniesKeyCannotWriteAPositionOrEmployeeTypeValue(t *testing.T) { // BR27
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.allLevels("test.all_levels")
	position := e.position("Scope Position")
	employeeType := e.item("employee_type", "FT", "Full time", true)
	a := e.staff(rbac.SettingsRead, rbac.SettingsManage)

	wantError(t, e.create(a, key, e.versionBody("position", position, 5, "2027-04-01", "Position")), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.create(a, key, e.versionBody("employee_type", employeeType, 5, "2027-04-01", "Employee type")), http.StatusForbidden, "FORBIDDEN")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
	if n := e.changeCount(key); n != 0 {
		t.Fatalf("%d settings_changes rows, want 0", n)
	}
}

func TestAnActorWithoutTheAllCompaniesKeyCannotCorrectOrCancelAGlobalOrDivisionVersion(t *testing.T) { // BR27
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.allLevels("test.all_levels")
	division := e.division("Scope Division", "")
	global := e.version(key, "global", "", "", "4", "2027-06-01", "")
	divisionVersion := e.version(key, "division", "division_id", division, "4", "2027-06-01", "")
	companyX := e.company("CX", "Company X", true)
	a := e.companyMaker(companyX)

	for name, c := range map[string]struct {
		id, level string
		scope     any
	}{
		"global":   {global, "global", nil},
		"division": {divisionVersion, "division", division},
	} {
		put := e.do(http.MethodPut, versionsPath(key)+"/"+c.id, a.Token, e.versionBody(c.level, c.scope, 6, "2027-06-01", "Koreksi"))
		wantError(t, put, http.StatusForbidden, "FORBIDDEN")
		cancel := e.do(http.MethodPost, versionsPath(key)+"/"+c.id+"/cancel", a.Token, map[string]any{"reason": "Batal", "idempotency_key": e.newKey()})
		wantError(t, cancel, http.StatusForbidden, "FORBIDDEN")
		if v := e.versionRowByID(c.id); v.Value != "4" || v.Cancelled {
			t.Fatalf("%s version changed: %+v", name, v)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d history rows, want 0", n)
	}
}

func TestAnActorWithoutTheAllCompaniesKeyCorrectsAndCancelsAVersionAtItsOwnCompanyAndLocation(t *testing.T) { // BR27
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.allLevels("test.all_levels")
	companyX := e.company("CX", "Company X", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	locationX := e.locationIn(companyX, typeID, "LX", "Asia/Jakarta")
	a := e.companyMaker(companyX)

	for _, c := range []struct {
		level, column, id string
	}{
		{"company", "company_id", companyX},
		{"location", "location_id", locationX},
	} {
		versionID := e.version(key, c.level, c.column, c.id, "4", "2027-06-01", "")
		put := e.do(http.MethodPut, versionsPath(key)+"/"+versionID, a.Token, e.versionBody(c.level, c.id, 6, "2027-06-01", "Koreksi"))
		wantStatus(t, put, http.StatusOK)
		if v := e.versionRowByID(versionID); v.Value != "6" {
			t.Fatalf("%s value = %s, want 6", c.level, v.Value)
		}
		cancel := e.do(http.MethodPost, versionsPath(key)+"/"+versionID+"/cancel", a.Token, map[string]any{"reason": "Batal", "idempotency_key": e.newKey()})
		wantStatus(t, cancel, http.StatusOK)
		if v := e.versionRowByID(versionID); !v.Cancelled {
			t.Fatalf("%s version is not cancelled", c.level)
		}
	}
}

// ---- Permission matrix cells (ui.md) ----------------------------------------------------------------------------

func TestAMasterDataAdministratorWithoutTheAllCompaniesKeyManagesTheOwnCompany(t *testing.T) { // Permission matrix
	e := newEnv(t)
	own := e.company("OWN", "Own Company", true)
	kind := e.item("location_type", "HQ", "Head Office", true)
	editable := e.location(own, kind, "L01", "Editable", true)
	deactivated := e.location(own, kind, "L02", "Deactivated", true)
	unused := e.location(own, kind, "L03", "Unused", true)
	admin := e.staff(rbac.MasterDataManage)
	e.grantCompanies(admin.ID, own)

	wantStatus(t, e.do("PATCH", base+"/locations/"+editable, admin.Token, map[string]any{"name": "Renamed"}), http.StatusOK)
	if name := queryString(t, e.pool, `SELECT name FROM locations WHERE id = $1`, editable); name != "Renamed" {
		t.Fatalf("location name = %q, want Renamed", name)
	}
	wantStatus(t, e.do("PATCH", base+"/locations/"+deactivated, admin.Token, map[string]any{"active": false}), http.StatusOK)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM locations WHERE id = $1 AND NOT active`, deactivated); n != 1 {
		t.Fatal("the location is still active")
	}
	wantStatus(t, e.do("DELETE", base+"/locations/"+unused, admin.Token, nil), http.StatusNoContent)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM locations WHERE id = $1`, unused); n != 0 {
		t.Fatal("the unused location was not deleted")
	}

	wantStatus(t, e.do("PATCH", base+"/companies/"+own, admin.Token, map[string]any{"legal_name": "Own Renamed"}), http.StatusOK)
	if name := queryString(t, e.pool, `SELECT legal_name FROM companies WHERE id = $1`, own); name != "Own Renamed" {
		t.Fatalf("company name = %q, want Own Renamed", name)
	}
	wantStatus(t, e.do("PATCH", base+"/companies/"+own, admin.Token, map[string]any{"active": false}), http.StatusOK)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM companies WHERE id = $1 AND NOT active`, own); n != 1 {
		t.Fatal("the company is still active")
	}
}

func TestAnAccountWithoutTheApproveKeyCannotApproveOrReject(t *testing.T) { // Permission matrix
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	noApprove := e.checker(rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)

	wantError(t, e.approve(noApprove, c.Id, checkerPassword), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.reject(noApprove, c.Id, ""), http.StatusForbidden, "FORBIDDEN")
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending", st)
	}
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
}

func TestAReadOnlyAccountCannotSubmitAWorkflowVersion(t *testing.T) { // Permission matrix
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	reader := e.staff(rbac.SettingsRead)
	body := map[string]any{
		"company_id": nil, "effective_from": "2027-04-01", "reason": "Ubah alur", "idempotency_key": e.newKey(),
		"steps": []map[string]any{{"approver_permission": rbac.SettingsApprove, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": 24}},
	}
	wantError(t, e.do(http.MethodPost, "/api/app/settings/workflows/"+processKey+"/versions", reader.Token, body), http.StatusForbidden, "FORBIDDEN")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes`); n != 0 {
		t.Fatalf("%d changes, want 0", n)
	}
}
