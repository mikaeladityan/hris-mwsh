package me

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

const schedulePath = "/api/app/me/schedule"

// withClock mounts the module again with a fixed clock. The route reads `from` against today.
func (e *env) withClock(now time.Time) {
	e.t.Helper()
	d := e.d
	d.Now = func() time.Time { return now }
	mux := httpx.NewRouter()
	Register(mux, d)
	e.h = dbtest.ValidateResponses(e.t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
}

func queryOne(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	return scanOne[string](t, pool, sql, args...)
}

// scheduleFixture seeds a company with two locations, a FIXED pattern from the company level (Monday to Saturday
// 09:00 to 17:30), and a SHIFT version with the shift III for the rosters. It returns the ids.
type schedFx struct {
	company, locA, locB, shiftVersion, shiftIII, area string
}

func scheduleFixture(e *env) schedFx {
	e.t.Helper()
	p := e.pool
	mustExec(e.t, p, `TRUNCATE schedule_roster_notices, schedule_roster_warn_reasons, schedule_roster_entries, schedule_rosters, schedule_shifts,
		schedule_pattern_days, schedule_pattern_versions, schedule_assignments, schedule_patterns CASCADE`)
	dbtest.TruncateCascade(e.t, p, `TRUNCATE employees CASCADE`)
	mustExec(e.t, p, `DELETE FROM locations`)
	mustExec(e.t, p, `DELETE FROM companies`)
	mustExec(e.t, p, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'schedule.work_mode.by_arrangement'`)
	mustExec(e.t, p, `DELETE FROM settings_parameters WHERE key = 'schedule.work_mode.by_arrangement'`)
	mustExec(e.t, p, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ('schedule.work_mode.by_arrangement', 'schedule', 'map', 'object', '{}', ARRAY['global','company','location']::settings_scope_level[], now())`)
	mustExec(e.t, p, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('schedule.work_mode.by_arrangement', 'global', '{}'::jsonb, '2020-01-01', now())`)
	mustExec(e.t, p, `INSERT INTO reference_list_kinds (kind) VALUES ('location_type'), ('employee_type'), ('wfa_area') ON CONFLICT DO NOTHING`)
	item := func(kind, code, name string) string {
		return queryOne(e.t, p, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $3, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true, name = $3 RETURNING id`, kind, code, name)
	}
	locType := item("location_type", "ME_LT", "ME_LT")
	var fx schedFx
	fx.area = item("wfa_area", "ME_AREA", "Dekat Office 1 dan Manukan")
	fx.company = queryOne(e.t, p, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('MEA', 'MEA', now()) RETURNING id`)
	loc := func(code string) string {
		return queryOne(e.t, p, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
			VALUES ($1, $2, $2, $3, 'Asia/Jakarta', now()) RETURNING id`, fx.company, code, locType)
	}
	fx.locA, fx.locB = loc("MLA"), loc("MLB")

	fixed := queryOne(e.t, p, `INSERT INTO schedule_patterns (company_id, name, pattern_type, updated_at) VALUES ($1, 'KANTOR', 'FIXED', now()) RETURNING id`, fx.company)
	fixedVersion := queryOne(e.t, p, `INSERT INTO schedule_pattern_versions (pattern_id, pattern_type, version_no, period, updated_at)
		VALUES ($1, 'FIXED', 1, daterange('2026-01-01', NULL), now()) RETURNING id`, fixed)
	for weekday := 1; weekday <= 7; weekday++ {
		if weekday == 7 {
			mustExec(e.t, p, `INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off) VALUES ($1, 'FIXED', 7, true)`, fixedVersion)
			continue
		}
		mustExec(e.t, p, `INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off, start_time, end_time, break_minutes, break_paid)
			VALUES ($1, 'FIXED', $2, false, '09:00', '17:30', 60, false)`, fixedVersion, weekday)
	}
	mustExec(e.t, p, `INSERT INTO schedule_assignments (company_id, pattern_id, target_level, period, updated_at)
		VALUES ($1, $2, 'COMPANY', daterange('2026-01-01', NULL), now())`, fx.company, fixed)

	shiftPattern := queryOne(e.t, p, `INSERT INTO schedule_patterns (company_id, name, pattern_type, updated_at) VALUES ($1, 'TOKO', 'SHIFT', now()) RETURNING id`, fx.company)
	fx.shiftVersion = queryOne(e.t, p, `INSERT INTO schedule_pattern_versions (pattern_id, pattern_type, version_no, period, updated_at)
		VALUES ($1, 'SHIFT', 1, daterange('2026-01-01', NULL), now()) RETURNING id`, shiftPattern)
	fx.shiftIII = queryOne(e.t, p, `INSERT INTO schedule_shifts (version_id, code, name, start_time, end_time, ends_next_day, break_minutes, break_paid, updated_at)
		VALUES ($1, 'III', 'III', '13:00', '22:00', false, 60, false, now()) RETURNING id`, fx.shiftVersion)
	return fx
}

var schedSeq int

// scheduleEmployee seeds an account with an employee that is placed at the location. An empty location makes no placement.
func scheduleEmployee(e *env, fx schedFx, account, location string) string {
	e.t.Helper()
	schedSeq++
	e.account(account)
	id := queryOne(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3::text, 'ACTIVE', $3::text, '2026-01-01', now()) RETURNING id`, fmt.Sprintf("EMP20260101%04d", schedSeq), fx.company, account)
	if location != "" {
		et := queryOne(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('employee_type', 'ME_ET', 'ME_ET', true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)
		mustExec(e.t, e.pool, `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
				employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
			VALUES ($1, (SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'), 'unit', 'staff', $2, $3,
				(SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'), 1,
				daterange('2026-01-01', NULL), 'acc', 'HR Tester', now())`, id, location, et)
	}
	return id
}

func scheduleRoster(e *env, fx schedFx, location, start, end, status string) string {
	e.t.Helper()
	return queryOne(e.t, e.pool, `INSERT INTO schedule_rosters (location_id, period_start, period_end, status, pattern_version_id, pattern_type,
			created_by_account_id, updated_by_account_id, updated_at)
		VALUES ($1, $2::date, $3::date, $4::schedule_roster_status, $5, 'SHIFT', 'acc', 'acc', now()) RETURNING id`, location, start, end, status, fx.shiftVersion)
}

func shiftEntry(e *env, fx schedFx, roster, employee, day string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, shift_id, pattern_version_id, is_day_off, updated_at)
		VALUES ($1, $2, $3::date, $4, $5, false, now())`, roster, employee, day, fx.shiftIII, fx.shiftVersion)
}

// AC39, BR22: the card of an APPROVED entry shows the shift; a SUBMITTED entry is not read (the pattern answers); the
// list has 14 days from `from`; the roster status of the entry day is APPROVED.
func TestAC39_OnlyApprovedOrLockedRostersCount(t *testing.T) {
	e := newEnv(t)
	e.withClock(time.Date(2027, 3, 10, 5, 0, 0, 0, time.UTC))
	fx := scheduleFixture(e)
	emp := scheduleEmployee(e, fx, "emp-a", fx.locA)
	shiftEntry(e, fx, scheduleRoster(e, fx, fx.locA, "2027-03-08", "2027-03-14", "APPROVED"), emp, "2027-03-11")
	shiftEntry(e, fx, scheduleRoster(e, fx, fx.locB, "2027-03-08", "2027-03-14", "SUBMITTED"), emp, "2027-03-12")

	rec := e.as(e.token("emp-a"), http.MethodGet, schedulePath+"?from=2027-03-10", nil)
	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	days := data["days"].([]any)
	if len(days) != 14 || data["from"] != "2027-03-10" {
		t.Fatalf("days = %d, from = %v, want 14 from 2027-03-10", len(days), data["from"])
	}
	approved := days[1].(map[string]any)
	planned := approved["planned"].(map[string]any)
	if planned["work_date"] != "2027-03-11" || planned["status"] != "PLANNED" || planned["local_start"] != "13:00" || approved["roster_status"] != "APPROVED" {
		t.Fatalf("approved day = %v", approved)
	}
	submitted := days[2].(map[string]any)
	pattern := submitted["planned"].(map[string]any)
	if pattern["local_start"] != "09:00" || pattern["roster_entry_id"] != nil || submitted["roster_status"] != nil {
		t.Fatalf("a SUBMITTED entry was read: %v", submitted)
	}
	if occ := submitted["occurrences"].([]any); len(occ) != 1 {
		t.Fatalf("occurrences = %v, want one", occ)
	}
}

// AC128, BR47, BR49: a WFA entry with an area shows the hours of the pattern, the mode, and the name of the area.
func TestAC128_AWfaEntryShowsTheAreaName(t *testing.T) {
	e := newEnv(t)
	e.withClock(time.Date(2027, 1, 6, 5, 0, 0, 0, time.UTC))
	fx := scheduleFixture(e)
	emp := scheduleEmployee(e, fx, "ragel", fx.locA)
	roster := scheduleRoster(e, fx, fx.locA, "2027-01-04", "2027-01-10", "APPROVED")
	mustExec(t, e.pool, `INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, shift_id, pattern_version_id, is_day_off,
			work_mode, wfa_area_id, updated_at)
		VALUES ($1, $2, '2027-01-07', NULL, $3, false, 'WFA', $4, now())`, roster, emp, fx.shiftVersion, fx.area)

	rec := e.as(e.token("ragel"), http.MethodGet, schedulePath+"?from=2027-01-06", nil)
	wantStatus(t, rec, 200)
	card := objectOf(t, rec)["days"].([]any)[1].(map[string]any)["planned"].(map[string]any)
	area, _ := card["wfa_area"].(map[string]any)
	if card["work_date"] != "2027-01-07" || card["local_start"] != "09:00" || card["local_end"] != "17:30" || card["work_mode"] != "WFA" ||
		card["work_mode_source"] != "ROSTER_ENTRY" || area["name"] != "Dekat Office 1 dan Manukan" {
		t.Fatalf("card = %v", card)
	}
}

// AC40, AB10, S05: the route has no employee id; an account reads only its own rows. A query field that names another
// employee answers 422. An account without an employee gets an empty list and 200.
func TestAC40_OnlyTheOwnRowsAreRead(t *testing.T) {
	e := newEnv(t)
	e.withClock(time.Date(2027, 3, 10, 5, 0, 0, 0, time.UTC))
	fx := scheduleFixture(e)
	scheduleEmployee(e, fx, "emp-a", fx.locA)
	other := scheduleEmployee(e, fx, "emp-b", fx.locA)
	roster := scheduleRoster(e, fx, fx.locA, "2027-03-08", "2027-03-14", "LOCKED")
	shiftEntry(e, fx, roster, other, "2027-03-11")
	e.account("no-employee")

	rec := e.as(e.token("emp-a"), http.MethodGet, schedulePath+"?from=2027-03-10", nil)
	wantStatus(t, rec, 200)
	card := objectOf(t, rec)["days"].([]any)[1].(map[string]any)["planned"].(map[string]any)
	if card["local_start"] != "09:00" || card["roster_entry_id"] != nil {
		t.Fatalf("the entry of another employee leaked: %v", card)
	}
	wantError(t, e.as(e.token("emp-a"), http.MethodGet, schedulePath+"?employee_id="+other, nil), 422, "ValidationError", "")

	empty := e.as(e.token("no-employee"), http.MethodGet, schedulePath+"?from=2027-03-10", nil)
	wantStatus(t, empty, 200)
	if days := objectOf(t, empty)["days"].([]any); len(days) != 0 {
		t.Fatalf("days of an account without an employee = %d, want 0", len(days))
	}
}

// 401 without a token; a `from` more than 60 days away answers 422; the default `from` is today.
func TestScheduleRouteNeedsATokenAndChecksFrom(t *testing.T) {
	e := newEnv(t)
	e.withClock(time.Date(2027, 3, 10, 5, 0, 0, 0, time.UTC))
	fx := scheduleFixture(e)
	scheduleEmployee(e, fx, "emp-a", fx.locA)

	wantError(t, e.do(http.MethodGet, schedulePath, nil), 401, "UnauthorizedError", "")
	wantError(t, e.as(e.token("emp-a"), http.MethodGet, schedulePath+"?from=2027-06-01", nil), 422, "ValidationError", "")
	rec := e.as(e.token("emp-a"), http.MethodGet, schedulePath, nil)
	wantStatus(t, rec, 200)
	if got := objectOf(t, rec)["from"]; got != "2027-03-10" {
		t.Fatalf("default from = %v, want 2027-03-10", got)
	}
}
