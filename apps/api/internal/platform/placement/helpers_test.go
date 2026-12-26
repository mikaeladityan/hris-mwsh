package placement_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// fakePolicy stands in for the Settings reader that the organization wiring will pass (BR25). It is a
// dependency of the unit under test, not the unit itself.
type fakePolicy struct {
	priorities map[string]int32
	backdate   int
}

func (f fakePolicy) Priority(_ context.Context, _ placement.DBTX, typeCode string, _ time.Time) (int32, bool, error) {
	p, ok := f.priorities[typeCode]
	return p, ok, nil
}

func (f fakePolicy) BackdateMaxDays(context.Context, placement.DBTX, time.Time) (int, error) {
	return f.backdate, nil
}

// defaultPolicy is the priority order of ASSUMPTION A3 and the backdate limit N = 90.
func defaultPolicy() fakePolicy {
	return fakePolicy{priorities: map[string]int32{"PRIMARY": 1, "TEMPORARY": 2, "BUSINESS_TRAVEL": 3}, backdate: 90}
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	w    *placement.Writer
	seq  int

	companyA, companyB string
	locA, locB         string
	employeeType       string
	typePrimary        string
	typeTemporary      string
	typeTravel         string
	waFull             string
	waHybrid           string
}

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func ptr[T any](v T) *T { return &v }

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

func queryInt(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var out int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

// newEnv starts with the clock at 2026-12-22 and the default policy.
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvAt(t, date("2026-12-22").Add(12*time.Hour), defaultPolicy())
}

// newEnvAt resets the tables that the tests write, then seeds two companies with one location each and one
// division, position, and role. The work arrangement and assignment type items come from the seed migration (T12).
func newEnvAt(t *testing.T, now time.Time, policy fakePolicy) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	dbtest.SeedDivision(t, pool, "div2", "")

	e := &env{t: t, pool: pool, w: placement.New(policy, func() time.Time { return now })}
	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	locationType := e.item("location_type", "TEST_LT", true)
	e.employeeType = e.item("employee_type", "TEST_ET", true)

	e.companyA = e.company("TCA")
	e.companyB = e.company("TCB")
	e.locA = e.location(e.companyA, "LA", locationType)
	e.locB = e.location(e.companyB, "LB", locationType)

	e.typePrimary = e.seeded("assignment_type", "PRIMARY")
	e.typeTemporary = e.seeded("assignment_type", "TEMPORARY")
	e.typeTravel = e.seeded("assignment_type", "BUSINESS_TRAVEL")
	e.waFull = e.seeded("work_arrangement", "FULL_WFO")
	e.waHybrid = e.seeded("work_arrangement", "HYBRID")
	return e
}

// item returns the id of a list item, inserting it when missing. The item keeps its fixture state across tests.
func (e *env) item(kind, code string, active bool) string {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ($1, $2, $2, $3, now()) ON CONFLICT (kind, code) DO UPDATE SET active = $3`, kind, code, active)
	return queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
}

// seeded returns the id of an item that the seed migration of T12 created.
func (e *env) seeded(kind, code string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2 AND active`, kind, code)
}

func (e *env) company(code string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ($1, $1, now()) RETURNING id`, code)
}

func (e *env) location(companyID, code, locationType string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, $2, $2, $3, 'Asia/Jakarta', now()) RETURNING id`, companyID, code, locationType)
}

// employee inserts an account and an ACTIVE employee of the company, and returns the employee id.
func (e *env) employee(companyID string) string {
	e.t.Helper()
	e.seq++
	account := fmt.Sprintf("acc-e%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	return queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMP20260101%04d", e.seq), companyID, account)
}

// input is a primary assignment of the employee in company A that starts on the date.
func (e *env) input(employeeID, start string) placement.AddInput {
	return placement.AddInput{
		EmployeeID: employeeID, AssignmentTypeID: e.typePrimary, DivisionID: "div", PositionID: "pos",
		LocationID: e.locA, EmployeeTypeID: e.employeeType, WorkArrangementID: e.waFull,
		StartsOn: date(start), DecidedByAccountID: "acc", DecidedByName: "HR Tester",
	}
}

// add runs Add in its own transaction, as a module service does, and commits on success.
func (e *env) add(in placement.AddInput) (placement.Added, error) {
	e.t.Helper()
	var out placement.Added
	err := db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
		var err error
		out, err = e.w.Add(context.Background(), tx, in)
		return err
	})
	return out, err
}

func (e *env) mustAdd(in placement.AddInput) placement.Added {
	e.t.Helper()
	out, err := e.add(in)
	if err != nil {
		e.t.Fatalf("add %+v: %v", in, err)
	}
	return out
}

func (e *env) rowCount(employeeID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE employee_id = $1`, employeeID)
}

// wantApp fails unless err is an *httpx.AppError with the status and code.
func wantApp(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("error = %v, want an AppError with status %d", err, status)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error = %d %s (%s), want %d %s", app.Status, app.Code, app.Message, status, code)
	}
}
