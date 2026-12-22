package schedule_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

func entP(employee, day string, code *string, period int) contract.ScheduleEntryInput {
	in := ent(employee, day, code)
	in.PeriodNo = &period
	return in
}

func entMode(employee, day string, mode contract.ScheduleWorkMode, area *string, period int) contract.ScheduleEntryInput {
	in := contract.ScheduleEntryInput{EmployeeId: employee, WorkDate: date(day), WorkMode: &mode, WfaAreaId: area}
	in.PeriodNo = &period
	return in
}

// areaItem inserts an Area WFA item (BR49).
func (e *env) areaItem(code string, active bool) string {
	e.t.Helper()
	e.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('wfa_area') ON CONFLICT DO NOTHING`)
	return e.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('wfa_area', $1, $1, $2, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = $2 RETURNING id`, code, active)
}

// splitEnv is a roster of the week of 2027-03-08 with the shifts P 07:00-11:00, S 17:00-21:00, X 10:00-14:00, and
// Y 11:00-14:00 (split shifts, BR62).
func splitEnv(t testing.TB) (*env, string, string) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("P", "07:00", "11:00"), shift("S", "17:00", "21:00"), shift("X", "10:00", "14:00"), shift("Y", "11:00", "14:00"))
	return e, e.mustRoster(e.location, "2027-03-08"), e.employee(e.company, e.location, "ACTIVE")
}

// AC103 (BR46, BR49): a shift with a mode, and a WFO with an area, answer 422 VALIDATION_ERROR and save nothing; a WFA
// with an area, a shift alone, and a day off alone pass. A raw row that breaks the exactly-one rule fails at the
// database (23514).
func TestAC103_AnEntryHoldsExactlyOneValue(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	area := e.areaItem("NEAR_O1", true)
	wfa, wfo := contract.WFA, contract.WFO
	both := ent(emp, "2027-03-09", ptr("I"))
	both.WorkMode = &wfa
	_, err := e.save(roster, 1, both)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	wfoArea := ent(emp, "2027-03-09", nil)
	wfoArea.WorkMode, wfoArea.WfaAreaId = &wfo, &area
	_, err = e.save(roster, 1, wfoArea)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 0 {
		t.Fatalf("entries = %d, want 0", n)
	}
	out := e.mustSave(roster, 1, entMode(emp, "2027-03-09", wfa, &area, 1), ent(emp, "2027-03-10", ptr("I")), ent(emp, "2027-03-11", nil))
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries`); n != 3 || out.RowVersion != 2 {
		t.Fatalf("entries = %d, row version = %d, want 3 and 2", n, out.RowVersion)
	}
	_, err = e.pool.Exec(context.Background(), `INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, is_day_off, updated_at)
		VALUES ($1, $2, '2027-03-12', false, now())`, roster, emp)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" {
		t.Fatalf("raw row with no value: err = %v, want 23514", err)
	}
}

// AC108 and AB21 (BR49): an inactive item and an item of another list kind answer 422 for a new entry; an old entry
// keeps its inactive item.
func TestAC108_TheAreaMustBeAnActiveWfaAreaItem(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	wfa := contract.WFA
	active, inactive := e.areaItem("NEAR_O1", true), e.areaItem("OLD_AREA", true)
	other := e.str(`SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)
	out := e.mustSave(roster, 1, entMode(emp, "2027-03-09", wfa, &inactive, 1))
	e.exec(`UPDATE reference_list_items SET active = false WHERE id = $1`, inactive)
	_, err := e.save(roster, out.RowVersion, entMode(emp, "2027-03-10", wfa, &inactive, 1))
	wantErr(t, err, 422, "VALIDATION_ERROR")
	_, err = e.save(roster, out.RowVersion, entMode(emp, "2027-03-10", wfa, &other, 1))
	wantErr(t, err, 422, "VALIDATION_ERROR")
	// The old entry keeps the inactive item when the same body is saved again.
	out = e.mustSave(roster, out.RowVersion, entMode(emp, "2027-03-09", wfa, &inactive, 1), entMode(emp, "2027-03-11", wfa, &active, 1))
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE wfa_area_id IS NOT NULL`); n != 2 {
		t.Fatalf("entries with an area = %d, want 2", n)
	}
}

// BR50: a roster of a location with no shift list takes day offs and work modes; a shift entry answers NO_SHIFT_LIST.
func TestShiftEntryOnARosterWithNoShiftListAnswersNoShiftList(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	roster := e.mustRoster(e.location, "2027-03-08")
	emp := e.employee(e.company, e.location, "ACTIVE")
	_, err := e.save(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	wantErr(t, err, 422, "NO_SHIFT_LIST")
	e.mustSave(roster, 1, entMode(emp, "2027-03-09", contract.WFO, nil, 1), ent(emp, "2027-03-10", nil))
}

// AC109 (BR46, BR51): a work-mode entry on a date whose pattern is SHIFT saves, and the board shows the BLOCK finding
// MODE_WITHOUT_HOURS. A WFO entry on a roster with a shift pattern is the case.
func TestAC109_AModeWithoutHoursIsABlockFinding(t *testing.T) {
	e, roster, emp := rosterEnv(t)
	out := e.mustSave(roster, 1, entMode(emp, "2027-03-09", contract.WFO, nil, 1))
	got := rules(out.Findings, contract.MODEWITHOUTHOURS)
	if len(got) != 1 || got[0].Severity != contract.BLOCK {
		t.Fatalf("MODE_WITHOUT_HOURS = %+v, want one BLOCK", got)
	}
}

// AC147 and AC148 (BR62): two periods of one date are stored with their numbers; an overlap answers PERIOD_OVERLAP; a
// fourth period, a gap in the numbers, a repeated period, and a day off with a period each answer 422.
func TestAC147AndAC148_SplitPeriodsOfOneDate(t *testing.T) {
	e, roster, emp := splitEnv(t)
	out := e.mustSave(roster, 1, entP(emp, "2027-03-09", ptr("P"), 1), entP(emp, "2027-03-09", ptr("S"), 2))
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-03-09' AND period_no IN (1, 2)`); n != 2 {
		t.Fatalf("stored periods = %d, want 2", n)
	}
	// 07:00-11:00 and 11:00-14:00 touch but do not overlap.
	out = e.mustSave(roster, out.RowVersion, entP(emp, "2027-03-09", ptr("P"), 1), entP(emp, "2027-03-09", ptr("Y"), 2))

	_, err := e.save(roster, out.RowVersion, entP(emp, "2027-03-09", ptr("P"), 1), entP(emp, "2027-03-09", ptr("X"), 2))
	wantErr(t, err, 422, "PERIOD_OVERLAP")
	for name, body := range map[string][]contract.ScheduleEntryInput{
		"fourth period":      {entP(emp, "2027-03-09", ptr("P"), 4)},
		"periods 1 and 3":    {entP(emp, "2027-03-09", ptr("P"), 1), entP(emp, "2027-03-09", ptr("S"), 3)},
		"day off and period": {ent(emp, "2027-03-09", nil), entP(emp, "2027-03-09", ptr("P"), 2)},
		"day off period 2":   {entP(emp, "2027-03-09", nil, 2)},
		"out of time order":  {entP(emp, "2027-03-09", ptr("S"), 1), entP(emp, "2027-03-09", ptr("P"), 2)},
	} {
		if _, err := e.save(roster, out.RowVersion, body...); err == nil {
			t.Fatalf("%s: want 422, got nil", name)
		} else {
			wantErr(t, err, 422, "VALIDATION_ERROR")
		}
	}
	_, err = e.save(roster, out.RowVersion, entP(emp, "2027-03-09", ptr("P"), 1), entP(emp, "2027-03-09", ptr("S"), 1))
	wantErr(t, err, 422, "DUPLICATE_ENTRY")
	if n := e.count(`SELECT count(*) FROM schedule_roster_entries WHERE work_date = '2027-03-09'`); n != 2 {
		t.Fatalf("a refused save changed the stored periods: %d rows, want 2 (P and Y)", n)
	}
}

// AC150 (BR62, BR14): MIN_REST is measured between dates, not between periods of one date.
func TestAC150_MinRestIsMeasuredBetweenDates(t *testing.T) {
	e, roster, emp := splitEnv(t)
	// Monday P and S, Tuesday P: the rest runs from Monday 21:00 to Tuesday 07:00 = 10 hours, below the 11 hours.
	out := e.mustSave(roster, 1, entP(emp, "2027-03-08", ptr("P"), 1), entP(emp, "2027-03-08", ptr("S"), 2), ent(emp, "2027-03-09", ptr("P")))
	got := rules(out.Findings, contract.MINREST)
	if len(got) != 1 || got[0].WorkDate == nil || got[0].WorkDate.Time.Format("2006-01-02") != "2027-03-09" {
		t.Fatalf("MIN_REST = %+v, want one finding on Tuesday and none for the 11:00-17:00 gap of Monday", got)
	}
	out = e.mustSave(roster, out.RowVersion, entP(emp, "2027-03-08", ptr("P"), 1), entP(emp, "2027-03-08", ptr("S"), 2))
	if got := rules(out.Findings, contract.MINREST); len(got) != 0 {
		t.Fatalf("two periods of one date gave MIN_REST %+v", got)
	}
}
