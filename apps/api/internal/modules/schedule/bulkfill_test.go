package schedule_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const keyBulkMaxPeriods = "schedule.roster.bulk_max_periods"

// intSetting seeds one integer Settings parameter at the global level.
func (e *env) intSetting(key string, value int) {
	e.t.Helper()
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
	e.exec(`DELETE FROM settings_parameters WHERE key = $1`, key)
	e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'schedule', $1, 'integer'::settings_value_type, '{}', ARRAY['global','company','location']::settings_scope_level[], now())`, key)
	e.exec(`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', to_jsonb($2::int), '2020-01-01'::date, now())`, key, value)
}

// bulkEnv is a location with the shifts I 07:00-15:00 and X 10:00-19:00 from 2027-01-01, the roster settings, a limit
// of 13 periods, a Siklus maximum of 8 weeks, and three ACTIVE employees placed at the location.
func bulkEnv(t testing.TB) (*env, []string) {
	e := newEnv(t)
	e.rosterSettings("")
	e.intSetting(keyBulkMaxPeriods, 13)
	e.intSetting(keyCycleMaxWeeks, 8)
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"), shift("X", "10:00", "19:00"))
	return e, e.members(3)
}

func (e *env) fillBase(from, until string) contract.RequestScheduleBulkFill {
	return contract.RequestScheduleBulkFill{IdempotencyKey: key(), LocationId: e.location, FromPeriodStart: date(from), UntilDate: date(until)}
}

func valueFill(in contract.RequestScheduleBulkFill, employees []string, weekdays []int, value contract.ScheduleCellValue) contract.RequestScheduleBulkFill {
	in.EmployeeIds, in.Weekdays, in.Value = &employees, &weekdays, &value
	return in
}

func shiftValue(code string) contract.ScheduleCellValue {
	return contract.ScheduleCellValue{Kind: contract.ScheduleCellKindSHIFT, ShiftCode: &code}
}

func cycleFill(in contract.RequestScheduleBulkFill, cycle string) contract.RequestScheduleBulkFill {
	in.CycleId = &cycle
	return in
}

// dry runs the request as a dry run and returns the answer.
func (e *env) dry(in contract.RequestScheduleBulkFill) (contract.ResponseScheduleBulkFill, error) {
	in.DryRun, in.IdempotencyKey = true, key()
	return e.svc.BulkFill(e.ctx, in)
}

// real runs the dry run first and then the real request with the version pairs of the dry run.
func (e *env) real(in contract.RequestScheduleBulkFill) (contract.ResponseScheduleBulkFill, error) {
	d, err := e.dry(in)
	if err != nil {
		return d, err
	}
	in.DryRun, in.ScopeVersions, in.IdempotencyKey = false, d.ScopeVersions, key()
	return e.svc.BulkFill(e.ctx, in)
}

func (e *env) mustReal(in contract.RequestScheduleBulkFill) contract.ResponseScheduleBulkFill {
	e.t.Helper()
	out, err := e.real(in)
	if err != nil {
		e.t.Fatalf("bulk fill: %v", err)
	}
	return out
}

func weekdays(days ...int) []int { return days }

func (e *env) entryCount() int { return e.count(`SELECT count(*) FROM schedule_roster_entries`) }

func (e *env) setStatus(location, start, status string, current bool) {
	e.t.Helper()
	e.exec(`UPDATE schedule_rosters SET status = $3::schedule_roster_status, is_current = $4 WHERE location_id = $1 AND period_start = $2::date`,
		location, start, status, current)
}

// forceFailureFrom makes every insert of an entry on or after the date fail with a unique violation, the forced failure
// of AC83 and AC117. The cleanup removes the trigger.
func (e *env) forceFailureFrom(day string) {
	e.t.Helper()
	e.exec(`CREATE FUNCTION sch_forced_failure() RETURNS trigger AS $$
		BEGIN IF NEW.work_date >= '` + day + `'::date THEN RAISE EXCEPTION 'forced failure' USING ERRCODE = '23505'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`)
	e.exec(`CREATE TRIGGER sch_forced_failure BEFORE INSERT ON schedule_roster_entries FOR EACH ROW EXECUTE FUNCTION sch_forced_failure()`)
	e.t.Cleanup(func() {
		e.exec(`DROP TRIGGER IF EXISTS sch_forced_failure ON schedule_roster_entries`)
		e.exec(`DROP FUNCTION IF EXISTS sch_forced_failure()`)
	})
}

// written is the number of rosters, entries, and stored bulk-fill requests: a failed fill must leave it as it was.
func (e *env) written() [3]int {
	return [3]int{
		e.count(`SELECT count(*) FROM schedule_rosters`), e.count(`SELECT count(*) FROM schedule_roster_entries`),
		e.count(`SELECT count(*) FROM schedule_requests WHERE result_type = 'bulk_fill'`),
	}
}

func (e *env) assertSame(label string, before [3]int) {
	e.t.Helper()
	if now := e.written(); now != before {
		e.t.Fatalf("%s: rosters, entries, and requests = %v, want %v", label, now, before)
	}
}

// AC75 (BR36): the dry run counts and saves nothing; the real fill creates one DRAFT per period, fills an existing
// DRAFT instead of creating a second one, and keeps the cells that the fill does not name.
func TestAC75_TheDryRunCountsAndTheFillCreatesOneDraftPerPeriod(t *testing.T) {
	e, team := bulkEnv(t)
	existing := e.mustRoster(e.location, "2027-03-15")
	e.mustSave(existing, 1, ent(team[0], "2027-03-20", ptr("X")))
	rosters := e.count(`SELECT count(*) FROM schedule_rosters`)
	in := valueFill(e.fillBase("2027-03-08", "2027-03-29"), team, weekdays(1, 2, 3, 4, 5), shiftValue("I"))

	dry, err := e.dry(in)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !dry.DryRun || dry.CellsToChange != 60 || dry.RostersToCreate != 3 || len(dry.RosterIds) != 0 || dry.ScopeVersions == nil || len(*dry.ScopeVersions) != 12 {
		t.Fatalf("dry run = %+v, want 60 cells, 3 rosters to create, no ids, 12 pairs", dry)
	}
	if e.count(`SELECT count(*) FROM schedule_rosters`) != rosters || e.entryCount() != 1 {
		t.Fatal("a dry run must write nothing")
	}

	out := e.mustReal(in)
	if out.DryRun || out.CellsToChange != 60 || out.RostersToCreate != 3 || len(out.RosterIds) != 4 || out.ScopeVersions != nil {
		t.Fatalf("real run = %+v", out)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE status = 'DRAFT' AND revision_no = 1`); n != 4 {
		t.Fatalf("DRAFT rosters = %d, want 4", n)
	}
	if n := e.entryCount(); n != 61 {
		t.Fatalf("entries = %d, want 60 filled + 1 kept", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = $1 AND work_date = '2027-03-20'`, existing); n != 1 {
		t.Fatalf("the Saturday entry of the existing DRAFT = %d, want 1: the fill must keep cells it does not name", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = $1`, existing); n != 16 {
		t.Fatalf("entries of the existing DRAFT = %d, want 15 filled + 1 kept", n)
	}
}

// AC76 (BR36): a range above the limit answers 422; a SUBMITTED period is skipped and listed; a date with attendance
// is skipped and counted; a shift code that the version lacks is skipped and counted.
func TestAC76_TheLimitAndTheSkips(t *testing.T) {
	e, team := bulkEnv(t)
	long := valueFill(e.fillBase("2027-03-08", "2027-06-07"), team, weekdays(1), shiftValue("I"))
	before := e.written()
	_, err := e.dry(long)
	wantErr(t, err, 422, "RANGE_TOO_LONG")
	_, err = e.svc.BulkFill(e.ctx, long)
	wantErr(t, err, 422, "RANGE_TOO_LONG")
	e.assertSame("too long", before)

	e.mustRoster(e.location, "2027-03-15")
	e.setStatus(e.location, "2027-03-15", "SUBMITTED", false)
	e.svc.WithAttendance(fakeAttendance{{EmployeeID: team[0], Date: date("2027-03-09").Time}: true})
	in := valueFill(e.fillBase("2027-03-08", "2027-03-22"), team, weekdays(1, 2), shiftValue("I"))
	out := e.mustReal(in)
	if len(out.SkippedPeriods) != 1 || out.SkippedPeriods[0].PeriodStart.Format(time.DateOnly) != "2027-03-15" ||
		out.SkippedPeriods[0].Status == nil || *out.SkippedPeriods[0].Status != contract.ScheduleRosterStatusSUBMITTED {
		t.Fatalf("skipped periods = %+v, want the SUBMITTED period 2027-03-15", out.SkippedPeriods)
	}
	if out.SkippedAttendance != 1 || out.CellsToChange != 11 {
		t.Fatalf("attendance skipped %d, cells %d; want 1 and 11 (3x2x2 minus the date with attendance)", out.SkippedAttendance, out.CellsToChange)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE employee_id = $1 AND work_date = '2027-03-09'`, team[0]); n != 0 {
		t.Fatal("a date with attendance must not change")
	}

	missing := e.mustReal(valueFill(e.fillBase("2027-03-22", "2027-03-22"), team[:1], weekdays(1, 2, 3), shiftValue("ZZ")))
	if missing.SkippedMissingShift != 3 || missing.CellsToChange != 0 {
		t.Fatalf("missing shift = %+v, want 3 skipped and 0 changed", missing)
	}
}

// AC77 (BR36, d4): one employee outside the board list refuses the whole request.
func TestAC77_AnEmployeeOffTheBoardRefusesTheRequest(t *testing.T) {
	e, team := bulkEnv(t)
	outsider := e.employee(e.company, e.secondLocation(), "ACTIVE")
	before := e.written()
	_, err := e.dry(valueFill(e.fillBase("2027-03-08", "2027-03-15"), append([]string{outsider}, team...), weekdays(1), shiftValue("I")))
	wantErr(t, err, 422, "EMPLOYEE_NOT_ON_BOARD")
	_, err = e.svc.BulkFill(e.ctx, valueFill(e.fillBase("2027-03-08", "2027-03-15"), append([]string{outsider}, team...), weekdays(1), shiftValue("I")))
	wantErr(t, err, 422, "EMPLOYEE_NOT_ON_BOARD")
	e.assertSame("off the board", before)
}

// AC78 (BR36, service side): a bulk fill checks the source shape and the value.
func TestAC78_TheSourceAndTheValueAreChecked(t *testing.T) {
	e, team := bulkEnv(t)
	base := e.fillBase("2027-03-08", "2027-03-08")
	cycle := e.mustCycle("Tim", 1, team, nil)
	both := cycleFill(valueFill(base, team, weekdays(1), shiftValue("I")), cycle)
	neither := base
	wfa := contract.WFA
	cases := map[string]contract.RequestScheduleBulkFill{
		"both sources":     both,
		"no source":        neither,
		"no weekday":       valueFill(base, team, weekdays(), shiftValue("I")),
		"weekday 8":        valueFill(base, team, weekdays(8), shiftValue("I")),
		"shift with mode":  valueFill(base, team, weekdays(1), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindSHIFT, ShiftCode: ptr("I"), WorkMode: &wfa}),
		"mode no mode":     valueFill(base, team, weekdays(1), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindWORKMODE}),
		"day off period 2": valueFill(base, team, weekdays(1), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindDAYOFF, PeriodNo: ptr(2)}),
		"unknown area":     valueFill(base, team, weekdays(1), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindWORKMODE, WorkMode: &wfa, WfaAreaId: ptr("00000000-0000-4000-8000-000000000000")}),
		"until before":     valueFill(e.fillBase("2027-03-15", "2027-03-08"), team, weekdays(1), shiftValue("I")),
		"start not Monday": valueFill(e.fillBase("2027-03-09", "2027-03-15"), team, weekdays(1), shiftValue("I")),
	}
	before := e.written()
	for name, in := range cases {
		if _, err := e.dry(in); err == nil {
			t.Errorf("%s: want 422, got nil", name)
		} else {
			wantErr(t, err, 422, "VALIDATION_ERROR")
		}
	}
	e.assertSame("shape", before)
}

// AC83 (BR36, d3-F2): a failure in period 3 after periods 1 and 2 were written rolls back every period, the stored
// result, and the request. The test runs on the real test database; the failure is a unique violation that a trigger
// raises on the first entry of period 3.
func TestAC83_AFailureInPeriodThreeRollsBackEveryPeriod(t *testing.T) {
	e, team := bulkEnv(t)
	in := valueFill(e.fillBase("2027-03-08", "2027-03-29"), team, weekdays(1, 2, 3, 4, 5), shiftValue("I"))
	d, err := e.dry(in)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	before := e.written()
	e.forceFailureFrom("2027-03-22")
	in.DryRun, in.ScopeVersions = false, d.ScopeVersions
	if _, err := e.svc.BulkFill(e.ctx, in); err == nil {
		t.Fatal("want the forced failure, got nil")
	}
	e.assertSame("forced failure", before)
}

// AC84 (BR36): an APPROVED period and a LOCKED period with no open revision are skipped and listed with their state;
// the first and the last period are filled.
func TestAC84_ApprovedAndLockedPeriodsAreSkippedAndListed(t *testing.T) {
	e, team := bulkEnv(t)
	e.mustRoster(e.location, "2027-03-15")
	e.mustRoster(e.location, "2027-03-22")
	e.setStatus(e.location, "2027-03-15", "APPROVED", false)
	e.setStatus(e.location, "2027-03-22", "LOCKED", true)
	out := e.mustReal(valueFill(e.fillBase("2027-03-08", "2027-03-29"), team, weekdays(1), shiftValue("I")))
	if len(out.SkippedPeriods) != 2 {
		t.Fatalf("skipped periods = %+v, want 2", out.SkippedPeriods)
	}
	states := map[string]contract.ScheduleRosterStatus{}
	for _, p := range out.SkippedPeriods {
		states[p.PeriodStart.Format(time.DateOnly)] = *p.Status
	}
	if states["2027-03-15"] != contract.ScheduleRosterStatusAPPROVED || states["2027-03-22"] != contract.ScheduleRosterStatusLOCKED {
		t.Fatalf("states = %v", states)
	}
	if n := e.entryCount(); n != 6 {
		t.Fatalf("entries = %d, want 6 (3 employees in 2 periods)", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries x JOIN schedule_rosters r ON r.id = x.roster_id WHERE r.period_start IN ('2027-03-15', '2027-03-22')`); n != 0 {
		t.Fatalf("a skipped period changed: %d entries", n)
	}
}

// BR36, BR37, BR46, BR62: the kinds of the value. A day off and "Ikut pola" clear every period of the date; a shift
// writes one period and keeps the others; a Tempat Kerja writes mode and area.
func TestBulkFillValueKinds(t *testing.T) {
	e, team := bulkEnv(t)
	area := e.areaItem("OFFICE1", true)
	wfa := contract.WFA
	week := e.fillBase("2027-03-08", "2027-03-08")
	e.mustReal(valueFill(week, team[:1], weekdays(1), shiftValue("I")))
	p2 := contract.ScheduleCellValue{Kind: contract.ScheduleCellKindSHIFT, ShiftCode: ptr("X"), PeriodNo: ptr(2)}
	_, err := e.dry(valueFill(week, team[:1], weekdays(1), p2))
	wantErr(t, err, 422, "PERIOD_OVERLAP")
	e.mustReal(valueFill(week, team[:1], weekdays(1, 2), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindWORKMODE, WorkMode: &wfa, WfaAreaId: &area}))
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_mode = 'WFA' AND wfa_area_id = $1 AND period_no = 1`, area); n != 2 {
		t.Fatalf("WFA entries with the area = %d, want 2", n)
	}
	e.mustReal(valueFill(week, team[:1], weekdays(1), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindDAYOFF}))
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE is_day_off AND work_date = '2027-03-08'`); n != 1 {
		t.Fatalf("day off = %d, want 1", n)
	}
	e.mustReal(valueFill(week, team[:1], weekdays(1), contract.ScheduleCellValue{Kind: contract.ScheduleCellKindFOLLOWPATTERN}))
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-03-08'`); n != 0 {
		t.Fatalf("entries on Monday after \"Ikut pola\" = %d, want 0", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-03-09'`); n != 1 {
		t.Fatalf("Tuesday must stay: %d", n)
	}
}

// BR32: a retry of a real fill with the same key and body returns the stored answer and writes nothing again; the same
// key with another body answers 409.
func TestBulkFillIsIdempotent(t *testing.T) {
	e, team := bulkEnv(t)
	in := valueFill(e.fillBase("2027-03-08", "2027-03-15"), team, weekdays(1), shiftValue("I"))
	d, err := e.dry(in)
	if err != nil {
		t.Fatal(err)
	}
	in.DryRun, in.ScopeVersions = false, d.ScopeVersions
	first, err := e.svc.BulkFill(e.ctx, in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	again, err := e.svc.BulkFill(e.ctx, in)
	if err != nil || len(again.RosterIds) != 2 || again.RosterIds[0] != first.RosterIds[0] || again.CellsToChange != first.CellsToChange {
		t.Fatalf("retry = %+v, %v; want the stored answer %+v", again, err, first)
	}
	if n := e.entryCount(); n != 6 {
		t.Fatalf("entries = %d, want 6", n)
	}
	in.Weekdays = &[]int{2}
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
}

// BR24, AB19: a team lead fills its own location only; another location answers 404.
func TestBulkFillOwnLocationRule(t *testing.T) {
	e, team := bulkEnv(t)
	lead := managerCtx(e.accountOf(team[0]))
	other := e.secondLocation()
	in := valueFill(e.fillBase("2027-03-08", "2027-03-08"), team[:1], weekdays(1), shiftValue("I"))
	in.LocationId, in.DryRun = other, true
	_, err := e.svc.BulkFill(lead, in)
	wantErr(t, err, 404, "NOT_FOUND")
	in.LocationId = e.location
	if _, err := e.svc.BulkFill(lead, in); err != nil {
		t.Fatalf("own location: %v", err)
	}
}

// teamCycle is the Siklus "Tim IT" of 4 members and 4 weeks, anchor 2026-12-21, and its members.
func (e *env) teamCycle() (cycle string, team []string, area string) {
	e.t.Helper()
	e.intSetting(keyBulkMaxPeriods, 13)
	e.intSetting(keyCycleMaxWeeks, 8)
	area = e.areaItem("OFFICE1", true)
	team = e.members(4)
	return e.mustCycle("Tim IT", 4, team, weeksCells(team, 4, area)), team, area
}

// AC114 is cycleDayNo (cycle_day_internal_test.go). AC115 (BR53): an empty DRAFT of 2027-01-04 to 2027-01-10 gets 24
// entries from the Siklus; Sunday has none; Wednesday is WFO, Thursday WFA with the area; each member has 3 WFO and 3
// WFA. The dry run counts 24 cells and writes nothing.
func TestAC115_TheSiklusFillsAnEmptyDraft(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, team, area := e.teamCycle()
	roster := e.mustRoster(e.location, "2027-01-04")
	in := cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle)

	dry, err := e.dry(in)
	if err != nil || dry.CellsToChange != 24 || dry.RostersToCreate != 0 {
		t.Fatalf("dry run = %+v, %v; want 24 cells and 0 rosters to create", dry, err)
	}
	if e.entryCount() != 0 {
		t.Fatal("a dry run must write nothing")
	}
	out := e.mustReal(in)
	if out.CellsToChange != 24 || len(out.RosterIds) != 1 || out.RosterIds[0] != roster {
		t.Fatalf("real run = %+v", out)
	}
	if n := e.entryCount(); n != 24 {
		t.Fatalf("entries = %d, want 24", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-10'`); n != 0 {
		t.Fatalf("Sunday entries = %d, want 0", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-06' AND work_mode = 'WFO'`); n != 4 {
		t.Fatalf("Wednesday WFO = %d, want 4", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-07' AND work_mode = 'WFA' AND wfa_area_id = $1`, area); n != 4 {
		t.Fatalf("Thursday WFA with area = %d, want 4", n)
	}
	for _, m := range team {
		wfo := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE employee_id = $1 AND work_mode = 'WFO'`, m)
		wfa := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE employee_id = $1 AND work_mode = 'WFA'`, m)
		if wfo != 3 || wfa != 3 {
			t.Fatalf("member %s has %d WFO and %d WFA, want 3 and 3", m, wfo, wfa)
		}
	}
}

// AC116 and AC137 (BR53, UX2-Q1): a calendar OFF Friday 2027-01-01 skips the 4 cells of that date and lists them with
// CALENDAR_OFF; the other 20 cells of the week are written; the cycle is not shifted: Monday 2027-01-04 holds the values
// of day number 15. A date with attendance is skipped. A member that left the board is skipped and listed; a member
// that is not ACTIVE too; the others are written.
func TestAC116_AC137_TheCalendarTheAttendanceAndTheBoardSkipCells(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, team, _ := e.teamCycle()
	e.svc.WithCalendar(fakeCalendar{"2027-01-01": {{Effect: plannedwork.CalendarOff}}})
	in := cycleFill(e.fillBase("2026-12-28", "2027-01-10"), cycle)

	out := e.mustReal(in)
	off := 0
	for _, c := range *out.SkippedCells {
		if c.Reason == contract.ScheduleBulkSkipReasonCALENDAROFF {
			off++
			if c.WorkDate == nil || c.WorkDate.Format(time.DateOnly) != "2027-01-01" {
				t.Fatalf("CALENDAR_OFF cell on %v, want 2027-01-01", c.WorkDate)
			}
		}
	}
	if off != 4 || out.CellsToChange != 44 {
		t.Fatalf("CALENDAR_OFF %d, cells %d; want 4 and 44 (20 + 24)", off, out.CellsToChange)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-01'`); n != 0 {
		t.Fatalf("entries on the holiday = %d, want 0", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries x JOIN schedule_rosters r ON r.id = x.roster_id WHERE r.period_start = '2026-12-28'`); n != 20 {
		t.Fatalf("entries of 2026-12-28 to 2027-01-03 = %d, want 20", n)
	}
	// AC137: the cells of Monday 2027-01-04 are the cells of day number 15 (a holiday does not shift the cycle).
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-04'`); n != 4 {
		t.Fatalf("Monday entries = %d, want 4", n)
	}

	// Attendance, a member that left the board (no entry, no placement), and a member that is not ACTIVE (it stays on
	// the board through its entries). The cells that the fill writes again are the ones that changed.
	e.exec(`DELETE FROM schedule_roster_entries WHERE employee_id = $1 OR (employee_id = $2 AND work_date = '2027-01-05')`, team[3], team[0])
	e.exec(`UPDATE employee_assignments SET location_id = $2 WHERE employee_id = $1`, team[3], e.secondLocation())
	e.exec(`UPDATE employees SET status = 'SUSPENDED' WHERE id = $1`, team[2])
	e.svc.WithAttendance(fakeAttendance{{EmployeeID: team[0], Date: date("2027-01-05").Time}: true})
	again := e.mustReal(cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle))
	reasons := map[contract.ScheduleBulkSkipReason]int{}
	for _, c := range *again.SkippedCells {
		reasons[c.Reason]++
	}
	if reasons[contract.ScheduleBulkSkipReasonATTENDANCEEXISTS] != 1 || reasons[contract.ScheduleBulkSkipReasonNOTONBOARD] != 1 || reasons[contract.ScheduleBulkSkipReasonNOTACTIVE] != 1 {
		t.Fatalf("skip reasons = %v, want one attendance, one NOT_ON_BOARD, one NOT_ACTIVE", reasons)
	}
	if again.SkippedAttendance != 1 {
		t.Fatalf("skipped attendance = %d, want 1", again.SkippedAttendance)
	}
}

// AC137 (BR53): only the day number 15 differs from the others, so a shifted cycle shows at once.
func TestAC137_AHolidayDoesNotShiftTheCycle(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.intSetting(keyBulkMaxPeriods, 13)
	e.intSetting(keyCycleMaxWeeks, 8)
	team := e.members(1)
	wfo, wfa := contract.WFO, contract.WFA
	cycle := e.mustCycle("Tim", 4, team, []contract.ScheduleCycleCell{
		{EmployeeId: team[0], DayNo: 1, WorkMode: &wfo}, {EmployeeId: team[0], DayNo: 15, WorkMode: &wfa}, {EmployeeId: team[0], DayNo: 14, IsDayOff: true},
	})
	e.svc.WithCalendar(fakeCalendar{"2027-01-01": {{Effect: plannedwork.CalendarOff}}})
	e.mustReal(cycleFill(e.fillBase("2026-12-28", "2027-01-10"), cycle))
	var mode string
	if err := e.pool.QueryRow(context.Background(), `SELECT work_mode::text FROM schedule_roster_entries WHERE work_date = '2027-01-04'`).Scan(&mode); err != nil || mode != "WFA" {
		t.Fatalf("Monday 2027-01-04 = %q, %v; want the WFA of day number 15", mode, err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-03'`); n != 1 {
		t.Fatalf("Sunday 2027-01-03 is day number 14 (a day off): %d entries, want 1", n)
	}
}

// AC116 (BR53): a shift code that the period lacks is skipped and counted.
func TestAC116_ASiklusShiftCodeThatThePeriodLacksIsSkipped(t *testing.T) {
	e, team := bulkEnv(t)
	cycle := e.mustCycle("Toko", 1, team[:2], []contract.ScheduleCycleCell{
		{EmployeeId: team[0], DayNo: 1, ShiftCode: ptr("I")}, {EmployeeId: team[1], DayNo: 1, ShiftCode: ptr("ZZ")},
	})
	out := e.mustReal(cycleFill(e.fillBase("2027-03-08", "2027-03-08"), cycle))
	if out.SkippedMissingShift != 1 || out.CellsToChange != 1 {
		t.Fatalf("answer = %+v, want 1 skipped and 1 changed", out)
	}
}

// AC116 and AB20 (BR53): a SUBMITTED period is skipped and listed, and its plan does not change.
func TestAB20_AGenerationOverASubmittedPeriodChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, _, _ := e.teamCycle()
	roster := e.mustRoster(e.location, "2027-01-04")
	e.setStatus(e.location, "2027-01-04", "SUBMITTED", false)
	out := e.mustReal(cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle))
	if len(out.SkippedPeriods) != 1 || out.CellsToChange != 0 || len(out.RosterIds) != 0 {
		t.Fatalf("answer = %+v, want the period skipped", out)
	}
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE roster_id = $1`, roster); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
}

// AC113 and AB19: a deactivated Siklus answers 422 CYCLE_INACTIVE; the Siklus of another location answers 404, also for
// a team lead of the own location.
func TestAB19_TheSiklusOfAnotherLocationOrAnInactiveOneIsRefused(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, team, _ := e.teamCycle()
	other := e.secondLocation()
	foreign, err := e.cycleIn(e.ctx, other, "Lokasi lain", 1, team[:1], nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.dry(cycleFill(e.fillBase("2027-01-04", "2027-01-10"), foreign))
	wantErr(t, err, 404, "NOT_FOUND")
	if err := e.svc.SetCycleActive(e.ctx, cycle, false); err != nil {
		t.Fatal(err)
	}
	_, err = e.dry(cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle))
	wantErr(t, err, 422, "CYCLE_INACTIVE")
	in := cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle)
	before := e.written()
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 422, "CYCLE_INACTIVE")
	e.assertSame("inactive", before)
}

// AC117 (BR53, BR36): the Siklus source has the range limit and rolls back every period on a failure in period 3.
func TestAC117_TheSiklusFillRollsBackEveryPeriod(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, _, _ := e.teamCycle()
	_, err := e.dry(cycleFill(e.fillBase("2027-01-04", "2027-04-05"), cycle))
	wantErr(t, err, 422, "RANGE_TOO_LONG")
	in := cycleFill(e.fillBase("2027-01-04", "2027-01-25"), cycle)
	d, err := e.dry(in)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	before := e.written()
	e.forceFailureFrom("2027-01-18")
	in.DryRun, in.ScopeVersions = false, d.ScopeVersions
	if _, err := e.svc.BulkFill(e.ctx, in); err == nil {
		t.Fatal("want the forced failure, got nil")
	}
	e.assertSame("forced failure", before)
}

// AC117 (BR36): two team leads who generate into the same DRAFT at once run one after the other under the chain lock.
// Both read the same version pairs, so the second finds them stale (409 STALE_SCOPE) and writes nothing.
func TestAC117_TwoGenerationsIntoTheSameDraftRunOneAfterTheOther(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, _, _ := e.teamCycle()
	e.mustRoster(e.location, "2027-01-04")
	in := cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle)
	d, err := e.dry(in)
	if err != nil {
		t.Fatal(err)
	}
	in.DryRun, in.ScopeVersions = false, d.ScopeVersions
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := in
			req.IdempotencyKey = key()
			_, err := e.svc.BulkFill(e.ctx, req)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	var ok, stale int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		default:
			wantErr(t, err, 409, "STALE_SCOPE")
			stale++
		}
	}
	if ok != 1 || stale != 1 || e.entryCount() != 24 {
		t.Fatalf("ok %d, stale %d, entries %d; want 1, 1, 24", ok, stale, e.entryCount())
	}
}

// AC135 (BR60, bulk fill): a request without a pair answers 422; a stale pair answers 409 STALE_SCOPE, rolls back every
// period, and writes nothing; the removal case: an entry added after the dry run on a date whose cell is absent makes the
// fill stale and is not removed.
func TestAC135_BulkFillVersionPairs(t *testing.T) {
	e, team := bulkEnv(t)
	in := valueFill(e.fillBase("2027-03-08", "2027-03-15"), team, weekdays(1), shiftValue("I"))
	d, err := e.dry(in)
	if err != nil || len(*d.ScopeVersions) != 6 {
		t.Fatalf("dry run = %+v, %v; want 6 pairs (3 employees x 2 periods)", d, err)
	}
	in.DryRun = false
	before := e.written()
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	short := (*d.ScopeVersions)[1:]
	in.ScopeVersions, in.IdempotencyKey = &short, key()
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	e.assertSame("missing pair", before)

	// A second period gets a roster and an entry after the dry run: that pair is stale and the whole request rolls back.
	roster := e.mustRoster(e.location, "2027-03-15")
	e.mustSave(roster, 1, ent(team[1], "2027-03-17", ptr("X")))
	in.ScopeVersions, in.IdempotencyKey = d.ScopeVersions, key()
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 409, "STALE_SCOPE")
	if n := e.entryCount(); n != 1 {
		t.Fatalf("entries = %d, want 1: the stale request must roll back every period", n)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE period_start = '2027-03-08'`); n != 0 {
		t.Fatal("the roster of period 1 must not exist after the rollback")
	}
}

// AC135 (BR53, removal case): the Siklus has no cell for Sunday 2027-01-10. The dry run shows no entry for the member
// on that Sunday. When another lead adds a WFO entry there, the real fill with the dry-run versions answers 409
// STALE_SCOPE and the added entry stays.
func TestAC135_TheRemovalCaseMakesTheFillStale(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, team, _ := e.teamCycle()
	roster := e.mustRoster(e.location, "2027-01-04")
	in := cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle)
	d, err := e.dry(in)
	if err != nil || len(*d.ScopeVersions) != 4 {
		t.Fatalf("dry run = %+v, %v; want 4 pairs, one for each member, also with no counted change on the Sunday", d, err)
	}
	e.mustSave(roster, 1, entMode(team[0], "2027-01-10", contract.WFO, nil, 1))
	in.DryRun, in.ScopeVersions = false, d.ScopeVersions
	_, err = e.svc.BulkFill(e.ctx, in)
	wantErr(t, err, 409, "STALE_SCOPE")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-01-10' AND employee_id = $1`, team[0]); n != 1 {
		t.Fatal("the entry that another lead added must not be removed")
	}
	if n := e.entryCount(); n != 1 {
		t.Fatalf("entries = %d, want 1: nothing else is saved", n)
	}
}

// BR53 and BR60: the Siklus source with scope_employee_ids limits the members; an id that is no member answers 422.
func TestSiklusSourceTakesAScope(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	cycle, team, _ := e.teamCycle()
	in := cycleFill(e.fillBase("2027-01-04", "2027-01-10"), cycle)
	in.ScopeEmployeeIds = &[]string{team[0], team[1]}
	out := e.mustReal(in)
	if out.CellsToChange != 12 {
		t.Fatalf("answer = %+v, want 12 cells", out)
	}
	in.ScopeEmployeeIds = &[]string{e.employee(e.company, e.location, "ACTIVE")}
	_, err := e.dry(in)
	wantErr(t, err, 422, "VALIDATION_ERROR")
}

// T80 (AC144, bulk fill): a held shared employee lock makes the real fill wait; when the clock-in commits and the port
// answers attendance, the cell is skipped (BR34) and the fill writes the rest.
func TestAC144_AHeldSharedEmployeeLockMakesTheBulkFillWait(t *testing.T) {
	e, team := bulkEnv(t)
	port := &switchAttendance{}
	e.svc.WithAttendance(port)
	in := valueFill(e.fillBase("2027-03-08", "2027-03-08"), team[:1], weekdays(1), shiftValue("I"))
	d, err := e.dry(in)
	if err != nil {
		t.Fatal(err)
	}
	in.DryRun, in.ScopeVersions = false, d.ScopeVersions

	clockIn, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = clockIn.Rollback(context.Background()) }()
	if err := plannedwork.LockEmployeeShared(context.Background(), clockIn, team[0]); err != nil {
		t.Fatal(err)
	}
	type result struct {
		out contract.ResponseScheduleBulkFill
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := e.svc.BulkFill(e.ctx, in)
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("the fill finished while the clock-in held the shared lock: %+v, %v", r.out, r.err)
	case <-time.After(300 * time.Millisecond):
	}
	port.on.Store(true)
	if err := clockIn.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil || r.out.SkippedAttendance != 1 || r.out.CellsToChange != 0 {
			t.Fatalf("answer = %+v, %v; want the cell skipped for attendance", r.out, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the fill did not finish after the clock-in committed")
	}
	if n := e.entryCount(); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
}
