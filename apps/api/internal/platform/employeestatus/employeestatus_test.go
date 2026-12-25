package employeestatus_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/employeestatus"
)

var jakarta = mustZone("Asia/Jakarta")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func dates(list ...string) []time.Time {
	out := make([]time.Time, len(list))
	for i, s := range list {
		out[i] = date(s)
	}
	return out
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func queryString(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	company string
	reason  string
	seq     int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)

	e := &env{t: t, pool: pool}
	e.company = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('TCS', 'TCS', now()) RETURNING id`)
	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('status_change_reason') ON CONFLICT DO NOTHING`)
	mustExec(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('status_change_reason', 'TEST_REASON', 'TEST_REASON', true, now()) ON CONFLICT (kind, code) DO NOTHING`)
	e.reason = queryString(t, pool, `SELECT id FROM reference_list_items WHERE kind = 'status_change_reason' AND code = 'TEST_REASON'`)
	return e
}

// employee inserts an employee with the current status and returns its id.
func (e *env) employee(current string) string {
	e.t.Helper()
	e.seq++
	account := "acc-s" + string(rune('a'+e.seq))
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	return queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, $4::employee_status, 'Test Employee', '2026-01-01', now()) RETURNING id`,
		"EMP20260101000"+string(rune('0'+e.seq)), e.company, account, current)
}

// transition appends one history row. at is a local time in Asia/Jakarta.
func (e *env) transition(employeeID, from, to, at string) {
	e.t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04", at, jakarta)
	if err != nil {
		e.t.Fatal(err)
	}
	mustExec(e.t, e.pool, `INSERT INTO employee_status_history (employee_id, from_status, to_status, reason_id, actor_name, created_at)
		VALUES ($1, $2::employee_status, $3::employee_status, $4, 'HR Tester', $5)`, employeeID, from, to, e.reason, ts)
}

func wantActive(t *testing.T, e *env, employeeID string, asOf []time.Time, want []bool) {
	t.Helper()
	got, err := employeestatus.IsActiveOn(context.Background(), e.pool, employeeID, asOf, jakarta)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("IsActiveOn(%v) = %v, want %v", asOf, got, want)
	}
}

// L-AC35 (N7): the status of a date is the to_status of the last row at or before the end of that local date.
// Active, inactive, and reactivated are three separate answers.
func TestIsActiveOn_AC35(t *testing.T) {
	e := newEnv(t)
	emp := e.employee("ACTIVE")
	// INACTIVE is a final status (BR5), so the reactivation goes through SUSPENDED (s3-F1).
	e.transition(emp, "ACTIVE", "SUSPENDED", "2026-03-11 10:00")
	e.transition(emp, "SUSPENDED", "ACTIVE", "2026-06-01 08:00")

	wantActive(t, e, emp,
		dates("2026-03-10", "2026-03-11", "2026-04-15", "2026-05-31", "2026-06-01", "2026-12-01"),
		[]bool{true, false, false, false, true, true})

	// The end of the local date decides: a change at 23:30 local time counts for that date, one at exactly 00:00 of
	// the next date does not (the bound is strict, s3-F2).
	late := e.employee("INACTIVE")
	e.transition(late, "ACTIVE", "INACTIVE", "2026-07-10 23:30")
	wantActive(t, e, late, dates("2026-07-10", "2026-07-09"), []bool{false, true})
	early := e.employee("INACTIVE")
	e.transition(early, "ACTIVE", "INACTIVE", "2026-07-11 00:00")
	wantActive(t, e, early, dates("2026-07-10", "2026-07-11"), []bool{true, false})
}

// L-AC35 (top1-s2-F3): the current status is inactive and the first transition comes after the date. The from_status
// of that transition answers, so 10 March is active although the employee is inactive now.
func TestIsActiveOnBeforeFirstTransition_AC35(t *testing.T) {
	e := newEnv(t)
	emp := e.employee("INACTIVE")
	e.transition(emp, "ACTIVE", "INACTIVE", "2026-03-11 10:00")

	wantActive(t, e, emp, dates("2026-01-05", "2026-03-10", "2026-03-11", "2026-09-01"), []bool{true, true, false, false})

	// A later transition does not change the answer of a date before the first one.
	e.transition(emp, "INACTIVE", "SUSPENDED", "2026-04-01 09:00")
	wantActive(t, e, emp, dates("2026-03-10"), []bool{true})

	// A first transition from a not active status answers inactive before it.
	draft := e.employee("ACTIVE")
	e.transition(draft, "DRAFT", "ACTIVE", "2026-02-01 09:00")
	wantActive(t, e, draft, dates("2026-01-31", "2026-02-01"), []bool{false, true})
}

// An employee with no history row has the current status on every date.
func TestIsActiveOnNoHistoryUsesCurrent(t *testing.T) {
	e := newEnv(t)
	active := e.employee("ACTIVE")
	inactive := e.employee("INACTIVE")
	asOf := dates("2020-01-01", "2026-06-01", "2030-01-01")

	wantActive(t, e, active, asOf, []bool{true, true, true})
	wantActive(t, e, inactive, asOf, []bool{false, false, false})
}

// An empty list answers an empty list. An unknown employee is not active (fail closed).
func TestIsActiveOnEdgeInputs(t *testing.T) {
	e := newEnv(t)
	wantActive(t, e, "no-such-employee", dates("2026-06-01"), []bool{false})
	wantActive(t, e, e.employee("ACTIVE"), nil, []bool{})
}
