package plannedwork

import (
	"context"
	"testing"
	"time"
	_ "time/tzdata" // the zone data does not depend on the host

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// These tests need no database. They run the resolution on rows held in memory, which is the same code that
// ResolveWork runs on rows from the database (one rule, L224).

func testDate(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func pgd(s string) pgtype.Date { return pgtype.Date{Time: testDate(s), Valid: true} }

// fakeReads answers from maps. It never fails.
type fakeReads struct {
	entries     map[string][]store.ListEffectiveRosterEntriesRow
	exceptions  map[string]dayException
	assignments []store.ListCoveringAssignmentsRow
	version     store.GetPatternVersionAtRow
	weekdays    map[int16][]store.ListPatternDayRow
}

func (f fakeReads) rosterEntries(_ context.Context, _ string, day time.Time) ([]store.ListEffectiveRosterEntriesRow, error) {
	return f.entries[day.Format(time.DateOnly)], nil
}

func (f fakeReads) dayException(_ context.Context, _ string, day time.Time) (dayException, bool, error) {
	e, ok := f.exceptions[day.Format(time.DateOnly)]
	return e, ok, nil
}

func (f fakeReads) coveringAssignments(context.Context, store.ListCoveringAssignmentsParams) ([]store.ListCoveringAssignmentsRow, error) {
	return f.assignments, nil
}

func (f fakeReads) patternVersionAt(context.Context, string, time.Time) (store.GetPatternVersionAtRow, bool, error) {
	return f.version, true, nil
}

func (f fakeReads) patternDay(_ context.Context, _ string, _ int, weekday int16) ([]store.ListPatternDayRow, error) {
	return f.weekdays[weekday], nil
}

// officeReads is a FIXED pattern: Monday to Friday 09:00 to 17:00, Saturday and Sunday off.
func officeReads() fakeReads {
	work := []store.ListPatternDayRow{{PeriodNo: 1, StartLocal: "09:00", EndLocal: "17:00", FixedMinutes: 480}}
	off := []store.ListPatternDayRow{{PeriodNo: 1, IsDayOff: true}}
	return fakeReads{
		exceptions:  map[string]dayException{},
		entries:     map[string][]store.ListEffectiveRosterEntriesRow{},
		assignments: []store.ListCoveringAssignmentsRow{{ID: "a1", PatternID: "p1", TargetLevel: "COMPANY"}},
		version:     store.GetPatternVersionAtRow{ID: "v1", PatternType: string(KindFixed), CycleWeeks: 1},
		weekdays:    map[int16][]store.ListPatternDayRow{1: work, 2: work, 3: work, 4: work, 5: work, 6: off, 7: off},
	}
}

func resolveOn(t *testing.T, reads dayReads, day string) Answer {
	t.Helper()
	r := NewReader()
	in := calendarInput{subject: settings.Subject{EmployeeID: "emp-1"}}
	occ, err := r.resolveBase(context.Background(), reads, Answer{WorkDate: testDate(day)}, settings.Placement{}, &in)
	if err != nil {
		t.Fatalf("resolveBase: %v", err)
	}
	return assemble(occ)
}

func TestExceptionAnswer(t *testing.T) {
	base := Answer{WorkDate: testDate("2027-03-10")}
	tests := []struct {
		name      string
		in        dayException
		wantErr   bool
		status    Status
		start     string
		end       string
		nextDay   bool
		minutes   int
		hasWindow bool
	}{
		{name: "day off", in: dayException{id: "x1", kind: "DAY_OFF", source: "REQUEST"}, status: StatusDayOff},
		{name: "custom hours", in: dayException{id: "x2", kind: "CUSTOM_HOURS", source: "HR", localStart: "10:00", localEnd: "14:30"}, status: StatusPlanned, start: "10:00", end: "14:30", minutes: 270, hasWindow: true},
		{name: "overnight custom hours", in: dayException{id: "x3", kind: "CUSTOM_HOURS", source: "HR", localStart: "22:00", localEnd: "06:00"}, status: StatusPlanned, start: "22:00", end: "06:00", nextDay: true, minutes: 480, hasWindow: true},
		{name: "unknown kind", in: dayException{id: "x4", kind: "HALF", source: "HR"}, wantErr: true},
		{name: "identical start and end", in: dayException{id: "x6", kind: "CUSTOM_HOURS", source: "HR", localStart: "08:00", localEnd: "08:00"}, wantErr: true},
		{name: "custom hours without times", in: dayException{id: "x5", kind: "CUSTOM_HOURS", source: "HR"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := exceptionAnswer(base, tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.status || got.ExceptionID != tc.in.id || string(got.ExceptionSource) != tc.in.source {
				t.Fatalf("got %+v", got)
			}
			if !tc.hasWindow {
				if got.LocalStart != "" || got.PlannedMinutes != nil {
					t.Fatalf("a day off holds no window: %+v", got)
				}
				return
			}
			if got.LocalStart != tc.start || got.LocalEnd != tc.end || got.EndsNextDay != tc.nextDay {
				t.Fatalf("window = %s-%s next day %v", got.LocalStart, got.LocalEnd, got.EndsNextDay)
			}
			if got.PlannedMinutes == nil || *got.PlannedMinutes != tc.minutes || got.OccurrenceNo != 1 {
				t.Fatalf("minutes = %v occurrence = %d, want %d and 1", got.PlannedMinutes, got.OccurrenceNo, tc.minutes)
			}
		})
	}
}

// The exception step comes after the roster entry and before the pattern (UXBR8).
func TestPlannedWorkExceptionOrderInMemory(t *testing.T) {
	reads := officeReads()
	reads.exceptions["2027-03-10"] = dayException{id: "ex-off", kind: "DAY_OFF", source: "REQUEST"}
	reads.exceptions["2027-03-11"] = dayException{id: "ex-hours", kind: "CUSTOM_HOURS", source: "HR", localStart: "13:00", localEnd: "17:00"}
	reads.exceptions["2027-03-12"] = dayException{id: "ex-lost", kind: "DAY_OFF", source: "HR"}
	reads.entries["2027-03-12"] = []store.ListEffectiveRosterEntriesRow{{
		EntryID: "entry-1", PeriodNo: 1, HasShift: true, LocalStart: "07:00", LocalEnd: "15:00", PlannedMinutes: 480,
	}}

	off := resolveOn(t, reads, "2027-03-10") // Wednesday
	if off.Status != StatusDayOff || off.ExceptionID != "ex-off" || off.ExceptionSource != ExceptionSourceRequest {
		t.Fatalf("day off exception on a work day: %+v", off)
	}
	hours := resolveOn(t, reads, "2027-03-11") // Thursday
	if hours.Status != StatusPlanned || hours.LocalStart != "13:00" || hours.LocalEnd != "17:00" ||
		hours.ExceptionID != "ex-hours" || hours.ExceptionSource != ExceptionSourceHR {
		t.Fatalf("custom hours exception: %+v", hours)
	}
	rosterWins := resolveOn(t, reads, "2027-03-12") // Friday: the roster entry beats the exception
	if rosterWins.LocalStart != "07:00" || rosterWins.RosterEntryID != "entry-1" || rosterWins.ExceptionID != "" {
		t.Fatalf("a roster entry beats an exception: %+v", rosterWins)
	}
	plain := resolveOn(t, reads, "2027-03-09") // Tuesday: no exception, the pattern answers
	if plain.Status != StatusPlanned || plain.LocalStart != "09:00" || plain.ExceptionID != "" {
		t.Fatalf("no exception: %+v", plain)
	}
}

// A request that adds one day off must keep the day off when the calendar says WORK (the substitute hours belong
// to a weekly day off of the pattern, not to a day that an exception removed).
func TestPlannedWorkExceptionDayOffBeatsCalendarWork(t *testing.T) {
	reads := officeReads()
	reads.exceptions["2027-03-10"] = dayException{id: "ex-off", kind: "DAY_OFF", source: "REQUEST"}
	r := NewReader()
	in := calendarInput{subject: settings.Subject{EmployeeID: "emp-1"}, substituteStart: "09:00", substituteEnd: "13:00"}
	occ, err := r.resolveBase(context.Background(), reads, Answer{WorkDate: testDate("2027-03-10")}, settings.Placement{}, &in)
	if err != nil {
		t.Fatal(err)
	}
	in.days = []CalendarDay{{EntryID: "cal-work", Effect: CalendarWork}}
	occ, err = r.applyCalendar(context.Background(), nil, occ, in)
	if err != nil {
		t.Fatal(err)
	}
	if occ[0].Status != StatusDayOff || occ[0].ExceptionID != "ex-off" {
		t.Fatalf("got %+v, want DAY_OFF from the exception", occ[0])
	}
}

// rangeFixture is one FIXED pattern from Monday 09:00 to Friday 17:00 over the weeks of March 2027, held as the rows
// that the range queries return.
func rangeFixture() *rangeReads {
	var dayRows []store.ListPatternDayRowsOfVersionsRow
	for wd := int32(1); wd <= 7; wd++ {
		row := store.ListPatternDayRowsOfVersionsRow{VersionID: "v1", WeekNo: 1, Weekday: wd, PeriodNo: 1}
		if wd >= 6 {
			row.IsDayOff = true
		} else {
			row.StartLocal, row.EndLocal, row.FixedMinutes = "09:00", "17:00", 480
		}
		dayRows = append(dayRows, row)
	}
	return newRangeReads(
		nil, nil,
		[]store.ListCoveringAssignmentsRangeRow{{ID: "a1", PatternID: "p1", TargetLevel: "COMPANY", ValidFrom: pgd("2027-01-01"), ValidUntil: pgd("9999-12-31")}},
		[]store.ListPatternVersionsRangeRow{{
			ID: "v1", PatternID: "p1", PatternType: string(KindFixed), CycleWeeks: 1, CycleAnchor: pgd("2027-01-04"),
			ValidFrom: pgd("2027-01-01"), ValidUntil: pgd("9999-12-31"),
		}},
		dayRows,
	)
}

func planPart(t *testing.T, reads *rangeReads, from, to string, zone *time.Location, zoneName string, cal map[time.Time][]CalendarDay) []Day {
	t.Helper()
	p := rangePart{
		employeeID: "emp-1", from: testDate(from), to: testDate(to), zone: zone, zoneName: zoneName, calendar: cal,
		period: store.GetEmploymentPeriodRow{JoinDate: pgd("2026-01-01"), Status: "ACTIVE"},
	}
	days, err := NewReader().planDays(context.Background(), nil, reads, p)
	if err != nil {
		t.Fatalf("planDays: %v", err)
	}
	return days
}

// AC29 of overtime: Sunday is a weekly rest day and Monday is planned from 09:00. The range Sunday to Monday holds
// no window on Sunday and one window on Monday. The overtime service tests its window against these windows.
func TestPlannedWindowsSundayToMondayInMemory(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err) // time/tzdata is imported, so a failure is a real fault (s8-F1)
	}
	days := planPart(t, rangeFixture(), "2027-03-14", "2027-03-15", jakarta, "Asia/Jakarta", nil)
	if len(days) != 2 {
		t.Fatalf("got %d days, want 2", len(days))
	}
	sunday, monday := days[0], days[1]
	if sunday.Status != StatusDayOff || len(sunday.Windows) != 0 {
		t.Fatalf("Sunday: %+v", sunday)
	}
	if monday.Status != StatusPlanned || len(monday.Windows) != 1 {
		t.Fatalf("Monday: %+v", monday)
	}
	w := monday.Windows[0]
	wantStart := time.Date(2027, 3, 15, 2, 0, 0, 0, time.UTC) // 09:00 +07:00
	if w.LocalStart != "09:00" || w.LocalEnd != "17:00" || !w.StartsAt.Equal(wantStart) || !w.EndsAt.Equal(wantStart.Add(8*time.Hour)) {
		t.Fatalf("Monday window: %+v", w)
	}
}

// A shift that runs past midnight shows its end on the next date, so the day before a range start matters (BR1 of
// overtime). The window of the night shift ends after 00:00 of the next date.
func TestPlannedWindowsRangeOvernightException(t *testing.T) {
	reads := rangeFixture()
	reads.exceptions[testDate("2027-03-16")] = dayException{id: "ex-n", kind: "CUSTOM_HOURS", source: "HR", localStart: "22:00", localEnd: "06:00"}
	days := planPart(t, reads, "2027-03-16", "2027-03-16", time.UTC, "UTC", nil)
	w := days[0].Windows[0]
	if !w.EndsNextDay || !w.EndsAt.Equal(time.Date(2027, 3, 17, 6, 0, 0, 0, time.UTC)) {
		t.Fatalf("window: %+v", w)
	}
}

// Leave AC11: Monday to Friday work, calendar OFF on Wednesday 2027-01-13. A request Monday to Friday counts 4 days;
// Saturday to Sunday counts 0.
func TestCountWorkDaysCalendarOffInMemory(t *testing.T) {
	cal := map[time.Time][]CalendarDay{testDate("2027-01-13"): {{EntryID: "cal-off", Effect: CalendarOff}}}
	week := planPart(t, rangeFixture(), "2027-01-11", "2027-01-15", time.UTC, "", cal)
	if got := countWorking(week); got != 4 {
		t.Fatalf("Monday to Friday with one OFF day = %d, want 4", got)
	}
	if week[2].Status != StatusDayOff || len(week[2].CalendarEntryIDs) != 1 {
		t.Fatalf("Wednesday: %+v", week[2])
	}
	weekend := planPart(t, rangeFixture(), "2027-01-16", "2027-01-17", time.UTC, "", nil)
	if got := countWorking(weekend); got != 0 {
		t.Fatalf("Saturday to Sunday = %d, want 0", got)
	}
}

// The batch reads hold the whole range in memory: a long range needs no further read.
func TestCountWorkDaysOneMonthInMemory(t *testing.T) {
	reads := rangeFixture()
	reads.exceptions[testDate("2027-02-03")] = dayException{id: "ex-off", kind: "DAY_OFF", source: "REQUEST"}
	days := planPart(t, reads, "2027-02-01", "2027-02-28", time.UTC, "", nil)
	if len(days) != 28 {
		t.Fatalf("got %d days, want 28", len(days))
	}
	// February 2027 has 20 Monday-to-Friday dates; one is a day off by exception.
	if got := countWorking(days); got != 19 {
		t.Fatalf("work days = %d, want 19", got)
	}
	if days[2].ExceptionID != "ex-off" || days[2].ExceptionSource != ExceptionSourceRequest {
		t.Fatalf("the day carries its exception: %+v", days[2])
	}
}

func TestCheckRange(t *testing.T) {
	if err := checkRange(testDate("2027-03-02"), testDate("2027-03-01")); err == nil {
		t.Fatal("an end before the start must fail")
	}
	if err := checkRange(testDate("2027-01-01"), testDate("2029-03-01")); err == nil {
		t.Fatal("a range above the bound must fail")
	}
	if err := checkRange(testDate("2027-01-01"), testDate("2027-01-01")); err != nil {
		t.Fatalf("one date is a range: %v", err)
	}
}
