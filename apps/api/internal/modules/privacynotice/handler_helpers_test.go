package privacynotice_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// redisSlot is the Redis slot of this package (dbtest.go lists it as 18). The route tests need no Redis: the Guard
// has no act-as store here and the module has no limiter. A test that calls dbtest.Redis uses this slot.
const redisSlot = 18

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

const (
	versionsPath = "/api/app/privacy-notice/versions"
)

func versionPath(id string) string { return versionsPath + "/" + id }
func submitPath(id string) string  { return versionPath(id) + "/submit" }
func approvePath(id string) string { return versionPath(id) + "/steps/approve" }
func rejectPath(id string) string  { return versionPath(id) + "/steps/reject" }
func newKeyBody() map[string]any   { return map[string]any{"idempotency_key": uuid.NewString()} }

// httpEnv mounts the module as cmd/api does: the real Guard, the real request validator, the real routes, and the
// response validator of the spec. The service tests of T23 to T25 share its fixtures (submitEnv).
//
// The response schema types an account id as a GUID, so the route tests act as accounts whose ids are GUIDs: the
// author and one holder of each review key. The accounts of newSubmitEnv (`hr`, `sec1`, ...) stay for the service tests.
type httpEnv struct {
	*submitEnv
	handler http.Handler
	tokens  *auth.Tokens
	seq     int

	authorID, secID, legalID, boardID string
}

func newHTTPEnv(t *testing.T) *httpEnv {
	t.Helper()
	s := newSubmitEnv(t)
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
	guard := middleware.NewGuard(middleware.GuardOptions{DB: s.pool, Tokens: tk})
	client, err := jobs.NewInsertOnlyClient(s.pool)
	if err != nil {
		t.Fatal(err)
	}
	mux := httpx.NewRouter()
	d := deps.Deps{
		Pool: s.pool, Tokens: tk, Guard: guard, Validate: validate, Jobs: client,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return submitClock },
	}
	d.Config.BusinessTimeZone = "Asia/Jakarta"
	privacynotice.Register(mux, d)
	e := &httpEnv{
		submitEnv: s, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk,
		authorID: uuid.NewString(), secID: uuid.NewString(), legalID: uuid.NewString(), boardID: uuid.NewString(),
	}
	// The author needs no role key: its token carries the keys, and CompanyScope reads `company:access:all` from it.
	dbtest.SeedAccount(t, s.pool, e.authorID, "ACTIVE", "pnv-role")
	s.holder(e.secID, secKey)
	s.holder(e.legalID, legalKey)
	s.holder(e.boardID, boardKey)
	return e
}

// suspendHolders suspends every account whose role holds the key, so that no active account holds it (BR5).
func (e *httpEnv) suspendHolders(key string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `UPDATE accounts SET status = 'SUSPENDED' WHERE role_id IN (SELECT id FROM roles WHERE $1 = ANY(permissions))`, key)
}

// token returns an access token of a seeded account with the keys. A refresh token row gives the session.
func (e *httpEnv) token(accountID string, perms ...string) string {
	e.t.Helper()
	e.seq++
	// refresh_tokens.family_id holds at most 32 characters, so a GUID account id gives its first 8.
	family := fmt.Sprintf("f%d-%.8s", e.seq, accountID)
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

// hrToken is the HR author: read and manage, all companies.
func (e *httpEnv) hrToken() string {
	return e.token(e.authorID, rbac.PrivacyNoticeRead, rbac.PrivacyNoticeManage, rbac.CompanyAccessAll)
}

// readOnlyToken holds privacy-notice:read and the all-companies scope, and nothing else (P-AC29).
func (e *httpEnv) readOnlyToken() string {
	return e.token(e.authorID, rbac.PrivacyNoticeRead, rbac.CompanyAccessAll)
}

// reviewerToken is the token of a holder that newSubmitEnv seeded: the account has company A in its list.
func (e *httpEnv) reviewerToken(id string, key string) string {
	return e.token(id, rbac.PrivacyNoticeRead, key)
}

func (e *httpEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(b)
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

// logLines counts the activity log lines that name the version. The table outlives a test, so the count is scoped
// to the id that the test made.
func (e *httpEnv) logLines(versionID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE '%' || $1 || '%'`, versionID)
}

// data decodes the success envelope into the strict generated type (a mirror type is not allowed, L407).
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

func dataVersion(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponsePrivacyNoticeVersion {
	t.Helper()
	return data[contract.ResponsePrivacyNoticeVersion](t, rec, status)
}

func dataVersionList(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponsePrivacyNoticeVersionList {
	t.Helper()
	return data[contract.ResponsePrivacyNoticeVersionList](t, rec, status)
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

// createBody is a valid create body for company A with the Tetap type and the NEW_PURPOSE category.
func (e *httpEnv) createBody(title string) map[string]any {
	return map[string]any{
		"title": title, "body": "Isi " + title, "company_ids": []string{e.companyA},
		"employee_type_ids": []string{e.typeFT}, "category_ids": []string{e.catPurpose},
	}
}

// createVia makes a draft through the route and returns its id.
func (e *httpEnv) createVia(title string) string {
	e.t.Helper()
	return dataVersion(e.t, e.do(http.MethodPost, versionsPath, e.hrToken(), e.createBody(title)), http.StatusCreated).Id
}

// submitVia submits a draft through the route as HR.
func (e *httpEnv) submitVia(id string) contract.ResponsePrivacyNoticeVersion {
	e.t.Helper()
	return dataVersion(e.t, e.do(http.MethodPost, submitPath(id), e.hrToken(), newKeyBody()), http.StatusOK)
}
