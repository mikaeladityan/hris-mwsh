package plannedwork_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// cycleFixture is the FIXED version V1 of AC138: it starts 2027-01-01 with two weeks and the anchor Monday 2027-03-01.
// Monday to Friday 08:00-16:00 in both weeks, Saturday 08:00-13:00 in week 1 and 08:00-15:30 in week 2, Sunday off.
// The pattern is assigned to the division of the employee. versionTo is the end of V1 ("" is open).
func cycleFixture(t *testing.T, versionTo string) (f *fixture, pattern, employee string) {
	t.Helper()
	f = newFixture(t)
	pattern = f.pattern(f.companyA, "IT", "FIXED")
	v1 := f.cycleVersion(pattern, "FIXED", 1, "2027-01-01", versionTo, 2, "2027-03-01")
	f.cycleWeek(v1, 2, 1, "13:00")
	f.cycleWeek(v1, 2, 2, "15:30")
	f.assign(f.companyA, pattern, "DIVISION", f.divChild, "2027-01-01", "")
	return f, pattern, f.standardEmployee()
}

// AC138 (BR61, BR1): the four Saturdays of two weeks alternate 13:00 and 15:30 with the cycle week; the 20 weekdays
// are 08:00-16:00 and every Sunday is a day off; a date before the anchor is week 2 (floor division).
func TestAC138_AlternatingWeeksPickTheHoursOfTheWeekOfTheCycle(t *testing.T) {
	f, _, emp := cycleFixture(t, "")
	for _, c := range []struct {
		day, end string
		week     int
	}{
		{"2027-03-06", "13:00", 1}, {"2027-03-13", "15:30", 2}, {"2027-03-20", "13:00", 1}, {"2027-03-27", "15:30", 2},
		{"2027-02-27", "15:30", 2},
	} {
		got := resolve(t, f, emp, c.day)
		if got.Status != plannedwork.StatusPlanned || got.LocalEnd != c.end || got.CycleWeek == nil || *got.CycleWeek != c.week {
			t.Fatalf("%s: got end %s week %v, want %s week %d", c.day, got.LocalEnd, got.CycleWeek, c.end, c.week)
		}
	}
	for _, day := range dates("2027-03-01", 28) {
		got := resolve(t, f, emp, day)
		switch w := date(day).Weekday(); {
		case w == 0:
			if got.Status != plannedwork.StatusDayOff || got.CycleWeek == nil {
				t.Fatalf("%s: got %s, want DAY_OFF with the cycle week", day, got.Status)
			}
		case w >= 1 && w <= 5:
			if got.LocalStart != "08:00" || got.LocalEnd != "16:00" {
				t.Fatalf("%s: got %s-%s, want 08:00-16:00", day, got.LocalStart, got.LocalEnd)
			}
		}
	}
}

// dates lists n consecutive dates from the first.
func dates(first string, n int) []string {
	out := make([]string, 0, n)
	d := date(first)
	for i := 0; i < n; i++ {
		out = append(out, d.AddDate(0, 0, i).Format("2006-01-02"))
	}
	return out
}

// AC140 (BR61, BR2): each version keeps its own cycle and anchor, and the reader uses the version of the date.
func TestAC140_EachVersionKeepsItsOwnAnchor(t *testing.T) {
	f, pattern, emp := cycleFixture(t, "2027-05-03")
	v2 := f.cycleVersion(pattern, "FIXED", 2, "2027-05-03", "", 3, "2027-05-03")
	for week := 1; week <= 3; week++ {
		f.cycleWeek(v2, 3, week, "12:00")
	}
	for _, c := range []struct {
		day  string
		week int
		end  string
	}{
		// V2 has the anchor 2027-05-03: week 2 starts on Monday 05-10, so Monday 05-10 is 08:00-16:00 and Saturday
		// 05-15 ends at 12:00 (V2 hours).
		{"2027-04-24", 2, "15:30"}, {"2027-05-01", 1, "13:00"}, {"2027-05-10", 2, "16:00"}, {"2027-05-15", 2, "12:00"},
	} {
		got := resolve(t, f, emp, c.day)
		if got.CycleWeek == nil || *got.CycleWeek != c.week || got.LocalEnd != c.end {
			t.Fatalf("%s: week %v end %s, want week %d end %s", c.day, got.CycleWeek, got.LocalEnd, c.week, c.end)
		}
	}
}

// AC141 (BR61): the cycle continues across the month and never resets; the fifth Saturday of May and the first of
// June keep the rhythm.
func TestAC141_TheCycleContinuesAcrossTheMonth(t *testing.T) {
	f, _, emp := cycleFixture(t, "")
	for _, c := range []struct {
		day, end string
		week     int
	}{
		{"2027-05-01", "13:00", 1}, {"2027-05-08", "15:30", 2}, {"2027-05-15", "13:00", 1},
		{"2027-05-22", "15:30", 2}, {"2027-05-29", "13:00", 1}, {"2027-06-05", "15:30", 2},
	} {
		got := resolve(t, f, emp, c.day)
		if got.LocalEnd != c.end || *got.CycleWeek != c.week {
			t.Fatalf("%s: got end %s week %d, want %s week %d", c.day, got.LocalEnd, *got.CycleWeek, c.end, c.week)
		}
	}
}

// AC143 (BR61): a version with cycle_weeks 1 removes the alternation from its start and the older dates still
// alternate; a three-week version counts 21 days as one full turn.
func TestAC143_ALaterVersionMayRemoveOrChangeTheCycle(t *testing.T) {
	f, pattern, emp := cycleFixture(t, "2027-06-07")
	v3 := f.cycleVersion(pattern, "FIXED", 2, "2027-06-07", "2027-09-06", 1, "")
	f.cycleWeek(v3, 1, 1, "14:00")
	v4 := f.cycleVersion(pattern, "FIXED", 3, "2027-09-06", "", 3, "2027-03-01")
	for week := 1; week <= 3; week++ {
		f.cycleWeek(v4, 3, week, "11:00")
	}
	if got := resolve(t, f, emp, "2027-06-05"); got.LocalEnd != "15:30" || *got.CycleWeek != 2 {
		t.Fatalf("2027-06-05 (V1): end %s week %d, want 15:30 week 2", got.LocalEnd, *got.CycleWeek)
	}
	for _, day := range []string{"2027-06-12", "2027-06-19", "2027-06-26"} {
		if got := resolve(t, f, emp, day); got.LocalEnd != "14:00" || *got.CycleWeek != 1 {
			t.Fatalf("%s (V3): end %s week %d, want 14:00 week 1", day, got.LocalEnd, *got.CycleWeek)
		}
	}
	// V4: 2027-09-06 is 189 days (27 weeks) after the anchor: 27 mod 3 = 0, so week 1; the next Monday is week 2.
	if got := resolve(t, f, emp, "2027-09-06"); *got.CycleWeek != 1 {
		t.Fatalf("2027-09-06 (V4): week %d, want 1", *got.CycleWeek)
	}
	if got := resolve(t, f, emp, "2027-09-13"); *got.CycleWeek != 2 {
		t.Fatalf("2027-09-13 (V4): week %d, want 2", *got.CycleWeek)
	}
}
