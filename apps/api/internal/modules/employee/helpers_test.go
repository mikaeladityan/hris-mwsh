package employee_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const defaultPassword = "Welcome-Default-2026!"

var jakarta = time.FixedZone("WIB", 7*3600)

// clock is the fixed time of every test: 2026-12-22 10:00 in Jakarta.
func clock() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, jakarta) }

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

// env is one test setup: a clean database, two companies (MDL, FLB) with one location each, the Jabatan of
// (div, pos), and the actor "acc" who holds employee:manage.
type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *employee.Service
	logs *logBuffer
	seq  int

	actor              auth.User
	companyMDL         string
	companyFLB         string
	locMDL, locFLB     string
	employeeType       string
	workArrangement    string
	inactiveWorkArr    string
	division, position string
}

// testCredentialKey is the 32-byte key of the credential file in the tests (never a real key).
var testCredentialKey = []byte("0123456789abcdef0123456789abcdef")

// logBuffer captures the log lines of the service under test, so a test can scan them (AC117).
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// seedVersions holds the global versions that the catalog sync wrote into the template database. The access
// reset below empties settings_parameter_versions (it references employees, which reference accounts), so each
// env writes them again. The first env of the package reads them before any reset runs.
var (
	seedOnce     sync.Once
	seedVersions []struct{ key, value string }
)

func readSeedVersions(t testing.TB, pool *pgxpool.Pool) {
	seedOnce.Do(func() {
		rows, err := pool.Query(context.Background(), `SELECT parameter_key, value::text FROM settings_parameter_versions
			WHERE scope_level = 'global' AND effective_to IS NULL AND cancelled_at IS NULL`)
		if err != nil {
			t.Fatalf("read seed versions: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var v struct{ key, value string }
			if err := rows.Scan(&v.key, &v.value); err != nil {
				t.Fatalf("scan seed version: %v", err)
			}
			seedVersions = append(seedVersions, v)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("seed versions: %v", err)
		}
		if len(seedVersions) < 6 {
			t.Fatalf("the template holds %d global versions, want at least the six of hr-core (run test:setup)", len(seedVersions))
		}
	})
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	readSeedVersions(t, pool)
	dbtest.ResetAccessData(t, pool)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	for _, sql := range []string{
		`TRUNCATE employee_number_counters`,
		`TRUNCATE logging_activities`,
		`DELETE FROM locations`,
		`DELETE FROM companies`,
		`DELETE FROM settings_parameter_versions`,
	} {
		mustExec(t, pool, sql)
	}
	for _, v := range seedVersions {
		mustExec(t, pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
			VALUES ($1, 'global', $2::jsonb, '2020-01-01', now())`, v.key, v.value)
	}
	dbtest.SeedBase(t, pool, nil)

	logs := &logBuffer{}
	svc := employee.NewService(pool, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})), clock, "Asia/Jakarta",
		hrsettings.NewPolicy(settings.NewReader()))
	svc.SetImportCredentialKey(testCredentialKey)
	e := &env{t: t, pool: pool, svc: svc, logs: logs}
	e.actor = auth.User{ID: "acc", Email: "acc@example.test", Perms: []string{rbac.EmployeeManage, rbac.CompanyAccessAll}}

	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type'), ('location_type') ON CONFLICT DO NOTHING`)
	locationType := e.item("location_type", "TEST_LT", true)
	e.employeeType = e.item("employee_type", "TEST_ET", true)
	e.workArrangement = e.seeded("work_arrangement", "FULL_WFO")
	e.inactiveWorkArr = e.item("work_arrangement", "TEST_OLD_WA", false)
	e.companyMDL = e.company("MDL")
	e.companyFLB = e.company("FLB")
	e.locMDL = e.location(e.companyMDL, "LMDL", locationType)
	e.locFLB = e.location(e.companyFLB, "LFLB", locationType)
	e.division, e.position = "div", "pos"
	return e
}

// ctx is the context of a request of the actor.
func (e *env) ctx() context.Context { return auth.WithUser(context.Background(), e.actor) }

func (e *env) item(kind, code string, active bool) string {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ($1, $2, $2, $3, now()) ON CONFLICT (kind, code) DO UPDATE SET active = $3`, kind, code, active)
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

func (e *env) newKey() string { return queryString(e.t, e.pool, `SELECT gen_random_uuid()::text`) }

func date(s string) openapi_types.Date {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: d}
}

// body is a valid create request of company MDL with a join date of today, a fresh email, and a fresh key.
func (e *env) body() contract.RequestEmployeeCreate {
	e.t.Helper()
	e.seq++
	birth := date("1990-05-01")
	phone := "081234567890"
	personal := openapi_types.Email(fmt.Sprintf("personal%d@test.local", e.seq))
	login := openapi_types.Email(fmt.Sprintf("new%d@test.local", e.seq))
	return contract.RequestEmployeeCreate{
		CompanyId: e.companyMDL, DivisionId: e.division, PositionId: e.position, LocationId: e.locMDL,
		EmployeeTypeId: e.employeeType, WorkArrangementId: e.workArrangement,
		Email:    &login,
		FullName: "Budi Santoso", JoinDate: date("2026-12-22"), BirthDate: &birth, Phone: &phone, PersonalEmail: &personal,
		IdempotencyKey: e.newKey(),
	}
}

// emailOf makes the optional login email of a create request (T49).
func emailOf(s string) *openapi_types.Email {
	v := openapi_types.Email(s)
	return &v
}

func (e *env) create(in contract.RequestEmployeeCreate) (contract.ResponseEmployee, error) {
	return e.svc.Create(e.ctx(), in)
}

func (e *env) created(in contract.RequestEmployeeCreate) contract.ResponseEmployee {
	e.t.Helper()
	out, err := e.create(in)
	if err != nil {
		e.t.Fatalf("create: %v", err)
	}
	return out
}

// setCounter sets the last used sequence of a company.
func (e *env) setCounter(companyID string, last int) {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO employee_number_counters (company_id, last_value) VALUES ($1, $2)
		ON CONFLICT (company_id) DO UPDATE SET last_value = $2`, companyID, last)
}

// counter returns the last used sequence of a company, or -1 when it has no counter row.
func (e *env) counter(companyID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT COALESCE((SELECT last_value FROM employee_number_counters WHERE company_id = $1), -1)::int`, companyID)
}

// setSetting writes a new global value of a seeded parameter and restores the seed when the test ends. The
// revision trigger of the version table drops the reader cache.
func (e *env) setSetting(key, value string) {
	e.t.Helper()
	old := queryString(e.t, e.pool, `SELECT value::text FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_level = 'global' AND effective_to IS NULL`, key)
	mustExec(e.t, e.pool, `UPDATE settings_parameter_versions SET value = $2::jsonb WHERE parameter_key = $1 AND scope_level = 'global' AND effective_to IS NULL`, key, value)
	e.t.Cleanup(func() {
		mustExec(e.t, e.pool, `UPDATE settings_parameter_versions SET value = $2::jsonb WHERE parameter_key = $1 AND scope_level = 'global' AND effective_to IS NULL`, key, old)
	})
}

// rows counts the rows that a create writes, so a test can prove that nothing was saved.
type rows struct{ employees, profiles, accounts, access, assignments, history, requests, activity int }

func (e *env) rows() rows {
	e.t.Helper()
	return rows{
		employees:   queryInt(e.t, e.pool, `SELECT count(*)::int FROM employees`),
		profiles:    queryInt(e.t, e.pool, `SELECT count(*)::int FROM users WHERE account_id <> 'acc'`),
		accounts:    queryInt(e.t, e.pool, `SELECT count(*)::int FROM accounts`),
		access:      queryInt(e.t, e.pool, `SELECT count(*)::int FROM account_companies`),
		assignments: queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_assignments`),
		history:     queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_status_history`),
		requests:    queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_create_requests`),
		activity:    queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities`),
	}
}

func (e *env) wantNothingSaved(before rows) {
	e.t.Helper()
	if after := e.rows(); after != before {
		e.t.Fatalf("rows changed: before %+v, after %+v; want no change", before, after)
	}
}

// issuePaths returns the first path element of each issue of a validation error, sorted.
func issuePaths(app *httpx.AppError) []string {
	issues, _ := app.Details.([]httpx.Issue)
	out := make([]string, 0, len(issues))
	for _, issue := range issues {
		if len(issue.Path) > 0 {
			out = append(out, fmt.Sprint(issue.Path[0]))
		}
	}
	sort.Strings(out)
	return out
}

// wantCode asserts the status and the machine code of an *httpx.AppError. An empty code skips the code check.
func wantCode(t *testing.T, err error, status int, code string) {
	t.Helper()
	_ = wantAppError(t, err, status, code)
}

// wantAppError is wantCode that also returns the error, for a test that reads its details.
func wantAppError(t *testing.T, err error, status int, code string) *httpx.AppError {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) {
		t.Fatalf("err = %v, want an *httpx.AppError with status %d code %q", err, status, code)
	}
	if app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("err = status %d code %q (%v), want status %d code %q", app.Status, app.Code, err, status, code)
	}
	return app
}
