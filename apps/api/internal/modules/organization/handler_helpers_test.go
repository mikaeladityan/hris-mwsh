package organization_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// httpEnv mounts the module as cmd/api does: the real Guard, the real request validator, and the response
// validator of the spec. It needs no Redis: the Guard has no act-as store, and no route here has a limiter.
type httpEnv struct {
	*env
	handler http.Handler
	tokens  *auth.Tokens
}

func newHTTPEnv(t *testing.T) *httpEnv { return newHTTPEnvWith(t, defaultPolicy()) }

func newHTTPEnvWith(t *testing.T, policy placement.Policy) *httpEnv {
	t.Helper()
	e := newEnvAt(t, "2026-12-22", defaultPolicy())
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
	guard := middleware.NewGuard(middleware.GuardOptions{DB: e.pool, Tokens: tk})
	mux := httpx.NewRouter()
	d := deps.Deps{
		Pool: e.pool, Tokens: tk, Guard: guard, Validate: validate,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return date("2026-12-22").Add(12 * time.Hour) },
	}
	organization.Register(mux, d, policy)
	return &httpEnv{env: e, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk}
}

// token returns an access token of the seeded account with the keys. A refresh token row gives the session.
func (e *httpEnv) token(accountID string, perms ...string) string {
	e.t.Helper()
	e.seq++
	family := fmt.Sprintf("fam-%s-%d", accountID, e.seq)
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, accountID, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: accountID, Role: "r", Perms: perms, IsSystem: false, Email: accountID + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// hrToken is the HR actor with both keys and the all-companies scope.
func (e *httpEnv) hrToken() string {
	return e.token("hr", "employee:read", "employee:manage", "company:access:all")
}

func (e *httpEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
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

// createBody is the JSON body of a primary assignment in company A that starts on the date.
func (e *httpEnv) createBody(start string) map[string]any {
	return map[string]any{
		"idempotency_key": newKey(), "assignment_type_id": e.typePrimary, "division_id": divID, "position_id": posID,
		"location_id": e.locA, "employee_type_id": e.employeeType, "work_arrangement_id": e.waFull,
		"start_date": start, "end_date": nil, "manager_id": nil,
	}
}

func assignmentsPath(employeeID string) string {
	return "/api/app/organization/employees/" + employeeID + "/assignments"
}

// data decodes the success envelope into out with the strict generated type (a mirror type is not allowed, L407).
func data[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	var envelope struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	var out T
	dec := json.NewDecoder(bytes.NewReader(envelope.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("data does not match the generated type: %v; data %s", err, envelope.Data)
	}
	return out
}

// wantError fails unless the reply has the status and, when code is not empty, the code.
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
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
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != code {
		t.Fatalf("code = %q (err %v), want %q; body %s", body.Code, err, code, rec.Body.String())
	}
}
