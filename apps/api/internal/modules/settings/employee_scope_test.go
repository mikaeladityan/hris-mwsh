package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// employeeLevelKey is the typed key of the fixture parameter that allows the employee level. The key
// archtest reads a literal and a catalog entry (BR35), so the fixture declares both here.
var employeeLevelKey = platformsettings.NewKey("test.employee_level")

var _ = platformsettings.Parameter{Key: employeeLevelKey, OwnerModule: "test"}

// employeeLevel registers test.employee_level: integer 1 to 10, not sensitive, levels global, company,
// location, employee_type, and employee.
func (e *env) employeeLevel() string {
	e.t.Helper()
	return e.parameter("test.employee_level", "integer", `{"type":"integer","minimum":1,"maximum":10}`, `{"minimum":1,"maximum":10}`, false,
		"global", "company", "location", "employee_type", "employee")
}

// employee inserts an ACTIVE employee of the company with its own account and returns its id.
func (e *env) employee(companyID, name string) string {
	e.t.Helper()
	n := e.seq.Add(1)
	account := queryString(e.t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at)
		VALUES (gen_random_uuid()::text, $1, 'x', 'ACTIVE'::"STATUS", $2, now()) RETURNING id`,
		"emp"+strconv.FormatInt(n, 10)+"@test.local", e.roleID)
	return queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', $4, '2026-01-01', now()) RETURNING id`,
		"TST2026010100"+strconv.FormatInt(n, 10), companyID, account, name)
}

// assign gives the employee a live assignment from 2026-01-01 at the location with the employee type.
func (e *env) assign(employeeID, locationID, employeeTypeID string) {
	e.assignAt(employeeID, locationID, employeeTypeID, 1)
}

// assignAt is assign with the priority of the assignment type (BR2): the highest priority wins.
func (e *env) assignAt(employeeID, locationID, employeeTypeID string, priority int) {
	e.t.Helper()
	n := strconv.FormatInt(e.seq.Add(1), 10)
	assignmentType := e.item("assignment_type", "AT"+n, "Assignment type "+n, true)
	workArrangement := e.item("work_arrangement", "WA"+n, "Work arrangement "+n, true)
	division := e.division("Assign Division "+n, "")
	position := e.position("Assign Position " + n)
	mustExec(e.t, e.pool, `INSERT INTO employee_assignments
		(employee_id, assignment_type_id, division_id, position_id, location_id, employee_type_id, work_arrangement_id,
		 priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, daterange('2026-01-01', NULL, '[)'), 'system', 'System', now())`,
		employeeID, assignmentType, division, position, locationID, employeeTypeID, workArrangement, priority)
}

func resolveFor(t *testing.T, e *env, employeeID string, day time.Time) platformsettings.Resolved {
	t.Helper()
	got, err := platformsettings.NewReader().Resolve(context.Background(), e.pool, employeeLevelKey,
		platformsettings.Subject{EmployeeID: employeeID}, day)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// ---- E-AC29: a value at the employee scope -----------------------------------------------------------------

func TestE_AC29_AMakerSavesAnEmployeeValueAndTheReaderReturnsItForThatEmployeeFirst(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.employeeLevel()
	maker := e.maker()
	company := e.company("EC", "Employee Company", true)
	employeeE := e.employee(company, "Employee E")
	employeeF := e.employee(company, "Employee F")
	e.version(key, "global", "", "", "3", "2027-01-01", "")
	e.version(key, "company", "company_id", company, "4", "2027-01-01", "")

	v := e.created(maker, key, e.versionBody("employee", employeeE, 7, "2027-04-01", "Karyawan khusus"))

	if v.Scope.Level != "employee" || v.Scope.Name != "Employee E" {
		t.Fatalf("scope = %+v, want employee Employee E", v.Scope)
	}
	row := e.versionRowByID(v.Id)
	if row.ScopeLevel != "employee" || row.ScopeKey != "employee:"+employeeE {
		t.Fatalf("stored scope = %s %s, want employee employee:%s", row.ScopeLevel, row.ScopeKey, employeeE)
	}
	if n := e.historyOf(v.Id); n != 1 {
		t.Fatalf("%d history rows, want 1", n)
	}

	day := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	forE := resolveFor(t, e, employeeE, day)
	var value int
	if err := json.Unmarshal(forE.Value, &value); err != nil || value != 7 || forE.VersionID != v.Id {
		t.Fatalf("reader for E = %s version %s (%v), want 7 from %s", forE.Value, forE.VersionID, err, v.Id)
	}
	forF := resolveFor(t, e, employeeF, day)
	if err := json.Unmarshal(forF.Value, &value); err != nil || value == 7 || forF.VersionID == v.Id {
		t.Fatalf("reader for F = %s version %s (%v), want a value that is not the one of E", forF.Value, forF.VersionID, err)
	}
}

func TestE_AC29_TheEmployeeLevelNeedsAnExistingEmployeeInTheScopeOfTheActor(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.employeeLevel()
	companyX := e.company("EX", "Company X", true)
	companyY := e.company("EY", "Company Y", true)
	own := e.employee(companyX, "Own Employee")
	other := e.employee(companyY, "Other Employee")
	a := e.companyMaker(companyX)

	// The scope write rule: an employee is bound to its company, so the access list of the actor decides.
	e.created(a, key, e.versionBody("employee", own, 5, "2027-04-01", "Karyawan sendiri"))
	wantError(t, e.create(a, key, e.versionBody("employee", other, 5, "2027-04-01", "Perusahaan lain")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.create(a, key, e.versionBody("employee", missingID, 5, "2027-04-01", "Tidak ada")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.create(a, key, e.versionBody("employee", nil, 5, "2027-04-01", "Tanpa target")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions, want 1", n)
	}

	// The list leaves the version of another company out.
	e.version(key, "employee", "employee_id", other, "6", "2027-06-01", "")
	list := e.do(http.MethodGet, versionsPath(key)+"?scope_level=employee", a.Token, nil)
	wantStatus(t, list, http.StatusOK)
	var out contract.ResponseSettingsVersionList
	strictData(t, list, &out)
	if len(out.Items) != 1 || out.Items[0].Scope.Name != "Own Employee" {
		t.Fatalf("list = %+v, want only the version of Own Employee", out.Items)
	}
}

func TestE_AC29_ASensitiveEmployeeValueGoesThroughApprovalAndTheReaderReturnsItAfterwards(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.sensitive("test.employee_level", "global", "company", "employee")
	companyX := e.company("EX", "Company X", true)
	companyY := e.company("EY", "Company Y", true)
	employeeE := e.employee(companyX, "Employee E")
	outsider := e.companyMaker(companyY)
	maker := e.companyMaker(companyX)

	wantError(t, e.create(outsider, key, e.versionBody("employee", employeeE, 5.5, "2027-04-01", "Perusahaan lain")), http.StatusNotFound, "NOT_FOUND")
	c := e.submitted(maker, key, e.versionBody("employee", employeeE, 5.5, "2027-04-01", "Karyawan khusus"))
	if c.Scope.Level != "employee" || c.Scope.Name != "Employee E" {
		t.Fatalf("change scope = %+v, want employee Employee E", c.Scope)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE id = $1 AND employee_id = $2`, c.Id, employeeE); n != 1 {
		t.Fatalf("%d change rows with the employee, want 1", n)
	}
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions before the approval, want 0", n)
	}

	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)

	versionID := queryString(t, e.pool, `SELECT id FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_key = $2`, key, "employee:"+employeeE)
	got := resolveFor(t, e, employeeE, time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC))
	if got.VersionID != versionID {
		t.Fatalf("reader version = %s, want %s", got.VersionID, versionID)
	}
}

func TestE_AC29_TheScopeTargetsOfTheEmployeeLevelFollowTheCompanyScope(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	companyX := e.company("EX", "Company X", true)
	companyY := e.company("EY", "Company Y", true)
	e.employee(companyX, "Ayu Lestari")
	e.employee(companyX, "Budi Santoso")
	e.employee(companyY, "Citra Dewi")
	a := e.companyMaker(companyX)

	rec := e.do(http.MethodGet, "/api/app/settings/scope-targets?level=employee&search=ayu", a.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseSettingsScopeTargetList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].Name != "Ayu Lestari" || list.Total != 1 {
		t.Fatalf("targets = %+v, want only Ayu Lestari", list)
	}

	all := e.do(http.MethodGet, "/api/app/settings/scope-targets?level=employee", a.Token, nil)
	wantStatus(t, all, http.StatusOK)
	strictData(t, all, &list)
	if list.Total != 2 {
		t.Fatalf("total = %d, want the two employees of company X", list.Total)
	}
}

// ---- E-AC30: the impact preview counts employees ------------------------------------------------------------

func impactOf(t *testing.T, e *env, a actor, path string) contract.ResponseSettingsImpact {
	t.Helper()
	rec := e.do(http.MethodGet, path, a.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsImpact
	strictData(t, rec, &out)
	return out
}

func TestE_AC30_TheImpactPreviewShowsThreeEmployeesAtTheLocation(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.employeeLevel()
	maker := e.maker()
	company := e.company("IC", "Impact Company", true)
	otherCompany := e.company("ID", "Other Company", true)
	locationType := e.item("location_type", "OFFICE", "Office", true)
	locationL := e.locationIn(company, locationType, "LL", "Asia/Jakarta")
	locationM := e.locationIn(company, locationType, "LM", "Asia/Jakarta")
	permanent := e.item("employee_type", "TETAP", "Permanent", true)
	contractType := e.item("employee_type", "KONTRAK", "Contract", true)

	for i, name := range []string{"A", "B", "C"} {
		emp := e.employee(company, "At L "+name)
		typeID := permanent
		if i == 2 {
			typeID = contractType
		}
		e.assign(emp, locationL, typeID)
	}
	atM := e.employee(company, "At M")
	e.assign(atM, locationM, permanent)
	e.employee(company, "No assignment")
	e.employee(otherCompany, "Other company")
	cancelled := e.employee(company, "Cancelled")
	e.assign(cancelled, locationL, permanent)
	mustExec(t, e.pool, `UPDATE employees SET status = 'CANCELLED', account_id = NULL WHERE id = $1`, cancelled)

	want := func(name, path string, count int) {
		t.Helper()
		out := impactOf(t, e, maker, path)
		if out.EmployeeCount == nil || *out.EmployeeCount != count {
			t.Fatalf("%s: employee_count = %v, want %d", name, out.EmployeeCount, count)
		}
	}
	want("location", impactPath(key, "location", locationL, "2027-04-01"), 3)
	want("employee type", impactPath(key, "employee_type", permanent, "2027-04-01"), 3)
	want("company", impactPath(key, "company", company, "2027-04-01"), 5)

	global := impactOf(t, e, maker, impactPath(key, "global", "", "2027-04-01"))
	if global.EmployeeCount != nil {
		t.Fatalf("global: employee_count = %d, want null", *global.EmployeeCount)
	}
}

func TestE_AC30_TheEffectiveAssignmentOnTheDateDecidesTheCount(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.employeeLevel()
	company := e.company("IC", "Impact Company", true)
	locationType := e.item("location_type", "OFFICE", "Office", true)
	locationL := e.locationIn(company, locationType, "LL", "Asia/Jakarta")
	locationM := e.locationIn(company, locationType, "LM", "Asia/Jakarta")
	permanent := e.item("employee_type", "TETAP", "Permanent", true)

	// The primary assignment sits at L. A temporary assignment of higher priority sits at M today.
	emp := e.employee(company, "Moved")
	e.assign(emp, locationL, permanent)
	e.assignAt(emp, locationM, permanent, 2)

	for location, want := range map[string]int{locationL: 0, locationM: 1} {
		out := impactOf(t, e, e.maker(), impactPath(key, "location", location, "2027-04-01"))
		if out.EmployeeCount == nil || *out.EmployeeCount != want {
			t.Fatalf("location %s: employee_count = %v, want %d", location, out.EmployeeCount, want)
		}
	}
}

// ---- $list values of organization -------------------------------------------------------------------------

func TestTheThreeHrCoreListValuesFollowTheMasterDataKey(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	manager := e.staff(rbac.MasterDataManage)
	reader := e.staff(rbac.SettingsRead)

	for _, kind := range []string{"work_arrangement", "assignment_type", "status_change_reason"} {
		path := "/api/app/settings/reference-lists/" + kind + "/items"
		wantStatus(t, e.do(http.MethodGet, path, manager.Token, nil), http.StatusOK)
		wantError(t, e.do(http.MethodGet, path, reader.Token, nil), http.StatusForbidden, "FORBIDDEN")
		wantError(t, e.do(http.MethodGet, path, "", nil), http.StatusUnauthorized, "")
	}
}
