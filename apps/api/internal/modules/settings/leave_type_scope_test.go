package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// leaveTypeLevelKey is the typed key of the fixture parameter that allows the leave_type level. The key
// archtest reads a literal and a catalog entry (BR35), so the fixture declares both here.
var leaveTypeLevelKey = platformsettings.NewKey("test.leave_type_level")

var _ = platformsettings.Parameter{Key: leaveTypeLevelKey, OwnerModule: "test"}

// leaveTypeLevel registers test.leave_type_level: integer 1 to 100, not sensitive, levels global, employee_type, leave_type.
func (e *env) leaveTypeLevel() string {
	e.t.Helper()
	return e.parameter("test.leave_type_level", "integer", `{"type":"integer","minimum":1,"maximum":100}`, `{"minimum":1,"maximum":100}`, false,
		"global", "employee_type", "leave_type")
}

// leaveTypeItem inserts one item of the list kind leave_type and returns its id. The kind row comes from the
// catalog sync in production; the fixture adds it itself.
func (e *env) leaveTypeItem(code, name string, active bool) string {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT (kind) DO NOTHING`)
	return e.item("leave_type", code, name, active)
}

// TestScopeLevelLeaveType: a maker saves a value at the level leave_type (D03, S05). The stored row has
// exactly the column of the level, the history row exists, and the reader returns the value for that leave type only.
func TestScopeLevelLeaveType(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.leaveTypeLevel()
	maker := e.maker()
	sick := e.leaveTypeItem("SAKIT", "Sakit", true)
	annual := e.leaveTypeItem("TAHUNAN", "Cuti Tahunan", true)
	e.version(key, "global", "", "", "30", "2027-01-01", "")

	v := e.created(maker, key, e.versionBody("leave_type", sick, 3, "2027-04-01", "Batas surat sakit"))

	if v.Scope.Level != "leave_type" || v.Scope.Name != "Sakit" {
		t.Fatalf("scope = %+v, want leave_type Sakit", v.Scope)
	}
	row := e.versionRowByID(v.Id)
	if row.ScopeLevel != "leave_type" || row.ScopeKey != "leave_type:"+sick {
		t.Fatalf("stored scope = %s %s, want leave_type leave_type:%s", row.ScopeLevel, row.ScopeKey, sick)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_parameter_versions WHERE id = $1 AND leave_type_id = $2 AND employee_id IS NULL AND employee_type_id IS NULL
		AND company_id IS NULL AND location_id IS NULL AND division_id IS NULL AND position_id IS NULL`, v.Id, sick); n != 1 {
		t.Fatalf("%d rows with only the leave type column set, want 1", n)
	}
	if n := e.historyOf(v.Id); n != 1 {
		t.Fatalf("%d history rows, want 1", n)
	}

	day := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	reader := platformsettings.NewReader()
	forSick, err := reader.Resolve(context.Background(), e.pool, leaveTypeLevelKey, platformsettings.Subject{LeaveTypeID: sick}, day)
	if err != nil {
		t.Fatal(err)
	}
	var value int
	if err := json.Unmarshal(forSick.Value, &value); err != nil || value != 3 || forSick.VersionID != v.Id {
		t.Fatalf("reader for sick = %s version %s (%v), want 3 from %s", forSick.Value, forSick.VersionID, err, v.Id)
	}
	forAnnual, err := reader.Resolve(context.Background(), e.pool, leaveTypeLevelKey, platformsettings.Subject{LeaveTypeID: annual}, day)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(forAnnual.Value, &value); err != nil || value != 30 || forAnnual.VersionID == v.Id {
		t.Fatalf("reader for annual = %s version %s (%v), want the global 30", forAnnual.Value, forAnnual.VersionID, err)
	}
}

// TestScopeLevelLeaveTypeNotFound404: a leave type that does not exist, or is of another kind, answers 404.
// An inactive item answers 422, as an inactive employee type does. A missing target answers 422.
func TestScopeLevelLeaveTypeNotFound404(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.leaveTypeLevel()
	maker := e.maker()
	e.leaveTypeItem("SAKIT", "Sakit", true)
	inactive := e.leaveTypeItem("LAMA", "Lama", false)
	otherKind := e.item("employee_type", "TETAP", "Tetap", true)

	wantError(t, e.create(maker, key, e.versionBody("leave_type", missingID, 5, "2027-04-01", "Tidak ada")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.create(maker, key, e.versionBody("leave_type", otherKind, 5, "2027-04-01", "Jenis lain")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.create(maker, key, e.versionBody("leave_type", inactive, 5, "2027-04-01", "Tidak aktif")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.create(maker, key, e.versionBody("leave_type", nil, 5, "2027-04-01", "Tanpa target")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
}

// A parameter that does not list leave_type refuses the level (BR4).
func TestScopeLevelLeaveTypeRefusedWhenTheParameterDoesNotAllowIt(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.employeeLevel() // levels: global, company, location, employee_type, employee
	maker := e.maker()
	sick := e.leaveTypeItem("SAKIT", "Sakit", true)

	wantError(t, e.create(maker, key, e.versionBody("leave_type", sick, 5, "2027-04-01", "Tidak diizinkan")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

// The scope write rule: leave_type is not bound to one company, so the actor needs company:access:all.
func TestScopeLevelLeaveTypeNeedsAccessToAllCompanies(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.leaveTypeLevel()
	sick := e.leaveTypeItem("SAKIT", "Sakit", true)
	company := e.company("LC", "Leave Company", true)
	a := e.companyMaker(company)

	wantError(t, e.create(a, key, e.versionBody("leave_type", sick, 5, "2027-04-01", "Perusahaan saja")), http.StatusForbidden, "FORBIDDEN")
}

// The scope targets of the level are the active items of the list leave_type.
func TestScopeTargetsOfTheLeaveTypeLevel(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.leaveTypeItem("SAKIT", "Sakit", true)
	e.leaveTypeItem("TAHUNAN", "Cuti Tahunan", true)
	e.leaveTypeItem("LAMA", "Lama", false)
	e.item("employee_type", "TETAP", "Tetap", true)

	rec := e.do(http.MethodGet, "/api/app/settings/scope-targets?level=leave_type", e.maker().Token, nil)

	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseSettingsScopeTargetList
	strictData(t, rec, &list)
	if list.Total != 2 || len(list.Items) != 2 || list.Items[0].Name != "Cuti Tahunan" || list.Items[1].Name != "Sakit" {
		t.Fatalf("targets = %+v, want Cuti Tahunan and Sakit", list)
	}
}
