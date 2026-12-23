package plannedwork_test

import (
	"context"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// AC12 (BR8): a calendar entry OFF with no roster entry answers DAY_OFF with the entry id. With an APPROVED
// roster entry on that date, the entry answers and is flagged holiday_work.
func TestAC12_ACalendarOffDayIsADayOffUnlessARosterEntryWorksIt(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pFixed, _ := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pFixed, "LOCATION", f.locA, "2027-01-01", "")
	cal := fakeCalendar{"2027-03-11": {{EntryID: "cal-off", Effect: plannedwork.CalendarOff}}}
	r := plannedwork.NewReader(plannedwork.WithCalendar(cal))

	got := resolveWith(t, r, f, emp, "2027-03-11")
	if got.Status != plannedwork.StatusDayOff || len(got.CalendarEntryIDs) != 1 || got.CalendarEntryIDs[0] != "cal-off" {
		t.Fatalf("got %+v, want DAY_OFF with calendar entry cal-off", got)
	}
	if got.LocalStart != "" || got.PlannedMinutes != nil || got.HolidayWork {
		t.Fatalf("a day off holds no window: %+v", got)
	}
	// The pattern still answers the days that the calendar does not name.
	if other := resolveWith(t, r, f, emp, monday); other.Status != plannedwork.StatusPlanned || len(other.CalendarEntryIDs) != 0 {
		t.Fatalf("a date with no calendar entry: %+v", other)
	}

	shiftPattern := f.pattern(f.companyA, "STORE", "SHIFT")
	version := f.version(shiftPattern, "SHIFT", 1, "2027-01-01", "")
	shift := f.shift(version, "I", "10:00", "19:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	entry := f.entry(roster, emp, "2027-03-11", version, shift)
	worked := resolveWith(t, r, f, emp, "2027-03-11")
	if worked.Status != plannedwork.StatusPlanned || !worked.HolidayWork || worked.RosterEntryID != entry || worked.CalendarEntryIDs[0] != "cal-off" {
		t.Fatalf("got %+v, want PLANNED, holiday_work, entry %s", worked, entry)
	}
}

// AC13 (BR9): a calendar entry WORK on a weekly day off uses the substitute day hours of the pattern. With the
// field empty the status is SUBSTITUTE_UNDEFINED. A working weekday is not changed.
func TestAC13_AWorkDayOnAWeeklyDayOffUsesTheSubstituteHours(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pattern, version := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pattern, "LOCATION", f.locA, "2027-01-01", "")
	cal := fakeCalendar{
		"2027-03-14": {{EntryID: "cal-work", Effect: plannedwork.CalendarWork}}, // Sunday: the day off of the pattern
		monday:       {{EntryID: "cal-work-mon", Effect: plannedwork.CalendarWork}},
	}
	r := plannedwork.NewReader(plannedwork.WithCalendar(cal))

	if got := resolveWith(t, r, f, emp, "2027-03-14"); got.Status != plannedwork.StatusSubstituteUndefined || got.CalendarEntryIDs[0] != "cal-work" {
		t.Fatalf("empty field: %+v, want SUBSTITUTE_UNDEFINED", got)
	}
	f.exec(`UPDATE schedule_pattern_versions SET substitute_start = '09:00', substitute_end = '15:00' WHERE id = $1`, version)
	got := resolveWith(t, r, f, emp, "2027-03-14")
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "09:00" || got.LocalEnd != "15:00" {
		t.Fatalf("substitute hours: %+v, want PLANNED 09:00-15:00", got)
	}
	if got.PlannedMinutes == nil || *got.PlannedMinutes != 360 || got.PatternVersionID != version {
		t.Fatalf("minutes or version: %+v", got)
	}
	if mon := resolveWith(t, r, f, emp, monday); mon.LocalStart != "09:00" || mon.LocalEnd != "17:30" {
		t.Fatalf("a working weekday keeps its hours: %+v", mon)
	}
}

// AC14 (BR10): shift I 10:00-19:00 (break 60) with HALF until 12:00 gives 10:00-12:00 with break 0, because the
// 2-hour window is below the Settings limit of continuous work.
func TestAC14_AHalfDayWindowBelowTheLimitHasNoBreak(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "I", "10:00", "19:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, "2027-03-10", version, shift)
	r := halfDayReader(fakeCalendar{"2027-03-10": {{EntryID: "cal-half", Effect: plannedwork.CalendarHalf, WorkUntil: "12:00"}}})

	got := resolveWith(t, r, f, emp, "2027-03-10")
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "10:00" || got.LocalEnd != "12:00" {
		t.Fatalf("got %+v, want PLANNED 10:00-12:00", got)
	}
	if got.BreakMinutes == nil || *got.BreakMinutes != 0 || got.PlannedMinutes == nil || *got.PlannedMinutes != 120 {
		t.Fatalf("break = %v, minutes = %v; want 0 and 120", got.BreakMinutes, got.PlannedMinutes)
	}
	if len(got.SettingsVersionIDs) != 1 || got.CalendarEntryIDs[0] != "cal-half" {
		t.Fatalf("the answer must name the Settings version and the calendar entry: %+v", got)
	}
}

// AC14 (BR10): a half-day window longer than the limit keeps its break.
func TestAC14_AHalfDayWindowAboveTheLimitKeepsItsBreak(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "I", "10:00", "19:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, "2027-03-10", version, shift)
	r := halfDayReader(fakeCalendar{"2027-03-10": {{EntryID: "cal-half", Effect: plannedwork.CalendarHalf, WorkUntil: "16:00"}}})

	got := resolveWith(t, r, f, emp, "2027-03-10") // 6 hours, the limit is 4 hours
	if got.LocalEnd != "16:00" || got.BreakMinutes == nil || *got.BreakMinutes != 60 {
		t.Fatalf("got %+v, want 10:00-16:00 with the break of 60", got)
	}
}

// AC15 (BR10): shift III 13:00-22:00 with HALF until 12:00 has an empty intersection: DAY_OFF, HALF_DAY_NO_OVERLAP.
func TestAC15_AHalfDayWithNoOverlapIsADayOff(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "III", "13:00", "22:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, "2027-03-10", version, shift)
	r := halfDayReader(fakeCalendar{"2027-03-10": {{EntryID: "cal-half", Effect: plannedwork.CalendarHalf, WorkUntil: "12:00"}}})

	got := resolveWith(t, r, f, emp, "2027-03-10")
	if got.Status != plannedwork.StatusDayOff || got.Reason != plannedwork.ReasonHalfDayNoOverlap || got.LocalStart != "" {
		t.Fatalf("got %+v, want DAY_OFF with HALF_DAY_NO_OVERLAP and no window", got)
	}
}

// A half day with no Settings reader fails: the reader holds no default limit (BR20).
func TestAHalfDayWithoutTheSettingsReaderFails(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pFixed, _ := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pFixed, "LOCATION", f.locA, "2027-01-01", "")
	r := plannedwork.NewReader(plannedwork.WithCalendar(fakeCalendar{monday: {{EntryID: "c", Effect: plannedwork.CalendarHalf, WorkUntil: "12:00"}}}))
	if _, err := r.ResolveWork(context.Background(), f.db, emp, date(monday)); err == nil {
		t.Fatal("want an error: no Settings reader and no default limit")
	}
}
