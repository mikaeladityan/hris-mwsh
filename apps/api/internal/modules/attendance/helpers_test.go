package attendance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	apiBase    = "/api/app/attendance"
	unknownID  = "00000000-0000-4000-8000-000000000001"
)

// fixedNow is 10:00 in Jakarta (UTC+7) on 2026-12-23.
var fixedNow = time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC)

// attendanceTables are all the tables of migrations 00030 to 00032. TRUNCATE fires no row trigger, so the append-only
// triggers of punches and corrections do not stop the cleanup.
const attendanceTables = `attendance_geofence_versions, attendance_geofence_exceptions, attendance_records, attendance_devices, attendance_attempts`

// fakePlanned answers a configurable list of occurrences. T10 does not use it; the punch tasks do.
type fakePlanned struct {
	answer plannedwork.Answer
	next   time.Time
	hasNxt bool
}

func (f *fakePlanned) ResolveWork(context.Context, plannedwork.DBTX, string, time.Time) (plannedwork.Answer, error) {
	return f.answer, nil
}

func (f *fakePlanned) NextPlannedStart(context.Context, plannedwork.DBTX, string, time.Time) (time.Time, bool, error) {
	return f.next, f.hasNxt, nil
}

type fakePrivacy struct{ compliant bool }

func (f fakePrivacy) Status(context.Context, dbstore.DBTX, string, time.Time) (privacynotice.Status, error) {
	return privacynotice.Status{Compliant: f.compliant}, nil
}

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	handler http.Handler
	tokens  *auth.Tokens
	issued  map[string]string
	seq     int

	company, other      string // two companies
	location, otherSite string // a location of each company
	planned             *fakePlanned
	now                 time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	mustExec(t, pool, `TRUNCATE `+attendanceTables+` CASCADE`)
	dbtest.ResetAccessData(t, pool)
	mustExec(t, pool, `DELETE FROM logging_activities`)
	mustExec(t, pool, `TRUNCATE employees CASCADE`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('location_type') ON CONFLICT DO NOTHING`)
	locType := queryString(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('location_type', 'ATT_LT', 'ATT_LT', true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)

	e := &env{t: t, pool: pool, issued: map[string]string{}, planned: &fakePlanned{}, now: fixedNow}
	e.company = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('ATA', 'Atta Co', now()) RETURNING id`)
	e.other = queryString(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('ATB', 'Attb Co', now()) RETURNING id`)
	e.location = queryString(t, pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'LA', 'Kantor A', $2, 'Asia/Jakarta', now()) RETURNING id`, e.company, locType)
	e.otherSite = queryString(t, pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'LB', 'Kantor B', $2, 'Asia/Makassar', now()) RETURNING id`, e.other, locType)

	tk, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	redis := dbtest.Redis(t, redisSlot)
	mux := httpx.NewRouter()
	attendance.Register(mux, deps.Deps{
		Pool: pool, Redis: redis, Config: config.Config{BusinessTimeZone: "Asia/Jakarta"}, Tokens: tk,
		Guard:    middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tk, ActAs: rbac.NewActAsStore(redis)}),
		Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time { return e.now },
	}, attendance.Services{
		Settings: settings.NewReader(),
		Planned:  e.planned,
		Privacy:  fakePrivacy{compliant: true},
		Ports: attendance.Ports{
			Overtime: attendanceports.NoOvertimeOrders{}, OpenRequests: attendanceports.NoOpenRequests{}, Opener: attendanceports.NoRequestOpener{},
		},
	})
	e.tokens = tk
	e.handler = dbtest.ValidateResponses(t, httpx.Base(mux))
	return e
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

func queryInt(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var out int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return out
}

// token is an access token of the seeded account "acc" with the keys. IsSystem is false, so a missing key is a real 403.
func (e *env) token(perms ...string) string {
	e.t.Helper()
	name := strings.Join(perms, ",")
	if tok, ok := e.issued[name]; ok {
		return tok
	}
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-att-"+strconv.Itoa(len(e.issued)), "acc", "accfamily", time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: "acc", Role: "role", Perms: perms, Email: "acc@example.test", Fid: "accfamily"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	e.issued[name] = tok
	return tok
}

// hrToken holds the geofence key and the access to every company.
func (e *env) hrToken() string {
	return e.token(rbac.AttendanceGeofenceManage, rbac.CompanyAccessAll)
}

// scopedToken holds the geofence key and an access list of the first company only.
func (e *env) scopedToken() string {
	mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1) ON CONFLICT DO NOTHING`, e.company)
	return e.token(rbac.AttendanceGeofenceManage)
}

func (e *env) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

// data decodes the `data` of a success envelope into dst.
func data(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("envelope: %v (%s)", err, rec.Body.String())
	}
	if err := json.Unmarshal(envelope.Data, dst); err != nil {
		t.Fatalf("data: %v (%s)", err, envelope.Data)
	}
}

// wantStatus fails unless the response has the status; with a code it also checks the error code.
func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	if code == "" {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %s", rec.Body.String())
	}
	if body.Code != code {
		t.Fatalf("code = %q, want %q; body %s", body.Code, code, rec.Body.String())
	}
}

// employee inserts an account and an ACTIVE employee of the company and returns the employee id and the account id.
func (e *env) employee(company string) (employeeID, accountID string) {
	e.t.Helper()
	e.seq++
	accountID = fmt.Sprintf("acc-e%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, accountID, "ACTIVE", "role")
	employeeID = queryString(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', $4, '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("ATT20260101%04d", e.seq), company, accountID, fmt.Sprintf("Karyawan %d", e.seq))
	return employeeID, accountID
}

func newKey(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// punchWithVersion inserts a record and a Clock In punch of the employee that names the geofence version, so the version
// is "in use" (BR11, AC12). It returns the record id.
func (e *env) punchWithVersion(employeeID, locationID, versionID string) string {
	e.t.Helper()
	e.seq++
	recordID := queryString(e.t, e.pool, `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, updated_at)
		VALUES ($1, '2026-12-23', 1, $2, 'WFO', 'Asia/Jakarta', '2026-12-23T02:00:00Z', '2026-12-23T10:00:00Z', now()) RETURNING id`,
		employeeID, locationID)
	mustExec(e.t, e.pool, `INSERT INTO attendance_punches (record_id, employee_id, kind, server_at, geofence_version_id, idempotency_key, request_hash)
		VALUES ($1, $2, 'CLOCK_IN', '2026-12-23T02:00:00Z', $3, $4::uuid, decode(repeat('ab', 32), 'hex'))`,
		recordID, employeeID, versionID, newKey(e.seq))
	return recordID
}
