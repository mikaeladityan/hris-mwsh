package placement_test

import (
	"context"
	"sort"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// assign writes one live primary row for the employee directly, from the first of 2026-01-01. The audience query
// reads the same columns as GetEffectivePlacement, so the test needs no Add call (no Jabatan pair rule).
func (e *env) assign(employeeID, division, position, location, employeeType string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1, daterange('2026-01-01', NULL, '[)'), 'acc', 'HR Tester', now())`,
		employeeID, e.typePrimary, division, position, location, employeeType, e.waFull)
}

func (e *env) setStatus(employeeID, status string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE employees SET status = $2::employee_status WHERE id = $1`, employeeID, status)
}

func (e *env) resolve(in placement.AudienceInput) []string {
	e.t.Helper()
	if in.Mode == "" {
		in.Mode = placement.AudienceModeFilters
	}
	if in.Limit == 0 {
		in.Limit = 100
	}
	in.BusinessDate = date("2026-12-22")
	got, err := placement.ResolveAudience(context.Background(), e.pool, in)
	if err != nil {
		e.t.Fatalf("ResolveAudience(%+v): %v", in, err)
	}
	sort.Strings(got)
	return got
}

func sorted(ids ...string) []string {
	out := append([]string{}, ids...)
	sort.Strings(out)
	return out
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func wantIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !equalIDs(got, sorted(want...)) {
		t.Fatalf("recipients = %v, want %v", got, sorted(want...))
	}
}

// AC9: company A, type "Tetap", division D with a child division: only the employee in company A, type Tetap, and D or its child.
func TestResolveAudienceMatchesTheCompanyTypeAndDivisionTree(t *testing.T) {
	e := newEnv(t)
	tetap := e.item("employee_type", "AUD_TETAP", true)
	kontrak := e.item("employee_type", "AUD_KONTRAK", true)
	dbSeedChild(e, "d-child", "div")

	e1 := e.employee(e.companyA)
	e.assign(e1, "d-child", "pos", e.locA, tetap) // in the child of D: matches
	e2 := e.employee(e.companyA)
	e.assign(e2, "div", "pos", e.locA, kontrak) // wrong type
	e3 := e.employee(e.companyB)
	e.assign(e3, "div", "pos", e.locB, tetap) // wrong company
	e4 := e.employee(e.companyA)
	e.assign(e4, "div2", "pos", e.locA, tetap) // outside the tree of D

	got := e.resolve(placement.AudienceInput{
		CompanyIDs: []string{e.companyA}, EmployeeTypeIDs: []string{tetap}, DivisionIDs: []string{"div"},
	})
	wantIDs(t, got, e1)
}

// AC10: AND between dimensions, OR inside one dimension.
func TestResolveAudienceUsesAndBetweenDimensionsAndOrInsideOne(t *testing.T) {
	e := newEnv(t)
	tetap := e.item("employee_type", "AUD_TETAP2", true)
	kontrak := e.item("employee_type", "AUD_KONTRAK2", true)
	magang := e.item("employee_type", "AUD_MAGANG2", true)
	locA2 := e.location(e.companyA, "LA2", queryString(t, e.pool, `SELECT location_type_id FROM locations WHERE id = $1`, e.locA))
	locA3 := e.location(e.companyA, "LA3", queryString(t, e.pool, `SELECT location_type_id FROM locations WHERE id = $1`, e.locA))

	both := e.employee(e.companyA)
	e.assign(both, "div", "pos", locA2, kontrak) // type 2 of 2 and location 1 of 2
	other := e.employee(e.companyA)
	e.assign(other, "div", "pos", locA2, tetap) // type 1 of 2 and location 1 of 2
	wrongLoc := e.employee(e.companyA)
	e.assign(wrongLoc, "div", "pos", locA3, tetap) // location outside the list
	wrongType := e.employee(e.companyA)
	e.assign(wrongType, "div", "pos", locA2, magang) // type outside the list

	got := e.resolve(placement.AudienceInput{
		EmployeeTypeIDs: []string{tetap, kontrak}, LocationIDs: []string{locA2, e.locA},
	})
	wantIDs(t, got, both, other)
}

// AC14: a SUSPENDED employee is not a recipient. Only ACTIVE employees match, in both modes.
func TestResolveAudienceKeepsOnlyActiveEmployees(t *testing.T) {
	e := newEnv(t)
	active := e.employee(e.companyA)
	e.assign(active, "div", "pos", e.locA, e.employeeType)
	suspended := e.employee(e.companyA)
	e.assign(suspended, "div", "pos", e.locA, e.employeeType)
	e.setStatus(suspended, "SUSPENDED")

	wantIDs(t, e.resolve(placement.AudienceInput{CompanyIDs: []string{e.companyA}}), active)

	byList := e.resolve(placement.AudienceInput{
		Mode: placement.AudienceModeEmployees, EmployeeIDs: []string{active, suspended},
	})
	wantIDs(t, byList, active)
}

// The mode "employees" ignores the filters and returns the listed employees that are ACTIVE.
func TestResolveAudienceEmployeesModeIgnoresTheFilters(t *testing.T) {
	e := newEnv(t)
	a := e.employee(e.companyA)
	b := e.employee(e.companyB)
	notListed := e.employee(e.companyA)

	got := e.resolve(placement.AudienceInput{
		Mode: placement.AudienceModeEmployees, EmployeeIDs: []string{a, b},
		CompanyIDs: []string{e.companyA}, DivisionIDs: []string{"div2"},
	})
	wantIDs(t, got, a, b)
	_ = notListed
}

// An employee with no effective assignment on the date matches only a dimension with no filter.
func TestResolveAudienceEmployeeWithoutAssignmentMatchesOnlyAnEmptyDimension(t *testing.T) {
	e := newEnv(t)
	bare := e.employee(e.companyA) // no assignment row

	wantIDs(t, e.resolve(placement.AudienceInput{CompanyIDs: []string{e.companyA}}), bare)
	wantIDs(t, e.resolve(placement.AudienceInput{CompanyIDs: []string{e.companyA}, DivisionIDs: []string{"div"}}))
	wantIDs(t, e.resolve(placement.AudienceInput{PositionIDs: []string{"pos"}}))
	wantIDs(t, e.resolve(placement.AudienceInput{LocationIDs: []string{e.locA}}))
	wantIDs(t, e.resolve(placement.AudienceInput{EmployeeTypeIDs: []string{e.employeeType}}))

	// A row that has ended before the date does not apply either.
	ended := e.employee(e.companyA)
	mustExec(t, e.pool, `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, 'div', 'pos', $3, $4, $5, 1, daterange('2026-01-01', '2026-06-01', '[)'), 'acc', 'HR', now())`,
		ended, e.typePrimary, e.locA, e.employeeType, e.waFull)
	wantIDs(t, e.resolve(placement.AudienceInput{DivisionIDs: []string{"div"}}))
}

// The highest priority row wins, as in GetEffectivePlacement.
func TestResolveAudienceReadsTheEffectiveAssignment(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA)
	e.assign(emp, "div", "pos", e.locA, e.employeeType)
	mustExec(t, e.pool, `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, 'div2', 'pos', $3, $4, $5, 2, daterange('2026-02-01', NULL, '[)'), 'acc', 'HR', now())`,
		emp, e.typeTemporary, e.locA, e.employeeType, e.waFull)

	wantIDs(t, e.resolve(placement.AudienceInput{DivisionIDs: []string{"div2"}}), emp)
	wantIDs(t, e.resolve(placement.AudienceInput{DivisionIDs: []string{"div"}}))
}

// The LIMIT is the value of the input (the caller passes the safety limit + 1), and the statement is one query.
func TestResolveAudienceAppliesTheLimit(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 5; i++ {
		e.assign(e.employee(e.companyA), "div", "pos", e.locA, e.employeeType)
	}
	if got := e.resolve(placement.AudienceInput{CompanyIDs: []string{e.companyA}, Limit: 3}); len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got := e.resolve(placement.AudienceInput{CompanyIDs: []string{e.companyA}, Limit: 100}); len(got) != 5 {
		t.Fatalf("len = %d, want 5", len(got))
	}
	_, err := placement.ResolveAudience(context.Background(), e.pool, placement.AudienceInput{Mode: placement.AudienceModeFilters, Limit: 0})
	if err == nil {
		t.Fatal("a limit of 0 must fail: the caller always passes the safety limit + 1")
	}
}

// An unknown mode fails closed instead of matching everyone.
func TestResolveAudienceRefusesAnUnknownMode(t *testing.T) {
	e := newEnv(t)
	_, err := placement.ResolveAudience(context.Background(), e.pool, placement.AudienceInput{Mode: "all", Limit: 10})
	if err == nil {
		t.Fatal("an unknown mode must fail")
	}
}

func dbSeedChild(e *env, id, parent string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO divisions (id, name, slug, parent_id, updated_at) VALUES ($1::text, $1::text, $1::text, $2::text, now())`, id, parent)
}
