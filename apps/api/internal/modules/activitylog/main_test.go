package activitylog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 9

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

const day = 24 * time.Hour

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "activitylog"))
}

// env is one test's mounted module: the pool, the handler that cmd/api would serve, and a token per user.
type env struct {
	pool    *pgxpool.Pool
	deps    deps.Deps
	handler http.Handler
	tokens  *auth.Tokens
}

// Users of the env. "reader" holds activity_log:read, "cleaner" holds activity_log:clean, "plain" holds
// no permission, "super" is a system account.
const (
	userReader  = "reader"
	userCleaner = "cleaner"
	userPlain   = "plain"
	userSuper   = "super"
)

// newEnv empties the tables of the module, seeds the four users, and mounts the module routes on a
// test mux behind httpx.Base, as cmd/api does (plan N5). Redis slot 0 only.
func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE logging_activities RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE river_job`); err != nil {
		t.Fatal(err)
	}
	dbtest.ResetAccessData(t, pool)

	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	// A role is unique per (division, position), so each user gets its own position.
	dbtest.SeedPosition(t, pool, "pos-reader", &rank, false)
	dbtest.SeedPosition(t, pool, "pos-cleaner", &rank, false)
	dbtest.SeedPosition(t, pool, "pos-plain", &rank, false)
	dbtest.SeedPosition(t, pool, "syspos", nil, true)
	dbtest.SeedRole(t, pool, "r-reader", "div", "pos-reader", []string{rbac.ActivityLogRead})
	dbtest.SeedRole(t, pool, "r-cleaner", "div", "pos-cleaner", []string{rbac.ActivityLogClean})
	dbtest.SeedRole(t, pool, "r-plain", "div", "pos-plain", nil)
	dbtest.SeedRole(t, pool, "r-super", "div", "syspos", nil)
	for _, u := range []struct{ id, role string }{
		{userReader, "r-reader"}, {userCleaner, "r-cleaner"}, {userPlain, "r-plain"}, {userSuper, "r-super"},
	} {
		dbtest.SeedAccount(t, pool, u.id, "ACTIVE", u.role)
		dbtest.SeedRefreshToken(t, pool, "rt-"+u.id, u.id, "fam-"+u.id, time.Hour, false)
	}

	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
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
	client, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}
	d := deps.Deps{
		Pool:     pool,
		Redis:    dbtest.Redis(t, redisSlot),
		Tokens:   tokens,
		Jobs:     client,
		Validate: validate,
		Now:      time.Now,
		Guard: middleware.NewGuard(middleware.GuardOptions{
			DB: pool, Tokens: tokens, ActAs: rbac.NewActAsStore(dbtest.Redis(t, redisSlot)),
		}),
	}
	mux := httpx.NewRouter()
	Register(mux, d)
	return &env{pool: pool, deps: d, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tokens}
}

// token issues an access token for one of the users, with the permissions of its role.
func (e *env) token(t *testing.T, id string) string {
	t.Helper()
	claims := auth.AccessClaims{Sub: id, Role: "r", Email: id + "@example.test", Fid: "fam-" + id}
	switch id {
	// The reader and the cleaner of the tests written before the company scope hold company:access:all, so they
	// keep the all-rows view and the clean (BR-L2, BR-L6). A scoped reader comes from scopedToken.
	case userReader:
		claims.Perms = []string{rbac.ActivityLogRead, rbac.CompanyAccessAll}
	case userCleaner:
		claims.Perms = []string{rbac.ActivityLogClean, rbac.CompanyAccessAll}
	case userSuper:
		claims.IsSystem = true
	}
	tok, err := e.tokens.EncryptAccess(claims, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// call sends a request through the handler. An empty token sends no Authorization header.
func (e *env) call(method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return body
}

// wantStatus fails unless the response has the status. When the body is an error body it also
// checks the error code ("" skips the check).
func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	body := decode(t, rec)
	if code != "" && body["code"] != code {
		t.Fatalf("code = %v, want %s; body %s", body["code"], code, rec.Body.String())
	}
	return body
}

func dataOf(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	d, ok := body["data"].(map[string]any)
	if !ok || body["status"] != "success" {
		t.Fatalf("not a success envelope: %v", body)
	}
	return d
}

// seedLog inserts one row with an explicit created_at (UTC).
func seedLog(t testing.TB, pool *pgxpool.Pool, email, activity, description string, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO logging_activities (email, activity, description, created_at) VALUES ($1, $2::"LogActivities", $3, $4)`,
		email, activity, description, at.UTC())
	if err != nil {
		t.Fatal(err)
	}
}

// seedSeries inserts count LOGIN rows of one email: row i is i*step older than newest.
func seedSeries(t testing.TB, pool *pgxpool.Pool, email, activity, descPrefix string, count int, newest time.Time, step time.Duration) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO logging_activities (email, activity, description, created_at)
		 SELECT $1, $2::"LogActivities", $3 || ' ' || g, $4::timestamp - (g * $5::bigint) * interval '1 microsecond'
		 FROM generate_series(0, $6::int - 1) AS g`,
		email, activity, descPrefix, newest.UTC(), step.Microseconds(), count)
	if err != nil {
		t.Fatal(err)
	}
}

func countRows(t testing.TB, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
