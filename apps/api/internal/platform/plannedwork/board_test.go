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
