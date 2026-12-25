package app

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// AC112, AB33 (employee BR54): while an account has the flag "must change password", every route under /api/app
// answers 403 PASSWORD_CHANGE_REQUIRED except the allowlist. The test walks the operations of the contract, so a
// route that a module adds and that skips RequireActive fails here.

// appOperation is one operation of the contract under /api/app.
type appOperation struct {
	method, path string
}

func (o appOperation) pattern() string { return o.method + " " + o.path }

// appOperations lists every operation of the contract under /api/app. A path parameter becomes the value "x".
func appOperations(t *testing.T) []appOperation {
	t.Helper()
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var ops []appOperation
	for path, item := range doc.Paths.Map() {
		if !strings.HasPrefix(path, "/api/app/") {
			continue
		}
		for method := range item.Operations() {
			ops = append(ops, appOperation{method: method, path: path})
		}
	}
	slices.SortFunc(ops, func(a, b appOperation) int { return strings.Compare(a.pattern(), b.pattern()) })
	return ops
}

// concretePath fills the path parameters of an operation with a value, so the request matches its pattern.
func concretePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			parts[i] = "x"
		}
	}
	return strings.Join(parts, "/")
}

// routeTableViolations calls every operation with the token of a flagged account. It returns one line for each
// route that is registered, is not on the allowlist, and does not answer 403 PASSWORD_CHANGE_REQUIRED, and one for
// each allowlist route that does. registered counts the operations that the handler routes (a contract operation
// with no route answers the catch-all 404 and is skipped).
func routeTableViolations(t *testing.T, h http.Handler, ops []appOperation, token string, allowlist []string) (violations []string, registered int) {
	t.Helper()
	for _, op := range ops {
		req := httptest.NewRequest(op.method, concretePath(op.path), strings.NewReader(""))
		req.Header.Set("X-BFF-Secret", testSecret)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := bodyOf(t, rec)
		code, _ := body["code"].(string)
		if rec.Code == http.StatusNotFound && code == "NOT_FOUND" && body["message"] == "The requested resource does not exist" {
			continue
		}
		registered++
		refused := rec.Code == http.StatusForbidden && code == middleware.CodePasswordChangeRequired
		switch {
		case slices.Contains(allowlist, op.pattern()) && refused:
			violations = append(violations, op.pattern()+": on the allowlist and still refused")
		case !slices.Contains(allowlist, op.pattern()) && !refused:
			violations = append(violations, op.pattern()+": answered "+http.StatusText(rec.Code)+" "+code+" instead of 403 PASSWORD_CHANGE_REQUIRED")
		}
	}
	return violations, registered
}

// flaggedToken seeds an ACTIVE account with the flag and returns an access token of it.
func flaggedToken(t *testing.T, h http.Handler) string {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, "unit", "")
	dbtest.SeedPosition(t, pool, "staff", &rank, false)
	dbtest.SeedRole(t, pool, "staffrole", "unit", "staff", []string{"employee:manage", "user:update"})
	dbtest.SeedAccount(t, pool, "flagged", "ACTIVE", "staffrole")
	hash, err := auth.HashPassword("Password1!")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE accounts SET password = $1, must_change_password = true WHERE id = 'flagged'`, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO users (id, account_id, first_name, updated_at) VALUES ('u-flagged', 'flagged', 'Flagged', now())`); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"identifier":"flagged@example.test","password":"Password1!"}`))
	req.Header.Set("X-BFF-Secret", testSecret)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", rec.Code, rec.Body.String())
	}
	data, _ := bodyOf(t, rec)["data"].(map[string]any)
	token, _ := data["accessToken"].(string)
	if token == "" {
		t.Fatalf("login gave no access token: %s", rec.Body.String())
	}
	return token
}

// walkHandler is the real handler of cmd/api without the response check of the contract: the walk calls routes
// that the contract does not list (a route of another pipeline) and reads a 403 that some operations do not declare.
func walkHandler(t *testing.T) http.Handler {
	t.Helper()
	jobClient, err := jobs.NewInsertOnlyClient(dbtest.Pool(t))
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(ProcessDeps{
		Config: config.Config{
			Env: "test", BFFSecret: testSecret, PasetoLocalKey: testKeyHex,
			AccessTokenTTLSec: 900, RefreshTokenTTLSec: 2592000, RefreshCookieName: "REFRESH-TOKEN",
			RefreshTokenRetentionDays: 30, S3PresignedTTLSec: 3600,
		},
		Pool: dbtest.Pool(t), Redis: dbtest.Redis(t, redisSlot), Jobs: jobClient, Storage: dbtest.NopStorage{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Started: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAC112_EveryAppRouteRefusesAFlaggedAccountExceptTheAllowlist(t *testing.T) {
	h := walkHandler(t)
	token := flaggedToken(t, h)
	ops := appOperations(t)

	violations, registered := routeTableViolations(t, h, ops, token, middleware.MustChangeAllowlist)
	if registered < 20 {
		t.Fatalf("only %d registered /api/app routes were found: the walk does not reach the route table", registered)
	}
	if len(violations) > 0 {
		t.Fatalf("a route skips the must-change-password guard (BR54):\n%s", strings.Join(violations, "\n"))
	}
	// Every allowlist entry is a registered route of the contract.
	for _, entry := range middleware.MustChangeAllowlist {
		if !slices.ContainsFunc(ops, func(o appOperation) bool { return o.pattern() == entry }) {
			t.Errorf("allowlist entry %q is no operation of the contract", entry)
		}
	}
}

// Positive control: the walk fails for a route that skips the guard, and for an allowlist route that is refused.
func TestAC112_TheWalkFailsOnAnUnguardedRoute(t *testing.T) {
	mux := http.NewServeMux()
	refuse := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":"PASSWORD_CHANGE_REQUIRED"}`))
	}
	mux.HandleFunc("GET /api/app/guarded", refuse)
	mux.HandleFunc("GET /api/app/leak", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("GET /api/app/allowed", refuse)
	ops := []appOperation{{"GET", "/api/app/guarded"}, {"GET", "/api/app/leak"}, {"GET", "/api/app/allowed"}}

	got, registered := routeTableViolations(t, mux, ops, "t", []string{"GET /api/app/allowed"})
	if registered != 3 || len(got) != 2 {
		t.Fatalf("registered %d, violations %v; want 3 and the leak and the refused allowlist route", registered, got)
	}
	if !strings.HasPrefix(got[0], "GET /api/app/leak") || !strings.HasPrefix(got[1], "GET /api/app/allowed") {
		t.Fatalf("violations = %v", got)
	}
}
