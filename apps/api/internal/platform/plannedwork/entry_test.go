package plannedwork_test

import (
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// AC10 (BR5): an APPROVED entry beats the FIXED pattern. A SUBMITTED entry for the same date does not change the answer.
func TestAC10_AnApprovedEntryBeatsThePatternAndASubmittedOneDoesNot(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pFixed, _ := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pFixed, "LOCATION", f.locA, "2027-01-01", "")
	shiftPattern := f.pattern(f.companyA, "STORE", "SHIFT")
	version := f.version(shiftPattern, "SHIFT", 1, "2027-01-01", "")
	shift := f.shift(version, "III", "13:00", "22:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "SUBMITTED", 1, false, "")
	entry := f.entry(roster, emp, monday, version, shift)

	if got := resolve(t, f, emp, monday); got.LocalStart != "09:00" || got.RosterEntryID != "" {
		t.Fatalf("SUBMITTED: got %+v, want the FIXED window 09:00 and no entry", got)
	}
	f.exec(`UPDATE schedule_rosters SET status = 'APPROVED' WHERE id = $1`, roster)
	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "13:00" || got.LocalEnd != "22:00" || got.RosterEntryID != entry {
		t.Fatalf("APPROVED: got %+v, want 13:00-22:00 from entry %s", got, entry)
	}
}

// AC11 (BR7): a cross-midnight shift is one occurrence on its start date, in the zone of the location, with UTC instants.
func TestAC11_ACrossMidnightShiftKeepsItsStartDateAndHasUTCInstants(t *testing.T) {
	f := newFixture(t)
	f.exec(`UPDATE locations SET time_zone = 'Asia/Makassar' WHERE id = $1`, f.locA)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "N", "22:00", "06:00", true, 0)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, monday, version, shift)

	got := resolve(t, f, emp, monday)
	if got.WorkDate.Format(time.DateOnly) != monday || got.TimeZone != "Asia/Makassar" {
		t.Fatalf("work date = %s, zone = %s", got.WorkDate.Format(time.DateOnly), got.TimeZone)
	}
	if got.LocalStart != "22:00" || got.LocalEnd != "06:00" || !got.EndsNextDay {
		t.Fatalf("local window = %s-%s next day %v, want 22:00-06:00 next day", got.LocalStart, got.LocalEnd, got.EndsNextDay)
	}
	wantStart := time.Date(2027, 3, 8, 14, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2027, 3, 8, 22, 0, 0, 0, time.UTC)
	if !got.StartsAt.Equal(wantStart) || !got.EndsAt.Equal(wantEnd) {
		t.Fatalf("instants = %s to %s, want %s to %s", got.StartsAt, got.EndsAt, wantStart, wantEnd)
	}
	if got.PlannedMinutes == nil || *got.PlannedMinutes != 480 {
		t.Fatalf("planned minutes = %v, want 480", got.PlannedMinutes)
	}
}

// AC57 (BR11, reader side): the new week has no entry where the copy skipped a code that its SHIFT version lacks.
// The reader answers NO_ROSTER_ENTRY for that date and PLANNED for the date whose code was copied.
func TestAC57_ADateWithNoCopiedEntryAnswersNoRosterEntry(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shiftI := f.shift(version, "I", "10:00", "19:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, monday, version, shiftI) // copied
	// 2027-03-09 was "III" in the previous week; the new version has no "III", so the copy left it empty.

	if got := resolve(t, f, emp, monday); got.Status != plannedwork.StatusPlanned || got.ShiftCode != "I" {
		t.Fatalf("copied date: %+v, want PLANNED with shift I", got)
	}
	if got := resolve(t, f, emp, "2027-03-09"); got.Reason != plannedwork.ReasonNoRosterEntry {
		t.Fatalf("skipped date: %+v, want NO_ROSTER_ENTRY", got)
	}
}

// AC67 (BR5, BR33, reader side): a chain whose revision 1 is APPROVED is read from revision 1. After revision 1
// is LOCKED and current, an APPROVED revision 2 is ignored until it locks; then revision 2 is the only answer.
func TestAC67_TheReaderFollowsTheCurrentRevisionOfAChain(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shiftI := f.shift(version, "I", "10:00", "19:00", false, 60)
	shiftII := f.shift(version, "II", "11:00", "20:00", false, 60)
	r1 := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	e1 := f.entry(r1, emp, monday, version, shiftI)

	if got := resolve(t, f, emp, monday); got.RosterEntryID != e1 || got.LocalStart != "10:00" {
		t.Fatalf("APPROVED revision 1 with no current row: %+v, want entry %s", got, e1)
	}

	f.exec(`UPDATE schedule_rosters SET status = 'LOCKED', is_current = true WHERE id = $1`, r1)
	if got := resolve(t, f, emp, monday); got.RosterEntryID != e1 || got.RevisionNo == nil || *got.RevisionNo != 1 {
		t.Fatalf("LOCKED current revision 1: %+v", got)
	}

	r2 := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 2, false, r1)
	e2 := f.entry(r2, emp, monday, version, shiftII)
	if got := resolve(t, f, emp, monday); got.RosterEntryID != e1 {
		t.Fatalf("APPROVED revision 2 beside a current LOCKED revision 1: %+v, want entry %s", got, e1)
	}

	f.exec(`UPDATE schedule_rosters SET is_current = false WHERE id = $1`, r1)
	f.exec(`UPDATE schedule_rosters SET status = 'LOCKED', is_current = true WHERE id = $1`, r2)
	got := resolve(t, f, emp, monday)
	if got.RosterEntryID != e2 || got.LocalStart != "11:00" || got.RevisionNo == nil || *got.RevisionNo != 2 {
		t.Fatalf("LOCKED current revision 2: %+v, want entry %s", got, e2)
	}
}

// AC78 (BR37, reader side): a cell "Ikut pola" has no entry, so the reader answers the pattern window.
func TestAC78_ACellWithNoEntryFollowsThePattern(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pFixed, _ := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pFixed, "LOCATION", f.locA, "2027-01-01", "")
	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "09:00" || got.RosterEntryID != "" {
		t.Fatalf("got %+v, want the pattern window and no entry", got)
	}
}
