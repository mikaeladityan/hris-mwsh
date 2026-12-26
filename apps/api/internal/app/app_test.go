package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 11

const (
	testSecret = "test-bff-secret-of-at-least-32-chars"
	testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "app"))
}

// testHandler builds the real handler of cmd/api (NewHandler, not a copy) on the test database and Redis.
// rdb may be replaced to test an unhealthy process.
func testHandler(t *testing.T, rdb *goredis.Client) http.Handler {
	t.Helper()
	return testHandlerEnv(t, rdb, "test")
}

// testHandlerEnv is testHandler for another NODE_ENV: the global limiter is off in "test" only.
func testHandlerEnv(t *testing.T, rdb *goredis.Client, env string) http.Handler {
	t.Helper()
	pool := dbtest.Pool(t)
	if rdb == nil {
		rdb = dbtest.Redis(t, redisSlot)
	}
	jobClient, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(ProcessDeps{
		Config: config.Config{
			Env: env, BFFSecret: testSecret, PasetoLocalKey: testKeyHex,
			AccessTokenTTLSec: 900, RefreshTokenTTLSec: 2592000, RefreshCookieName: "REFRESH-TOKEN",
			RefreshTokenRetentionDays: 30, S3PresignedTTLSec: 3600,
		},
		Pool: pool, Redis: rdb, Jobs: jobClient, Storage: dbtest.NopStorage{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Started: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return dbtest.ValidateResponses(t, h)
}

func call(h http.Handler, method, path string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func bodyOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON (status %d): %q", rec.Code, rec.Body.String())
	}
	return body
}

// Every module is mounted on the one router. A request with the BFF credential and no access token
// reaches the guard of the module and answers 401 "Bearer token required". An unmounted route would
// answer the 404 of the router.
func TestEveryModuleIsMounted(t *testing.T) {
	h := testHandler(t, nil)
	for _, route := range []struct{ module, method, path string }{
		{"auth", http.MethodGet, "/api/auth/me"},
		{"me", http.MethodGet, "/api/app/me"},
		{"rbac", http.MethodGet, "/api/app/rbac/divisions"},
		{"user", http.MethodGet, "/api/app/users"},
		{"master", http.MethodGet, "/api/app/master/users"},
		{"activitylog", http.MethodGet, "/api/app/activity-logs"},
	} {
		t.Run(route.module, func(t *testing.T) {
			rec := call(h, route.method, route.path, "X-BFF-Secret", testSecret)

			body := bodyOf(t, rec)
			if rec.Code != http.StatusUnauthorized || body["message"] != "Bearer token required" {
				t.Fatalf("%s %s = %d %v, want 401 Bearer token required", route.method, route.path, rec.Code, body)
			}
		})
	}
}

// The login route is public: a bad body reaches the validator of the real spec.
func TestLoginRouteReachesTheValidator(t *testing.T) {
	h := testHandler(t, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"identifier":"someone"}`)) // the password is required (T49: the email has no format)
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
}

// BR3, AC4: with no BFF credential every operation of the contract, and every path that is not one,
// answers 401 before it does anything else. Only /health is outside.
func TestNoRouteSkipsTheBFFCredential(t *testing.T) {
	h := testHandler(t, nil)
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}

	checked := 0
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			concrete := strings.NewReplacer("{id}", "x", "{slug}", "x", "{jobId}", "1").Replace(path)
			for _, headers := range [][]string{nil, {"X-BFF-Secret", "wrong"}} {
				rec := call(h, method, concrete, headers...)
				if rec.Code != http.StatusUnauthorized || bodyOf(t, rec)["message"] != "BFF credential required" {
					t.Errorf("%s %s with headers %v = %d %s, want 401 BFF credential required", method, concrete, headers, rec.Code, rec.Body.String())
				}
			}
			checked++
		}
	}
	if checked < 50 {
		t.Fatalf("only %d operations checked: the walk over the contract is broken", checked)
	}

	for _, probe := range []struct{ method, path string }{
		{http.MethodGet, "/nothing-here"}, {http.MethodPost, "/health"}, {http.MethodGet, "/health/extra"},
		{http.MethodGet, "/healthz"}, {http.MethodGet, "/"},
	} {
		rec := call(h, probe.method, probe.path)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401: only GET /health skips the credential", probe.method, probe.path, rec.Code)
		}
	}
}

// GET /health is outside the contract and needs no secret: a local probe has none.
func TestHealthNeedsNoCredential(t *testing.T) {
	h := testHandler(t, nil)

	rec := call(h, http.MethodGet, "/health")

	body := bodyOf(t, rec)
	if rec.Code != http.StatusOK || body["status"] != "healthy" || body["database"] != true || body["redis"] != true {
		t.Fatalf("status = %d, body = %v", rec.Code, body)
	}
}

// With Redis down the probe answers 503 "Service Unhealthy" and tells nothing else.
func TestHealthAnswers503WhenRedisIsDown(t *testing.T) {
	dead := goredis.NewClient(&goredis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = dead.Close() })
	h := testHandler(t, dead)

	rec := call(h, http.MethodGet, "/health")

	body := bodyOf(t, rec)
	if rec.Code != http.StatusServiceUnavailable || body["message"] != "Service Unhealthy" {
		t.Fatalf("status = %d, body = %v", rec.Code, body)
	}
	for _, leak := range []string{"127.0.0.1", "refused", "redis", "database"} {
		if strings.Contains(strings.ToLower(rec.Body.String()), leak) {
			t.Fatalf("the body names %q: %s", leak, rec.Body.String())
		}
	}
	// The other routes still ask for the credential while Redis is down.
	if rec := call(h, http.MethodGet, "/api/auth/me"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}
