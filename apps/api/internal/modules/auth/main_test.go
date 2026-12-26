package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/auth"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package. Slots 0 to 2 belong to platform/redis, 3 to platform/rbac, 4 to the
// middleware package; T10 (me) takes slot 6.
const redisSlot = 5

const (
	testSecret = "test-bff-secret-of-at-least-32-chars"
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	password   = "Password1!"
	// userAgent is what a test sends unless it says otherwise.
	userAgent = "go-test/1.0"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "auth"))
}

var (
	hashOnce sync.Once
	hashed   string
)

// passwordHash hashes the test password once: argon2id is slow on purpose.
func passwordHash(t testing.TB) string {
	t.Helper()
	hashOnce.Do(func() {
		var err error
		if hashed, err = platformauth.HashPassword(password); err != nil {
			t.Fatal(err)
		}
	})
	return hashed
}

// testClock is the clock of the service under test. It follows the real time until a test sets it. A device session
// test sets it to the instants of its scenario: the grace of 60 s, the idle end, and the absolute end are decided
// against this clock (SP-AC3, SP-AC4, SP-AC7a).
type testClock struct {
	mu    sync.Mutex
	fixed *time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fixed != nil {
		return *c.fixed
	}
	return time.Now()
}

func (c *testClock) isSet() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fixed != nil
}

func (c *testClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fixed = &t
}

// env is one module under test: the handler chain of cmd/api (BFF credential, client IP, request ID,
// recover) around a mux that holds the auth routes.
type env struct {
	t      *testing.T
	h      http.Handler
	pool   *pgxpool.Pool
	rdb    *goredis.Client
	tokens *platformauth.Tokens
	cfg    config.Config
	d      deps.Deps
	clk    *testClock
	// dec is the decision clock of a refresh when a test sets it; prodRead switches to the production Postgres read.
	dec      *testClock
	prodRead *atomic.Bool
	// decides counts the reads of the decision clock: one per refresh decision (SR-BR2).
	decides *atomic.Int64
	// checks counts the password checks of the login service of this env (AC89).
	checks *atomic.Int64
	// setRefreshHook sets the hook that runs in a refresh between the two reads of the token row (SR-AC8).
	setRefreshHook func(hook func(context.Context))
}

// newEnv resets the access data, seeds the base division, position, and role, and mounts the module.
// tune changes the config before the module reads it.
func newEnv(t *testing.T, tune ...func(*config.Config)) *env {
	t.Helper()
	return newEnvWithDeps(t, nil, tune...)
}

// newEnvWithDeps is newEnv with a hook that changes the deps (for example the Pusher) before the module reads them.
func newEnvWithDeps(t *testing.T, tuneDeps func(*deps.Deps), tune ...func(*config.Config)) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	mustExec(t, pool, `TRUNCATE logging_activities, notifications, auth_sessions`)

	rank := 10
	dbtest.SeedDivision(t, pool, "unit", "")
	dbtest.SeedPosition(t, pool, "staff", &rank, false)
	dbtest.SeedRole(t, pool, "staffrole", "unit", "staff", nil)

	cfg := config.Config{
		Env:                       "test",
		RefreshCookieName:         "REFRESH-TOKEN",
		AccessTokenTTLSec:         900,
		RefreshTokenTTLSec:        2592000,
		RefreshTokenRetentionDays: 30,
		BFFSecret:                 testSecret,
	}
	for _, fn := range tune {
		fn(&cfg)
	}

	tokens, err := platformauth.NewTokens(testKeyHex, time.Duration(cfg.AccessTokenTTLSec)*time.Second, time.Duration(cfg.RefreshTokenTTLSec)*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	rdb := dbtest.Redis(t, redisSlot)
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	clk := &testClock{}
	d := deps.Deps{
		Pool:     pool,
		Redis:    rdb,
		Config:   cfg,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Tokens:   tokens,
		Guard:    middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tokens, ActAs: rbac.NewActAsStore(rdb)}),
		Validate: validate,
		Now:      clk.Now,
	}
	if tuneDeps != nil {
		tuneDeps(&d)
	}
	mux := httpx.NewRouter()
	checks := &atomic.Int64{}
	// The decision clock of a refresh (SR-BR2). It follows the service clock, so a device session test that sets that
	// clock decides at the same instant. A test that sets `dec` makes the decision time unlike the host clock and the
	// database clock; a test that sets `prodRead` uses the production read of the Postgres clock.
	dec := &testClock{}
	prodRead := &atomic.Bool{}
	decides := &atomic.Int64{}
	decide := func(ctx context.Context, q devicesession.DBTX) (time.Time, error) {
		decides.Add(1)
		if prodRead.Load() {
			return devicesession.DecisionTime(ctx, q)
		}
		if dec.isSet() {
			return dec.Now(), nil
		}
		return clk.Now(), nil
	}
	setRefreshHook := auth.RegisterWithRefreshHook(mux, d, func(hash, plain string) (bool, error) {
		checks.Add(1)
		return platformauth.VerifyPassword(hash, plain)
	}, decide)
	h := dbtest.ValidateResponses(t, httpx.Base(httpx.Chain(mux, middleware.BFFCredential(testSecret), middleware.ClientIP())))
	return &env{t: t, h: h, pool: pool, rdb: rdb, tokens: tokens, cfg: cfg, d: d, clk: clk, dec: dec, prodRead: prodRead, decides: decides, checks: checks, setRefreshHook: setRefreshHook}
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func scanOne[T any](t testing.TB, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return v
}

// account seeds an ACTIVE account of the base role with the test password and a profile row.
// Its email is <id>@example.test.
func (e *env) account(id string) string {
	e.t.Helper()
	return e.accountWithRole(id, "staffrole")
}

func (e *env) accountWithRole(id, roleID string) string {
	e.t.Helper()
	dbtest.SeedAccount(e.t, e.pool, id, "ACTIVE", roleID)
	mustExec(e.t, e.pool, `UPDATE accounts SET password = $2 WHERE id = $1`, id, passwordHash(e.t))
	mustExec(e.t, e.pool, `INSERT INTO users (id, account_id, first_name, updated_at) VALUES ($1, $2, $3, now())`, "u-"+id, id, "First "+id)
	return id + "@example.test"
}

type reqOpt func(*http.Request)

func withHeader(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }
func withBearer(tok string) reqOpt  { return withHeader("Authorization", "Bearer "+tok) }
func withCookie(name, value string) reqOpt {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: name, Value: value}) }
}
func withIP(ip string) reqOpt { return withHeader("X-Client-IP", ip) }

// do sends one request through the handler chain. A non-nil body is sent as JSON.
func (e *env) do(method, path string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, reader)
	r.Header.Set("X-BFF-Secret", testSecret)
	r.Header.Set("X-Client-IP", "127.0.0.1")
	r.Header.Set("User-Agent", userAgent)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for _, opt := range opts {
		opt(r)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func (e *env) post(path string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, path, body, opts...)
}

func (e *env) get(path string, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodGet, path, nil, opts...)
}

func decode(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON (status %d): %q", rec.Code, rec.Body.String())
	}
	return body
}

// dataOf returns the `data` object of a success envelope.
func dataOf(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	body := decode(t, rec)
	if body["status"] != "success" {
		t.Fatalf("status %d, body %s: want a success envelope", rec.Code, rec.Body.String())
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("data is not an object: %s", rec.Body.String())
	}
	return data
}

// wantError checks the status, the error class, the code, and (when not "") the message of an error body.
func wantError(t testing.TB, rec *httptest.ResponseRecorder, status int, class, code, message string) {
	t.Helper()
	body := decode(t, rec)
	if rec.Code != status || body["error"] != class || body["success"] != false {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body.String(), status, class)
	}
	if code != "" && body["code"] != code {
		t.Fatalf("code = %v, want %s (%s)", body["code"], code, rec.Body.String())
	}
	if message != "" && body["message"] != message {
		t.Fatalf("message = %v, want %q", body["message"], message)
	}
}

// login signs in and returns the session data. It fails the test unless the answer is 200.
func (e *env) login(email string, opts ...reqOpt) map[string]any {
	e.t.Helper()
	rec := e.post("/api/auth/login", map[string]string{"email": email, "password": password}, opts...)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body.String())
	}
	return dataOf(e.t, rec)
}

func str(t testing.TB, m map[string]any, key string) string {
	t.Helper()
	v, ok := m[key].(string)
	if !ok {
		t.Fatalf("%s is not a string in %v", key, m)
	}
	return v
}

func cookieOf(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func countTokens(t testing.TB, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	return scanOne[int](t, pool, `SELECT count(*)::int FROM refresh_tokens WHERE `+where, args...)
}
