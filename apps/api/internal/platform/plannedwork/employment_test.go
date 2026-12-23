package plannedwork_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// officeEmployee is an employee with a FIXED pattern at location A for the whole of 2027.
func officeEmployee(f *fixture) string {
	emp := f.standardEmployee()
	pattern, _ := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pattern, "COMPANY", "", "2026-01-01", "")
	return emp
}

// markInactive writes an INACTIVE row of the status history at the given instant and sets the status.
func markInactive(f *fixture, employeeID, at string) {
	f.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('status_change_reason') ON CONFLICT DO NOTHING`)
	reason := f.item("status_change_reason", "TEST_RESIGN")
	f.exec(`INSERT INTO employee_status_history (employee_id, from_status, to_status, reason_id, actor_name, created_at)
		VALUES ($1, 'ACTIVE', 'INACTIVE', $2, 'HR Tester', $3::timestamptz)`, employeeID, reason, at)
	f.exec(`UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, employeeID)
}

// AC80 (BR39) case 1, start: a date before the join date answers OUTSIDE_EMPLOYMENT; the join date answers normally.
func TestAC80_ADateBeforeTheJoinDateIsOutsideEmployment(t *testing.T) {
	f := newFixture(t)
	emp := officeEmployee(f)
	f.exec(`UPDATE employees SET join_date = '2027-04-01' WHERE id = $1`, emp)

	got := resolve(t, f, emp, "2027-03-31")
	if got.Status != plannedwork.StatusNoScheduleMatch || got.Reason != plannedwork.ReasonOutsideEmployment {
		t.Fatalf("2027-03-31: %+v, want NO_SCHEDULE_MATCH, OUTSIDE_EMPLOYMENT", got)
	}
	if got.LocalStart != "" || got.AssignmentID != "" {
		t.Fatalf("an answer outside employment holds no hours and no ids: %+v", got)
	}
	if ok := resolve(t, f, emp, "2027-04-01"); ok.Status != plannedwork.StatusPlanned { // a Thursday
		t.Fatalf("join date: %+v, want the normal answer", ok)
	}
}

// AC80 (BR39) case 1, fallback: the column resign_date does not exist on this base (N9), so an INACTIVE employee ends on
// the local date of the INACTIVE row in the zone of the work location. 2027-06-30 10:00 +07:00 is 2027-06-30 03:00 UTC.
func TestAC80_AnInactiveEmployeeEndsOnTheLocalDateOfTheStatusRow(t *testing.T) {
	f := newFixture(t)
	emp := officeEmployee(f)
	markInactive(f, emp, "2027-06-30 10:00:00+07")

	if got := resolve(t, f, emp, "2027-06-30"); got.Status != plannedwork.StatusPlanned {
		t.Fatalf("2027-06-30: %+v, want the normal answer (the end date counts)", got)
	}
	for _, day := range []string{"2027-07-01", "2027-07-15"} {
		got := resolve(t, f, emp, day)
		if got.Status != plannedwork.StatusNoScheduleMatch || got.Reason != plannedwork.ReasonOutsideEmployment {
			t.Fatalf("%s: %+v, want OUTSIDE_EMPLOYMENT", day, got)
		}
	}
}

// AC80 (BR39): the zone decides the local date of the status row. 2027-06-30 20:00 UTC is 2027-07-01 03:00 in WIB, so the
// last normal date is 2027-07-01, one day later than the UTC date.
func TestAC80_TheZoneOfTheWorkLocationDecidesTheEndDate(t *testing.T) {
	f := newFixture(t)
	emp := officeEmployee(f)
	markInactive(f, emp, "2027-06-30 20:00:00+00")

	if got := resolve(t, f, emp, "2027-07-01"); got.Status != plannedwork.StatusPlanned {
		t.Fatalf("2027-07-01: %+v, want the normal answer in WIB", got)
	}
	if got := resolve(t, f, emp, "2027-07-02"); got.Reason != plannedwork.ReasonOutsideEmployment {
		t.Fatalf("2027-07-02: %+v, want OUTSIDE_EMPLOYMENT", got)
	}
}

// AC80 (BR39) case 4: an ACTIVE employee has no end, and an INACTIVE employee with no INACTIVE row has none either.
func TestAC80_AnActiveEmployeeHasNoEndDate(t *testing.T) {
	f := newFixture(t)
	emp := officeEmployee(f)
	if got := resolve(t, f, emp, "2030-03-04"); got.Status != plannedwork.StatusPlanned {
		t.Fatalf("far future: %+v, want the normal answer", got)
	}
	f.exec(`UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, emp)
	if got := resolve(t, f, emp, "2030-03-04"); got.Reason == plannedwork.ReasonOutsideEmployment {
		t.Fatalf("INACTIVE with no history row: %+v, want no end date", got)
	}
}

// AC78 (reader side): an employee outside employment gets no entry either, even with an APPROVED roster entry.
func TestAnEmployeeOutsideEmploymentGetsNoRosterEntry(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "I", "10:00", "19:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, monday, version, shift)
	f.exec(`UPDATE employees SET join_date = '2027-03-09' WHERE id = $1`, emp)

	if got := resolve(t, f, emp, monday); got.Reason != plannedwork.ReasonOutsideEmployment || got.RosterEntryID != "" {
		t.Fatalf("got %+v, want OUTSIDE_EMPLOYMENT and no entry", got)
	}
}
