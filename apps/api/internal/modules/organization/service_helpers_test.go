package organization_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// fakePolicy stands in for the Settings adapter that worker A builds in T15 (BR25). It is a dependency of the
// unit under test, never the unit itself. The service depends only on placement.Policy.
type fakePolicy struct {
	priorities map[string]int32
	backdate   int
	// fixedTermYears is L of BR19.
	fixedTermYears int
	// expiryWindow is W of BR22.
	expiryWindow int
}

func (f fakePolicy) ExpiryWindowDays(context.Context, placement.DBTX, time.Time) (int, error) {
	return f.expiryWindow, nil
}

func (f fakePolicy) FixedTermMaxYears(context.Context, placement.DBTX, time.Time) (int, error) {
	return f.fixedTermYears, nil
}

func (f fakePolicy) Priority(_ context.Context, _ placement.DBTX, typeCode string, _ time.Time) (int32, bool, error) {
	p, ok := f.priorities[typeCode]
	return p, ok, nil
}

func (f fakePolicy) BackdateMaxDays(context.Context, placement.DBTX, time.Time) (int, error) {
	return f.backdate, nil
}

// Fixture ids of divisions and positions (GUIDs, as the spec requires).
const (
	divID  = "00000000-0000-4000-8000-0000000000d1"
	div2ID = "00000000-0000-4000-8000-0000000000d2"
	div3ID = "00000000-0000-4000-8000-0000000000d3"
	posID  = "00000000-0000-4000-8000-0000000000a1"
	pos2ID = "00000000-0000-4000-8000-0000000000a2"
)

// defaultPolicy is the priority order of ASSUMPTION A3 and the backdate limit N = 90.
func defaultPolicy() fakePolicy {
	return fakePolicy{priorities: map[string]int32{"PRIMARY": 1, "TEMPORARY": 2, "BUSINESS_TRAVEL": 3}, backdate: 90, fixedTermYears: 5, expiryWindow: 30}
}

// env is one test setup: a clean database and the service with a fixed clock.
//
// Fixtures: company A (locations locA, locA2) and company B (locB); roles "role" = (div, pos) for employee
// accounts, "hrrole" = (div, pos2) with employee:read and employee:manage for the actor "hr", and "role2" =
// (div2, pos) with employee:read, the Jabatan of a division change.
type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *organization.Service
	seq  int

	companyA, companyB string
	locA, locA2, locB  string
	employeeType       string
	typePrimary        string
	typeTemporary      string
	typeTravel         string
	waFull             string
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

// newEnv starts with the clock at 2026-12-22 noon and the default policy.
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvAt(t, "2026-12-22", defaultPolicy())
}

// newEnvAt resets the tables that the tests write and seeds the fixtures. The assignment type and work
// arrangement items come from the seed migration of T12.
func newEnvAt(t *testing.T, today string, policy fakePolicy) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`) // also empties employee_contracts
	mustExec(t, pool, `DELETE FROM contract_types`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	// Division and position ids are GUIDs: the response validator checks the spec pattern. The fixtures of
	// dbtest.SeedBase use text ids, so they are seeded by hand here.
	rank10, rank5 := 10, 5
	dbtest.SeedDivision(t, pool, divID, "")
	dbtest.SeedDivision(t, pool, div2ID, "")
	dbtest.SeedPosition(t, pool, posID, &rank10, false)
	dbtest.SeedPosition(t, pool, pos2ID, &rank5, false)
	dbtest.SeedRole(t, pool, "role", divID, posID, nil)
	dbtest.SeedAccount(t, pool, "acc", "ACTIVE", "role")
	dbtest.SeedRole(t, pool, "role2", div2ID, posID, []string{"employee:read"})
	dbtest.SeedRole(t, pool, "hrrole", divID, pos2ID, []string{"employee:read", "employee:manage"})
	dbtest.SeedAccount(t, pool, "hr", "ACTIVE", "hrrole")
	dbtest.SeedAccount(t, pool, "hr2", "ACTIVE", "hrrole")

	clock := func() time.Time { return date(today).Add(12 * time.Hour) }
	e := &env{t: t, pool: pool}
	e.svc = organization.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), policy, clock, "UTC")

	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	locationType := e.item("location_type", "TEST_LT")
	e.employeeType = e.item("employee_type", "TEST_ET")
	e.companyA = e.company("TCA")
	e.companyB = e.company("TCB")
	e.locA = e.location(e.companyA, "LA", locationType)
	e.locA2 = e.location(e.companyA, "LA2", locationType)
	e.locB = e.location(e.companyB, "LB", locationType)
	e.typePrimary = e.seeded("assignment_type", "PRIMARY")
	e.typeTemporary = e.seeded("assignment_type", "TEMPORARY")
	e.typeTravel = e.seeded("assignment_type", "BUSINESS_TRAVEL")
	e.waFull = e.seeded("work_arrangement", "FULL_WFO")
	return e
}

func (e *env) item(kind, code string) string {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ($1, $2, $2, true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`, kind, code)
	return queryString(e.t, e.pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
}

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

// employee inserts an account on role "role" and an employee of the company in the state.
func (e *env) employee(companyID, status string) string {
	e.t.Helper()
	e.seq++
	account := fmt.Sprintf("acc-e%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	return queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, $4::employee_status, 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMP20260101%04d", e.seq), companyID, account, status)
}

func (e *env) numberOf(employeeID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT employee_number FROM employees WHERE id = $1`, employeeID)
}

func (e *env) accountOf(employeeID string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT account_id FROM employees WHERE id = $1`, employeeID)
}

// hr is a context for the HR actor "hr" with the key and the all-companies scope.
func (e *env) hr() context.Context { return actorCtx("hr", platformrbac.CompanyAccessAll) }

// hrOf is a context for an HR actor that covers only the company on its access list.
func (e *env) hrOf(accountID, companyID string) context.Context {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, accountID, companyID)
	return actorCtx(accountID)
}

func actorCtx(accountID string, extra ...string) context.Context {
	perms := append([]string{"employee:read", "employee:manage"}, extra...)
	return auth.WithUser(context.Background(), auth.User{ID: accountID, Email: accountID + "@example.test", Perms: perms})
}

// input is a primary assignment in company A that starts on the date.
func (e *env) input(start string) organization.AssignmentInput {
	return organization.AssignmentInput{
		IdempotencyKey: newKey(), AssignmentTypeID: e.typePrimary, DivisionID: divID, PositionID: posID,
		LocationID: e.locA, EmployeeTypeID: e.employeeType, WorkArrangementID: e.waFull, StartDate: date(start),
	}
}

var keySeq int

// newKey returns a fresh GUID-shaped idempotency key.
func newKey() string {
	keySeq++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", keySeq)
}

func (e *env) mustAdd(ctx context.Context, employeeID string, in organization.AssignmentInput) string {
	e.t.Helper()
	out, err := e.svc.AddAssignment(ctx, employeeID, in)
	if err != nil {
		e.t.Fatalf("add %+v: %v", in, err)
	}
	return out.Id
}

func (e *env) rowCount(employeeID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_assignments WHERE employee_id = $1`, employeeID)
}

func (e *env) requestCount(accountID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM organization_requests WHERE actor_account_id = $1`, accountID)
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

func dateText(d openapi_types.Date) string { return d.Format(time.DateOnly) }
