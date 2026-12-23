package calendar_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Account ids in a response must be GUIDs (the Guid pattern of the spec). A test names an account by a label such as
// "hr" or "appr-1"; the account row gets the id acct(label), and its email stays "<label>@example.test".
var acctLabels sync.Map // id -> label

// acct returns the GUID of the account with the label. The same label gives the same id.
func acct(label string) string {
	sum := sha256.Sum256([]byte("calendar-test-account/" + label))
	h := hex.EncodeToString(sum[:16])
	id := h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
	acctLabels.Store(id, label)
	return id
}

// acctID accepts a label or an id and returns the id.
func acctID(labelOrID string) string {
	if len(labelOrID) == 36 {
		return labelOrID
	}
	return acct(labelOrID)
}

// relabel puts the labels back into a text that holds account ids, so an expectation reads "appr-1" and not a GUID.
func relabel(text string) string {
	acctLabels.Range(func(id, label any) bool {
		text = strings.ReplaceAll(text, id.(string), label.(string))
		return true
	})
	return text
}

// seedAccount inserts an active or other account under the label and returns its id.
func seedAccount(t testing.TB, pool *pgxpool.Pool, label, status, roleID string) string {
	t.Helper()
	id := acct(label)
	dbtest.SeedAccount(t, pool, id, status, roleID)
	mustExec(t, pool, `UPDATE accounts SET email = $2 WHERE id = $1`, id, label+"@example.test")
	return id
}

// seedRoleOf inserts a role with its own division and position: the pair of a role is unique.
func seedRoleOf(t testing.TB, pool *pgxpool.Pool, label string, perms []string) string {
	t.Helper()
	rank := 5
	dbtest.SeedDivision(t, pool, "div-"+label, "")
	dbtest.SeedPosition(t, pool, "pos-"+label, &rank, false)
	dbtest.SeedRole(t, pool, "role-"+label, "div-"+label, "pos-"+label, perms)
	return "role-" + label
}

// env is one test setup: a clean database and the service with a fixed clock.
//
// Fixtures: company A with locations locJakarta (Asia/Jakarta, UTC+7) and locJayapura (Asia/Jayapura, UTC+9),
// company B with locB. `hr` holds the all scope; `scopedA` has only company A in its access list.
type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *calendar.Service

	companyA, companyB string
	locJakarta         string
	locJayapura        string
	locB               string

	hr      auth.User
	scopedA auth.User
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

// expireImportRun moves the expiry of a run one minute before the fixed clock of the fixtures (day23). The service
// compares expires_at with its own clock, so the database clock would make the test depend on the real time.
func expireImportRun(t testing.TB, pool *pgxpool.Pool, importID string) {
	t.Helper()
	mustExec(t, pool, `UPDATE import_runs SET expires_at = $2 WHERE id = $1`, importID, day23.Add(-time.Minute))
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

// newEnv starts with the clock at 2026-12-23 10:00 UTC (17:00 in Jakarta, 19:00 in Jayapura).
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvAt(t, time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))
}

// newEnvAt resets the tables that the tests write and seeds the fixtures. The clock is fixed at `now`.
func newEnvAt(t *testing.T, now time.Time) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	mustExec(t, pool, `TRUNCATE calendars CASCADE`) // also empties assignments, entries, and changes
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('location_type') ON CONFLICT DO NOTHING`)
	mustExec(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('location_type', 'CAL_TEST_LT', 'CAL_TEST_LT', true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`)
	locationType := queryString(t, pool, `SELECT id FROM reference_list_items WHERE kind = 'location_type' AND code = 'CAL_TEST_LT'`)

	e := &env{t: t, pool: pool}
	e.svc = calendar.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return now }, "Asia/Jakarta")
	e.companyA = e.company("CALA")
	e.companyB = e.company("CALB")
	e.locJakarta = e.location(e.companyA, "LJKT", locationType, "Asia/Jakarta")
	e.locJayapura = e.location(e.companyA, "LJYP", locationType, "Asia/Jayapura")
	e.locB = e.location(e.companyB, "LB", locationType, "Asia/Jakarta")

	rank := 5
	dbtest.SeedDivision(t, pool, "cal-div", "")
	dbtest.SeedPosition(t, pool, "cal-pos", &rank, false)
	dbtest.SeedRole(t, pool, "cal-role", "cal-div", "cal-pos", nil)
	hrID := seedAccount(t, pool, "hr", "ACTIVE", "cal-role")
	scopedID := seedAccount(t, pool, "scoped-a", "ACTIVE", "cal-role")
	mustExec(t, pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, scopedID, e.companyA)
	e.hr = auth.User{ID: hrID, Email: "hr@example.test", Perms: []string{rbac.CalendarRead, rbac.CalendarManage, rbac.CompanyAccessAll}}
	e.scopedA = auth.User{ID: scopedID, Email: "scoped-a@example.test", Perms: []string{rbac.CalendarRead, rbac.CalendarManage}}
	return e
}

func (e *env) company(code string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ($1, $1, now()) RETURNING id`, code)
}

func (e *env) location(companyID, code, locationType, zone string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, $2, $2, $3, $4, now()) RETURNING id`, companyID, code, locationType, zone)
}

// as returns a context that carries the request user, as the authenticate middleware sets it.
func (e *env) as(user auth.User) context.Context {
	return auth.WithUser(context.Background(), user)
}

// newCalendar creates a calendar through the service as `hr`.
func (e *env) newCalendar(companyID, name string, isDefault bool) calendar.Calendar {
	e.t.Helper()
	cal, err := e.svc.CreateCalendar(e.as(e.hr), calendar.CreateCalendarInput{CompanyID: companyID, Name: name, IsDefault: isDefault})
	if err != nil {
		e.t.Fatalf("create calendar %q: %v", name, err)
	}
	return cal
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
