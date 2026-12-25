package employee_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

const (
	createPath     = "/api/app/employee/employees"
	formConfigPath = "/api/app/employee/form-config"
)

// httpEnv is env with the module mounted on a test mux as cmd/api mounts it (chain order of
// internal/modules/doc.go). Redis holds the act-as session of the forbid-act-as test.
type httpEnv struct {
	*env
	handler http.Handler
	tokens  *auth.Tokens
	actAs   *platformrbac.ActAsStore
	// redis is the client of the module under test: the link tests fill or close it (AA-AC37).
	redis *goredis.Client
}

// Redis slot of this package (list in dbtest.go).
const redisSlot = 14

func newHTTPEnv(t *testing.T) *httpEnv { return newHTTPEnvAt(t, clock) }

// newHTTPEnvAt is newHTTPEnv with the clock of the module under test.
func newHTTPEnvAt(t *testing.T, now func() time.Time) *httpEnv {
	t.Helper()
	e := newEnv(t)
	tk, err := auth.NewTokens(testKeyHex, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	validate, err := middleware.NewRequestValidator(dbtest.Spec(t)) // the spec is parsed once per test binary
	if err != nil {
		t.Fatal(err)
	}
	redis := dbtest.Redis(t, redisSlot)
	actAs := platformrbac.NewActAsStore(redis)
	guard := middleware.NewGuard(middleware.GuardOptions{DB: e.pool, Tokens: tk, ActAs: actAs})
	mux := httpx.NewRouter()
	jobsClient, err := jobs.NewInsertOnlyClient(e.pool) // the approve route queues the publish job (plan T16)
	if err != nil {
		t.Fatal(err)
	}
	employee.Register(mux, deps.Deps{
		Pool: e.pool, Redis: redis, Jobs: jobsClient, Config: config.Config{
			BusinessTimeZone:    "Asia/Jakarta",
			ImportCredentialKey: base64.StdEncoding.EncodeToString(testCredentialKey), // the HTTP service reads the credential file with the same key as e.svc
		}, Tokens: tk, Guard: guard,
		Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: now,
	})
	// The contract requires GUIDs for the division and the position; the service tests use plain ids.
	e.division = queryString(t, e.pool, `INSERT INTO divisions (id, name, slug, updated_at)
		VALUES (gen_random_uuid()::text, 'Http Division', 'http-division', now()) RETURNING id`)
	e.position = queryString(t, e.pool, `INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
		VALUES (gen_random_uuid()::text, 'Http Position', 'http-position', 10, false, now()) RETURNING id`)
	mustExec(t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, 'http-role', $1, $2, '{}'::text[], now())`, e.division, e.position)
	return &httpEnv{env: e, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk, actAs: actAs, redis: redis}
}

// token returns an access token of the seeded account "acc" with the given permissions. IsSystem is false, so
// a missing key is a real 403.
func (h *httpEnv) token(perms ...string) string {
	h.t.Helper()
	// The sequence keeps the row id unique when one test asks for the same permissions twice.
	h.seq++
	dbtest.SeedRefreshToken(h.t, h.pool, fmt.Sprintf("rt-http-%d", h.seq), "acc", "accfamily", time.Hour, false)
	tok, err := h.tokens.EncryptAccess(
		auth.AccessClaims{Sub: "acc", Role: "role", Perms: perms, IsSystem: false, Email: "acc@example.test", Fid: "accfamily"},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		h.t.Fatal(err)
	}
	return tok
}

func (h *httpEnv) managerToken() string {
	return h.token(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll)
}

func (h *httpEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			h.t.Fatal(err)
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
	h.handler.ServeHTTP(rec, req)
	return rec
}

// payload turns a create request into the JSON object a client sends: no null keys for the absent options.
func payload(t testing.TB, in contract.RequestEmployeeCreate) map[string]any {
	t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for key, value := range out {
		if value == nil {
			delete(out, key)
		}
	}
	return out
}

func wantStatus(t testing.TB, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
}

// wantError checks the status and the machine code of an error body. A "" code is not checked.
func wantError(t testing.TB, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	wantStatus(t, rec, status)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	if code != "" && body["code"] != code {
		t.Fatalf("code = %v, want %s; body %s", body["code"], code, rec.Body.String())
	}
}

// strictData decodes the data of a success envelope and refuses a key that the contract type lacks.
func strictData(t testing.TB, rec *httptest.ResponseRecorder, out any) {
	t.Helper()
	var envelope struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Status != "success" {
		t.Fatalf("status field = %q, want success; body %s", envelope.Status, rec.Body.String())
	}
	dec := json.NewDecoder(bytes.NewReader(envelope.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		t.Fatalf("data does not match the contract: %v\n%s", err, envelope.Data)
	}
}

func TestE_AC_BothRoutesAnswer401WithoutAToken(t *testing.T) {
	h := newHTTPEnv(t)
	wantError(t, h.do(http.MethodGet, formConfigPath, "", nil), http.StatusUnauthorized, "")
	wantError(t, h.do(http.MethodPost, createPath, "", payload(t, h.body())), http.StatusUnauthorized, "")
	if h.rows().employees != 0 {
		t.Fatal("a create without a token saved an employee")
	}
}

func TestE_AC_BothRoutesAnswer403WithoutEmployeeManage(t *testing.T) {
	h := newHTTPEnv(t)
	// employee:read does not give the create or the form config; only employee:manage does.
	token := h.token(platformrbac.EmployeeRead, platformrbac.CompanyAccessAll)
	before := h.rows()
	wantError(t, h.do(http.MethodGet, formConfigPath, token, nil), http.StatusForbidden, "")
	wantError(t, h.do(http.MethodPost, createPath, token, payload(t, h.body())), http.StatusForbidden, "")
	h.wantNothingSaved(before)
}

func TestE_AC11_ACreateOverHTTPAnswers201AndTheResponseNeverHoldsTheDefaultPassword(t *testing.T) {
	h := newHTTPEnv(t)
	rec := h.do(http.MethodPost, createPath, h.managerToken(), payload(t, h.body()))
	wantStatus(t, rec, http.StatusCreated)
	var out contract.ResponseEmployee
	strictData(t, rec, &out)
	if out.Id == "" || out.EmployeeNumber == "" {
		t.Fatalf("response lacks the id or the number: %+v", out)
	}
	if strings.Contains(rec.Body.String(), defaultPassword) {
		t.Fatal("the response body holds the default password")
	}
	// The account summary holds password_change_due_at (a date, BR37); it must hold no password value or hash.
	if body := strings.ToLower(rec.Body.String()); strings.Contains(body, `"password"`) || strings.Contains(body, "password_hash") || strings.Contains(rec.Body.String(), defaultPassword) {
		t.Fatalf("the response body names a password field: %s", rec.Body.String())
	}
	// AA-AC1: the answer holds no link and no token. HR issues the link with its own route.
	if body := strings.ToLower(rec.Body.String()); strings.Contains(body, "token") || strings.Contains(body, "link_url") {
		t.Fatalf("the response body holds a token or a link: %s", rec.Body.String())
	}
	if got := queryInt(t, h.pool, `SELECT count(*)::int FROM employees WHERE id = $1`, out.Id); got != 1 {
		t.Fatalf("employees with the id = %d, want 1", got)
	}
}

func TestE_AC13_AReplayOverHTTPAnswers201WithTheSameEmployeeAndAnotherPayloadAnswers409(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()
	in := payload(t, h.body())

	first := h.do(http.MethodPost, createPath, token, in)
	wantStatus(t, first, http.StatusCreated)
	var created contract.ResponseEmployee
	strictData(t, first, &created)

	replay := h.do(http.MethodPost, createPath, token, in)
	wantStatus(t, replay, http.StatusCreated)
	var again contract.ResponseEmployee
	strictData(t, replay, &again)
	if again.Id != created.Id || again.EmployeeNumber != created.EmployeeNumber {
		t.Fatalf("replay = %s %s, want %s %s", again.Id, again.EmployeeNumber, created.Id, created.EmployeeNumber)
	}
	if got := h.rows().employees; got != 1 {
		t.Fatalf("employees after a replay = %d, want 1", got)
	}

	other := payload(t, h.body())
	other["idempotency_key"] = in["idempotency_key"]
	wantError(t, h.do(http.MethodPost, createPath, token, other), http.StatusConflict, employee.CodeIdempotencyReused)
	if got := h.rows().employees; got != 1 {
		t.Fatalf("employees after a reused key = %d, want 1", got)
	}
}

func TestE_AC32_ABodyWithNikOrBankAccountAnswers422AndSavesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()
	for _, key := range []string{"nik", "bank_account"} {
		before := h.rows()
		in := payload(t, h.body())
		in[key] = "3201010101010001"
		wantError(t, h.do(http.MethodPost, createPath, token, in), http.StatusUnprocessableEntity, "")
		h.wantNothingSaved(before)
	}
}

func TestE_AC3_ABodyWithTheNumberOrTheIdAnswers422AndSavesNothing(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()
	for _, key := range []string{"employee_number", "id"} {
		before := h.rows()
		in := payload(t, h.body())
		in[key] = "MDL-2612-9999"
		wantError(t, h.do(http.MethodPost, createPath, token, in), http.StatusUnprocessableEntity, "")
		h.wantNothingSaved(before)
	}
}

func TestE_AC14_TheFormConfigListsTheAlwaysRequiredFieldsAndTheSettingsList(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()

	rec := h.do(http.MethodGet, formConfigPath, token, nil)
	wantStatus(t, rec, http.StatusOK)
	var out contract.ResponseEmployeeFormConfig
	strictData(t, rec, &out)
	always := []string{"company_id", "full_name", "join_date", "division_id", "position_id",
		"location_id", "employee_type_id", "work_arrangement_id"}
	for _, field := range append(always, "birth_date", "phone") {
		if !slices.Contains(out.RequiredFields, field) {
			t.Fatalf("required_fields = %v, want %q in it", out.RequiredFields, field)
		}
	}
	if slices.Contains(out.RequiredFields, "gender") {
		t.Fatalf("required_fields = %v, gender is not in the seeded Settings list", out.RequiredFields)
	}

	// The Settings list is the source (E-AC9): a changed list changes the answer, with no code change.
	h.setSetting("employee.required_fields", `{"fields":["gender"]}`)
	rec = h.do(http.MethodGet, formConfigPath, token, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &out)
	if !slices.Contains(out.RequiredFields, "gender") || slices.Contains(out.RequiredFields, "phone") {
		t.Fatalf("required_fields = %v, want gender and no phone after the Settings change", out.RequiredFields)
	}
}
