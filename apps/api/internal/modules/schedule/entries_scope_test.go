package schedule_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

func emptyVersion() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}

func (e *env) versionOf(roster string, ids ...string) map[string]string {
	e.t.Helper()
	got, err := e.svc.EmployeeVersions(e.ctx, roster, ids)
	if err != nil {
		e.t.Fatalf("employee versions: %v", err)
	}
	return got
}

// scopedSave saves the entries for the employees in view with the versions that the client read.
func (e *env) scopedSave(roster string, k string, versions map[string]string, entries ...contract.ScheduleEntryInput) (contract.ResponseScheduleEntriesSaved, error) {
	ids := make([]contract.Guid, 0, len(versions))
	pairs := make([]contract.ScheduleScopeEmployeeVersion, 0, len(versions))
	for id, v := range versions {
		ids = append(ids, id)
		pairs = append(pairs, contract.ScheduleScopeEmployeeVersion{EmployeeId: id, Version: v})
	}
	slices.Sort(ids)
	return e.svc.SaveEntries(e.ctx, roster, contract.RequestScheduleEntriesSave{
		IdempotencyKey: k, RowVersion: 1, Entries: entries, ScopeEmployeeIds: &ids, ScopeVersions: &pairs,
	})
}

// AC134 (BR60): an entry for an employee outside the scope answers 422 OUT_OF_SCOPE; a scope id that is not on the board
// answers 422 EMPLOYEE_NOT_ON_BOARD; a scope without a version for each employee answers 422 VALIDATION_ERROR. Nothing
// is saved in any case.
func TestAC134_AScopedSaveRefusesEntriesOutsideTheScope(t *testing.T) {
	e, roster, a := rosterEnv(t)
	b := e.employee(e.company, e.location, "ACTIVE")
	_, err := e.scopedSave(roster, key(), map[string]string{a: emptyVersion()}, ent(b, "2027-03-09", ptr("I")))
	wantErr(t, err, 422, "OUT_OF_SCOPE")
	_, err = e.scopedSave(roster, key(), map[string]string{"00000000-0000-4000-8000-000000000009": emptyVersion()})
	wantErr(t, err, 422, "EMPLOYEE_NOT_ON_BOARD")
	ids := []contract.Guid{a, b}
	_, err = e.svc.SaveEntries(e.ctx, roster, contract.RequestScheduleEntriesSave{
		IdempotencyKey: key(), RowVersion: 1, ScopeEmployeeIds: &ids,
		ScopeVersions: &[]contract.ScheduleScopeEmployeeVersion{{EmployeeId: a, Version: emptyVersion()}},
	})
	wantErr(t, err, 422, "VALIDATION_ERROR")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
}

// AC135 and AB23 (BR60): two disjoint scopes both succeed and the other rows stay; a stale employee version answers 409
// STALE_SCOPE and saves nothing; the same employee in a second save is refused; a save with no scope and an old row
// version answers 409 STALE_VERSION; a retry with the same key replays the stored result.
func TestAC135_DisjointScopesBothSucceedAndAStaleVersionIsRefused(t *testing.T) {
	e, roster, a := rosterEnv(t)
	b := e.employee(e.company, e.location, "ACTIVE")
	read := e.versionOf(roster, a, b) // the board of lead A, B, and C at row version 1

	keyA := key()
	first, err := e.scopedSave(roster, keyA, map[string]string{a: read[a]}, ent(a, "2027-03-09", ptr("I")))
	if err != nil {
		t.Fatalf("lead A: %v", err)
	}
	second, err := e.scopedSave(roster, key(), map[string]string{b: read[b]}, ent(b, "2027-03-09", ptr("X")))
	if err != nil {
		t.Fatalf("lead B: %v", err)
	}
	if second.RowVersion != 3 || first.RowVersion != 2 {
		t.Fatalf("row versions = %d and %d, want 2 and 3", first.RowVersion, second.RowVersion)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 2 {
		t.Fatalf("entries = %d, want both sets (2)", n)
	}

	// Lead C read the board before lead A saved: the version of A is stale, and nothing changes.
	_, err = e.scopedSave(roster, key(), map[string]string{a: read[a]}, ent(a, "2027-03-10", ptr("III")))
	wantErr(t, err, 409, "STALE_SCOPE")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-03-10'`); n != 0 {
		t.Fatalf("a stale scoped save wrote %d rows", n)
	}
	// A save with no scope and the old row version.
	_, err = e.save(roster, 1, ent(a, "2027-03-09", ptr("I")))
	wantErr(t, err, 409, "STALE_VERSION")
	// A retry of lead A with the same key returns the stored result and writes nothing.
	replay, err := e.scopedSave(roster, keyA, map[string]string{a: read[a]}, ent(a, "2027-03-09", ptr("I")))
	// The replay answers the current row version (3, after lead B), as AC64 does; it writes nothing.
	if err != nil || replay.RowVersion != second.RowVersion {
		t.Fatalf("replay = %+v, %v; want the current row version %d", replay, err, second.RowVersion)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 2 {
		t.Fatalf("the replay changed the entries: %d rows, want 2", n)
	}
}

// AC135 (version): a change of only wfa_area_id changes the version; a rewrite of equal values does not.
func TestAC135_TheVersionCoversEveryStoredValue(t *testing.T) {
	e, roster, a := rosterEnv(t)
	one, two := e.areaItem("AREA_ONE", true), e.areaItem("AREA_TWO", true)
	wfa := contract.WFA
	v0 := e.versionOf(roster, a)[a]
	if v0 != emptyVersion() {
		t.Fatalf("empty version = %s, want the hash of the empty string", v0)
	}
	if _, err := e.scopedSave(roster, key(), map[string]string{a: v0}, entMode(a, "2027-03-09", wfa, &one, 1)); err != nil {
		t.Fatal(err)
	}
	v1 := e.versionOf(roster, a)[a]
	if _, err := e.scopedSave(roster, key(), map[string]string{a: v1}, entMode(a, "2027-03-09", wfa, &one, 1)); err != nil {
		t.Fatal(err)
	}
	if v2 := e.versionOf(roster, a)[a]; v2 != v1 || v1 == v0 {
		t.Fatalf("versions v0=%s v1=%s v2=%s; a rewrite of equal values must keep v1 and v1 must differ from v0", v0, v1, v2)
	}
	if _, err := e.scopedSave(roster, key(), map[string]string{a: v1}, entMode(a, "2027-03-09", wfa, &two, 1)); err != nil {
		t.Fatal(err)
	}
	if v3 := e.versionOf(roster, a)[a]; v3 == v1 {
		t.Fatal("a change of only the area must change the version")
	}
}

// BR60: a test fails for a column of schedule_roster_entries that is neither hashed nor excluded.
func TestEveryEntryColumnIsHashedOrExcluded(t *testing.T) {
	e := newEnv(t)
	rows, err := e.pool.Query(context.Background(), `SELECT column_name FROM information_schema.columns WHERE table_name = 'schedule_roster_entries'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	known := append(slices.Clone(schedule.HashedEntryColumns), schedule.ExcludedEntryColumns...)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(known, name) {
			t.Errorf("column %s is neither in the employee version nor in the excluded list (data.md → Employee version)", name)
		}
	}
}

// fakeCalendar answers the entries of a date for EMPTY_WORK_MODE.
type fakeCalendar map[string][]plannedwork.CalendarDay

func (c fakeCalendar) DayEntries(_ context.Context, _ plannedwork.DBTX, _, _ string, day time.Time) ([]plannedwork.CalendarDay, error) {
	return c[day.Format(time.DateOnly)], nil
}

// scheduledEnv is a roster of the week of 2027-03-08 and an employee with a FIXED pattern (Monday to Saturday) whose
// Mode Kerja item maps to the word.
func scheduledEnv(t testing.TB, word string) (*env, string, string) {
	e, roster, _ := rosterEnv(t)
	e.exec(`UPDATE settings_parameter_versions SET value = jsonb_build_object('FULL_WFO', $1::text) WHERE parameter_key = $2`, word, keyWorkModeMap)
	emp := e.employee(e.company, e.location, "ACTIVE")
	pattern, err := e.createFixed("Tim IT", cycleDays("13:00"), nil, nil)
	if err != nil {
		t.Fatalf("fixed pattern: %v", err)
	}
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', NULL) WHERE pattern_id = $1`, pattern)
	target := emp
	assignment, err := e.assign(pattern, "EMPLOYEE", &target, "2027-04-01", nil)
	if err != nil {
		t.Fatalf("assign: %v", err)
	}
	e.exec(`UPDATE schedule_assignments SET period = daterange('2027-01-01', NULL) WHERE id = $1`, assignment)
	return e, roster, emp
}

// AC106 and AC137 (BR51): an employee mapped SCHEDULED with no Tempat Kerja gets one EMPTY_WORK_MODE warning for each
// planned date; a filled cell, a day off, and a calendar OFF date give none.
func TestAC106_AScheduledEmployeeWithAnEmptyCellGetsAWarning(t *testing.T) {
	e, roster, emp := scheduledEnv(t, "SCHEDULED")
	e.svc.WithCalendar(fakeCalendar{"2027-03-10": {{EntryID: "cal-off", Effect: plannedwork.CalendarOff}}})
	out := e.mustSave(roster, 1, entMode(emp, "2027-03-08", contract.WFO, nil, 1))
	var days []string
	for _, f := range rules(out.Findings, contract.EMPTYWORKMODE) {
		if f.EmployeeId == emp && f.Severity == contract.WARN {
			days = append(days, f.WorkDate.Time.Format(time.DateOnly))
		}
	}
	slices.Sort(days)
	// Monday is filled, Wednesday is a holiday, Sunday is a day off of the pattern: Tuesday, Thursday, Friday, Saturday.
	want := []string{"2027-03-09", "2027-03-11", "2027-03-12", "2027-03-13"}
	if !slices.Equal(days, want) {
		t.Fatalf("EMPTY_WORK_MODE on %v, want %v", days, want)
	}
}

// AC107 (BR51): a WFA entry for an employee mapped ALWAYS_WFO gives MODE_ARRANGEMENT_MISMATCH; submit without a reason
// answers 422 WARN_REASON_REQUIRED and passes with one.
func TestAC107_AMismatchNeedsAReasonAtSubmit(t *testing.T) {
	e, roster, emp := scheduledEnv(t, "ALWAYS_WFO")
	e.quietAll()
	out := e.mustSave(roster, 1, entMode(emp, "2027-03-08", contract.WFA, nil, 1))
	if got := rules(out.Findings, contract.MODEARRANGEMENTMISMATCH); len(got) != 1 || got[0].Severity != contract.WARN {
		t.Fatalf("MODE_ARRANGEMENT_MISMATCH = %+v, want one WARN", got)
	}
	_, err := e.submit(roster, out.RowVersion)
	wantErr(t, err, 422, "WARN_REASON_REQUIRED")
	if _, err := e.submit(roster, out.RowVersion, contract.ScheduleWarnReason{RuleCode: contract.MODEARRANGEMENTMISMATCH, Reason: "Tugas luar kantor"}); err != nil {
		t.Fatalf("submit with a reason: %v", err)
	}
}
