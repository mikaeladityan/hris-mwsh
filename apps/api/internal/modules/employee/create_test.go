package employee_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// ---- E-AC11, E-AC26, BR17: one create makes every record ---------------------------------------------------------

func TestE_AC11_E_AC26_ACreateMakesTheEmployeeTheProfileTheAccountTheAccessRowAndTheFirstAssignment(t *testing.T) {
	e := newEnv(t)
	in := e.body()

	out := e.created(in)

	if out.EmployeeNumber != "MDL202612220001" || out.Company.Code != "MDL" || out.FullName != "Budi Santoso" {
		t.Fatalf("employee = %+v, want number MDL202612220001 of company MDL", out)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees WHERE id = $1 AND company_id = $2`, out.Id, e.companyMDL); n != 1 {
		t.Fatalf("%d employee rows, want 1", n)
	}
	if out.Account == nil || out.Account.Email == nil || *out.Account.Email != string(*in.Email) {
		t.Fatalf("account = %+v, want the login email %s", out.Account, *in.Email)
	}
	account := out.Account.Id
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM users WHERE account_id = $1 AND first_name = 'Budi' AND last_name = 'Santoso' AND phone = '081234567890'`, account); n != 1 {
		t.Fatalf("%d profile rows, want 1 with the name and the phone", n)
	}
	if role := queryString(t, e.pool, `SELECT role_id FROM accounts WHERE id = $1`, account); role != "role" {
		t.Fatalf("account role = %q, want the Jabatan of (div, pos)", role)
	}
	// E-AC26: the access list of the account holds the company of the employee and nothing else.
	if got := queryString(t, e.pool, `SELECT string_agg(company_id, ',') FROM account_companies WHERE account_id = $1`, account); got != e.companyMDL {
		t.Fatalf("access list = %q, want only %s", got, e.companyMDL)
	}
	// One primary assignment that starts on the join date, with the Settings priority snapshot.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments a
		JOIN reference_list_items t ON t.kind = 'assignment_type' AND t.id = a.assignment_type_id
		WHERE a.employee_id = $1 AND t.code = 'PRIMARY' AND lower(a.period) = '2026-12-22' AND upper_inf(a.period) AND a.priority = 1
		  AND a.division_id = $2 AND a.position_id = $3 AND a.location_id = $4 AND a.decided_by_account_id = 'acc'`,
		out.Id, e.division, e.position, e.locMDL); n != 1 {
		t.Fatalf("%d matching primary assignments, want 1", n)
	}
	if out.PrimaryAssignment == nil || out.PrimaryAssignment.Division.Id != e.division || out.PrimaryAssignment.Location.Id != e.locMDL {
		t.Fatalf("primary assignment = %+v, want the division and location of the request", out.PrimaryAssignment)
	}
	// The first status history row goes from DRAFT to the first state (flow.md → State machine).
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_status_history WHERE employee_id = $1 AND from_status = 'DRAFT' AND to_status = 'ACTIVE' AND actor_account_id = 'acc'`, out.Id); n != 1 {
		t.Fatalf("%d first history rows, want 1", n)
	}
	// The reason of the first row is the item of the create, not the item of the daily start job.
	if code := queryString(t, e.pool, `SELECT i.code FROM employee_status_history h
		JOIN reference_list_items i ON i.kind = h.reason_kind AND i.id = h.reason_id WHERE h.employee_id = $1`, out.Id); code != "EMPLOYEE_CREATED" {
		t.Fatalf("first history reason = %q, want EMPLOYEE_CREATED", code)
	}
	// The key row is the last record of the same transaction.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_create_requests WHERE employee_id = $1 AND actor_account_id = 'acc'`, out.Id); n != 1 {
		t.Fatalf("%d key rows, want 1", n)
	}

	// BR17: one activity line with the number and the id, and no personal value or email.
	var line string
	if err := e.pool.QueryRow(context.Background(), `SELECT description FROM logging_activities WHERE email = 'acc@example.test'`).Scan(&line); err != nil {
		t.Fatalf("activity line: %v", err)
	}
	if !strings.Contains(line, out.EmployeeNumber) || !strings.Contains(line, out.Id) {
		t.Fatalf("activity line %q lacks the number or the id", line)
	}
	for _, secret := range []string{string(*in.Email), "1990-05-01", "081234567890", "Budi", string(*in.PersonalEmail)} {
		if strings.Contains(line, secret) {
			t.Fatalf("activity line %q holds the personal value %q", line, secret)
		}
	}
	if got := e.rows().activity; got != 1 {
		t.Fatalf("%d activity rows, want 1", got)
	}
}

// ---- E-AC16: join date today ------------------------------------------------------------------------------------

func TestE_AC16_ACreateWithAJoinDateOfTodayMakesAnActiveEmployeeAndAnActiveAccountThatWaitsForActivation(t *testing.T) {
	e := newEnv(t)

	out := e.created(e.body())

	if out.Status != contract.EmployeeStatusACTIVE || out.Account == nil || out.Account.Status != contract.StatusACTIVE {
		t.Fatalf("status = %s, account = %+v, want ACTIVE and ACTIVE", out.Status, out.Account)
	}
	var flag, activated, periodStarted bool
	if err := e.pool.QueryRow(context.Background(), `SELECT must_change_password, activated_at IS NOT NULL, default_password_since IS NOT NULL
		FROM accounts WHERE id = $1`, out.Account.Id).Scan(&flag, &activated, &periodStarted); err != nil {
		t.Fatal(err)
	}
	if !flag || activated {
		t.Fatalf("flag = %v, activated = %v, want the flag and no activation (AA-BR1)", flag, activated)
	}
	// EA-AC5: an ACTIVE create starts the password period, so the daily job can lock the account after 30 days.
	if !periodStarted {
		t.Fatal("default_password_since is empty on an ACTIVE create, want the start of the period")
	}
}

// EA-AC1, AA-AC1, AA-BR16: the form create reads no password from the process environment. The account holds an
// unusable hash: no known value verifies, and the hash is not the hash of the legacy default.
func TestEA_AC1_ACreateGivesTheAccountAnUnusableHashAndReadsNoPasswordFromTheEnvironment(t *testing.T) {
	// aabe-r1-r1-s11-F1: the variable holds a valid value, so a create that still read it would store its hash.
	const legacy = "Legacy#Default9"
	t.Setenv("NEW_ACCOUNT_DEFAULT_PASSWORD", legacy)
	e := newEnv(t)

	first := e.created(e.body())
	second := e.created(e.body())

	hashOf := func(id string) string {
		return queryString(t, e.pool, `SELECT password FROM accounts WHERE id = $1`, id)
	}
	a, b := hashOf(first.Account.Id), hashOf(second.Account.Id)
	if !strings.HasPrefix(a, "$argon2id$") || a == "" {
		t.Fatalf("hash = %q, want an argon2id hash", a)
	}
	if a == b {
		t.Fatal("two creates share one hash, want one unusable hash for each create")
	}
	// A salted hash of the same value differs each time, so the check is a verify on both accounts: no error and false.
	for _, hash := range []string{a, b} {
		for _, known := range []string{legacy, defaultPassword, "", "password"} {
			ok, err := auth.VerifyPassword(hash, known)
			if err != nil || ok {
				t.Fatalf("verify %q = %v, %v; want false with no error: a hash that no value opens", known, ok, err)
			}
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND must_change_password AND activated_at IS NULL`, first.Account.Id); n != 1 {
		t.Fatal("the account has no flag, or has an activation, want the flag and activated_at null")
	}
}

// EA-AC5: an employee that starts later has a PENDING account with no password period. The start job starts it.
func TestEA_AC5_ACreateWithAFutureJoinDateStartsNoPasswordPeriod(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.JoinDate = date("2027-02-01")

	out := e.created(in)

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts WHERE id = $1 AND default_password_since IS NULL AND activated_at IS NULL AND must_change_password`, out.Account.Id); n != 1 {
		t.Fatal("a PENDING account has a password period, want none until the start job")
	}
}

// ---- E-AC39: join date in the future ----------------------------------------------------------------------------

func TestE_AC39_ACreateWithAFutureJoinDateMakesAPreOnboardingEmployeeAndAPendingAccount(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.JoinDate = date("2027-02-01")

	out := e.created(in)

	if out.Status != contract.EmployeeStatusPREONBOARDING || out.Account == nil || out.Account.Status != contract.StatusPENDING {
		t.Fatalf("status = %s, account = %+v, want PRE_ONBOARDING and PENDING", out.Status, out.Account)
	}
	// The login refuses a PENDING account with the reply of a wrong password (auth/service.go: !isActive). The
	// account row holds the default password hash and the flag, so only the status blocks the login.
	if got := queryString(t, e.pool, `SELECT status::text FROM accounts WHERE id = $1`, out.Account.Id); got != "PENDING" {
		t.Fatalf("account status = %q, want PENDING", got)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_status_history WHERE employee_id = $1 AND to_status = 'PRE_ONBOARDING'`, out.Id); n != 1 {
		t.Fatalf("%d history rows to PRE_ONBOARDING, want 1", n)
	}
	// The assignment starts on the join date, which is later than today.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE employee_id = $1 AND lower(period) = '2027-02-01'`, out.Id); n != 1 {
		t.Fatalf("%d assignments starting on the join date, want 1", n)
	}
}

// ---- E-AC2, E-AC17: a taken email ----------------------------------------------------------------------------------

func TestE_AC2_E_AC17_ATakenEmailAnswers409AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	first := e.body()
	e.created(first)
	before := e.rows()
	counter := e.counter(e.companyMDL)

	second := e.body()
	second.Email = first.Email
	_, err := e.create(second)

	wantCode(t, err, http.StatusConflict, "")
	e.wantNothingSaved(before)
	if got := e.counter(e.companyMDL); got != counter {
		t.Fatalf("counter = %d, want %d (the rollback keeps it)", got, counter)
	}
}

// ---- E-AC14, E-AC9: the required fields come from Settings ------------------------------------------------------

func TestE_AC14_ACreateWithoutARequiredFieldAnswers422AndNamesTheField(t *testing.T) {
	e := newEnv(t)
	before := e.rows()
	in := e.body()
	in.BirthDate = nil
	in.Phone = nil

	_, err := e.create(in)

	app := wantAppError(t, err, http.StatusUnprocessableEntity, "")
	body := strings.Join(issuePaths(app), ",")
	if !strings.Contains(body, "birth_date") || !strings.Contains(body, "phone") || strings.Contains(body, "personal_email") {
		t.Fatalf("issue paths = %q, want birth_date and phone but not personal_email", body)
	}
	e.wantNothingSaved(before)
}

func TestE_AC9_TheRequiredFieldListComesFromSettingsNotFromCode(t *testing.T) {
	e := newEnv(t)
	e.setSetting("employee.required_fields", `{"fields":["gender"]}`)
	in := e.body()
	in.BirthDate = nil
	in.Phone = nil
	in.PersonalEmail = nil

	_, err := e.create(in)

	app := wantAppError(t, err, http.StatusUnprocessableEntity, "")
	if got := strings.Join(issuePaths(app), ","); got != "gender" {
		t.Fatalf("issue paths = %q, want only gender (the list of Settings)", got)
	}
	female := contract.Gender("FEMALE")
	in.Gender = &female
	e.created(in)
}

// ---- E-AC12, O-AC12, O-AC38: the Jabatan and the first assignment ----------------------------------------------------

func TestE_AC12_ACreateWithNoJabatanForThePairAnswers422AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "pos-nojabatan", nil, false)
	before := e.rows()
	in := e.body()
	in.PositionId = "pos-nojabatan"

	_, err := e.create(in)

	wantCode(t, err, http.StatusUnprocessableEntity, "NO_JABATAN_FOR_PAIR")
	e.wantNothingSaved(before)
}

func TestE_AC12_AFailureOfTheAssignmentWriteAfterTheAccountAndTheEmployeeLeavesNoRow(t *testing.T) {
	e := newEnv(t)
	before := e.rows()
	counter := e.counter(e.companyMDL)
	in := e.body()
	// The work arrangement is inactive: placement refuses it after the number, the account, and the employee are written.
	in.WorkArrangementId = e.inactiveWorkArr

	_, err := e.create(in)

	wantCode(t, err, http.StatusUnprocessableEntity, "INACTIVE_REFERENCE")
	e.wantNothingSaved(before)
	if got := e.counter(e.companyMDL); got != counter {
		t.Fatalf("counter = %d, want %d", got, counter)
	}
}

func TestRollbackAFailureAfterTheAccountTheEmployeeAndTheAssignmentLeavesNoRowAndNoActivityLine(t *testing.T) {
	e := newEnv(t)
	before := e.rows()
	counter := e.counter(e.companyMDL)
	// The last write of the create is the key row. A trigger makes it fail, so every earlier write must roll back.
	mustExec(t, e.pool, `CREATE OR REPLACE FUNCTION test_refuse_create_request() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'refused by the test' USING ERRCODE = 'P0001'; END; $$`)
	mustExec(t, e.pool, `CREATE TRIGGER test_refuse_create_request BEFORE INSERT ON employee_create_requests
		FOR EACH ROW EXECUTE FUNCTION test_refuse_create_request()`)
	t.Cleanup(func() {
		mustExec(t, e.pool, `DROP TRIGGER IF EXISTS test_refuse_create_request ON employee_create_requests`)
		mustExec(t, e.pool, `DROP FUNCTION IF EXISTS test_refuse_create_request()`)
	})

	_, err := e.create(e.body())

	if err == nil {
		t.Fatal("create succeeded, want the failure of the key row")
	}
	// After the failure: no employee, profile, account, access row, assignment, history row, key row, or activity row.
	e.wantNothingSaved(before)
	if got := e.counter(e.companyMDL); got != counter {
		t.Fatalf("counter = %d, want %d", got, counter)
	}
}

func TestO_AC12_AJabatanWithKeysTheActorLacksAnswers403AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	dbtest.SeedPosition(t, e.pool, "pos-keyed", nil, false)
	dbtest.SeedRole(t, e.pool, "role-keyed", "div", "pos-keyed", []string{"settings:manage"})
	dbtest.SeedPosition(t, e.pool, "pos-system", nil, true)
	dbtest.SeedRole(t, e.pool, "role-system", "div", "pos-system", nil)
	// The actor is not a system account: its keys come from its stored Jabatan, which holds none.
	e.actor = auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{"employee:manage", "company:access:all"}}
	before := e.rows()

	for _, position := range []string{"pos-keyed", "pos-system"} {
		in := e.body()
		in.PositionId = position
		_, err := e.create(in)
		wantCode(t, err, http.StatusForbidden, "")
	}
	e.wantNothingSaved(before)
}

func TestO_AC38_TheFirstAssignmentMayStartInThePast(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	in.JoinDate = date("2020-01-01")

	out := e.created(in)

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE employee_id = $1 AND lower(period) = '2020-01-01'`, out.Id); n != 1 {
		t.Fatalf("%d assignments from 2020-01-01, want 1 (no backdate limit on the first row, organization BR9)", n)
	}
	if out.EmployeeNumber != "MDL202001010001" || out.Status != contract.EmployeeStatusACTIVE {
		t.Fatalf("employee = %s %s, want MDL202001010001 ACTIVE", out.EmployeeNumber, out.Status)
	}
}

func TestACreateWithAManagerWritesTheManagerOnTheFirstAssignment(t *testing.T) {
	e := newEnv(t)
	manager := e.created(e.body())
	in := e.body()
	in.ManagerId = &manager.Id

	out := e.created(in)

	if out.PrimaryAssignment == nil || out.PrimaryAssignment.Manager == nil || out.PrimaryAssignment.Manager.Id != manager.Id ||
		out.PrimaryAssignment.Manager.EmployeeNumber != manager.EmployeeNumber {
		t.Fatalf("primary assignment = %+v, want the manager %s", out.PrimaryAssignment, manager.EmployeeNumber)
	}
}

// ---- BR14, BR15: the company scope of the actor -----------------------------------------------------------------------

func TestACreateForACompanyOutsideTheAccessListAnswers404AndSavesNothing(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.companyFLB)
	e.actor = auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{"employee:manage"}}
	before := e.rows()

	_, err := e.create(e.body()) // company MDL: not on the list of the actor

	wantCode(t, err, http.StatusNotFound, "")
	e.wantNothingSaved(before)

	in := e.body()
	in.CompanyId, in.LocationId = e.companyFLB, e.locFLB
	if out := e.created(in); out.EmployeeNumber != "FLB202612220001" {
		t.Fatalf("number = %s, want FLB202612220001 for the company on the list", out.EmployeeNumber)
	}
}
