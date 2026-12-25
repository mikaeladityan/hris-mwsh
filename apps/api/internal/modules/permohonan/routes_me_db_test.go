package permohonan

// The route tests of the eight self-service routes (plan T50). They mount the real routes with the real Guard,
// the real request validator, and the response validator of the spec, over the services of the create tests (fake
// ledger, types, planned work, and storage; real Postgres). CI only.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/config"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// redisSlot is the Redis slot of this package (the Guard reads the act-as session, and the limiter counts in Redis).
const redisSlot = 26

const (
	routeKey1 = "11111111-1111-4111-8111-111111111111"
	routeKey2 = "22222222-2222-4222-8222-222222222222"
	routeKey3 = "33333333-3333-4333-8333-333333333333"
	routeKey4 = "44444444-4444-4444-8444-444444444444"
	routeKey5 = "55555555-5555-4555-8555-555555555555"
	unknownID = "99999999-9999-4999-8999-999999999999"
	meBase    = basePath + "/me"
)

// signedStorage gives a presigned URL. memStorage returns an empty one, which the response schema refuses.
type signedStorage struct{ *memStorage }

func (s signedStorage) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://files.example.test/" + key + "?sig=1", nil
}

// transferReads moves the employee from Makassar to Jakarta on 2027-01-01 (a transfer). The zone of a work date before
// the transfer is the old one (amendment A2, toa2-r1-r1-s0-F2).
type transferReads struct{ validationReads }

func (transferReads) WorkZone(_ context.Context, _ string, on time.Time) (*time.Location, error) {
	name := "Asia/Jakarta"
	if on.Before(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		name = "Asia/Makassar"
	}
	return time.LoadLocation(name)
}

type routeEnv struct {
	*createEnv
	tokens  *auth.Tokens
	handler http.Handler
	redis   *goredis.Client
	issued  int
	tb      *testing.T
}

// newRouteEnv mounts the routes. envName "test" turns the limiter off, as in production tests; any other name turns it on.
func newRouteEnv(t *testing.T, envName string) *routeEnv {
	t.Helper()
	e := &routeEnv{createEnv: newCreateEnv(t), tb: t}
	e.storage = &memStorage{}
	e.svc.Storage = signedStorage{e.storage}
	inner := e.svc.readsFor
	e.svc.readsFor = func(d timeoffports.DBTX) validationReads { return guidReads{transferReads{inner(d)}} }
	// The response schema types employee_id as a GUID, so the two fixture employees get GUID ids.
	execSQL(t, e.pool, `UPDATE employees SET id = $2 WHERE id = $1`, e.emp1, emp1ID)
	execSQL(t, e.pool, `UPDATE employees SET id = $2 WHERE id = $1`, e.emp2, emp2ID)
	e.emp1, e.emp2 = emp1ID, emp2ID
	e.atasan = map[string]string{emp1ID: "mgr"}

	tk, err := auth.NewTokens("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", 15*time.Minute, 30*24*time.Hour)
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
	e.tokens = tk
	e.redis = dbtest.Redis(t, redisSlot)
	d := deps.Deps{
		Pool: e.pool, Redis: e.redis, Config: config.Config{BusinessTimeZone: "Asia/Jakarta", Env: envName}, Tokens: tk,
		Guard:    middleware.NewGuard(middleware.GuardOptions{DB: e.pool, Tokens: tk, ActAs: rbac.NewActAsStore(e.redis)}),
		Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Storage: e.svc.Storage, Now: e.svc.Now,
	}
	mux := httpx.NewRouter()
	mount(mux, d, e.svc)
	e.handler = dbtest.ValidateResponses(t, httpx.Base(mux))
	return e
}

// token is an access token of the account. act is set for an act-as token.
func (e *routeEnv) token(account string, act *auth.ActClaim) string {
	e.tb.Helper()
	e.issued++
	family := "fam-route-" + strconv.Itoa(e.issued)
	// The Guard reads the session state of the actor of an act-as token, so the refresh token family belongs to the actor.
	owner := account
	if act != nil {
		owner = act.Sub
	}
	dbtest.SeedRefreshToken(e.tb, e.pool, "rt-route-"+strconv.Itoa(e.issued), owner, family, time.Hour, false)
	// The Guard takes the keys from the token, so the token carries the keys of the role of the account.
	var role string
	var perms []string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT r.id, r.permissions FROM accounts a JOIN roles r ON r.id = a.role_id WHERE a.id = $1`, account).Scan(&role, &perms); err != nil {
		e.tb.Fatalf("role of %s: %v", account, err)
	}
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: account, Role: role, Perms: perms, Email: account + "@example.test", Fid: family, Act: act},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.tb.Fatal(err)
	}
	return tok
}

func (e *routeEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
	var reader io.Reader
	contentType := ""
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.tb.Fatal(err)
		}
		reader, contentType = bytes.NewReader(raw), "application/json"
	}
	return e.send(method, path, token, contentType, reader)
}

func (e *routeEnv) send(method, path, token, contentType string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func wantHTTP(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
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
		t.Fatalf("code = %q (%v), want %q; body %s", body.Code, err, code, rec.Body.String())
	}
}

func decodeData(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("envelope: %v (%s)", err, rec.Body.String())
	}
	if err := json.Unmarshal(envelope.Data, dst); err != nil {
		t.Fatalf("data: %v (%s)", err, envelope.Data)
	}
}

// annualBody is the create body of three days of annual leave (the dates of annualThreeDays).
func annualBody(key string) map[string]any {
	return map[string]any{
		"kind": "TIME_OFF", "leave_type_id": typeAnnual, "start_date": "2027-01-18", "end_date": "2027-01-20", "idempotency_key": key,
	}
}

func (e *routeEnv) createOwn(t *testing.T, token, key string) contract.ResponsePermohonanRequest {
	t.Helper()
	rec := e.do(http.MethodPost, meBase+"/requests", token, annualBody(key))
	wantHTTP(t, rec, http.StatusCreated, "")
	var out contract.ResponsePermohonanRequest
	decodeData(t, rec, &out)
	return out
}

// S01: each of the eight methods and paths answers 401 with no session (top1-s1-F11).
func TestPermohonanMeRoutes401(t *testing.T) {
	e := newRouteEnv(t, "test")
	routes := []struct{ method, path string }{
		{"GET", "/form-options"}, {"POST", "/requests/preview"}, {"POST", "/requests"}, {"GET", "/requests"},
		{"GET", "/requests/" + unknownID}, {"POST", "/requests/" + unknownID + "/cancel"},
		{"POST", "/requests/" + unknownID + "/cancellations"}, {"GET", "/requests/" + unknownID + "/attachments/" + unknownID},
	}
	for _, r := range routes {
		var body any
		if r.method == http.MethodPost {
			body = map[string]any{"idempotency_key": routeKey1}
		}
		wantHTTP(t, e.do(r.method, meBase+r.path, "", body), http.StatusUnauthorized, "")
	}
}

// tobp2-r1 s40: page 67108865 with take 64 is inside the bounds of api.md and gives the offset 2^32. The 32-bit SQL
// parameter must not wrap it into the first page: the page is empty and the total stays 1.
func TestListOwnFarPageIsEmpty(t *testing.T) {
	e := newRouteEnv(t, "test")
	own := e.token("acc-emp1", nil)
	e.createOwn(t, own, routeKey1)

	rec := e.do(http.MethodGet, meBase+"/requests?page=67108865&take=64", own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var list contract.ResponsePermohonanRequestList
	decodeData(t, rec, &list)
	if len(list.Items) != 0 || list.Total != 1 || list.Page != 67108865 {
		t.Fatalf("far page: %d items, total %d, page %d, want 0, 1, 67108865", len(list.Items), list.Total, list.Page)
	}
	rec = e.do(http.MethodGet, meBase+"/requests?page=1&take=64", own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &list)
	if len(list.Items) != 1 {
		t.Fatalf("first page: %d items, want 1", len(list.Items))
	}
}

// S05, S01: own rows only. Another employee reads nothing of the first one: the list is empty and the detail and the
// attachment answer one 404.
func TestPermohonanMeRoutes(t *testing.T) {
	e := newRouteEnv(t, "test")
	own, other := e.token("acc-emp1", nil), e.token("acc-emp2", nil)

	rec := e.do(http.MethodGet, meBase+"/form-options", own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var options contract.ResponsePermohonanFormOptions
	decodeData(t, rec, &options)
	if options.TimeZone == nil || *options.TimeZone != "Asia/Jakarta" || !options.DayChangeAllowed || len(options.AttendanceKinds) == 0 {
		t.Fatalf("form options = %+v", options)
	}

	created := e.createOwn(t, own, routeKey1)
	if created.Status != contract.PermohonanStatus("PENDING") || created.TimeOff == nil || created.TimeOff.Units != 6 || !created.CanCancel || created.CanDecide {
		t.Fatalf("created = %+v", created)
	}
	if len(created.Steps) != 2 || created.Steps[0].Status != contract.PermohonanStepStatus("WAITING") || created.Steps[0].DueAt == nil {
		t.Fatalf("steps = %+v", created.Steps)
	}
	// A replay of the key answers 200 and the same request (S11).
	rec = e.do(http.MethodPost, meBase+"/requests", own, annualBody(routeKey1))
	wantHTTP(t, rec, http.StatusOK, "")
	var replay contract.ResponsePermohonanRequest
	decodeData(t, rec, &replay)
	if replay.Id != created.Id {
		t.Fatalf("replay gave %s, want %s", replay.Id, created.Id)
	}

	var list contract.ResponsePermohonanRequestList
	rec = e.do(http.MethodGet, meBase+"/requests?status=PENDING&take=10", own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != created.Id || list.Items[0].Units == nil || *list.Items[0].Units != 6 {
		t.Fatalf("own list = %+v", list)
	}
	rec = e.do(http.MethodGet, meBase+"/requests", other, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &list)
	if list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("another employee sees %+v", list)
	}

	wantHTTP(t, e.do(http.MethodGet, meBase+"/requests/"+created.Id, own, nil), http.StatusOK, "")
	notFound := e.do(http.MethodGet, meBase+"/requests/"+created.Id, other, nil)
	wantHTTP(t, notFound, http.StatusNotFound, "NOT_FOUND")
	missing := e.do(http.MethodGet, meBase+"/requests/"+unknownID, own, nil)
	wantHTTP(t, missing, http.StatusNotFound, "NOT_FOUND")
	if notFound.Body.String() == "" || stripRequestID(notFound.Body.String()) != stripRequestID(missing.Body.String()) {
		t.Fatalf("a foreign request and a missing one differ:\n%s\n%s", notFound.Body.String(), missing.Body.String())
	}
	wantHTTP(t, e.do(http.MethodPost, meBase+"/requests/"+created.Id+"/cancel", other, map[string]any{"idempotency_key": routeKey2}), http.StatusNotFound, "NOT_FOUND")

	// The own cancel returns the cancelled request and frees the claims.
	rec = e.do(http.MethodPost, meBase+"/requests/"+created.Id+"/cancel", own, map[string]any{"idempotency_key": routeKey2})
	wantHTTP(t, rec, http.StatusOK, "")
	var cancelled contract.ResponsePermohonanRequest
	decodeData(t, rec, &cancelled)
	if cancelled.Status != contract.PermohonanStatus("CANCELLED") || cancelled.CanCancel {
		t.Fatalf("cancelled = %+v", cancelled)
	}
}

var requestIDField = regexp.MustCompile(`"requestId":"[^"]*",?`)

func stripRequestID(body string) string { return requestIDField.ReplaceAllString(body, "") }

// A guard of the form: a bad work_date is 422, and the zone follows the work date (amendment A2).
func TestFormOptionsZoneBeforeTransfer(t *testing.T) {
	e := newRouteEnv(t, "test")
	own := e.token("acc-emp1", nil)
	zoneOf := func(query string) string {
		rec := e.do(http.MethodGet, meBase+"/form-options"+query, own, nil)
		wantHTTP(t, rec, http.StatusOK, "")
		var out contract.ResponsePermohonanFormOptions
		decodeData(t, rec, &out)
		if out.TimeZone == nil {
			t.Fatalf("no time_zone: %s", rec.Body.String())
		}
		return *out.TimeZone
	}
	if got := zoneOf(""); got != "Asia/Jakarta" {
		t.Fatalf("zone of today = %s, want Asia/Jakarta", got)
	}
	if got := zoneOf("?work_date=2026-12-01"); got != "Asia/Makassar" {
		t.Fatalf("zone before the transfer = %s, want Asia/Makassar", got)
	}
	if got := zoneOf("?work_date=2027-01-05"); got != "Asia/Jakarta" {
		t.Fatalf("zone after the transfer = %s, want Asia/Jakarta", got)
	}
	wantHTTP(t, e.do(http.MethodGet, meBase+"/form-options?work_date=abc", own, nil), http.StatusUnprocessableEntity, "")
}

// movedBefore is a zone reader whose employee moved from Makassar to Jakarta on 2027-01-13, the day of the clock of the
// tests. A work date before the move is in Makassar; the zone of today is Jakarta.
type movedBefore struct{ validationReads }

func (movedBefore) WorkZone(_ context.Context, _ string, on time.Time) (*time.Location, error) {
	name := "Asia/Jakarta"
	if on.Before(time.Date(2027, 1, 13, 0, 0, 0, 0, time.UTC)) {
		name = "Asia/Makassar"
	}
	return time.LoadLocation(name)
}

// Amendment A1: the attendance detail of an own request carries the zone of the work date, not the zone of today or the
// business zone. The correction is for 12 January, before the move, so the zone is Asia/Makassar in the create answer
// and in the own read (tobp2-r1-r1-s16-F1).
func TestOwnAttendanceDetailZone(t *testing.T) {
	e := newRouteEnv(t, "test")
	inner := e.svc.readsFor
	e.svc.readsFor = func(d timeoffports.DBTX) validationReads { return movedBefore{inner(d)} }
	own := e.token("acc-emp1", nil)
	body := map[string]any{
		"kind": "ATTENDANCE", "work_date": "2027-01-12", "attendance_kind": "FORGOT_CLOCK_IN",
		"proposed_in": "2027-01-12T01:00:00.000Z", "reason": "lupa", "idempotency_key": routeKey3,
	}
	rec := e.do(http.MethodPost, meBase+"/requests", own, body)
	wantHTTP(t, rec, http.StatusCreated, "")
	var out contract.ResponsePermohonanRequest
	decodeData(t, rec, &out)
	if out.Attendance == nil || out.Attendance.TimeZone == nil || *out.Attendance.TimeZone != "Asia/Makassar" {
		t.Fatalf("create answer attendance = %+v, want Asia/Makassar", out.Attendance)
	}

	rec = e.do(http.MethodGet, meBase+"/requests/"+out.Id, own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var detail contract.ResponsePermohonanRequest
	decodeData(t, rec, &detail)
	if detail.Attendance == nil || detail.Attendance.TimeZone == nil || *detail.Attendance.TimeZone != "Asia/Makassar" {
		t.Fatalf("own read attendance = %+v, want Asia/Makassar", detail.Attendance)
	}
}

// AB13: an act-as token cannot create, cancel, or open a cancellation. Nothing is written.
func TestPermohonanMeActAsBlocked(t *testing.T) {
	e := newRouteEnv(t, "test")
	rank := 10
	dbtest.SeedPosition(t, e.pool, "pos-plain-ro", &rank, false)
	dbtest.SeedPosition(t, e.pool, "pos-system-ro", nil, true)
	dbtest.SeedRole(t, e.pool, "role-plain-ro", "div", "pos-plain-ro", nil)
	dbtest.SeedRole(t, e.pool, "role-system-ro", "div", "pos-system-ro", nil)
	execSQL(t, e.pool, `UPDATE accounts SET role_id = 'role-plain-ro' WHERE id = 'acc-emp1'`)
	dbtest.SeedAccount(t, e.pool, "acc-actor-ro", "ACTIVE", "role-system-ro")
	session, _, err := rbac.NewActAsStore(e.redis).Start(context.Background(), "acc-actor-ro", "acc-emp1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	act := e.token("acc-emp1", &auth.ActClaim{Sub: "acc-actor-ro", Email: "acc-actor-ro@example.test", SID: session.SID})
	// Two real requests of the employee that the operations can change: a PENDING one to cancel, and an APPROVED one with
	// live future claims to open a cancellation for (tobp2-r1-r1-s16-F2).
	own := e.token("acc-emp1", nil)
	pending := e.createOwn(t, own, routeKey1)
	approvedBody := map[string]any{
		"kind": "TIME_OFF", "leave_type_id": typeAnnual, "start_date": "2027-02-01", "end_date": "2027-02-02", "idempotency_key": routeKey2,
	}
	rec := e.do(http.MethodPost, meBase+"/requests", own, approvedBody)
	wantHTTP(t, rec, http.StatusCreated, "")
	var approved contract.ResponsePermohonanRequest
	decodeData(t, rec, &approved)
	if _, err := e.q.FinishRequest(context.Background(), store.FinishRequestParams{Status: store.PermohonanStatusAPPROVED, ID: approved.Id}); err != nil {
		t.Fatal(err)
	}

	statuses := func() string {
		var out string
		if err := e.pool.QueryRow(context.Background(), `SELECT string_agg(id || ':' || status::text, ',' ORDER BY id) FROM permohonan_requests`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	liveClaims := `SELECT count(*) FROM permohonan_day_claims WHERE released_at IS NULL`
	beforeStatuses, beforeClaims := statuses(), e.count(t, liveClaims)
	beforeRequests, beforeCommands := e.count(t, `SELECT count(*) FROM permohonan_requests`), e.count(t, `SELECT count(*) FROM permohonan_commands`)
	// The ledger fixture records every hold and release (tobp2-r2-r2-s6-F1): a release before the 403 would free the
	// balance while the claims and statuses stay the same.
	beforeReleases, beforeHolds, beforeAvailable := e.ledger.releaseCount(), e.ledger.holdCount(), e.ledger.available.Load()

	for _, r := range []struct {
		path string
		body map[string]any
	}{
		{"/requests", annualBody(routeKey3)},
		{"/requests/" + pending.Id + "/cancel", map[string]any{"idempotency_key": routeKey3}},
		{"/requests/" + approved.Id + "/cancellations", map[string]any{
			"idempotency_key": routeKey4, "days": []any{map[string]any{"work_date": "2027-02-01", "day_part": "FULL"}},
		}},
	} {
		wantHTTP(t, e.do(http.MethodPost, meBase+r.path, act, r.body), http.StatusForbidden, "ACT_AS_BLOCKED")
	}
	// Nothing changed: the same statuses, the same live claims (so the held balance stays), no cancellation row, and no
	// stored command.
	if got := statuses(); got != beforeStatuses {
		t.Fatalf("statuses after the blocked writes: %s, want %s", got, beforeStatuses)
	}
	if got := e.count(t, liveClaims); got != beforeClaims {
		t.Fatalf("%d live claims after the blocked writes, want %d", got, beforeClaims)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != beforeRequests {
		t.Fatalf("%d requests after the blocked writes, want %d", n, beforeRequests)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests WHERE kind = 'CANCELLATION'`); n != 0 {
		t.Fatalf("%d cancellation rows, want 0", n)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_commands`); n != beforeCommands {
		t.Fatalf("%d stored commands after the blocked writes, want %d", n, beforeCommands)
	}
	if got := e.ledger.releaseCount(); got != beforeReleases {
		t.Fatalf("%d releases after the blocked writes, want %d", got, beforeReleases)
	}
	if got, avail := e.ledger.holdCount(), e.ledger.available.Load(); got != beforeHolds || avail != beforeAvailable {
		t.Fatalf("%d holds and %d units available after the blocked writes, want %d and %d", got, avail, beforeHolds, beforeAvailable)
	}
}

// S15: the preview and the cancel route share one bucket per account, and the limiter answers 429. The limiter is on
// for an environment other than "test".
func TestPermohonanMeRateLimited(t *testing.T) {
	e := newRouteEnv(t, "development")
	own := e.token("acc-emp1", nil)
	preview := map[string]any{"kind": "TIME_OFF", "leave_type_id": typeAnnual, "start_date": "2027-01-18", "end_date": "2027-01-20"}
	limited := false
	for range writeRatePerMinute + 5 {
		if rec := e.do(http.MethodPost, meBase+"/requests/preview", own, preview); rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("no 429 after %d previews", writeRatePerMinute+5)
	}
	// The bucket is shared: the cancel route answers 429 for the same account at once.
	wantHTTP(t, e.do(http.MethodPost, meBase+"/requests/"+unknownID+"/cancel", own, map[string]any{"idempotency_key": routeKey5}), http.StatusTooManyRequests, "")
}

// AC29: a cancel body with a valid key and one unknown field answers 422. The request stays PENDING, the hold stays,
// and no activity row is written. The test fails if the handler ignores the field.
func TestCancelUnknownField422_AC29(t *testing.T) {
	e := newRouteEnv(t, "test")
	own := e.token("acc-emp1", nil)
	created := e.createOwn(t, own, routeKey1)
	holds := e.ledger.holdCount()
	activities := e.count(t, `SELECT count(*) FROM logging_activities`)

	rec := e.do(http.MethodPost, meBase+"/requests/"+created.Id+"/cancel", own, map[string]any{"idempotency_key": routeKey2, "reason": "x"})
	wantHTTP(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	var status string
	if err := e.pool.QueryRow(context.Background(), `SELECT status::text FROM permohonan_requests WHERE id = $1`, created.Id).Scan(&status); err != nil || status != "PENDING" {
		t.Fatalf("status = %q (%v), want PENDING", status, err)
	}
	if got := e.ledger.holdCount(); got != holds {
		t.Fatalf("holds = %d, want %d", got, holds)
	}
	if got := e.count(t, `SELECT count(*) FROM logging_activities`); got != activities {
		t.Fatalf("activity rows = %d, want %d", got, activities)
	}
}

// AB7, T84: a create body with one field of authority gives 422 through the route, and nothing is written: no request,
// claim, step, command, activity row, or hold. The same key then creates the request, so the refusals stored nothing
// (tobp2-r1-r1-s29-F1).
func TestCreateTamperedPayloadWritesNothing_AB7(t *testing.T) {
	e := newRouteEnv(t, "test")
	own := e.token("acc-emp1", nil)
	payload := func(extra map[string]any) string {
		body := map[string]any{"kind": "TIME_OFF", "leave_type_id": typeAnnual, "start_date": "2027-01-18", "idempotency_key": routeKey1}
		for k, v := range extra {
			body[k] = v
		}
		return payloadJSON(t, body)
	}
	written := func() int {
		return e.count(t, `SELECT (SELECT count(*) FROM permohonan_requests) + (SELECT count(*) FROM permohonan_day_claims) +
			(SELECT count(*) FROM permohonan_steps) + (SELECT count(*) FROM permohonan_commands) +
			(SELECT count(*) FROM logging_activities) + (SELECT count(*) FROM notifications)`)
	}
	rowsBefore, holdsBefore := written(), e.ledger.holdCount()
	for name, extra := range map[string]map[string]any{
		"status":      {"status": "APPROVED"},
		"units":       {"units": 99},
		"bucket":      {"bucket": "ANNUAL"},
		"approver":    {"approver": "emp1"},
		"steps":       {"steps": []any{map[string]any{"step_order": 1}}},
		"employee_id": {"employee_id": "emp2"},
	} {
		rec := e.multipartCreate(own, func(w *multipart.Writer) { addPayload(w, payload(extra)) })
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("body with %s: status %d (%s), want 422", name, rec.Code, rec.Body.String())
		}
	}
	if got := written(); got != rowsBefore {
		t.Fatalf("%d rows after the refused bodies, want %d", got, rowsBefore)
	}
	if got := e.ledger.holdCount(); got != holdsBefore {
		t.Fatalf("%d holds after the refused bodies, want %d", got, holdsBefore)
	}
	rec := e.multipartCreate(own, func(w *multipart.Writer) { addPayload(w, payload(nil)) })
	wantHTTP(t, rec, http.StatusCreated, "")
}

// A cancellation body repeats the same rule: an unknown field gives 422 before anything is read of the target.
func TestCancellationUnknownField422(t *testing.T) {
	e := newRouteEnv(t, "test")
	own := e.token("acc-emp1", nil)
	path := meBase + "/requests/" + unknownID + "/cancellations"
	// The base body is valid, so the unknown request is what answers: 404. This isolates the cause of the 422 below
	// (tobp2-r1-r1-s17-F2).
	valid := map[string]any{"idempotency_key": routeKey2, "days": []any{map[string]any{"work_date": "2027-02-01", "day_part": "FULL"}}}
	wantHTTP(t, e.do(http.MethodPost, path, own, valid), http.StatusNotFound, "NOT_FOUND")
	valid["employee_id"] = "emp2"
	wantHTTP(t, e.do(http.MethodPost, path, own, valid), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func (e *routeEnv) multipartCreate(token string, build func(w *multipart.Writer)) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	build(w)
	_ = w.Close()
	return e.send(http.MethodPost, meBase+"/requests", token, w.FormDataContentType(), &buf)
}

func addFile(w *multipart.Writer, name, contentType string, data []byte) {
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="files"; filename="`+name+`"`)
	h.Set("Content-Type", contentType)
	part, _ := w.CreatePart(h)
	_, _ = part.Write(data)
}

// addPayload writes the part "payload" with the content type application/json that the spec names for it
// (the request validator refuses a plain text part).
func addPayload(w *multipart.Writer, payload string) {
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="payload"`)
	h.Set("Content-Type", "application/json")
	part, _ := w.CreatePart(h)
	_, _ = part.Write([]byte(payload))
}

func payloadJSON(t *testing.T, body map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// AB8: the upload is checked before storage. A wrong magic byte, a wrong declared type, a fourth file, a part that the form
// does not name, and a file above 5 MiB each fail; no request row and no stored object remain. A good file is stored,
// the request lists it, and the own URL opens it (api.md → /me/requests/{id}/attachments/{aid}).
func TestAttachmentUploadAbuse_AB8(t *testing.T) {
	e := newRouteEnv(t, "test")
	own, other := e.token("acc-emp1", nil), e.token("acc-emp2", nil)
	sick := func(key string) string {
		return payloadJSON(t, map[string]any{"kind": "TIME_OFF", "leave_type_id": typeSick, "start_date": "2027-01-18", "idempotency_key": key})
	}
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01")

	cases := []struct {
		name   string
		build  func(w *multipart.Writer)
		status int
		code   string
	}{
		{"text bytes named png", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey1))
			addFile(w, "x.png", "image/png", []byte("MZ this is an executable"))
		}, http.StatusUnprocessableEntity, CodeAttachmentInvalid},
		{"declared type differs", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey2))
			addFile(w, "x.pdf", "application/pdf", png)
		}, http.StatusUnprocessableEntity, CodeAttachmentInvalid},
		// The spec caps files at maxItems 3, so the request validator answers before the service (the service keeps its
		// own cap for a caller that bypasses the validator).
		{"four files", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey3))
			for range 4 {
				addFile(w, "x.png", "image/png", png)
			}
		}, http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
		{"extra part", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey4))
			_ = w.WriteField("employee_id", "emp2")
		}, http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
		{"above 5 MiB", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey5))
			addFile(w, "x.png", "image/png", append(append([]byte{}, png...), make([]byte, 5<<20)...))
		}, http.StatusRequestEntityTooLarge, CodeFileTooLarge},
		// AB8: a path in the name is refused with 422 and nothing is written (tobp2-r1 s46). Go reads a '/' name as its
		// base name, so the handler must read the raw header.
		{"slash in the name", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey1))
			addFile(w, "folder/bukti.png", "image/png", png)
		}, http.StatusUnprocessableEntity, CodeAttachmentInvalid},
		{"backslash in the name", func(w *multipart.Writer) {
			addPayload(w, sick(routeKey1))
			addFile(w, `folder\bukti.png`, "image/png", png)
		}, http.StatusUnprocessableEntity, CodeAttachmentInvalid},
	}
	for _, c := range cases {
		wantHTTP(t, e.multipartCreate(own, c.build), c.status, c.code)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests after the refused uploads, want 0", n)
	}
	e.storage.mu.Lock()
	stored := len(e.storage.objects)
	e.storage.mu.Unlock()
	if stored != 0 {
		t.Fatalf("%d objects in storage after the refused uploads, want 0", stored)
	}

	rec := e.multipartCreate(own, func(w *multipart.Writer) {
		addPayload(w, sick("66666666-6666-4666-8666-666666666666"))
		addFile(w, "surat dokter.png", "image/png", png)
	})
	wantHTTP(t, rec, http.StatusCreated, "")
	var created contract.ResponsePermohonanRequest
	decodeData(t, rec, &created)
	if len(created.Attachments) != 1 || strings.ContainsAny(created.Attachments[0].Name, `/\`) {
		t.Fatalf("attachments = %+v", created.Attachments)
	}
	path := meBase + "/requests/" + created.Id + "/attachments/" + created.Attachments[0].Id
	rec = e.do(http.MethodGet, path, own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var url contract.ResponsePermohonanAttachmentUrl
	decodeData(t, rec, &url)
	if !strings.HasPrefix(url.Url, "https://files.example.test/") {
		t.Fatalf("url = %q", url.Url)
	}
	wantHTTP(t, e.do(http.MethodGet, path, other, nil), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodGet, meBase+"/requests/"+created.Id+"/attachments/"+unknownID, own, nil), http.StatusNotFound, "NOT_FOUND")
}

// routesWithoutPermission lists "METHOD path" of every registration with noPerm or self, whatever the HTTP method is.
func routesWithoutPermission(src string) []string {
	pattern := regexp.MustCompile(`route\("([A-Z]+) "\+basePath\+"(/[^"]*)",\s*h\.\w+,\s*(noPerm|self)`)
	var got []string
	for _, m := range pattern.FindAllStringSubmatch(src, -1) {
		got = append(got, m[1]+" "+"/api/app/permohonan"+m[2])
	}
	return got
}

// S01: the scan sees every method. A DELETE or a PUT without a permission key shows up in the list, so BSEC001 fails
// on it (tobp2-r1-r1-s17-F1).
func TestRoutesWithoutPermissionSeesEveryMethod(t *testing.T) {
	src := `
	route("GET "+basePath+"/me/a", h.A, self)
	route("DELETE "+basePath+"/me/a/{id}", h.B, noPerm)
	route("PUT "+basePath+"/me/a/{id}", h.C,
		self)
	route("PATCH "+basePath+"/me/c", h.D, perm("x:y"))
	`
	got := routesWithoutPermission(src)
	want := []string{"GET /api/app/permohonan/me/a", "DELETE /api/app/permohonan/me/a/{id}", "PUT /api/app/permohonan/me/a/{id}"}
	if !slices.Equal(got, want) {
		t.Fatalf("routes %v, want %v", got, want)
	}
}

// BSEC001: routes.go registers the eight self-service pairs and no other route without a permission key. The pairs are
// the exact list of the S01 catalog (N12); a ninth /me/ route needs a change of that list and of this test.
func TestPermohonanBSEC001List(t *testing.T) {
	raw, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	got := routesWithoutPermission(string(raw))
	want := []string{
		"GET /api/app/permohonan/me/form-options", "POST /api/app/permohonan/me/requests/preview", "POST /api/app/permohonan/me/requests",
		"GET /api/app/permohonan/me/requests", "GET /api/app/permohonan/me/requests/{id}", "POST /api/app/permohonan/me/requests/{id}/cancel",
		"POST /api/app/permohonan/me/requests/{id}/cancellations", "GET /api/app/permohonan/me/requests/{id}/attachments/{aid}",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("routes without a permission key:\n got %v\nwant %v", got, want)
	}
}
