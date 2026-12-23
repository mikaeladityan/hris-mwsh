package plannedwork_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// Monday 2027-03-08 is the date of the examples in the module README.
const monday = "2027-03-08"

func resolve(t *testing.T, f *fixture, employee, day string) plannedwork.Answer {
	t.Helper()
	got, err := plannedwork.NewReader().ResolveWork(context.Background(), f.db, employee, date(day))
	if err != nil {
		t.Fatalf("ResolveWork(%s): %v", day, err)
	}
	return got
}

// fixedPattern makes a FIXED pattern of company A with one open version and returns the pattern and version ids.
func fixedPattern(f *fixture, name, start, end string) (pattern, version string) {
	pattern = f.pattern(f.companyA, name, "FIXED")
	version = f.version(pattern, "FIXED", 1, "2027-01-01", "")
	f.fixedWeek(version, start, end, 45, true)
	return pattern, version
}

// AC6 (BR4): employee, location, and company assignments resolve in that order. When the nearer one ends, the next level applies.
func TestAC6_TheNearestLevelWinsAndTheNextLevelTakesOver(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pc, vc := fixedPattern(f, "PC", "08:00", "16:00")
	pl, vl := fixedPattern(f, "PL", "09:00", "17:00")
	pe, ve := fixedPattern(f, "PE", "10:00", "18:00")
	ac := f.assign(f.companyA, pc, "COMPANY", "", "2027-01-01", "")
	al := f.assign(f.companyA, pl, "LOCATION", f.locA, "2027-01-01", "2027-03-20")
	ae := f.assign(f.companyA, pe, "EMPLOYEE", emp, "2027-01-01", "2027-03-15")

	for _, c := range []struct {
		day, assignment, version, start string
	}{
		{monday, ae, ve, "10:00"},
		{"2027-03-15", al, vl, "09:00"}, // the end date of PE is exclusive
		{"2027-03-20", ac, vc, "08:00"},
	} {
		got := resolve(t, f, emp, c.day)
		if got.Status != plannedwork.StatusPlanned || got.AssignmentID != c.assignment || got.PatternVersionID != c.version || got.LocalStart != c.start {
			t.Fatalf("%s: got %+v, want assignment %s version %s start %s", c.day, got, c.assignment, c.version, c.start)
		}
		if got.Kind != plannedwork.KindFixed || got.RosterEntryID != "" {
			t.Fatalf("%s: kind = %q, entry = %q; want FIXED and no entry", c.day, got.Kind, got.RosterEntryID)
		}
	}
}

// AC6 (BR3): a cancelled assignment never applies, and a company of another tenant never applies.
func TestAC6_ACancelledAssignmentAndAnotherCompanyNeverApply(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pc, _ := fixedPattern(f, "PC", "08:00", "16:00")
	pe, _ := fixedPattern(f, "PE", "10:00", "18:00")
	f.assign(f.companyA, pc, "COMPANY", "", "2027-01-01", "")
	cancelled := f.assign(f.companyA, pe, "EMPLOYEE", emp, "2027-01-01", "")
	f.exec(`UPDATE schedule_assignments SET cancelled_at = now(), cancel_reason = 'wrong' WHERE id = $1`, cancelled)
	other := f.pattern(f.companyB, "PB", "FIXED")
	ov := f.version(other, "FIXED", 1, "2027-01-01", "")
	f.fixedWeek(ov, "05:00", "13:00", 0, false)
	f.assign(f.companyB, other, "COMPANY", "", "2027-01-01", "")

	if got := resolve(t, f, emp, monday); got.LocalStart != "08:00" {
		t.Fatalf("start = %s, want 08:00 from the company A pattern", got.LocalStart)
	}
}

// AC7 (BR4): the position assignment wins over the division assignment, and the employee type wins over the position.
// A division without its own assignment uses the nearest ancestor division.
func TestAC7_TheMoreSpecificLevelWins(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pDiv, _ := fixedPattern(f, "P-DIV", "08:00", "16:00")
	pPos, _ := fixedPattern(f, "P-POS", "09:00", "17:00")
	pType, _ := fixedPattern(f, "P-TYPE", "10:00", "18:00")
	f.assign(f.companyA, pDiv, "DIVISION", f.divChild, "2027-01-01", "")
	apos := f.assign(f.companyA, pPos, "POSITION", f.posA, "2027-01-01", "")

	if got := resolve(t, f, emp, monday); got.AssignmentID != apos || got.LocalStart != "09:00" {
		t.Fatalf("position vs division: got %+v, want the position assignment %s", got, apos)
	}
	atype := f.assign(f.companyA, pType, "EMPLOYEE_TYPE", f.typeA, "2027-01-01", "")
	if got := resolve(t, f, emp, monday); got.AssignmentID != atype || got.LocalStart != "10:00" {
		t.Fatalf("employee type vs position: got %+v, want the employee type assignment %s", got, atype)
	}
}

func TestAC7_ADivisionWithoutItsOwnAssignmentUsesTheNearestAncestor(t *testing.T) {
	f := newFixture(t)
	emp := f.employee(f.companyA, f.divGrand, f.posA, f.locA, f.typeA)
	pRoot, _ := fixedPattern(f, "P-ROOT", "08:00", "16:00")
	pChild, _ := fixedPattern(f, "P-CHILD", "09:00", "17:00")
	pLoc, _ := fixedPattern(f, "P-LOC", "10:00", "18:00")
	f.assign(f.companyA, pLoc, "LOCATION", f.locA, "2027-01-01", "")
	f.assign(f.companyA, pRoot, "DIVISION", f.divRoot, "2027-01-01", "")
	achild := f.assign(f.companyA, pChild, "DIVISION", f.divChild, "2027-01-01", "")

	// The grandchild division has no row. The parent is nearer than the root, and any division beats the location.
	if got := resolve(t, f, emp, monday); got.AssignmentID != achild || got.LocalStart != "09:00" {
		t.Fatalf("got %+v, want the parent division assignment %s", got, achild)
	}
}

// AC8 (BR4, BR6): no assignment at any level and no roster entry answers NO_ASSIGNMENT with no hours and no ids.
func TestAC8_NoAssignmentAnswersNoScheduleMatch(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusNoScheduleMatch || got.Reason != plannedwork.ReasonNoAssignment {
		t.Fatalf("status = %s, reason = %s; want NO_SCHEDULE_MATCH, NO_ASSIGNMENT", got.Status, got.Reason)
	}
	if got.LocalStart != "" || got.LocalEnd != "" || got.PlannedMinutes != nil || got.AssignmentID != "" || got.PatternVersionID != "" {
		t.Fatalf("answer holds hours or ids: %+v", got)
	}
}

func TestResolveWorkRefusesAnUnknownEmployee(t *testing.T) {
	f := newFixture(t)
	_, err := plannedwork.NewReader().ResolveWork(context.Background(), f.db, "no-such-employee", date(monday))
	if !errors.Is(err, plannedwork.ErrEmployeeNotFound) {
		t.Fatalf("err = %v, want ErrEmployeeNotFound", err)
	}
}

// AC9 (BR6), the first half: two live assignments at one target are refused by the database, below the service.
func TestAC9_TheDatabaseRefusesTwoLiveAssignmentsAtOneTarget(t *testing.T) {
	f := newFixture(t)
	p1, _ := fixedPattern(f, "P1", "08:00", "16:00")
	p2, _ := fixedPattern(f, "P2", "09:00", "17:00")
	f.assign(f.companyA, p1, "LOCATION", f.locA, "2027-01-01", "")

	_, err := f.pool.Exec(context.Background(), `INSERT INTO schedule_assignments (company_id, pattern_id, target_level, location_id, period, updated_at)
		VALUES ($1, $2, 'LOCATION', $3, daterange('2027-03-01', NULL), now())`, f.companyA, p2, f.locA)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" {
		t.Fatalf("err = %v, want an exclusion violation 23P01", err)
	}
	// A cancelled row does not count: the same insert passes once the first row is cancelled.
	f.exec(`UPDATE schedule_assignments SET cancelled_at = now(), cancel_reason = 'x'`)
	f.exec(`INSERT INTO schedule_assignments (company_id, pattern_id, target_level, location_id, period, updated_at)
		VALUES ($1, $2, 'LOCATION', $3, daterange('2027-03-01', NULL), now())`, f.companyA, p2, f.locA)
}

// AC9 (BR6), the second half: test data with two live assignments at the winning level, inserted below the
// service with the constraint dropped inside a transaction that is rolled back. The reader answers
// SCHEDULE_AMBIGUOUS and picks no pattern.
func TestAC9_TwoLiveAssignmentsAtTheWinningLevelAnswerAmbiguous(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	p1, _ := fixedPattern(f, "P1", "08:00", "16:00")
	p2, _ := fixedPattern(f, "P2", "09:00", "17:00")
	pCompany, _ := fixedPattern(f, "P-COMPANY", "10:00", "18:00")
	f.assign(f.companyA, pCompany, "COMPANY", "", "2027-01-01", "")

	tx, err := f.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	f.db = tx
	f.exec(`ALTER TABLE schedule_assignments DROP CONSTRAINT schedule_assignments_no_overlap`)
	f.assign(f.companyA, p1, "LOCATION", f.locA, "2027-01-01", "")
	f.assign(f.companyA, p2, "LOCATION", f.locA, "2027-01-01", "")

	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusScheduleAmbiguous {
		t.Fatalf("status = %s, want SCHEDULE_AMBIGUOUS", got.Status)
	}
	if got.PatternVersionID != "" || got.AssignmentID != "" || got.LocalStart != "" {
		t.Fatalf("an ambiguous answer picked a match: %+v", got)
	}
}

// AC28 (BR19): the answer holds the assignment id and the pattern version id. After a later version starts, an
// answer for an earlier date still names the version that was used, and a later date names the new one.
func TestAC28_TheAnswerNamesTheRecordsUsedAndKeepsThemAfterALaterVersion(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pattern, v1 := fixedPattern(f, "P1", "09:00", "17:00")
	a := f.assign(f.companyA, pattern, "LOCATION", f.locA, "2027-01-01", "")

	before := resolve(t, f, emp, monday)
	if before.AssignmentID != a || before.PatternVersionID != v1 {
		t.Fatalf("got %+v, want assignment %s version %s", before, a, v1)
	}

	f.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', '2027-04-01') WHERE id = $1`, v1)
	v2 := f.version(pattern, "FIXED", 2, "2027-04-01", "")
	f.fixedWeek(v2, "10:00", "18:00", 45, true)

	after := resolve(t, f, emp, monday)
	if after.AssignmentID != a || after.PatternVersionID != v1 || after.LocalStart != "09:00" {
		t.Fatalf("an earlier date changed: %+v", after)
	}
	later := resolve(t, f, emp, "2027-04-05")
	if later.PatternVersionID != v2 || later.AssignmentID != a || later.LocalStart != "10:00" {
		t.Fatalf("a later date: %+v, want version %s", later, v2)
	}
}

// AC28 (BR19): an answer from a roster entry holds the entry id, the roster id, the revision, and the version of the roster.
func TestAC28_AnEntryAnswerHoldsTheEntryRosterAndRevision(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	shiftPattern := f.pattern(f.companyA, "STORE", "SHIFT")
	version := f.version(shiftPattern, "SHIFT", 1, "2027-01-01", "")
	shift := f.shift(version, "III", "13:00", "22:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	entry := f.entry(roster, emp, monday, version, shift)

	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusPlanned || got.RosterEntryID != entry || got.RosterID != roster || got.PatternVersionID != version {
		t.Fatalf("got %+v, want entry %s roster %s version %s", got, entry, roster, version)
	}
	if got.RevisionNo == nil || *got.RevisionNo != 1 || got.ShiftCode != "III" || got.LocalStart != "13:00" || got.LocalEnd != "22:00" {
		t.Fatalf("shift fields: %+v", got)
	}
	if got.PlannedMinutes == nil || *got.PlannedMinutes != 540 || got.BreakMinutes == nil || *got.BreakMinutes != 60 || got.BreakPaid == nil || *got.BreakPaid {
		t.Fatalf("minutes and break: %+v", got)
	}
}

// AC47 (BR6): a SHIFT pattern with no APPROVED or LOCKED entry answers NO_ROSTER_ENTRY. A DRAFT entry does not count.
func TestAC47_AShiftPatternWithOnlyADraftEntryAnswersNoRosterEntry(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	shiftPattern := f.pattern(f.companyA, "STORE", "SHIFT")
	version := f.version(shiftPattern, "SHIFT", 1, "2027-01-01", "")
	shift := f.shift(version, "I", "10:00", "19:00", false, 60)
	f.assign(f.companyA, shiftPattern, "LOCATION", f.locA, "2027-01-01", "")
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "DRAFT", 1, false, "")
	f.entry(roster, emp, "2027-03-09", version, shift)

	got := resolve(t, f, emp, "2027-03-09")
	if got.Status != plannedwork.StatusNoScheduleMatch || got.Reason != plannedwork.ReasonNoRosterEntry {
		t.Fatalf("status = %s, reason = %s; want NO_SCHEDULE_MATCH, NO_ROSTER_ENTRY", got.Status, got.Reason)
	}
	if got.Kind != plannedwork.KindShift || got.PatternVersionID != version || got.AssignmentID == "" {
		t.Fatalf("the answer must name the SHIFT version and the assignment: %+v", got)
	}

	// A SUBMITTED entry is not enough either; an APPROVED one is.
	f.exec(`UPDATE schedule_rosters SET status = 'SUBMITTED' WHERE id = $1`, roster)
	if got := resolve(t, f, emp, "2027-03-09"); got.Reason != plannedwork.ReasonNoRosterEntry {
		t.Fatalf("SUBMITTED: reason = %s, want NO_ROSTER_ENTRY", got.Reason)
	}
	f.exec(`UPDATE schedule_rosters SET status = 'APPROVED' WHERE id = $1`, roster)
	if got := resolve(t, f, emp, "2027-03-09"); got.Status != plannedwork.StatusPlanned || got.LocalStart != "10:00" {
		t.Fatalf("APPROVED: got %+v, want PLANNED from 10:00", got)
	}
}

// AC48 (BR6): the assignment exists, but the only version of its pattern starts later.
func TestAC48_AnAssignmentWithNoVersionOnTheDateAnswersNoPatternVersion(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pattern := f.pattern(f.companyA, "LATE", "FIXED")
	v := f.version(pattern, "FIXED", 1, "2027-04-01", "")
	f.fixedWeek(v, "09:00", "17:00", 0, false)
	a := f.assign(f.companyA, pattern, "COMPANY", "", "2027-01-01", "")

	got := resolve(t, f, emp, "2027-03-09")
	if got.Status != plannedwork.StatusNoScheduleMatch || got.Reason != plannedwork.ReasonNoPatternVersion || got.AssignmentID != a {
		t.Fatalf("got %+v, want NO_SCHEDULE_MATCH, NO_PATTERN_VERSION, assignment %s", got, a)
	}
	if got.PatternVersionID != "" || got.LocalStart != "" {
		t.Fatalf("no version means no version id and no hours: %+v", got)
	}
	// A cancelled version does not count either.
	live := f.version(pattern, "FIXED", 2, "2027-03-01", "2027-04-01")
	f.fixedWeek(live, "09:00", "17:00", 0, false)
	f.exec(`UPDATE schedule_pattern_versions SET cancelled_at = now(), cancel_reason = 'x' WHERE id = $1`, live)
	if got := resolve(t, f, emp, "2027-03-09"); got.Reason != plannedwork.ReasonNoPatternVersion {
		t.Fatalf("cancelled version: reason = %s, want NO_PATTERN_VERSION", got.Reason)
	}
}

// BR1, BR4 (README note, flow.md): a FIXED day off answers DAY_OFF; a FLEXIBLE day answers the core hours and
// carries the start range and the kind for the later attendance module.
func TestAFixedDayOffAndAFlexibleDay(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pFixed, _ := fixedPattern(f, "FIXED", "09:00", "17:30")
	f.assign(f.companyA, pFixed, "LOCATION", f.locA, "2027-01-01", "2027-03-01")
	pFlex := f.pattern(f.companyA, "FLEX", "FLEXIBLE")
	vFlex := f.version(pFlex, "FLEXIBLE", 1, "2027-01-01", "")
	f.flexibleWeek(vFlex)
	f.assign(f.companyA, pFlex, "LOCATION", f.locA, "2027-03-01", "")

	sunday := resolve(t, f, emp, "2027-03-14")
	if sunday.Status != plannedwork.StatusDayOff || sunday.LocalStart != "" || sunday.Kind != plannedwork.KindFlexible {
		t.Fatalf("flexible Sunday: %+v, want DAY_OFF with no window", sunday)
	}
	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusPlanned || got.Kind != plannedwork.KindFlexible {
		t.Fatalf("flexible Monday: %+v", got)
	}
	if got.LocalStart != "10:00" || got.LocalEnd != "15:00" || got.EarliestStart != "07:00" || got.LatestStart != "09:00" {
		t.Fatalf("flexible window: %+v, want core 10:00-15:00 and start range 07:00-09:00", got)
	}
	if got.PlannedMinutes == nil || *got.PlannedMinutes != 480 || got.BreakMinutes == nil || *got.BreakMinutes != 30 {
		t.Fatalf("flexible minutes: %+v, want 480 planned and break 30", got)
	}

	fixedDay := resolve(t, f, emp, "2027-02-22") // a Monday under the FIXED assignment
	if fixedDay.Kind != plannedwork.KindFixed || fixedDay.LocalStart != "09:00" || fixedDay.LocalEnd != "17:30" ||
		fixedDay.PlannedMinutes == nil || *fixedDay.PlannedMinutes != 510 || fixedDay.EarliestStart != "" {
		t.Fatalf("fixed Monday: %+v", fixedDay)
	}
	if off := resolve(t, f, emp, "2027-02-28"); off.Status != plannedwork.StatusDayOff || off.Kind != plannedwork.KindFixed {
		t.Fatalf("fixed Sunday: %+v, want DAY_OFF", off)
	}
}

// BR6: more than one APPROVED or LOCKED entry for one employee and date answers SCHEDULE_AMBIGUOUS. The service
// keeps one entry per employee and date (BR12), so the test writes two chains of two locations below the service.
func TestMoreThanOneUsableEntryAnswersAmbiguous(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	shiftPattern := f.pattern(f.companyA, "STORE", "SHIFT")
	version := f.version(shiftPattern, "SHIFT", 1, "2027-01-01", "")
	shift := f.shift(version, "I", "10:00", "19:00", false, 60)
	r1 := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	r2 := f.roster(f.locA2, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(r1, emp, monday, version, shift)
	f.entry(r2, emp, monday, version, "")

	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusScheduleAmbiguous || got.LocalStart != "" || got.RosterEntryID != "" {
		t.Fatalf("got %+v, want SCHEDULE_AMBIGUOUS and no pick", got)
	}
}
