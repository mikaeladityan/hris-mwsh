package plannedwork_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// D09: PatternInfoBoard answers every employee and date of a range from a fixed number of reads. A FIXED day gives
// hours, the Sunday is a day off, a split Monday has two periods, and a SHIFT or unassigned employee has no hours.
func TestPatternInfoBoardAnswersManyEmployeesAndDates(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO"}`)
	office, split, shifts := f.standardEmployee(), f.standardEmployee(), f.standardEmployee()

	fixed, _ := fixedPattern(f, "IT", "08:00", "16:00")
	f.assign(f.companyA, fixed, "EMPLOYEE", office, "2027-01-01", "")
	pattern := f.pattern(f.companyA, "SPLIT", "FIXED")
	version := f.version(pattern, "FIXED", 1, "2027-01-01", "")
	f.splitDay(version, 1, 1, "07:00", "11:00", 0)
	f.splitDay(version, 1, 2, "17:00", "21:00", 0)
	f.assign(f.companyA, pattern, "EMPLOYEE", split, "2027-01-01", "")
	storeShiftPattern(f)

	got, err := halfDayReader(fakeCalendar{}).PatternInfoBoard(context.Background(), f.db, []string{office, split, shifts}, date(monday), date("2027-03-14"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3*7 {
		t.Fatalf("answers = %d, want 21 (three employees, seven dates)", len(got))
	}
	at := func(emp, day string) plannedwork.PatternInfo {
		return got[plannedwork.BoardKey{EmployeeID: emp, Date: date(day)}]
	}
	if i := at(office, monday); !i.Hours || i.Periods != 1 || i.DayOff || i.Arrangement != plannedwork.WorkModeWFO {
		t.Fatalf("office Monday = %+v", i)
	}
	if i := at(office, "2027-03-14"); !i.DayOff || i.Hours {
		t.Fatalf("office Sunday = %+v, want a day off", i)
	}
	if i := at(split, monday); i.Periods != 2 {
		t.Fatalf("split Monday periods = %d, want 2", i.Periods)
	}
	if i := at(shifts, monday); i.Hours || i.DayOff {
		t.Fatalf("shift employee = %+v, want no hours and no day off", i)
	}
}

// BR61, BR48 (finding q33-F1): a placement change inside the range moves the pattern and the arrangement from that
// date on. Wednesday 2027-03-10 is the first date of the new position.
func TestPatternInfoBoardFollowsAPlacementChangeInsideTheRange(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO","REMOTE":"ALWAYS_WFA"}`)
	remote := f.item("work_arrangement", "REMOTE")
	emp := f.standardEmployee()

	one, _ := fixedPattern(f, "ONE", "08:00", "16:00")
	f.assign(f.companyA, one, "POSITION", f.posA, "2027-01-01", "")
	two := f.pattern(f.companyA, "TWO", "FIXED")
	twoVersion := f.version(two, "FIXED", 1, "2027-01-01", "")
	f.splitDay(twoVersion, 1, 1, "07:00", "11:00", 0)
	f.splitDay(twoVersion, 1, 2, "17:00", "21:00", 0)
	f.splitDay(twoVersion, 2, 1, "07:00", "11:00", 0)
	f.splitDay(twoVersion, 2, 2, "17:00", "21:00", 0)
	f.splitDay(twoVersion, 3, 1, "07:00", "11:00", 0)
	f.splitDay(twoVersion, 3, 2, "17:00", "21:00", 0)
	f.assign(f.companyA, two, "POSITION", f.posB, "2027-01-01", "")

	f.exec(`UPDATE employee_assignments SET period = daterange('2026-01-01', '2027-03-10') WHERE employee_id = $1`, emp)
	f.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1, daterange('2027-03-10', NULL), 'acc', 'HR Tester', now())`,
		emp, f.assignmentType, f.divChild, f.posB, f.locA, f.typeA, remote)

	got, err := halfDayReader(fakeCalendar{}).PatternInfoBoard(context.Background(), f.db, []string{emp}, date(monday), date("2027-03-12"))
	if err != nil {
		t.Fatal(err)
	}
	at := func(day string) plannedwork.PatternInfo {
		return got[plannedwork.BoardKey{EmployeeID: emp, Date: date(day)}]
	}
	if i := at("2027-03-09"); i.Periods != 1 || i.Arrangement != plannedwork.WorkModeWFO {
		t.Fatalf("Tuesday before the change = %+v, want one period and WFO", i)
	}
	if i := at("2027-03-10"); i.Periods != 2 || i.Arrangement != plannedwork.WorkModeWFA {
		t.Fatalf("Wednesday after the change = %+v, want two periods and WFA", i)
	}
}

// BR48 (finding q33-F2): the Settings mapping that applies on each date is used, not the one of the first date.
func TestPatternInfoBoardReadsTheMappingOfEachDate(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO"}`)
	f.exec(`UPDATE settings_parameter_versions SET effective_to = '2027-03-10' WHERE parameter_key = 'schedule.work_mode.by_arrangement'`)
	f.exec(`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('schedule.work_mode.by_arrangement', 'global', '{"FULL_WFO":"ALWAYS_WFA"}'::jsonb, '2027-03-10', now())`)
	emp := f.standardEmployee()

	got, err := halfDayReader(fakeCalendar{}).PatternInfoBoard(context.Background(), f.db, []string{emp}, date(monday), date("2027-03-12"))
	if err != nil {
		t.Fatal(err)
	}
	at := func(day string) plannedwork.PatternInfo {
		return got[plannedwork.BoardKey{EmployeeID: emp, Date: date(day)}]
	}
	if i := at("2027-03-09"); i.Arrangement != plannedwork.WorkModeWFO {
		t.Fatalf("Tuesday = %+v, want WFO", i)
	}
	if i := at("2027-03-10"); i.Arrangement != plannedwork.WorkModeWFA {
		t.Fatalf("Wednesday = %+v, want WFA", i)
	}
}
