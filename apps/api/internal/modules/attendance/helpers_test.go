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
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const (
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	apiBase    = "/api/app/attendance"
	unknownID  = "00000000-0000-4000-8000-000000000001"
)

// fixedNow is 10:00 in Jakarta (UTC+7) on 2026-12-23.
var fixedNow = time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC)

// attendanceTables are all the tables of migrations 00037 to 00039. TRUNCATE fires no row trigger, so the append-only
// triggers of punches and corrections do not stop the cleanup.
const attendanceTables = `attendance_geofence_versions, attendance_geofence_exceptions, attendance_records, attendance_devices, attendance_attempts`

// fakePlanned answers the planned work of a local date from a map, and the next planned start from a list. A date with
// no entry answers NO_SCHEDULE_MATCH.
type fakePlanned struct {
	answers map[string]plannedwork.Answer
	starts  []time.Time
	// nextErr, when set, makes NextPlannedStart fail. A Clock In reads it only in the rebuild of its own record.
	nextErr error
	// nextSQLFailFor and resolveSQLFailFor name an employee. The reader runs a statement that fails inside the database
	// (division by zero) on the transaction it receives, so the transaction is aborted unless a savepoint holds the failure.
	// A Go error leaves the transaction usable and cannot prove a savepoint (tobd-r3-r3-s1-F2).
	nextSQLFailFor, resolveSQLFailFor string
}

// failInSQL runs a statement that the database rejects.
func failInSQL(ctx context.Context, tx plannedwork.DBTX) error {
	_, err := tx.Exec(ctx, `SELECT 1/0`)
	return err
}

func (f *fakePlanned) ResolveWork(ctx context.Context, tx plannedwork.DBTX, employeeID string, workDate time.Time) (plannedwork.Answer, error) {
	// The failure fires only inside a transaction, which is the savepoint of the judgment job. The record creation step of the
	// job reads the pool; a failure there counts the employee as failed once more and hides what the test proves (tobd-c3).
	if _, inTx := tx.(pgx.Tx); inTx && f.resolveSQLFailFor != "" && employeeID == f.resolveSQLFailFor {
		return plannedwork.Answer{}, failInSQL(ctx, tx)
	}
	if a, ok := f.answers[workDate.Format(time.DateOnly)]; ok {
		return a, nil
	}
	return plannedwork.Answer{WorkDate: workDate, Status: plannedwork.StatusNoScheduleMatch, Reason: plannedwork.ReasonNoAssignment}, nil
}

func (f *fakePlanned) NextPlannedStart(ctx context.Context, tx plannedwork.DBTX, employeeID string, after time.Time) (time.Time, bool, error) {
	if f.nextSQLFailFor != "" && employeeID == f.nextSQLFailFor {
		return time.Time{}, false, failInSQL(ctx, tx)
	}
	if f.nextErr != nil {
		return time.Time{}, false, f.nextErr
	}
	var best time.Time
	for _, s := range f.starts {
		if s.After(after) && (best.IsZero() || s.Before(best)) {
			best = s
		}
	}
	return best, !best.IsZero(), nil
}

type fakePrivacy struct{ compliant bool }

func (f *fakePrivacy) Status(context.Context, dbstore.DBTX, string, time.Time) (privacynotice.Status, error) {
	return privacynotice.Status{Required: !f.compliant, Compliant: f.compliant}, nil
}

// fakePlacement answers the location of every employee.
type fakePlacement struct{ company, location string }

func (f fakePlacement) EffectivePlacement(context.Context, dbstore.DBTX, string, time.Time) (settings.Placement, bool, error) {
	return settings.Placement{CompanyID: f.company, LocationID: f.location}, true, nil
}

// fakeStorage keeps the objects in memory. afterPut runs after a successful Put, so a test can break the commit.
type fakeStorage struct {
	mu       sync.Mutex
	objects  map[string][]byte
	puts     []string
	deletes  []string
	ttls     []time.Duration // the life of each presigned URL that was asked
	afterPut func(key string)
}

func (f *fakeStorage) Put(_ context.Context, key string, body []byte, _ string) error {
	f.mu.Lock()
	f.objects[key] = body
	f.puts = append(f.puts, key)
	hook := f.afterPut
	f.mu.Unlock()
	if hook != nil {
		hook(key)
	}
	return nil
}

func (f *fakeStorage) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	f.deletes = append(f.deletes, key)
	return nil
}

func (f *fakeStorage) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ttls = append(f.ttls, ttl)
	return "https://storage.example.test/" + key, nil
}

func (f *fakeStorage) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.objects)
}

// countingOpener records each request that attendance opens (BR10).
type countingOpener struct {
	mu    sync.Mutex
	calls []attendanceports.OpenRequestInput
}

func (c *countingOpener) OpenRequest(_ context.Context, _ attendanceports.DBTX, in attendanceports.OpenRequestInput) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, in)
	return fmt.Sprintf("req-%d", len(c.calls)), nil
}

// fakeOpenRequests answers the punches that an open request names (BR25).
type fakeOpenRequests struct {
	mu  sync.Mutex
	ids map[string]bool
}

func (f *fakeOpenRequests) OpenRequestPunchIDs(_ context.Context, _ attendanceports.DBTX, punchIDs []string) (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	for _, id := range punchIDs {
		if f.ids[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakeOpenRequests) set(id string, open bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ids[id] = open
}

// fakeOvertime answers the approved orders by local date.
type fakeOvertime struct {
	orders map[string]attendanceports.OvertimeOrder
}

func (f fakeOvertime) ApprovedOrder(_ context.Context, _ attendanceports.DBTX, _ string, day time.Time) (attendanceports.OvertimeOrder, bool, error) {
	o, ok := f.orders[day.Format(time.DateOnly)]
	return o, ok, nil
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
	privacy             *fakePrivacy
	storage             *fakeStorage
	opener              *countingOpener
	openReqs            *fakeOpenRequests
	overtime            fakeOvertime
	windows             *fakeWindows
	timeOff             *fakeTimeOff
	redis               *goredis.Client
	deps                deps.Deps
	services            attendance.Services
	now                 time.Time
	nowMu               sync.Mutex
}

// clock is the clock of the service. A test moves it with setNow.
func (e *env) clock() time.Time {
	e.nowMu.Lock()
	defer e.nowMu.Unlock()
	return e.now
}

func (e *env) setNow(t time.Time) {
	e.nowMu.Lock()
	defer e.nowMu.Unlock()
	e.now = t
}

func newEnv(t *testing.T) *env { return buildEnv(t, true) }

// buildEnv makes the test environment. wireWindows false leaves Ports.OvertimeWindows nil, as a service built before the
// time off wiring (T64) has it.
func buildEnv(t *testing.T, wireWindows bool) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	mustExec(t, pool, `TRUNCATE `+attendanceTables+` CASCADE`)
	dbtest.ResetAccessData(t, pool)
	mustExec(t, pool, `DELETE FROM logging_activities`)
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('location_type') ON CONFLICT DO NOTHING`)
	locType := queryString(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('location_type', 'ATT_LT', 'ATT_LT', true, now())
		ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)
	catalog, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(context.Background(), pool, catalog, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	e := &env{
		t: t, pool: pool, issued: map[string]string{}, now: fixedNow,
		planned: &fakePlanned{answers: map[string]plannedwork.Answer{}}, privacy: &fakePrivacy{compliant: true},
		storage: &fakeStorage{objects: map[string][]byte{}}, opener: &countingOpener{}, openReqs: &fakeOpenRequests{ids: map[string]bool{}},
		overtime: fakeOvertime{orders: map[string]attendanceports.OvertimeOrder{}},
		windows:  &fakeWindows{byDate: map[string][]attendanceports.OvertimeOrder{}},
		timeOff:  &fakeTimeOff{claims: map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}},
	}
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
	e.redis = redis
	mux := httpx.NewRouter()
	e.deps = deps.Deps{
		Pool: pool, Redis: redis, Config: config.Config{BusinessTimeZone: "Asia/Jakarta", Env: "test"}, Tokens: tk,
		Guard:    middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tk, ActAs: rbac.NewActAsStore(redis)}),
		Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Storage: e.storage,
		Now: e.clock,
	}
	e.services = attendance.Services{
		Settings:  settings.NewReader(),
		Planned:   e.planned,
		Privacy:   e.privacy,
		Placement: fakePlacement{company: e.company, location: e.location},
		Ports:     attendance.Ports{Overtime: e.overtime, OpenRequests: e.openReqs, Opener: e.opener},
		TimeOff:   e.timeOff,
	}
	if wireWindows {
		e.services.Ports.OvertimeWindows = e.windows
	}
	attendance.Register(mux, e.deps, e.services)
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

// setSetting changes the global value of a key. Call it before the first request of the test: the Settings reader
// caches the versions that it has read.
func (e *env) setSetting(key, value string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE settings_parameter_versions SET value = $2::jsonb WHERE parameter_key = $1 AND scope_level = 'global' AND effective_to IS NULL`, key, value)
}

// tokenOf is an access token of the account with the keys.
func (e *env) tokenOf(account string, perms ...string) string {
	e.t.Helper()
	name := account + "|" + strings.Join(perms, ",")
	if tok, ok := e.issued[name]; ok {
		return tok
	}
	family := "fam-" + strconv.Itoa(len(e.issued))
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-att-"+strconv.Itoa(len(e.issued)), account, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: account, Role: "role", Perms: perms, Email: account + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	e.issued[name] = tok
	return tok
}

// token is an access token of the seeded account "acc" with the keys. IsSystem is false, so a missing key is a real 403.
func (e *env) token(perms ...string) string { return e.tokenOf("acc", perms...) }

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
