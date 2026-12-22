package placement_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// O-AC37 (BR4, BR26): the Settings subject of an employee comes from its effective assignment on the business date.
// The higher priority wins (O-AC4 at the query level), a cancelled row never applies, and the company comes from the employee.
func TestO_AC37_TheSettingsSubjectFollowsTheEffectiveAssignmentOfTheDate(t *testing.T) {
	e := newEnvAt(t, date("2026-05-15").Add(12*time.Hour), defaultPolicy())
	emp := e.employee(e.companyA)
	e.mustAdd(e.input(emp, "2026-01-01")) // primary, priority 1, division div

	temp := e.input(emp, "2026-05-01")
	temp.AssignmentTypeID = e.typeTemporary
	temp.DivisionID = "div2"
	temp.EndsOn = ptr(date("2026-06-01"))
	e.mustAdd(temp) // temporary, priority 2

	src := placement.Source{}
	ctx := context.Background()
	for asOf, wantDivision := range map[string]string{
		"2026-04-30": "div",  // before the temporary row
		"2026-05-10": "div2", // the temporary row has the higher priority
		"2026-06-01": "div",  // the end date is exclusive
	} {
		got, err := settings.SubjectOf(ctx, e.pool, src, emp, date(asOf))
		if err != nil {
			t.Fatal(err)
		}
		want := settings.Subject{
			EmployeeID: emp, CompanyID: e.companyA, LocationID: e.locA, DivisionID: wantDivision,
			PositionID: "pos", EmployeeTypeID: e.employeeType,
		}
		if got != want {
			t.Fatalf("as of %s: subject = %+v, want %+v", asOf, got, want)
		}
	}

	// Before the first row, the employee has no assignment: only the employee and company levels remain.
	got, err := settings.SubjectOf(ctx, e.pool, src, emp, date("2025-12-31"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (settings.Subject{EmployeeID: emp, CompanyID: e.companyA}); got != want {
		t.Fatalf("before the first row: subject = %+v, want %+v", got, want)
	}

	// A cancelled row never applies.
	mustExec(t, e.pool, `UPDATE employee_assignments SET cancelled_at = now(), cancel_reason = 'wrong', cancelled_by_account_id = 'acc'
		WHERE employee_id = $1 AND priority = 2`, emp)
	got, err = settings.SubjectOf(ctx, e.pool, src, emp, date("2026-05-10"))
	if err != nil {
		t.Fatal(err)
	}
	if got.DivisionID != "div" {
		t.Fatalf("after the cancel: division = %q, want div", got.DivisionID)
	}

	// An unknown employee is not found.
	if _, found, err := src.EffectivePlacement(ctx, e.pool, "no-such-employee", date("2026-05-10")); err != nil || found {
		t.Fatalf("unknown employee: found = %v, err = %v; want false, nil", found, err)
	}
}
