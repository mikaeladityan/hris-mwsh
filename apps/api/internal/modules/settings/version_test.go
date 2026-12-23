package settings_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// scopeLockNamespace is the first key of the parameter scope lock (the same number as in service_version.go).
const scopeLockNamespace int32 = 7_303_002

// ---- Validation (BR3, BR4, BR19) -------------------------------------------------------------------

func TestCreateRefusesAValueAboveTheMaximum(t *testing.T) { // AC3
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.maxItems()
	rec := e.create(e.maker(), key, e.versionBody("global", nil, 11, "2027-02-01", "Too high"))
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions exist, want 0", n)
	}
}

func TestCreateRefusesAValueOfTheWrongType(t *testing.T) { // AC4
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.maxItems()
	rec := e.create(e.maker(), key, e.versionBody("global", nil, "five", "2027-02-01", "Wrong type"))
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions exist, want 0", n)
	}
}

func TestCreateRefusesAScopeLevelThatTheEntryDoesNotAllow(t *testing.T) { // AC5
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.maxItems()
	position := e.position("Level Test Position")
	rec := e.create(e.maker(), key, e.versionBody("position", position, 5, "2027-02-01", "Not allowed"))
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions exist, want 0", n)
	}
}

func TestCreateRefusesAMissingOrBlankReason(t *testing.T) { // AC26
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.maxItems()
	maker := e.maker()

	missing := e.versionBody("global", nil, 5, "2027-02-01", "x")
	delete(missing, "reason")
	wantError(t, e.create(maker, key, missing), http.StatusUnprocessableEntity, "")

	blank := e.versionBody("global", nil, 5, "2027-02-01", "   ")
	wantError(t, e.create(maker, key, blank), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions exist, want 0", n)
	}
}

func TestCreateRefusesAScopeIdOnTheGlobalLevelAndNoneOnOthers(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	division := e.division("Scope Id Division", "")

	wantError(t, e.create(maker, key, e.versionBody("global", division, 5, "2027-02-01", "Global with id")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.create(maker, key, e.versionBody("division", nil, 5, "2027-02-01", "Division without id")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.create(maker, key, e.versionBody("employee", missingID, 5, "2027-02-01", "Employee level")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestCreateOnAnUnknownKeyAnswers404(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 1, 20, 10, 0))
	wantError(t, e.create(e.maker(), "test.unknown", e.versionBody("global", nil, 5, "2027-02-01", "No entry")), http.StatusNotFound, "NOT_FOUND")
}

// ---- Business date (BR9) -----------------------------------------------------------------------------

func TestCreateRefusesADateThatHasBegunAtALocationInAnEarlierZone(t *testing.T) { // AC14
	// 2027-01-31 23:30 in Jakarta is 2027-02-01 01:30 in Jayapura.
	e := newEnvAt(t, clockAt(2027, 1, 31, 23, 30))
	key := e.maxItems()
	company := e.company("ZONE", "Zone Company", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	e.locationIn(company, typeID, "JYP", "Asia/Jayapura")
	e.locationIn(company, typeID, "JKT", "Asia/Jakarta")

	rec := e.create(e.maker(), key, e.versionBody("global", nil, 5, "2027-02-01", "Begun in Jayapura"))
	wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions exist, want 0", n)
	}
}

func TestCreateAcceptsTheNextDayWhenOnlyTheEarlierZoneIsAbsent(t *testing.T) { // AC15
	e := newEnvAt(t, clockAt(2027, 1, 31, 23, 30))
	key := e.maxItems()
	company := e.company("ZONE", "Zone Company", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	e.locationIn(company, typeID, "JKT", "Asia/Jakarta")

	v := e.created(e.maker(), key, e.versionBody("global", nil, 5, "2027-02-01", "Next day"))
	if v.EffectiveFrom.String() != "2027-02-01" || v.Status != "scheduled" {
		t.Fatalf("version = %+v", v)
	}
}

func TestCreateWithNoActiveLocationUsesTheBusinessZone(t *testing.T) {
	// No location: the environment zone (default Asia/Jakarta) gives today = 2027-01-31.
	e := newEnvAt(t, clockAt(2027, 1, 31, 23, 30))
	key := e.maxItems()
	maker := e.maker()
	wantError(t, e.create(maker, key, e.versionBody("global", nil, 5, "2027-01-31", "Today")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	e.created(maker, key, e.versionBody("global", nil, 5, "2027-02-01", "Tomorrow"))
}

func TestAnInactiveLocationDoesNotMoveTheBusinessDate(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 1, 31, 23, 30))
	key := e.maxItems()
	company := e.company("ZONE", "Zone Company", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	inactive := e.locationIn(company, typeID, "JYP", "Asia/Jayapura")
	mustExec(t, e.pool, `UPDATE locations SET active = false WHERE id = $1`, inactive)

	e.created(e.maker(), key, e.versionBody("global", nil, 5, "2027-02-01", "Inactive location"))
}

// ---- Effective dates (BR8, BR10–BR12) ---------------------------------------------------------------

func TestTheDatabaseRefusesOverlappingVersionsAtOneScope(t *testing.T) { // AC13
	e := newEnv(t)
	key := e.maxItems()
	e.version(key, "global", "", "", "5", "2027-01-01", "2027-07-01")

	_, err := e.pool.Exec(context.Background(), `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, effective_to, updated_at)
		VALUES ($1, 'global', '6'::jsonb, '2027-03-01', '2027-05-01', now())`, key)
	if err == nil || !strings.Contains(err.Error(), "settings_parameter_versions_no_overlap") {
		t.Fatalf("err = %v, want the no_overlap exclusion", err)
	}
}

func TestCreateEndsTheOpenEndedVersionAtTheSameScope(t *testing.T) { // AC16
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	first := e.version(key, "global", "", "", "5", "2027-01-01", "")

	second := e.created(e.maker(), key, e.versionBody("global", nil, 7, "2027-04-01", "Raise"))

	if got := e.versionRowByID(first); got.To != "2027-04-01" {
		t.Fatalf("first version ends %q, want 2027-04-01", got.To)
	}
	if got := e.versionRowByID(second.Id); got.To != "" || got.From != "2027-04-01" {
		t.Fatalf("second version = %+v, want open-ended from 2027-04-01", got)
	}
}

func TestCreateOverlappingABoundedVersionAnswers409(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	e.version(key, "global", "", "", "5", "2027-04-01", "2027-09-01")

	wantError(t, e.create(e.maker(), key, e.versionBody("global", nil, 7, "2027-05-01", "Overlap")), http.StatusConflict, "CONFLICT")
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions, want 1", n)
	}
}

func TestVersionsAtOtherScopesDoNotEndEachOther(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	division := e.division("Other Scope Division", "")
	global := e.version(key, "global", "", "", "5", "2027-01-01", "")

	e.created(e.maker(), key, e.versionBody("division", division, 7, "2027-04-01", "Division value"))

	if got := e.versionRowByID(global); got.To != "" {
		t.Fatalf("global version ends %q, want open-ended", got.To)
	}
}

func TestACorrectOrCancelOfABegunVersionAnswers409(t *testing.T) { // AC17
	e := newEnvAt(t, clockAt(2027, 2, 1, 10, 0))
	key := e.maxItems()
	begun := e.version(key, "global", "", "", "5", "2027-01-01", "")
	maker := e.maker()

	put := e.do(http.MethodPut, versionsPath(key)+"/"+begun, maker.Token, e.versionBody("global", nil, 6, "2027-03-01", "Edit a begun version"))
	wantError(t, put, http.StatusConflict, "CONFLICT")

	cancel := e.do(http.MethodPost, versionsPath(key)+"/"+begun+"/cancel", maker.Token, map[string]any{"reason": "Cancel a begun version", "idempotency_key": e.newKey()})
	wantError(t, cancel, http.StatusConflict, "CONFLICT")

	if got := e.versionRowByID(begun); got.Cancelled || got.Value != "5" || got.From != "2027-01-01" {
		t.Fatalf("version changed: %+v", got)
	}
}

func TestCancellingAFutureVersionGivesBackTheEarlierOpenEnd(t *testing.T) { // AC18
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	first := e.version(key, "global", "", "", "5", "2027-01-01", "")
	maker := e.maker()
	second := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Raise"))
	if got := e.versionRowByID(first); got.To != "2027-04-01" {
		t.Fatalf("setup: first ends %q", got.To)
	}

	rec := e.do(http.MethodPost, versionsPath(key)+"/"+second.Id+"/cancel", maker.Token, map[string]any{"reason": "Changed my mind", "idempotency_key": e.newKey()})
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsVersion
	strictData(t, rec, &out)
	if out.Status != "cancelled" {
		t.Fatalf("status = %s, want cancelled", out.Status)
	}

	if got := e.versionRowByID(first); got.To != "" {
		t.Fatalf("first ends %q, want open-ended again", got.To)
	}
	if got := e.versionRowByID(second.Id); !got.Cancelled {
		t.Fatal("second version is not cancelled")
	}
	if n := e.historyOf(second.Id); n != 2 {
		t.Fatalf("%d history rows of the second version, want 2 (create, cancel)", n)
	}
}

func TestACancelledVersionFreesItsPeriod(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	v := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "First try"))
	wantStatus(t, e.do(http.MethodPost, versionsPath(key)+"/"+v.Id+"/cancel", maker.Token, map[string]any{"reason": "Redo", "idempotency_key": e.newKey()}), http.StatusOK)

	e.created(maker, key, e.versionBody("global", nil, 8, "2027-04-01", "Second try"))
}

func TestACorrectChangesTheValueAndWritesOneHistoryRowWithOldAndNew(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	v := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Plan"))

	rec := e.do(http.MethodPut, versionsPath(key)+"/"+v.Id, maker.Token, e.versionBody("global", nil, 8, "2027-04-01", "Typo"))
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsVersion
	strictData(t, rec, &out)
	if out.Value != float64(8) {
		t.Fatalf("value = %v, want 8", out.Value)
	}
	var action, oldValue, newValue string
	if err := e.pool.QueryRow(context.Background(), `SELECT action::text, old_value::text, new_value::text FROM settings_history WHERE version_id = $1 AND action = 'correct'`, v.Id).
		Scan(&action, &oldValue, &newValue); err != nil {
		t.Fatalf("no correct history row: %v", err)
	}
	if oldValue != "7" || newValue != "8" {
		t.Fatalf("history old/new = %s/%s, want 7/8", oldValue, newValue)
	}
}

func TestACorrectCanMoveTheStartDateAndTheEarlierVersionFollows(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	first := e.version(key, "global", "", "", "5", "2027-01-01", "")
	maker := e.maker()
	v := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Plan"))

	wantStatus(t, e.do(http.MethodPut, versionsPath(key)+"/"+v.Id, maker.Token, e.versionBody("global", nil, 7, "2027-05-01", "Later")), http.StatusOK)
	if got := e.versionRowByID(first); got.To != "2027-05-01" {
		t.Fatalf("first ends %q, want 2027-05-01", got.To)
	}
	wantStatus(t, e.do(http.MethodPut, versionsPath(key)+"/"+v.Id, maker.Token, e.versionBody("global", nil, 7, "2027-03-15", "Earlier")), http.StatusOK)
	if got := e.versionRowByID(first); got.To != "2027-03-15" {
		t.Fatalf("first ends %q, want 2027-03-15", got.To)
	}
}

func TestACorrectRefusesAnotherScopeAndAnUnknownVersion(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	division := e.division("Correct Scope Division", "")
	v := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Plan"))

	wantError(t, e.do(http.MethodPut, versionsPath(key)+"/"+v.Id, maker.Token, e.versionBody("division", division, 7, "2027-04-01", "Other scope")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.do(http.MethodPut, versionsPath(key)+"/"+missingID, maker.Token, e.versionBody("global", nil, 7, "2027-04-01", "Unknown")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodPost, versionsPath(key)+"/"+missingID+"/cancel", maker.Token, map[string]any{"reason": "Unknown", "idempotency_key": e.newKey()}), http.StatusNotFound, "NOT_FOUND")
}

// ---- Not sensitive: applies at once (BR13, BR19) ------------------------------------------------------

func TestANonSensitiveVersionIsScheduledAtOnceWithOneHistoryRow(t *testing.T) { // AC19
	e := newEnvAt(t, clockAt(2027, 1, 31, 10, 0))
	key := e.maxItems()
	maker := e.maker()

	v := e.created(maker, key, e.versionBody("global", nil, 6, "2027-02-01", "Policy change"))

	if v.Status != "scheduled" || v.PendingChangeId != nil || v.Value != float64(6) {
		t.Fatalf("version = %+v", v)
	}
	if n := e.historyOf(v.Id); n != 1 {
		t.Fatalf("%d history rows, want 1", n)
	}
	var reason, makerEmail string
	var checker *string
	if err := e.pool.QueryRow(context.Background(), `SELECT reason, maker_email, checker_email FROM settings_history WHERE version_id = $1`, v.Id).Scan(&reason, &makerEmail, &checker); err != nil {
		t.Fatal(err)
	}
	if reason != "Policy change" || makerEmail != maker.Email || checker != nil {
		t.Fatalf("history = %q %q %v", reason, makerEmail, checker)
	}
	if log := e.activityLog(); len(log) != 1 {
		t.Fatalf("activity log = %v, want one row", log)
	}
}

func TestEveryVersionWriteRaisesTheSettingsRevision(t *testing.T) { // BR34 input: D10
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()

	before := e.revision()
	v := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Create"))
	afterCreate := e.revision()
	wantStatus(t, e.do(http.MethodPut, versionsPath(key)+"/"+v.Id, maker.Token, e.versionBody("global", nil, 8, "2027-04-01", "Correct")), http.StatusOK)
	afterCorrect := e.revision()
	wantStatus(t, e.do(http.MethodPost, versionsPath(key)+"/"+v.Id+"/cancel", maker.Token, map[string]any{"reason": "Cancel", "idempotency_key": e.newKey()}), http.StatusOK)
	afterCancel := e.revision()

	if before >= afterCreate || afterCreate >= afterCorrect || afterCorrect >= afterCancel {
		t.Fatalf("revision %d → %d → %d → %d, want a rise at each write", before, afterCreate, afterCorrect, afterCancel)
	}
}

func TestAFailedWriteLeavesNoVersionNoHistoryAndNoRevisionChange(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	before := e.revision()

	wantError(t, e.create(e.maker(), key, e.versionBody("global", nil, 99, "2027-04-01", "Too high")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	if e.versionCount(key) != 0 || e.revision() != before {
		t.Fatalf("a failed write left rows or a revision change")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d history rows, want 0", n)
	}
}

// ---- Company scope and the scope write rule (BR26, BR27, BR28) -----------------------------------------

func TestACompanyActorCannotReachTheLocationOfAnotherCompany(t *testing.T) { // AC32
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	companyX := e.company("CX", "Company X", true)
	companyY := e.company("CY", "Company Y", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	locationY := e.locationIn(companyY, typeID, "LY", "Asia/Jakarta")
	a := e.companyMaker(companyX)

	wantError(t, e.create(a, key, e.versionBody("location", locationY, 5, "2027-04-01", "Cross company")), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.create(a, key, e.versionBody("company", companyY, 5, "2027-04-01", "Cross company")), http.StatusNotFound, "NOT_FOUND")

	e.version(key, "location", "location_id", locationY, "4", "2027-01-01", "")
	list := e.do(http.MethodGet, versionsPath(key)+"?scope_level=location&scope_id="+locationY, a.Token, nil)
	wantStatus(t, list, http.StatusOK)
	if items := data(t, list)["items"].([]any); len(items) != 0 {
		t.Fatalf("list shows %d versions of another company, want 0", len(items))
	}
}

func TestACompanyActorWritesAtItsOwnCompanyAndLocation(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	companyX := e.company("CX", "Company X", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	locationX := e.locationIn(companyX, typeID, "LX", "Asia/Jakarta")
	a := e.companyMaker(companyX)

	company := e.created(a, key, e.versionBody("company", companyX, 5, "2027-04-01", "Company value"))
	if company.Scope.Level != "company" || company.Scope.Name != "Company X" {
		t.Fatalf("scope = %+v", company.Scope)
	}
	location := e.created(a, key, e.versionBody("location", locationX, 6, "2027-04-01", "Location value"))
	if location.Scope.Level != "location" || location.Scope.CompanyName == nil || *location.Scope.CompanyName != "Company X" {
		t.Fatalf("scope = %+v", location.Scope)
	}
}

func TestAnActorWithoutTheAllCompaniesKeyCannotWriteAGlobalValue(t *testing.T) { // AC33
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	a := e.staff(rbac.SettingsRead, rbac.SettingsManage)

	wantError(t, e.create(a, key, e.versionBody("global", nil, 5, "2027-04-01", "Global")), http.StatusForbidden, "FORBIDDEN")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
}

func TestAnActorWithoutTheAllCompaniesKeyCannotWriteADivisionValue(t *testing.T) { // AC44
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	division := e.division("Forbidden Division", "")
	a := e.staff(rbac.SettingsRead, rbac.SettingsManage)

	wantError(t, e.create(a, key, e.versionBody("division", division, 5, "2027-04-01", "Division")), http.StatusForbidden, "FORBIDDEN")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d history rows, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE target_key = $1`, key); n != 0 {
		t.Fatalf("%d settings_changes rows, want 0", n)
	}
}

func TestTheAllCompaniesKeyCoversACompanyCreatedAfterTheGrant(t *testing.T) { // AC34
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	g := e.staff(rbac.SettingsRead, rbac.SettingsManage, rbac.MasterDataManage, rbac.CompanyAccessAll)

	created := e.do(http.MethodPost, "/api/app/settings/companies", g.Token, map[string]any{"code": "ZZ", "legal_name": "Company Z", "idempotency_key": e.newKey()})
	wantStatus(t, created, http.StatusCreated)
	companyZ := data(t, created)["id"].(string)

	v := e.created(g, key, e.versionBody("company", companyZ, 5, "2027-04-01", "Company Z value"))
	list := e.do(http.MethodGet, versionsPath(key)+"?scope_level=company&scope_id="+companyZ, g.Token, nil)
	wantStatus(t, list, http.StatusOK)
	items := data(t, list)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != v.Id {
		t.Fatalf("list = %v, want the version of company Z", items)
	}
}

func TestVersionsAtAnUnboundScopeAreReadableByEveryReader(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	division := e.division("Readable Division", "")
	e.version(key, "global", "", "", "5", "2027-01-01", "")
	e.version(key, "division", "division_id", division, "6", "2027-01-01", "")
	reader := e.staff(rbac.SettingsRead)

	rec := e.do(http.MethodGet, versionsPath(key), reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	if items := data(t, rec)["items"].([]any); len(items) != 2 {
		t.Fatalf("%d versions, want 2", len(items))
	}
}

// ---- Act-as (BR37) ----------------------------------------------------------------------------------------

func TestDuringActAsANonSensitiveValueIsSavedAndTheHistoryNamesTheRealActor(t *testing.T) { // AC49
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	realActor := e.staff()
	token, targetID, targetEmail := e.actAsToken(realActor, "actas-target", rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)

	rec := e.do(http.MethodPost, versionsPath(key), token, e.versionBody("global", nil, 5, "2027-04-01", "Done on behalf"))
	wantStatus(t, rec, http.StatusCreated)
	var v contract.ResponseSettingsVersion
	strictData(t, rec, &v)

	var makerID, makerEmail string
	var actorEmail *string
	if err := e.pool.QueryRow(context.Background(), `SELECT maker_id, maker_email, actor_email FROM settings_history WHERE version_id = $1`, v.Id).
		Scan(&makerID, &makerEmail, &actorEmail); err != nil {
		t.Fatal(err)
	}
	if makerID != targetID || makerEmail != targetEmail || actorEmail == nil || *actorEmail != realActor.Email {
		t.Fatalf("history maker %s %s actor %v, want target %s %s and actor %s", makerID, makerEmail, actorEmail, targetID, targetEmail, realActor.Email)
	}
}

func TestDuringActAsASensitiveValueAnswers403ActAsBlocked(t *testing.T) { // AC49
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.rate()
	realActor := e.staff()
	token, _, _ := e.actAsToken(realActor, "actas-sensitive", rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)

	rec := e.do(http.MethodPost, versionsPath(key), token, e.versionBody("global", nil, 5.5, "2027-04-01", "Sensitive"))
	wantError(t, rec, http.StatusForbidden, "ACT_AS_BLOCKED")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
}

// ---- Idempotency (S11, AB7) ---------------------------------------------------------------------------------

func TestReplayingACreateWithTheSameKeyReturnsTheFirstVersion(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	body := e.versionBody("global", nil, 5, "2027-04-01", "Once")

	first := e.created(maker, key, body)
	second := e.created(maker, key, body)

	if first.Id != second.Id || e.versionCount(key) != 1 {
		t.Fatalf("ids %s and %s, %d versions, want one", first.Id, second.Id, e.versionCount(key))
	}
	if n := e.historyOf(first.Id); n != 1 {
		t.Fatalf("%d history rows, want 1", n)
	}
}

func TestTheSameKeyWithAnotherBodyAnswers409KeyReused(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	body := e.versionBody("global", nil, 5, "2027-04-01", "Once")
	e.created(maker, key, body)

	other := e.versionBody("global", nil, 6, "2027-04-01", "Once")
	other["idempotency_key"] = body["idempotency_key"]
	wantError(t, e.create(maker, key, other), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

func TestParallelCreatesWithOneKeyMakeOneVersion(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	body := e.versionBody("global", nil, 5, "2027-04-01", "Parallel")

	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.create(maker, key, body).Code
		}()
	}
	wg.Wait()

	for _, c := range codes {
		if c != http.StatusCreated {
			t.Fatalf("codes = %v, want all 201", codes)
		}
	}
	if n := e.versionCount(key); n != 1 {
		t.Fatalf("%d versions, want 1", n)
	}
}

// ---- Locks (D14, L381) -----------------------------------------------------------------------------------------

// A second writer waits on the scope lock and then sees the version that the first writer committed.
func TestASecondWriterWaitsOnTheScopeLockAndThenSeesTheFirstVersion(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`, scopeLockNamespace, key+"|global"); err != nil {
		t.Fatal(err)
	}

	done := make(chan contract.ResponseSettingsVersion, 1)
	status := make(chan int, 1)
	go func() {
		rec := e.create(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Second writer"))
		status <- rec.Code
		if rec.Code == http.StatusCreated {
			var v contract.ResponseSettingsVersion
			strictData(t, rec, &v)
			done <- v
		}
	}()

	e.waitForLockWaiter()
	// The first writer commits an open-ended version while the second one waits.
	var first string
	if err := tx.QueryRow(ctx, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', '5'::jsonb, '2027-01-01', now()) RETURNING id`, key).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case code := <-status:
		if code != http.StatusCreated {
			t.Fatalf("second writer status = %d, want 201", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the second writer did not finish")
	}
	<-done
	if got := e.versionRowByID(first); got.To != "2027-04-01" {
		t.Fatalf("first version ends %q: the second writer did not see it", got.To)
	}
}

// ---- History (BR19, BR20) ---------------------------------------------------------------------------------------

func TestTheHistoryTableRefusesUpdateAndDelete(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	v := e.created(e.maker(), key, e.versionBody("global", nil, 5, "2027-04-01", "Audit"))
	id := queryString(t, e.pool, `SELECT id FROM settings_history WHERE version_id = $1`, v.Id)

	for _, sql := range []string{
		`UPDATE settings_history SET reason = 'changed' WHERE id = $1`,
		`DELETE FROM settings_history WHERE id = $1`,
	} {
		ctx := context.Background()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, sql, id); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Fatalf("%s: err = %v, want the append-only refusal", sql, err)
		}
		_ = tx.Rollback(ctx)
	}
}

func TestNoRouteChangesAHistoryRow(t *testing.T) { // AC27
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	v := e.created(maker, key, e.versionBody("global", nil, 5, "2027-04-01", "Audit"))
	id := queryString(t, e.pool, `SELECT id FROM settings_history WHERE version_id = $1`, v.Id)

	for _, path := range []string{"/api/app/settings/history", "/api/app/settings/history/" + id} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			rec := e.do(method, path, maker.Token, nil)
			if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}
	if n := e.historyOf(v.Id); n != 1 {
		t.Fatalf("%d history rows, want 1", n)
	}
}

func TestTheHistoryListShowsTheSnapshotAndHidesCompaniesOutOfScope(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	companyX := e.company("CX", "Company X", true)
	companyY := e.company("CY", "Company Y", true)
	global := e.created(maker, key, e.versionBody("global", nil, 5, "2027-04-01", "Global change"))
	e.created(maker, key, e.versionBody("company", companyX, 6, "2027-04-01", "X change"))
	e.created(maker, key, e.versionBody("company", companyY, 7, "2027-04-01", "Y change"))

	scoped := e.companyMaker(companyX)
	rec := e.do(http.MethodGet, "/api/app/settings/history?target_type=parameter&target_key="+key, scoped.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseSettingsHistoryList
	strictData(t, rec, &list)

	reasons := map[string]bool{}
	for _, item := range list.Items {
		reasons[item.Reason] = true
		if item.Maker.Email != maker.Email || item.TargetKey != key || item.TargetType != "parameter" {
			t.Fatalf("item = %+v", item)
		}
	}
	if len(list.Items) != 2 || !reasons["Global change"] || !reasons["X change"] || reasons["Y change"] {
		t.Fatalf("reasons = %v, want the global and the X change only", reasons)
	}
	_ = global
}

// S05: the history list is fail-closed. A row of the `employee` level has no company link yet (the Employee
// record module adds it), so only an actor with `company:access:all` sees it. The versions table refuses the
// level; the history table accepts it, so the test writes the row directly.
func TestAnEmployeeLevelHistoryRowIsVisibleOnlyWithTheAllCompaniesKey(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	companyX := e.company("CX", "Company X", true)
	e.created(maker, key, e.versionBody("company", companyX, 6, "2027-04-01", "X change"))
	if _, err := e.pool.Exec(context.Background(), `
		INSERT INTO settings_history (target_type, target_key, action, scope_level, scope_key, scope_label, reason, maker_id, maker_email)
		VALUES ('parameter', $1, 'create', 'employee', 'employee:5a1b2c3d-0000-4000-8000-0000000000e1', 'Employee row', 'Employee change', $2, $3)`,
		key, maker.ID, maker.Email); err != nil {
		t.Fatal(err)
	}

	reasonsOf := func(token string) (map[string]bool, int) {
		rec := e.do(http.MethodGet, "/api/app/settings/history?target_type=parameter&target_key="+key, token, nil)
		wantStatus(t, rec, http.StatusOK)
		var list contract.ResponseSettingsHistoryList
		strictData(t, rec, &list)
		reasons := map[string]bool{}
		for _, item := range list.Items {
			reasons[item.Reason] = true
		}
		return reasons, int(list.Total)
	}

	scoped, scopedTotal := reasonsOf(e.companyMaker(companyX).Token)
	if scoped["Employee change"] || !scoped["X change"] || scopedTotal != 1 {
		t.Fatalf("company actor: reasons %v total %d, want the X change only", scoped, scopedTotal)
	}
	all, allTotal := reasonsOf(maker.Token)
	if !all["Employee change"] || !all["X change"] || allTotal != 2 {
		t.Fatalf("all-companies actor: reasons %v total %d, want both rows", all, allTotal)
	}
}

// ---- Impact (BR33) ----------------------------------------------------------------------------------------------

func impactPath(key, level, scopeID, from string) string {
	p := "/api/app/settings/parameters/" + key + "/impact?scope_level=" + level + "&effective_from=" + from
	if scopeID != "" {
		p += "&scope_id=" + scopeID
	}
	return p
}

func TestTheImpactOfADivisionValueCountsAccountsInTheDivisionTree(t *testing.T) { // AC39
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	divisionD := e.division("Impact D", "")
	child := e.division("Impact Child", divisionD)
	other := e.division("Impact Other", "")
	position := e.position("Impact Position")
	for _, d := range []string{divisionD, divisionD, child, child, other} {
		e.accountIn(d, position)
	}
	open := e.version(key, "division", "division_id", divisionD, "5", "2027-01-01", "")

	rec := e.do(http.MethodGet, impactPath(key, "division", divisionD, "2027-04-01"), maker.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsImpact
	strictData(t, rec, &out)
	if out.AccountCount == nil || *out.AccountCount != 4 {
		t.Fatalf("account_count = %v, want 4", out.AccountCount)
	}
	if len(out.AffectedVersions) != 1 || out.AffectedVersions[0].VersionId != open || out.AffectedVersions[0].Change != "ended" {
		t.Fatalf("affected = %+v, want the open version ended", out.AffectedVersions)
	}
}

func TestTheImpactOfAPositionValueCountsAccountsThatHoldIt(t *testing.T) { // AC39
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.parameter("test.position_level", "integer", `{"type":"integer"}`, `{}`, false, "global", "position")
	maker := e.maker()
	division := e.division("Position Impact Division", "")
	positionP := e.position("Position P")
	positionQ := e.position("Position Q")
	for _, p := range []string{positionP, positionP, positionP, positionQ} {
		e.accountIn(division, p)
	}

	rec := e.do(http.MethodGet, impactPath(key, "position", positionP, "2027-04-01"), maker.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsImpact
	strictData(t, rec, &out)
	if out.AccountCount == nil || *out.AccountCount != 3 || len(out.AffectedVersions) != 0 {
		t.Fatalf("impact = %+v, want 3 accounts and no version", out)
	}
}

func TestTheImpactOfALocationValueHasNoAccountCount(t *testing.T) { // AC40 (API part)
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	company := e.company("CX", "Company X", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	location := e.locationIn(company, typeID, "LX", "Asia/Jakarta")

	rec := e.do(http.MethodGet, impactPath(key, "location", location, "2027-04-01"), e.maker().Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsImpact
	strictData(t, rec, &out)
	if out.AccountCount != nil {
		t.Fatalf("account_count = %d, want null (needs the Employee record module)", *out.AccountCount)
	}
}

func TestTheImpactOfACorrectNamesTheVersionItReplaces(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	maker := e.maker()
	v := e.created(maker, key, e.versionBody("global", nil, 7, "2027-04-01", "Plan"))

	rec := e.do(http.MethodGet, impactPath(key, "global", "", "2027-05-01")+"&version_id="+v.Id, maker.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsImpact
	strictData(t, rec, &out)
	if len(out.AffectedVersions) != 1 || out.AffectedVersions[0].VersionId != v.Id || out.AffectedVersions[0].Change != "replaced" {
		t.Fatalf("affected = %+v, want the version replaced", out.AffectedVersions)
	}
}

func TestTheImpactFollowsTheScopeRules(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	division := e.division("Impact Rule Division", "")
	companyY := e.company("CY", "Company Y", true)
	companyX := e.company("CX", "Company X", true)

	scoped := e.companyMaker(companyX)
	wantError(t, e.do(http.MethodGet, impactPath(key, "company", companyY, "2027-04-01"), scoped.Token, nil), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodGet, impactPath(key, "division", division, "2027-04-01"), scoped.Token, nil), http.StatusForbidden, "FORBIDDEN")
	readOnly := e.staff(rbac.SettingsRead)
	wantError(t, e.do(http.MethodGet, impactPath(key, "global", "", "2027-04-01"), readOnly.Token, nil), http.StatusForbidden, "FORBIDDEN")
}

// ---- Catalog and versions: reads (BR1, BR2) ------------------------------------------------------------------------

func TestTheCatalogListShowsTypeLimitsAndLevels(t *testing.T) { // AC1 (API part)
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.maxItems()
	e.rate()
	reader := e.staff(rbac.SettingsRead)

	rec := e.do(http.MethodGet, "/api/app/settings/parameters?search=test.max_items", reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseSettingsParameterList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("list = %+v, want the one entry", list)
	}
	p := list.Items[0]
	if p.Key != maxItemsKey || p.ValueType != "integer" || p.Sensitive || p.Limits["minimum"] != float64(1) || p.Limits["maximum"] != float64(10) {
		t.Fatalf("entry = %+v", p)
	}
	if len(p.ScopeLevels) != 4 {
		t.Fatalf("levels = %v", p.ScopeLevels)
	}

	sensitive := e.do(http.MethodGet, "/api/app/settings/parameters?sensitive=true&owner_module=test", reader.Token, nil)
	wantStatus(t, sensitive, http.StatusOK)
	if items := data(t, sensitive)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["key"] != rateKey {
		t.Fatalf("sensitive filter = %v", items)
	}
}

func TestTheCatalogDetailShowsTheSchemaAndTheEarliestDate(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 1, 31, 23, 30))
	key := e.maxItems()
	rec := e.do(http.MethodGet, "/api/app/settings/parameters/"+key, e.staff(rbac.SettingsRead).Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseSettingsParameterDetail
	strictData(t, rec, &out)
	if out.EarliestEffectiveFrom.String() != "2027-02-01" || out.ValueSchema["type"] != "integer" {
		t.Fatalf("detail = %+v", out)
	}
	wantError(t, e.do(http.MethodGet, "/api/app/settings/parameters/test.unknown", e.staff(rbac.SettingsRead).Token, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestNoRouteWritesTheCatalog(t *testing.T) { // AC2, AB11
	e := newEnv(t)
	key := e.maxItems()
	maker := e.staff(rbac.SettingsRead, rbac.SettingsManage, rbac.SettingsApprove, rbac.MasterDataManage, rbac.CompanyAccessAll)
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_parameters`)

	for _, path := range []string{"/api/app/settings/parameters", "/api/app/settings/parameters/" + key} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			rec := e.do(method, path, maker.Token, map[string]any{"key": "test.new"})
			if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_parameters`); after != before {
		t.Fatalf("catalog has %d entries, want %d", after, before)
	}
}

func TestTheVersionListFiltersByDerivedStatusAndOrdersNewestFirst(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	reader := e.staff(rbac.SettingsRead)
	ended := e.version(key, "global", "", "", "1", "2026-01-01", "2026-06-01")
	current := e.version(key, "global", "", "", "2", "2026-06-01", "2027-05-01")
	scheduled := e.version(key, "global", "", "", "3", "2027-05-01", "")
	cancelled := e.version(key, "division", "division_id", e.division("Status Division", ""), "4", "2027-06-01", "")
	mustExec(t, e.pool, `UPDATE settings_parameter_versions SET cancelled_at = now() WHERE id = $1`, cancelled)

	ids := func(path string) []string {
		rec := e.do(http.MethodGet, path, reader.Token, nil)
		wantStatus(t, rec, http.StatusOK)
		var list contract.ResponseSettingsVersionList
		strictData(t, rec, &list)
		out := make([]string, len(list.Items))
		for i, item := range list.Items {
			out[i] = item.Id
		}
		return out
	}
	all := ids(versionsPath(key))
	if len(all) != 4 || all[0] != cancelled || all[1] != scheduled {
		t.Fatalf("order = %v, want newest start first", all)
	}
	for status, want := range map[string]string{"ended": ended, "effective": current, "scheduled": scheduled, "cancelled": cancelled} {
		got := ids(versionsPath(key) + "?status=" + status)
		if len(got) != 1 || got[0] != want {
			t.Fatalf("status %s = %v, want %s", status, got, want)
		}
	}
}

// ---- Scope targets ------------------------------------------------------------------------------------------------

func TestScopeTargetsFollowTheLevelAndTheCompanyScope(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	companyX := e.company("CX", "Company X", true)
	companyY := e.company("CY", "Company Y", true)
	typeID := e.item("location_type", "OFFICE", "Office", true)
	e.locationIn(companyX, typeID, "LX", "Asia/Jakarta")
	e.locationIn(companyY, typeID, "LY", "Asia/Jakarta")
	e.item("employee_type", "PKWT", "Contract", true)
	e.division("Target Division", "")
	mustExec(t, e.pool, `INSERT INTO divisions (id, name, slug, deleted_at, updated_at) VALUES (gen_random_uuid()::text, 'Deleted Division', 'deleted-division', now(), now())`)
	e.position("Target Position")
	scoped := e.staff(rbac.SettingsRead)
	e.grantCompanies(scoped.ID, companyX)

	names := func(level string) []string {
		rec := e.do(http.MethodGet, "/api/app/settings/scope-targets?level="+level, scoped.Token, nil)
		wantStatus(t, rec, http.StatusOK)
		var list contract.ResponseSettingsScopeTargetList
		strictData(t, rec, &list)
		out := make([]string, len(list.Items))
		for i, item := range list.Items {
			out[i] = item.Name
		}
		return out
	}
	if got := names("company"); len(got) != 1 || got[0] != "Company X" {
		t.Fatalf("companies = %v", got)
	}
	if got := names("location"); len(got) != 1 || got[0] != "LX" {
		t.Fatalf("locations = %v", got)
	}
	if got := names("division"); len(got) != 2 {
		// The fixture division of newEnv and "Target Division"; the deleted one is left out.
		t.Fatalf("divisions = %v", got)
	}
	if got := names("position"); len(got) < 1 {
		t.Fatalf("positions = %v", got)
	}
	if got := names("employee_type"); len(got) != 1 || got[0] != "Contract" {
		t.Fatalf("employee types = %v", got)
	}
	// The global level has no target. The employee level has one since hr-core (E-AC29).
	wantError(t, e.do(http.MethodGet, "/api/app/settings/scope-targets?level=global", scoped.Token, nil), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

// ---- Route chain (S01, T02) ---------------------------------------------------------------------------------------------

func (e *env) parameterRoutes(key string) []struct {
	method, path string
	body         any
	perm         string
} {
	body := e.versionBody("global", nil, 5, "2099-01-01", "Route test")
	cancel := map[string]any{"reason": "Route test", "idempotency_key": e.newKey()}
	return []struct {
		method, path string
		body         any
		perm         string
	}{
		{http.MethodGet, "/api/app/settings/parameters", nil, rbac.SettingsRead},
		{http.MethodGet, "/api/app/settings/parameters/" + key, nil, rbac.SettingsRead},
		{http.MethodGet, versionsPath(key), nil, rbac.SettingsRead},
		{http.MethodGet, impactPath(key, "global", "", "2099-01-01"), nil, rbac.SettingsManage},
		{http.MethodPost, versionsPath(key), body, rbac.SettingsManage},
		{http.MethodPut, versionsPath(key) + "/" + missingID, body, rbac.SettingsManage},
		{http.MethodPost, versionsPath(key) + "/" + missingID + "/cancel", cancel, rbac.SettingsManage},
		{http.MethodGet, "/api/app/settings/history", nil, rbac.SettingsRead},
		{http.MethodGet, "/api/app/settings/scope-targets?level=company", nil, rbac.SettingsRead},
	}
}

func TestEveryParameterRouteAnswers401WithoutAToken(t *testing.T) {
	e := newEnv(t)
	key := e.maxItems()
	for _, r := range e.parameterRoutes(key) {
		wantError(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized, "")
	}
}

func TestEveryParameterRouteAnswers403WithoutItsKey(t *testing.T) {
	e := newEnv(t)
	key := e.maxItems()
	nobody := e.staff(rbac.MasterDataManage, rbac.SettingsApprove, rbac.CompanyAccessAll)
	for _, r := range e.parameterRoutes(key) {
		wantError(t, e.do(r.method, r.path, nobody.Token, r.body), http.StatusForbidden, "")
	}
	// A reader has no write key.
	reader := e.staff(rbac.SettingsRead)
	for _, r := range e.parameterRoutes(key) {
		if r.perm != rbac.SettingsManage {
			continue
		}
		wantError(t, e.do(r.method, r.path, reader.Token, r.body), http.StatusForbidden, "")
	}
}

func TestEveryParameterRouteRunsForTheHolderOfItsKey(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	for _, r := range e.parameterRoutes(key) {
		holder := e.staff(r.perm, rbac.CompanyAccessAll)
		rec := e.do(r.method, r.path, holder.Token, r.body)
		if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
			t.Fatalf("%s %s = %d for the holder of %s", r.method, r.path, rec.Code, r.perm)
		}
	}
}

func TestASensitiveWriteWithoutAWorkflowSavesNoVersion(t *testing.T) {
	// No workflow version exists in this test, so the write cannot start an approval and saves nothing.
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.rate()
	rec := e.create(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Sensitive"))
	wantError(t, rec, http.StatusConflict, "CONFLICT")
	if n := e.versionCount(key); n != 0 {
		t.Fatalf("%d versions, want 0", n)
	}
}
