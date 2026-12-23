package plannedwork_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// workModeFixture is company A with a FIXED pattern (Monday to Saturday 08:00-16:00, Sunday off) assigned to the
// company, the Settings catalog, and an empty arrangement mapping.
func workModeFixture(t *testing.T) (*fixture, *plannedwork.Reader) {
	t.Helper()
	f := newFixture(t)
	seedSettings(t, f)
	pattern, _ := fixedPattern(f, "IT", "08:00", "16:00")
	f.assign(f.companyA, pattern, "COMPANY", "", "2027-01-01", "")
	return f, halfDayReader(fakeCalendar{})
}

// AC104 (BR46, BR47): an APPROVED work-mode entry takes its hours from the pattern day and gives the work place
// with the source ROSTER_ENTRY. A SUBMITTED entry does not count: the work place is none.
func TestAC104_AnApprovedWorkModeEntryGivesTheModeAndThePatternHours(t *testing.T) {
	f, r := workModeFixture(t)
	reffy, kujang := f.standardEmployee(), f.standardEmployee()
	approved := f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED")
	entry := f.modeEntry(approved, reffy, monday, "WFO", "", 1)
	f.modeEntry(approved, kujang, monday, "WFA", "", 1)

	got := resolveWith(t, r, f, reffy, monday)
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "08:00" || got.LocalEnd != "16:00" {
		t.Fatalf("Reffy = %+v, want PLANNED 08:00-16:00", got)
	}
	if got.WorkMode != plannedwork.WorkModeWFO || got.WorkModeSource != plannedwork.SourceRosterEntry || got.RosterEntryID != entry {
		t.Fatalf("Reffy work place = %q from %q (entry %q), want WFO from ROSTER_ENTRY (%s)", got.WorkMode, got.WorkModeSource, got.RosterEntryID, entry)
	}
	if got.AssignmentID == "" || got.PatternVersionID == "" || got.Kind != plannedwork.KindFixed {
		t.Fatalf("the hours came from the pattern, so the answer names it: %+v", got)
	}
	if k := resolveWith(t, r, f, kujang, monday); k.WorkMode != plannedwork.WorkModeWFA {
		t.Fatalf("Kujang work mode = %q, want WFA", k.WorkMode)
	}

	submitted := f.rosterNoShift(f.locA2, "2027-03-15", "2027-03-21", "SUBMITTED")
	f.modeEntry(submitted, reffy, "2027-03-16", "WFO", "", 1)
	got = resolveWith(t, r, f, reffy, "2027-03-16")
	if got.WorkMode != plannedwork.WorkModeNone || got.WorkModeSource != plannedwork.SourceNoPlace || got.RosterEntryID != "" {
		t.Fatalf("submitted entry: mode %q source %q entry %q, want none from NONE", got.WorkMode, got.WorkModeSource, got.RosterEntryID)
	}
}

// AC105 (BR47, BR48): with no entry, the work arrangement of the placement maps to a work place. The answer holds
// the item id and the Settings version.
func TestAC105_TheArrangementMapsToTheWorkPlaceWhenThereIsNoEntry(t *testing.T) {
	f, r := workModeFixture(t)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO","FULL_WFA":"ALWAYS_WFA","NO_SUCH_ITEM":"ALWAYS_WFA"}`)
	office, home := f.standardEmployee(), f.employeeWith("FULL_WFA")
	officeItem := f.workArrangement

	got := resolveWith(t, r, f, office, monday)
	if got.WorkMode != plannedwork.WorkModeWFO || got.WorkModeSource != plannedwork.SourceArrangement || got.ArrangementItemID != officeItem {
		t.Fatalf("office = %q from %q item %q, want WFO from ARRANGEMENT item %s", got.WorkMode, got.WorkModeSource, got.ArrangementItemID, officeItem)
	}
	if len(got.SettingsVersionIDs) != 1 {
		t.Fatalf("settings versions = %v, want the mapping version", got.SettingsVersionIDs)
	}
	got = resolveWith(t, r, f, home, monday)
	if got.WorkMode != plannedwork.WorkModeWFA || got.WorkModeSource != plannedwork.SourceArrangement || got.ArrangementItemID == "" {
		t.Fatalf("home = %q from %q item %q, want WFA from ARRANGEMENT", got.WorkMode, got.WorkModeSource, got.ArrangementItemID)
	}
}

// AC106 (reader side): a SCHEDULED item, and an item with no mapping, give no work place with the source NONE.
func TestAC106_AScheduledOrUnmappedArrangementGivesNoWorkPlace(t *testing.T) {
	f, r := workModeFixture(t)
	f.mapArrangements(`{"HYBRID":"SCHEDULED"}`)
	for _, code := range []string{"HYBRID", "FULL_WFO"} {
		emp := f.employeeWith(code)
		got := resolveWith(t, r, f, emp, monday)
		if got.Status != plannedwork.StatusPlanned || got.WorkMode != plannedwork.WorkModeNone || got.WorkModeSource != plannedwork.SourceNoPlace {
			t.Fatalf("%s: mode %q source %q, want none from NONE", code, got.WorkMode, got.WorkModeSource)
		}
	}
}

// AC107 (reader side): an explicit entry beats the arrangement.
func TestAC107_AnEntryBeatsTheArrangement(t *testing.T) {
	f, r := workModeFixture(t)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO"}`)
	emp := f.standardEmployee()
	f.modeEntry(f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED"), emp, "2027-03-09", "WFA", "", 1)
	got := resolveWith(t, r, f, emp, "2027-03-09")
	if got.WorkMode != plannedwork.WorkModeWFA || got.WorkModeSource != plannedwork.SourceRosterEntry {
		t.Fatalf("mode %q from %q, want WFA from ROSTER_ENTRY", got.WorkMode, got.WorkModeSource)
	}
}

// AC108 (reader side, BR49): the answer holds the id and the name of the Area WFA of the entry.
func TestAC108_TheAnswerHoldsTheAreaOfTheEntry(t *testing.T) {
	f, r := workModeFixture(t)
	f.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('wfa_area') ON CONFLICT DO NOTHING`)
	area := f.item("wfa_area", "NEAR_O1")
	emp := f.standardEmployee()
	f.modeEntry(f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED"), emp, "2027-03-11", "WFA", area, 1)
	got := resolveWith(t, r, f, emp, "2027-03-11")
	if got.WorkMode != plannedwork.WorkModeWFA || got.WfaAreaID != area || got.WfaAreaName != "NEAR_O1" {
		t.Fatalf("answer = %q area %q %q, want WFA with the area %s", got.WorkMode, got.WfaAreaID, got.WfaAreaName, area)
	}
}

// AC109 (reader side, BR46): a work-mode entry on a date whose pattern is SHIFT has no hours.
func TestAC109_AWorkModeEntryOnAShiftPatternHasNoHours(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	storeShiftPattern(f)
	r := halfDayReader(fakeCalendar{})
	emp := f.standardEmployee()
	f.modeEntry(f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED"), emp, "2027-03-09", "WFO", "", 1)
	got := resolveWith(t, r, f, emp, "2027-03-09")
	if got.Status != plannedwork.StatusNoScheduleMatch || got.Reason != plannedwork.ReasonNoHoursForMode || got.WorkMode != plannedwork.WorkModeNone {
		t.Fatalf("answer = %s %s mode %q, want NO_SCHEDULE_MATCH NO_HOURS_FOR_MODE with no mode", got.Status, got.Reason, got.WorkMode)
	}
}

// AC110 (BR46): a work-mode entry on a pattern day off answers DAY_OFF with no mode.
func TestAC110_AWorkModeEntryOnAPatternDayOffIsADayOff(t *testing.T) {
	f, r := workModeFixture(t)
	emp := f.standardEmployee()
	f.modeEntry(f.rosterNoShift(f.locA, "2027-03-08", "2027-03-14", "APPROVED"), emp, "2027-03-14", "WFO", "", 1)
	got := resolveWith(t, r, f, emp, "2027-03-14")
	if got.Status != plannedwork.StatusDayOff || got.WorkMode != plannedwork.WorkModeNone || got.WorkModeSource != plannedwork.SourceNone {
		t.Fatalf("answer = %s mode %q source %q, want DAY_OFF with no mode", got.Status, got.WorkMode, got.WorkModeSource)
	}
}

// AB18 (BR47): the reader writes nothing. It runs in a read-only transaction.
func TestAB18_TheReaderRunsInAReadOnlyTransaction(t *testing.T) {
	f, r := workModeFixture(t)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO"}`)
	emp := f.standardEmployee()
	f.modeEntry(f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED"), emp, monday, "WFA", "", 1)
	tx, err := f.pool.BeginTx(context.Background(), pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	got, err := r.ResolveWork(context.Background(), tx, emp, date(monday))
	if err != nil {
		t.Fatalf("ResolveWork in a read-only transaction: %v", err)
	}
	if got.WorkMode != plannedwork.WorkModeWFA {
		t.Fatalf("mode = %q, want the stored WFA", got.WorkMode)
	}
}

// AC149 (BR62, BR10, BR19): a Monday of two periods answers two occurrences; a work-mode entry of period 2 gives that
// period its mode only; a HALF day cuts each period; an OFF day is one DAY_OFF.
func TestAC149_ASplitDayAnswersOneOccurrenceForEachPeriod(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	f.mapArrangements(`{"FULL_WFO":"ALWAYS_WFO"}`)
	pattern := f.pattern(f.companyA, "SPLIT", "FIXED")
	version := f.version(pattern, "FIXED", 1, "2027-01-01", "")
	f.splitDay(version, 1, 1, "07:00", "11:00", 0)
	f.splitDay(version, 1, 2, "17:00", "21:00", 30)
	f.assign(f.companyA, pattern, "COMPANY", "", "2027-01-01", "")
	emp, other := f.standardEmployee(), f.standardEmployee()

	got := resolveWith(t, halfDayReader(fakeCalendar{}), f, emp, monday)
	if got.Status != plannedwork.StatusPlanned || len(got.Occurrences) != 2 {
		t.Fatalf("answer = %s with %d occurrences, want PLANNED with 2", got.Status, len(got.Occurrences))
	}
	first, second := got.Occurrences[0], got.Occurrences[1]
	if first.OccurrenceNo != 1 || first.LocalStart != "07:00" || first.LocalEnd != "11:00" || *first.BreakMinutes != 0 {
		t.Fatalf("occurrence 1 = %+v", first)
	}
	if second.OccurrenceNo != 2 || second.LocalStart != "17:00" || second.LocalEnd != "21:00" || *second.BreakMinutes != 30 {
		t.Fatalf("occurrence 2 = %+v", second)
	}
	if first.StartsAt.IsZero() || second.StartsAt.IsZero() || !second.StartsAt.After(first.EndsAt) {
		t.Fatalf("each occurrence has its own UTC instants: %v-%v and %v-%v", first.StartsAt, first.EndsAt, second.StartsAt, second.EndsAt)
	}
	if got.LocalStart != first.LocalStart || got.OccurrenceNo != 1 {
		t.Fatalf("the answer must equal the first occurrence: %+v", got)
	}

	// An OFF day is one DAY_OFF answer for the employee with no entry.
	off := resolveWith(t, halfDayReader(fakeCalendar{monday: {{EntryID: "cal-off", Effect: plannedwork.CalendarOff}}}), f, other, monday)
	if off.Status != plannedwork.StatusDayOff || len(off.Occurrences) != 0 {
		t.Fatalf("OFF = %s with %d occurrences, want one DAY_OFF", off.Status, len(off.Occurrences))
	}

	// A WFA entry of period 2 only: period 2 is WFA from the entry, period 1 follows the arrangement (WFO).
	f.modeEntry(f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED"), emp, monday, "WFA", "", 2)
	got = resolveWith(t, halfDayReader(fakeCalendar{}), f, emp, monday)
	if len(got.Occurrences) != 2 || got.Occurrences[0].WorkMode != plannedwork.WorkModeWFO || got.Occurrences[0].WorkModeSource != plannedwork.SourceArrangement ||
		got.Occurrences[1].WorkMode != plannedwork.WorkModeWFA || got.Occurrences[1].WorkModeSource != plannedwork.SourceRosterEntry {
		t.Fatalf("occurrences = %+v", got.Occurrences)
	}

	half := func(until string) plannedwork.Answer {
		return resolveWith(t, halfDayReader(fakeCalendar{monday: {{EntryID: "cal-half", Effect: plannedwork.CalendarHalf, WorkUntil: until}}}), f, other, monday)
	}
	if h := half("09:00"); len(h.Occurrences) != 1 || h.LocalStart != "07:00" || h.LocalEnd != "09:00" {
		t.Fatalf("HALF until 09:00 = %+v, want one occurrence 07:00-09:00", h)
	}
	if h := half("06:00"); h.Status != plannedwork.StatusDayOff || h.Reason != plannedwork.ReasonHalfDayNoOverlap {
		t.Fatalf("HALF until 06:00 = %s %s, want DAY_OFF HALF_DAY_NO_OVERLAP", h.Status, h.Reason)
	}
}

// BR62 (finding q39-F1): a day off is the only entry of its date. The database does not refuse a day off of period 1
// next to an entry of period 2, so the reader answers SCHEDULE_AMBIGUOUS and never lets the row order decide.
func TestADayOffNextToAnotherEntryAnswersAmbiguous(t *testing.T) {
	f := newFixture(t)
	seedSettings(t, f)
	pattern, _ := fixedPattern(f, "ONE", "08:00", "16:00")
	f.assign(f.companyA, pattern, "COMPANY", "", "2027-01-01", "")
	emp := f.standardEmployee()
	roster := f.rosterNoShift(f.locA, monday, "2027-03-14", "APPROVED")
	f.exec(`INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, period_no, is_day_off, updated_at)
		VALUES ($1, $2, $3::date, 1, true, now())`, roster, emp, monday)
	f.modeEntry(roster, emp, monday, "WFO", "", 2)

	if got := resolveWith(t, halfDayReader(fakeCalendar{}), f, emp, monday); got.Status != plannedwork.StatusScheduleAmbiguous {
		t.Fatalf("answer = %s, want SCHEDULE_AMBIGUOUS", got.Status)
	}
}
