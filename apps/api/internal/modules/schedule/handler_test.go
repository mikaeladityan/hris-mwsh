package schedule_test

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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

const (
	apiPatterns    = "/api/app/schedule/patterns"
	apiAssignments = "/api/app/schedule/assignments"
	apiLookup      = "/api/app/schedule/lookups/employees"
	apiDefaults    = "/api/app/schedule/lookups/pattern-defaults"
)

// httpEnv mounts the module as cmd/api does: the real Guard, the real request validator, and the response validator
// of the spec. It needs no Redis: the Guard has no act-as store and no route here has a limiter.
type httpEnv struct {
	*env
	handler http.Handler
	tokens  *auth.Tokens
}

func newHTTPEnv(t *testing.T, tweak ...func(*deps.Deps)) *httpEnv {
	return newHTTPEnvOpts(t, tweak)
}

// newHTTPEnvWith mounts the module with the options of schedule.Register.
func newHTTPEnvWith(t *testing.T, opts ...schedule.Option) *httpEnv {
	return newHTTPEnvOpts(t, nil, opts...)
}

func newHTTPEnvOpts(t *testing.T, tweak []func(*deps.Deps), opts ...schedule.Option) *httpEnv {
	t.Helper()
	e := newEnv(t)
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
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	mux := httpx.NewRouter()
	d := deps.Deps{
		Pool: e.pool, Tokens: tk, Guard: middleware.NewGuard(middleware.GuardOptions{DB: e.pool, Tokens: tk}), Validate: validate,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return clock },
		Jobs:   client,
	}
	d.Config.Env = "test" // turns the limiter of the import routes off; a test that needs it passes a tweak
	for _, f := range tweak {
		f(&d)
	}
	schedule.Register(mux, d, opts...)
	return &httpEnv{env: e, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk}
}

// token returns an access token of the seeded account "acc" with the keys.
func (e *httpEnv) token(perms ...string) string {
	e.t.Helper()
	e.seq++
	family := fmt.Sprintf("fam-%d", e.seq)
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, "acc", family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: "acc", Role: "r", Perms: perms, Email: "acc@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

func (e *httpEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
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

// routes lists every route of this track with a body that passes the validator, so 401 and 403 come from the chain.
func (e *httpEnv) routes() []struct{ method, path, body string } {
	id := "00000000-0000-4000-8000-000000000001"
	return []struct{ method, path, body string }{
		{"GET", apiPatterns, ""},
		{"POST", apiPatterns, `{}`},
		{"GET", apiPatterns + "/" + id, ""},
		{"PATCH", apiPatterns + "/" + id, `{}`},
		{"POST", apiPatterns + "/" + id + "/versions", `{}`},
		{"PATCH", apiPatterns + "/" + id + "/versions/" + id, `{}`},
		{"POST", apiPatterns + "/" + id + "/versions/" + id + "/cancel", `{}`},
		{"GET", apiAssignments, ""},
		{"POST", apiAssignments, `{}`},
		{"POST", apiAssignments + "/" + id + "/end", `{}`},
		{"POST", apiAssignments + "/" + id + "/cancel", `{}`},
		{"GET", apiLookup, ""},
		{"GET", apiDefaults, ""},
	}
}

func (e *httpEnv) send(method, path, token, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	var raw any
	if body != "" {
		raw = json.RawMessage(body)
	}
	return e.do(method, path, token, raw)
}

// 401 on every route without a token.
func TestRoutesRequireAuthentication(t *testing.T) {
	e := newHTTPEnv(t)
	for _, r := range e.routes() {
		if rec := e.send(r.method, r.path, "", r.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", r.method, r.path, rec.Code)
		}
	}
}

// 403 on every route without the key; a read key does not open a write route; the lookup needs the manage key.
func TestRoutesRequirePermission(t *testing.T) {
	e := newHTTPEnv(t)
	none, read := e.token(), e.token("schedule:read")
	for _, r := range e.routes() {
		if rec := e.send(r.method, r.path, none, r.body); rec.Code != http.StatusForbidden {
			t.Errorf("no key: %s %s = %d, want 403", r.method, r.path, rec.Code)
		}
		if r.method != "GET" || r.path == apiLookup || r.path == apiDefaults {
			if rec := e.send(r.method, r.path, read, r.body); rec.Code != http.StatusForbidden {
				t.Errorf("read key: %s %s = %d, want 403", r.method, r.path, rec.Code)
			}
		}
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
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

// AC30, AB4: a pattern, an assignment, and an employee of company B are 404 for an actor that covers company A only,
// and they are left out of the lists.
func TestCompanyScope(t *testing.T) {
	e := newHTTPEnv(t)
	pattern, err := e.svc.CreatePattern(e.ctx, contract.RequestSchedulePatternCreate{
		CompanyId: e.other, IdempotencyKey: key(), Name: "Lain", PatternType: contract.SchedulePatternTypeSHIFT,
		Shifts: &[]contract.ScheduleShiftInput{shift("A", "07:00", "15:00")}, ValidFrom: date("2027-04-01"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := e.svc.CreateAssignment(e.ctx, contract.RequestScheduleAssignmentCreate{
		IdempotencyKey: key(), PatternId: pattern, TargetLevel: contract.ScheduleTargetLevelCOMPANY, ValidFrom: date("2027-04-10"),
	}); err != nil {
		t.Fatalf("assign: %v", err)
	}
	assignment := e.str(`SELECT id FROM schedule_assignments`)
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)
	tok := e.token("schedule:read", "schedule:manage")

	for _, path := range []string{apiPatterns + "/" + pattern} {
		if rec := e.do("GET", path, tok, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
	if rec := e.do("POST", apiAssignments+"/"+assignment+"/cancel", tok, map[string]any{"reason": "x"}); rec.Code != http.StatusNotFound {
		t.Errorf("cancel assignment = %d, want 404", rec.Code)
	}
	if rec := e.do("POST", apiAssignments, tok, map[string]any{
		"idempotency_key": key(), "pattern_id": pattern, "target_level": "COMPANY", "target_id": nil, "valid_from": "2027-05-01", "valid_until": nil,
	}); rec.Code != http.StatusNotFound {
		t.Errorf("assign with a pattern of company B = %d, want 404", rec.Code)
	}
	if list := decode[contract.ResponseSchedulePatternList](t, e.do("GET", apiPatterns, tok, nil), 200); list.Total != 0 || len(list.Items) != 0 {
		t.Errorf("pattern list holds %d rows of company B", len(list.Items))
	}
	if list := decode[contract.ResponseScheduleAssignmentList](t, e.do("GET", apiAssignments, tok, nil), 200); list.Total != 0 || len(list.Items) != 0 {
		t.Errorf("assignment list holds %d rows of company B", len(list.Items))
	}
}

// AC33 over HTTP: an edit of a begun version answers 422 VERSION_BEGUN.
func TestUpdateBegunVersionOverHTTP(t *testing.T) {
	e := newHTTPEnv(t)
	id := e.createShiftPattern("Pagi", "2027-04-01", shift("P", "07:00", "15:00"))
	e.exec(`UPDATE schedule_pattern_versions SET period = daterange('2027-03-10', upper(period)) WHERE pattern_id = $1`, id)
	versionID, rv := e.versionAt(id, "2027-03-10")
	tok := e.token("schedule:read", "schedule:manage", "company:access:all")
	body := map[string]any{
		"row_version": rv, "valid_from": "2027-03-20", "substitute_start": nil, "substitute_end": nil,
		"shifts": []map[string]any{{"code": "P", "name": "Shift P", "start_time": "08:00", "end_time": "16:00", "ends_next_day": false, "break_minutes": 60, "break_paid": false}},
	}
	rec := e.do("PATCH", apiPatterns+"/"+id+"/versions/"+versionID, tok, body)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "VERSION_BEGUN") {
		t.Fatalf("status = %d, body %s; want 422 VERSION_BEGUN", rec.Code, rec.Body.String())
	}
}

// The happy path of a create, a list, and an employee lookup passes the response validator of the spec.
func TestCreateListAndLookup(t *testing.T) {
	e := newHTTPEnv(t)
	tok := e.token("schedule:read", "schedule:manage", "company:access:all")
	rec := e.do("POST", apiPatterns, tok, map[string]any{
		"company_id": e.company, "idempotency_key": key(), "name": "Pagi", "pattern_type": "SHIFT", "valid_from": "2027-04-01",
		"substitute_start": nil, "substitute_end": nil,
		"shifts": []map[string]any{{"code": "P", "name": "Shift P", "start_time": "07:00", "end_time": "15:00", "ends_next_day": false, "break_minutes": 60, "break_paid": false}},
	})
	created := decode[contract.ResponseSchedulePattern](t, rec, 201)
	if list := decode[contract.ResponseSchedulePatternList](t, e.do("GET", apiPatterns+"?search=pag", tok, nil), 200); list.Total != 1 || list.Items[0].Id != created.Id {
		t.Fatalf("pattern list = %+v", list)
	}
	rec = e.do("POST", apiAssignments, tok, map[string]any{
		"idempotency_key": key(), "pattern_id": created.Id, "target_level": "LOCATION", "target_id": e.location, "valid_from": "2027-04-10", "valid_until": nil,
	})
	assignment := decode[contract.ResponseScheduleAssignment](t, rec, 201)
	if assignment.Status != contract.ScheduleValidityStatusUPCOMING {
		t.Fatalf("status = %s, want UPCOMING", assignment.Status)
	}
	if list := decode[contract.ResponseScheduleAssignmentList](t, e.do("GET", apiAssignments+"?status=UPCOMING", tok, nil), 200); list.Total != 1 {
		t.Fatalf("assignment list total = %d, want 1", list.Total)
	}
	e.seedEntryEmployee()
	if list := decode[contract.ResponseScheduleEmployeeLookupList](t, e.do("GET", apiLookup+"?search=test", tok, nil), 200); list.Total != 1 {
		t.Fatalf("lookup total = %d, want 1", list.Total)
	}
}

// seedEntryEmployee inserts one employee of company A.
func (e *httpEnv) seedEntryEmployee() {
	e.t.Helper()
	e.seq++
	account := fmt.Sprintf("acc-lk-%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	e.exec(`INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Lookup', '2026-01-01', now())`, fmt.Sprintf("EMP20260101%04d", e.seq), e.company, account)
}
