package calendar_test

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

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// redisSlot is the Redis slot of this package (dbtest.go lists it). The route tests need no Redis: the Guard has
// no act-as store here and the module has no limiter. A test that calls dbtest.Redis uses this slot.
const redisSlot = 15

const testKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// httpEnv mounts the module as cmd/api does: the real Guard, the real request validator, and the response
// validator of the spec.
type httpEnv struct {
	*env
	handler http.Handler
	tokens  *auth.Tokens
	seq     int
	// fx is the fixture that newSourceHTTPEnv built (the calendar, the workflow). Nil for the other helpers.
	fx *fixture
}

func newHTTPEnv(t *testing.T) *httpEnv {
	t.Helper()
	return newHTTPEnvWith(t, nil)
}

// newHTTPEnvWith is newHTTPEnv with a change of the Deps before the module is mounted. The default Deps has the
// environment "test", so the limiter of the submit route is off and needs no Redis.
func newHTTPEnvWith(t *testing.T, change func(*deps.Deps)) *httpEnv {
	t.Helper()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	e := newEnvAt(t, now)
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
		Now:    func() time.Time { return now },
	}
	d.Config.Env = "test"
	if change != nil {
		change(&d)
	}
	calendar.Register(mux, d)
	return &httpEnv{env: e, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk}
}

// token returns an access token of the seeded account with the keys. A refresh token row gives the session.
func (e *httpEnv) token(label string, perms ...string) string {
	e.t.Helper()
	e.seq++
	accountID := acctID(label)
	family := fmt.Sprintf("fam-%s-%d", label, e.seq)
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, accountID, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: accountID, Role: "r", Perms: perms, IsSystem: false, Email: label + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// hrToken is the HR actor: both keys and the all-companies scope.
func (e *httpEnv) hrToken() string {
	return e.token("hr", "calendar:read", "calendar:manage", "company:access:all")
}

// scopedToken is an actor with both keys and company A only.
func (e *httpEnv) scopedToken() string {
	return e.token("scoped-a", "calendar:read", "calendar:manage")
}

// readOnlyToken holds calendar:read and nothing else.
func (e *httpEnv) readOnlyToken() string {
	return e.token("hr", "calendar:read", "company:access:all")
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

func (e *httpEnv) activityLines() int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM logging_activities`)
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

func dataCalendar(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendar {
	t.Helper()
	return data[contract.ResponseCalendar](t, rec, status)
}

func dataCalendarList(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendarList {
	t.Helper()
	return data[contract.ResponseCalendarList](t, rec, status)
}

func dataEntries(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendarEntryList {
	t.Helper()
	return data[contract.ResponseCalendarEntryList](t, rec, status)
}

func dataAssignment(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendarAssignment {
	t.Helper()
	return data[contract.ResponseCalendarAssignment](t, rec, status)
}

func dataAssignmentList(t *testing.T, rec *httptest.ResponseRecorder, status int) contract.ResponseCalendarAssignmentList {
	t.Helper()
	return data[contract.ResponseCalendarAssignmentList](t, rec, status)
}

const calendarsPath = "/api/app/calendar/calendars"
const assignmentsCreatePath = "/api/app/calendar/location-assignments"

func calendarPath(id string) string { return calendarsPath + "/" + id }
