package user_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Redis slot of this package (list in dbtest.go).
const redisSlot = 8

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "user"))
}

// gid returns a GUID in the 8-4-4-4-12 form. The path and body validators need this form.
func gid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// missing is a well-formed GUID that no row holds. It is not an RFC 9562 version (BR1 regression of the TS test).
const missing = "bbbbbbbb-0000-0000-0000-000000000099"

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	tokens  *auth.Tokens
	handler http.Handler
}

// newEnv mounts the user routes on a test mux with the real guard and the spec validator, then
// resets the access data (the tests of one package share one database clone).
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvOn(t, dbtest.Pool(t))
}

func newEnvOn(t *testing.T, pool *pgxpool.Pool) *env {
	t.Helper()
	tokens, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rdb := dbtest.Redis(t, redisSlot)
	guard := middleware.NewGuard(middleware.GuardOptions{DB: pool, Tokens: tokens, ActAs: rbac.NewActAsStore(rdb)})
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	mux := httpx.NewRouter()
	user.Register(mux, deps.Deps{
		Pool: pool, Redis: rdb, Logger: slog.New(slog.DiscardHandler),
		Tokens: tokens, Guard: guard, Validate: validate, Now: time.Now,
	})
	return &env{t: t, pool: pool, tokens: tokens, handler: dbtest.ValidateResponses(t, httpx.Base(mux))}
}

// token issues an access token for an existing account. The permission keys come from the token. A token of a
// plain actor also holds company:access:all, so the tests written before the company scope keep their all-rows view
// (T12); a test of the scope uses scopedToken.
func (e *env) token(accountID string, system bool, perms ...string) string {
	e.t.Helper()
	return e.scopedToken(accountID, system, append(slices.Clone(perms), rbac.CompanyAccessAll)...)
}

// scopedToken issues an access token with exactly the keys given: no company:access:all unless the caller passes it.
func (e *env) scopedToken(accountID string, system bool, perms ...string) string {
	e.t.Helper()
	tok, err := e.tokens.EncryptAccess(auth.AccessClaims{
		Sub: accountID, Role: "r", Email: email(accountID), Perms: perms, IsSystem: system,
	}, auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)})
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func email(accountID string) string { return accountID + "@example.test" }

// do sends a request. A body of type string goes out as is; any other body goes out as JSON.
func (e *env) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = bytes.NewReader([]byte(b))
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return out
}

// data returns the `data` object of the success envelope. It checks the status and the envelope shape (AC2).
func data(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) map[string]any {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, wantStatus, rec.Body.String())
	}
	body := decodeMap(t, rec)
	if body["status"] != "success" {
		t.Fatalf("envelope status = %v, want success; body %v", body["status"], body)
	}
	d, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("data is not an object: %v", body["data"])
	}
	return d
}

// wantError checks the status, the error class, and the code of an error body. A message other than "" must match.
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, class, code, message string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	body := decodeMap(t, rec)
	if body["success"] != false || body["error"] != class || body["code"] != code {
		t.Fatalf("error body = %v, want %s/%s", body, class, code)
	}
	if message != "" && body["message"] != message {
		t.Fatalf("message = %v, want %q", body["message"], message)
	}
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
}

func contextTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func queryOne[T any](e *env, sql string, args ...any) T {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var v T
	if err := e.pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
	return v
}
