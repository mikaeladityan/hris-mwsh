package schedule_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	keyPeriodDays     = "schedule.roster.period_days"
	keyStartWeekday   = "schedule.roster.start_weekday"
	keyCorrectionDays = "schedule.roster.correction_max_days"
	keyConflictRules  = "schedule.conflict.rules"
	keyWorkModeMap    = "schedule.work_mode.by_arrangement"
	keyRestHours      = "schedule.rest.min_hours_between_shifts"
	keyRestWindow     = "schedule.rest.weekly_window_days"
	keyRestDaysOff    = "schedule.rest.weekly_days_off"
)

// rosterSettings seeds the two period parameters: Monday start, and a period of 7 days, changed to 14 days from
// changeFrom when it is not empty (AC31).
func (e *env) rosterSettings(changeFrom string) {
	e.t.Helper()
	keys := []string{keyPeriodDays, keyStartWeekday, keyConflictRules, keyRestHours, keyRestWindow, keyRestDaysOff, keyWorkModeMap, keyCorrectionDays}
	e.exec(`DELETE FROM settings_parameter_versions WHERE parameter_key = ANY($1::text[])`, keys)
	e.exec(`DELETE FROM settings_parameters WHERE key = ANY($1::text[])`, keys)
	for _, k := range keys {
		valueType := "integer"
		if k == keyConflictRules || k == keyWorkModeMap {
			valueType = "object"
		}
		e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
			VALUES ($1, 'schedule', $1, $2::settings_value_type, '{}', ARRAY['global','company','location']::settings_scope_level[], now())`, k, valueType)
	}
	version := func(key, value, from, to string) {
		var end any
		if to != "" {
			end = to
		}
		e.exec(`INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, effective_to, updated_at)
			VALUES ($1, 'global', $2::jsonb, $3::date, $4::date, now())`, key, value, from, end)
	}
	version(keyStartWeekday, "1", "2020-01-01", "")
	version(keyCorrectionDays, "7", "2020-01-01", "")
	version(keyWorkModeMap, "{}", "2020-01-01", "")
	version(keyRestHours, "11", "2020-01-01", "")
	version(keyRestWindow, "7", "2020-01-01", "")
	version(keyRestDaysOff, "1", "2020-01-01", "")
	version(keyConflictRules, `{"EMPTY_SHIFT":{"enabled":true},"WEEKLY_OFF_COUNT":{"enabled":true},"MIN_REST":{"enabled":true},`+
		`"TIME_ZONE":{"enabled":true},"PLACEMENT_MISMATCH":{"enabled":true}}`, "2020-01-01", "")
	if changeFrom == "" {
		version(keyPeriodDays, "7", "2020-01-01", "")
		return
	}
	version(keyPeriodDays, "7", "2020-01-01", changeFrom)
	version(keyPeriodDays, "14", changeFrom, "")
}

// shiftPatternFor creates a SHIFT pattern with the codes, moves its first version to start on 2027-01-01, and assigns it
// to the location from the same date. Dates before today need SQL: the service refuses a begun start.
func (e *env) shiftPatternFor(location, name string, shifts ...contract.ScheduleShiftInput) string {
	e.t.Helper()
	id := e.createShiftPattern(name, "2027-04-01", shifts...)
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', NULL) WHERE pattern_id = $1`, id)
	target := location
	assignment, err := e.assign(id, "LOCATION", &target, "2027-04-01", nil)
	if err != nil {
		e.t.Fatalf("assign: %v", err)
	}
	e.exec(`UPDATE schedule_assignments SET period = daterange('2027-01-01', NULL) WHERE id = $1`, assignment)
	return id
}

func (e *env) createRoster(ctx context.Context, location, start string, copyPrevious bool) (string, error) {
	return e.svc.CreateRoster(ctx, contract.RequestScheduleRosterCreate{
		LocationId: location, PeriodStart: date(start), CopyPrevious: &copyPrevious, IdempotencyKey: key(),
	})
}

func (e *env) mustRoster(location, start string) string {
	e.t.Helper()
	id, err := e.createRoster(e.ctx, location, start, false)
	if err != nil {
		e.t.Fatalf("create roster %s: %v", start, err)
	}
	return id
}

// employee inserts an employee of the company with the status; the placement is at the location when it is not empty.
func (e *env) employee(company, location, status string) string {
	e.t.Helper()
	e.seq++
	account := fmt.Sprintf("acc-r-%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	id := e.str(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, $4::employee_status, $5, '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMP20260101%04d", e.seq), company, account, status, fmt.Sprintf("Pegawai %02d", e.seq))
	if location != "" {
		e.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type') ON CONFLICT DO NOTHING`)
		et := e.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('employee_type', 'SCH_ET', 'SCH_ET', true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)
		e.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
				employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
			VALUES ($1, (SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'), 'div', 'pos', $2, $3,
				(SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'), 1,
				daterange('2026-01-01', NULL), 'acc', 'HR Tester', now())`, id, location, et)
	}
	return id
}

func (e *env) accountOf(employee string) string {
	return e.str(`SELECT account_id FROM employees WHERE id = $1`, employee)
}

func (e *env) secondLocation() string {
	e.t.Helper()
	return e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		SELECT company_id, 'LA2', 'LA2', location_type_id, 'Asia/Jakarta', now() FROM locations WHERE id = $1 RETURNING id`, e.location)
}

func managerCtx(account string) context.Context {
	return auth.WithUser(context.Background(), auth.User{ID: account, Email: account + "@example.test", Perms: []string{rbac.ScheduleRosterManage, rbac.ScheduleRead, rbac.CompanyAccessAll}})
}

// AC16: a second roster for the same location and week answers 409 ROSTER_EXISTS.
func TestCreateRosterTwice(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	first := e.mustRoster(e.location, "2027-03-08")
	if first == "" {
		t.Fatal("no roster id")
	}
	_, err := e.createRoster(e.ctx, e.location, "2027-03-08", false)
	wantErr(t, err, 409, "ROSTER_EXISTS")
	if n := e.count(`SELECT count(*) FROM schedule_rosters`); n != 1 {
		t.Fatalf("rosters = %d, want 1", n)
	}
}

// Idempotency: the same key and body answer the same roster id.
func TestCreateRosterIdempotent(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	in := contract.RequestScheduleRosterCreate{LocationId: e.location, PeriodStart: date("2027-03-08"), IdempotencyKey: key()}
	first, err := e.svc.CreateRoster(e.ctx, in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := e.svc.CreateRoster(e.ctx, in)
	if err != nil || second != first {
		t.Fatalf("replay = %q, %v; want %q", second, err, first)
	}
}

// AC31: a period length change from 2027-04-05 leaves earlier rosters at 7 days.
func TestRosterPeriodFollowsSettings(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("2027-04-05")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	early, later := e.mustRoster(e.location, "2027-03-08"), e.mustRoster(e.location, "2027-04-05")
	end := func(id string) string {
		return e.str(`SELECT period_end::text FROM schedule_rosters WHERE id = $1`, id)
	}
	if got := end(early); got != "2027-03-14" {
		t.Fatalf("early period ends %s, want 2027-03-14", got)
	}
	if got := end(later); got != "2027-04-18" {
		t.Fatalf("later period ends %s, want 2027-04-18", got)
	}
}

// BR11: the first day must be the start weekday of Settings. BR50: a location with no SHIFT assignment gets a roster
// with no shift list (both version columns null); it is no longer a 422.
func TestCreateRosterValidation(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	id, err := e.createRoster(e.ctx, e.location, "2027-03-08", false)
	if err != nil {
		t.Fatalf("roster with no shift list: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_rosters WHERE id = '` + id + `' AND pattern_version_id IS NULL AND pattern_type IS NULL`); n != 1 {
		t.Fatalf("a roster with no shift list must keep both version columns null, rows = %d", n)
	}
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	_, err = e.createRoster(e.ctx, e.location, "2027-03-16", false)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	if n := e.count(`SELECT count(*) FROM schedule_rosters`); n != 1 {
		t.Fatalf("rosters = %d, want 1", n)
	}
}

// The roster keeps the version of its period start, and the board shows the shifts of that version.
func TestRosterBindsVersionOfPeriodStart(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	pattern := e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	v1, _ := e.versionAt(pattern, "2027-01-01")
	id := e.mustRoster(e.location, "2027-03-08")
	if got := e.str(`SELECT pattern_version_id FROM schedule_rosters WHERE id = $1`, id); got != v1 {
		t.Fatalf("version = %s, want %s", got, v1)
	}
	roster, err := e.svc.GetRoster(e.ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(roster.Shifts) != 1 || roster.Shifts[0].Code != "I" || roster.Status != contract.ScheduleRosterStatusDRAFT || roster.RowVersion != 1 {
		t.Fatalf("roster = %+v", roster)
	}
}

// AC43, AC44, AB5: a holder of only schedule:roster:manage writes and reads the roster of its own placement only.
func TestRosterOwnLocationRule(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	other := e.secondLocation()
	e.shiftPatternFor(e.location, "Toko A", shift("I", "07:00", "15:00"))
	e.shiftPatternFor(other, "Toko B", shift("I", "07:00", "15:00"))
	head := e.employee(e.company, e.location, "ACTIVE")
	storeHead := managerCtx(e.accountOf(head))

	if _, err := e.createRoster(storeHead, e.location, "2027-03-08", false); err != nil {
		t.Fatalf("own location: %v", err)
	}
	_, err := e.createRoster(storeHead, other, "2027-03-08", false)
	wantErr(t, err, 404, "NOT_FOUND")

	foreign := e.mustRoster(other, "2027-03-15")
	if _, err := e.svc.GetRoster(storeHead, foreign); err == nil {
		t.Fatal("read of another location succeeded")
	} else {
		wantErr(t, err, 404, "NOT_FOUND")
	}
	_, err = e.svc.RosterCandidates(storeHead, foreign, schedule.LookupQuery{Page: 1, Take: 25})
	wantErr(t, err, 404, "NOT_FOUND")

	// The account "acc" owns no employee.
	_, err = e.createRoster(managerCtx("acc"), e.location, "2027-03-22", false)
	wantErr(t, err, 404, "NOT_FOUND")
	own := e.mustRoster(e.location, "2027-03-29")
	_, err = e.svc.GetRoster(managerCtx("acc"), own)
	wantErr(t, err, 404, "NOT_FOUND")
}

// AC46 (candidates): the list holds ACTIVE employees of the company that are not on the board.
func TestRosterCandidates(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	other := e.secondLocation()
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	onBoard := e.employee(e.company, e.location, "ACTIVE")
	borrowed := e.employee(e.company, other, "ACTIVE")
	e.employee(e.company, other, "SUSPENDED")
	e.employee(e.other, "", "ACTIVE")
	id := e.mustRoster(e.location, "2027-03-08")

	roster, err := e.svc.GetRoster(e.ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(roster.Employees) != 1 || roster.Employees[0].Id != onBoard {
		t.Fatalf("board = %+v, want only %s", roster.Employees, onBoard)
	}
	list, err := e.svc.RosterCandidates(e.ctx, id, schedule.LookupQuery{Page: 1, Take: 25})
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if list.Total != 1 || list.Items[0].Id != borrowed {
		t.Fatalf("candidates = %+v, want only %s", list.Items, borrowed)
	}
}

// AC57: copy previous moves entries by the period offset, skips a shift code that the new version lacks and an employee
// that is not ACTIVE, and lists the skipped ones.
func TestCopyPreviousPeriod(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	pattern := e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"), shift("III", "15:00", "23:00"))
	// The new week has a version with the code I only.
	if _, err := e.svc.AddVersion(e.ctx, pattern, contract.RequestScheduleVersionCreate{
		IdempotencyKey: key(), ValidFrom: date("2027-03-11"), Shifts: &[]contract.ScheduleShiftInput{shift("I", "07:00", "15:00")},
	}); err != nil {
		t.Fatalf("add version: %v", err)
	}
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-01-01', '2027-03-08') WHERE pattern_id = $1 AND lower(period) = '2027-01-01'`, pattern)
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-03-08', NULL) WHERE pattern_id = $1 AND lower(period) = '2027-03-11'`, pattern)

	active := e.employee(e.company, e.location, "ACTIVE")
	gone := e.employee(e.company, e.location, "ACTIVE")
	previous := e.mustRoster(e.location, "2027-03-01")
	oldVersion := e.str(`SELECT pattern_version_id FROM schedule_rosters WHERE id = $1`, previous)
	put := func(emp, day, code string) {
		e.exec(`INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, shift_id, pattern_version_id, is_day_off, updated_at)
			VALUES ($1, $2, $3::date, (SELECT id FROM schedule_shifts WHERE version_id = $4 AND code = $5), $4, false, now())`, previous, emp, day, oldVersion, code)
	}
	put(active, "2027-03-01", "I")
	put(active, "2027-03-02", "III")
	put(gone, "2027-03-01", "I")
	e.exec(`UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, gone)

	next := e.mustRoster(e.location, "2027-03-08")
	out, report, err := e.svc.CopyPrevious(e.ctx, next, contract.RequestScheduleRosterCopyPrevious{RowVersion: 1})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if len(out.Entries) != 1 || out.Entries[0].EmployeeId != active || out.Entries[0].WorkDate.Format(time.DateOnly) != "2027-03-08" ||
		out.Entries[0].ShiftCode == nil || *out.Entries[0].ShiftCode != "I" {
		t.Fatalf("entries = %+v, want E on 2027-03-08 shift I", out.Entries)
	}
	if len(report.SkippedShiftCodes) != 1 || report.SkippedShiftCodes[0] != "III" || report.SkippedInactive != 1 || report.Copied != 1 {
		t.Fatalf("report = %+v", report)
	}
	if out.Skipped == nil || len(*out.Skipped) != 1 || (*out.Skipped)[0].EmployeeId != active ||
		(*out.Skipped)[0].Reason != contract.ScheduleSkipReasonSHIFTNOTINVERSION || (*out.Skipped)[0].WorkDate.Format(time.DateOnly) != "2027-03-09" {
		t.Fatalf("skipped = %+v, want E on 2027-03-09 SHIFT_NOT_IN_VERSION", out.Skipped)
	}
	if out.RowVersion != 2 {
		t.Fatalf("row_version = %d, want 2", out.RowVersion)
	}

	_, _, err = e.svc.CopyPrevious(e.ctx, next, contract.RequestScheduleRosterCopyPrevious{RowVersion: 1})
	wantErr(t, err, 409, "STALE_VERSION")
	e.exec(`UPDATE schedule_rosters SET status = 'SUBMITTED' WHERE id = $1`, next)
	_, _, err = e.svc.CopyPrevious(e.ctx, next, contract.RequestScheduleRosterCopyPrevious{RowVersion: 2})
	wantErr(t, err, 409, "INVALID_STATE")
}

// L381: a roster create waits for the chain lock (namespace 7_309_003).
func TestCreateRosterWaitsForChainLock(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(context.Background(),
		`SELECT pg_advisory_xact_lock(7309003::int, hashtext($1::text || ':' || $2::date::text))`, e.location, "2027-03-08"); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.createRoster(e.ctx, e.location, "2027-03-08", false)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("create finished while the lock was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("release: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("create after release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("create did not finish after the lock was released")
	}
}
