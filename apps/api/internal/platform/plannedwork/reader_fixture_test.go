package plannedwork_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// execer is a pool or a transaction. A test swaps the fixture to a transaction when it must change a
// constraint below the service and roll the change back.
type execer interface {
	plannedwork.DBTX
}

// fixture seeds one deployment: company A with two locations, a division tree, two positions, and two
// employee types. Every helper inserts rows below the service, as AC9 needs, and returns the new id.
type fixture struct {
	t    testing.TB
	pool *pgxpool.Pool
	db   execer
	seq  int

	companyA, companyB string
	locA, locA2, locB  string
	divRoot, divChild  string
	divGrand           string
	posA, posB         string
	typeA, typeB       string
	assignmentType     string
	workArrangement    string
}

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	pool := dbtest.Pool(t)
	f := &fixture{t: t, pool: pool, db: pool}
	// schedule_day_exceptions restricts accounts and employees (T78): clear it before ResetAccessData deletes accounts.
	f.exec(`TRUNCATE schedule_day_exceptions`)
	f.exec(`TRUNCATE schedule_roster_warn_reasons, schedule_roster_entries, schedule_rosters, schedule_shifts, schedule_pattern_days,
		schedule_pattern_versions, schedule_assignments, schedule_patterns CASCADE`)
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	f.exec(`DELETE FROM locations`)
	f.exec(`DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	f.divRoot, f.divChild, f.divGrand = "div-root", "div-child", "div-grand"
	dbtest.SeedDivision(t, pool, f.divRoot, "")
	dbtest.SeedDivision(t, pool, f.divChild, f.divRoot)
	dbtest.SeedDivision(t, pool, f.divGrand, f.divChild)
	f.posA, f.posB = "pos", "pos-b"
	rank := 20
	dbtest.SeedPosition(t, pool, f.posB, &rank, false)

	f.exec(`INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	locationType := f.item("location_type", "TEST_LT")
	f.typeA = f.item("employee_type", "TEST_ET_A")
	f.typeB = f.item("employee_type", "TEST_ET_B")
	f.assignmentType = f.str(`SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`)
	f.workArrangement = f.str(`SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)

	f.companyA = f.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ('SCA', 'SCA', now()) RETURNING id`)
	f.companyB = f.str(`INSERT INTO companies (code, legal_name, updated_at) VALUES ('SCB', 'SCB', now()) RETURNING id`)
	f.locA = f.location(f.companyA, "LA", locationType)
	f.locA2 = f.location(f.companyA, "LA2", locationType)
	f.locB = f.location(f.companyB, "LB", locationType)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (f *fixture) str(sql string, args ...any) string {
	f.t.Helper()
	var out string
	if err := f.db.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		f.t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

func (f *fixture) item(kind, code string) string {
	f.t.Helper()
	return f.str(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $2, true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`, kind, code)
}

func (f *fixture) location(companyID, code, locationType string) string {
	f.t.Helper()
	return f.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, $2, $2, $3, 'Asia/Jakarta', now()) RETURNING id`, companyID, code, locationType)
}

// employee inserts an ACTIVE employee of the company that joined on 2026-01-01 and places it from that date.
func (f *fixture) employee(companyID, division, position, location, employeeType string) string {
	f.t.Helper()
	f.seq++
	account := fmt.Sprintf("acc-sch-%d", f.seq)
	dbtest.SeedAccount(f.t, f.pool, account, "ACTIVE", "role")
	id := f.str(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMP20260101%04d", f.seq), companyID, account)
	f.exec(`INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1, daterange('2026-01-01', NULL), 'acc', 'HR Tester', now())`,
		id, f.assignmentType, division, position, location, employeeType, f.workArrangement)
	return id
}

// standardEmployee is an employee of company A at location A, division child, position A, type A.
func (f *fixture) standardEmployee() string {
	return f.employee(f.companyA, f.divChild, f.posA, f.locA, f.typeA)
}

func (f *fixture) pattern(companyID, name, patternType string) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_patterns (company_id, name, pattern_type, updated_at) VALUES ($1, $2, $3::schedule_pattern_type, now()) RETURNING id`,
		companyID, name, patternType)
}

// version inserts a live version with the period [from, to). An empty to is an open end.
func (f *fixture) version(patternID, patternType string, versionNo int, from, to string) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_pattern_versions (pattern_id, pattern_type, version_no, period, updated_at)
		VALUES ($1, $2::schedule_pattern_type, $3, daterange($4::date, NULLIF($5, '')::date), now()) RETURNING id`,
		patternID, patternType, versionNo, from, to)
}

// fixedWeek writes seven rows: Monday to Saturday work from start to end with the break, Sunday is a day off.
func (f *fixture) fixedWeek(versionID, start, end string, breakMinutes int, breakPaid bool) {
	f.t.Helper()
	for weekday := 1; weekday <= 7; weekday++ {
		if weekday == 7 {
			f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off) VALUES ($1, 'FIXED', 7, true)`, versionID)
			continue
		}
		f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off, start_time, end_time, break_minutes, break_paid)
			VALUES ($1, 'FIXED', $2, false, $3::time, $4::time, $5, $6)`, versionID, weekday, start, end, breakMinutes, breakPaid)
	}
}

// flexibleWeek writes seven FLEXIBLE rows: Monday to Saturday with a start range, core hours, and a minimum; Sunday off.
func (f *fixture) flexibleWeek(versionID string) {
	f.t.Helper()
	for weekday := 1; weekday <= 7; weekday++ {
		if weekday == 7 {
			f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off) VALUES ($1, 'FLEXIBLE', 7, true)`, versionID)
			continue
		}
		f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off, earliest_start, latest_start,
				core_start, core_end, min_work_minutes, break_minutes, break_paid)
			VALUES ($1, 'FLEXIBLE', $2, false, '07:00', '09:00', '10:00', '15:00', 480, 30, true)`, versionID, weekday)
	}
}

func (f *fixture) shift(versionID, code, start, end string, endsNextDay bool, breakMinutes int) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_shifts (version_id, code, name, start_time, end_time, ends_next_day, break_minutes, break_paid, updated_at)
		VALUES ($1, $2, $2, $3::time, $4::time, $5, $6, false, now()) RETURNING id`, versionID, code, start, end, endsNextDay, breakMinutes)
}

// assign inserts a live assignment. level is COMPANY, LOCATION, DIVISION, POSITION, EMPLOYEE_TYPE, or EMPLOYEE.
// target is the id of the target; it is ignored for COMPANY. An empty to is an open end.
func (f *fixture) assign(companyID, patternID, level, target, from, to string) string {
	f.t.Helper()
	column := map[string]string{
		"LOCATION": "location_id", "DIVISION": "division_id", "POSITION": "position_id",
		"EMPLOYEE_TYPE": "employee_type_id", "EMPLOYEE": "employee_id",
	}[level]
	if level == "COMPANY" {
		return f.str(`INSERT INTO schedule_assignments (company_id, pattern_id, target_level, period, updated_at)
			VALUES ($1, $2, 'COMPANY', daterange($3::date, NULLIF($4, '')::date), now()) RETURNING id`, companyID, patternID, from, to)
	}
	return f.str(`INSERT INTO schedule_assignments (company_id, pattern_id, target_level, `+column+`, period, updated_at)
		VALUES ($1, $2, $3::schedule_target_level, $4, daterange($5::date, NULLIF($6, '')::date), now()) RETURNING id`,
		companyID, patternID, level, target, from, to)
}

// roster inserts a revision of a chain. previous is the id of the revision that it copies ("" for revision 1).
func (f *fixture) roster(locationID, periodStart, periodEnd, versionID, status string, revisionNo int, current bool, previous string) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_rosters (location_id, period_start, period_end, revision_no, status, previous_revision_id, is_current,
			pattern_version_id, pattern_type, created_by_account_id, updated_by_account_id, updated_at)
		VALUES ($1, $2::date, $3::date, $4, $5::schedule_roster_status, NULLIF($6, ''), $7, $8, 'SHIFT', 'acc', 'acc', now()) RETURNING id`,
		locationID, periodStart, periodEnd, revisionNo, status, previous, current, versionID)
}

// entry inserts one cell. An empty shiftID is an explicit day off.
func (f *fixture) entry(rosterID, employeeID, workDate, versionID, shiftID string) string {
	f.t.Helper()
	return f.str(`INSERT INTO schedule_roster_entries (roster_id, employee_id, work_date, shift_id, pattern_version_id, is_day_off, updated_at)
		VALUES ($1, $2, $3::date, NULLIF($4, ''), $5, $4 = '', now()) RETURNING id`, rosterID, employeeID, workDate, shiftID, versionID)
}
