package leave

import (
	"bytes"
	"context"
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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const handlerTestKeyHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

// routeEnv mounts the module as cmd/api does: the real Guard, the real request validator, and the response validator
// of the spec. The Guard has no act-as store, so no test here sends an act-as token (the guard test of the middleware
// package covers ACT_AS_BLOCKED); the leave routes need no Redis slot.
type routeEnv struct {
	*ledgerEnv
	handler http.Handler
	tokens  *auth.Tokens
	runner  *AdjustImportRunner
	seq     int
}

func newRouteEnv(t *testing.T) *routeEnv {
	t.Helper()
	l := newLedgerEnv(t)
	// A type made through the API has the numbers of the spec: 1 to 366 days per request, the document from day 1 or more.
	l.settings.fallback = &TypeNumbers{MaxDaysPerRequest: 30, BackdateMaxWorkDays: 7, AttachmentFromDay: 2}
	tk, err := auth.NewTokens(handlerTestKeyHex, 15*time.Minute, 30*24*time.Hour)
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
	mux := httpx.NewRouter()
	d := deps.Deps{
		Pool: l.pool, Tokens: tk, Validate: validate, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Guard: middleware.NewGuard(middleware.GuardOptions{DB: l.pool, Tokens: tk}),
		Now:   func() time.Time { return l.now },
	}
	d.Config.Env = "test"
	jobsClient, err := jobs.NewInsertOnlyClient(l.pool)
	if err != nil {
		t.Fatal(err)
	}
	runner := NewAdjustImportRunner(l.pool, l.ledger, jobsClient, d.Logger, d.Now)
	Register(mux, d, Services{
		Balances:     NewBalances(l.pool, l.ledger, d.Logger, d.Now, time.UTC),
		Types:        NewTypeAdmin(l.pool, l.settings, d.Logger, d.Now, time.UTC),
		Importer:     NewAdjustImporter(l.pool, fixedImportSettings{maxRows: 2000}, d.Now, time.UTC),
		ImportRunner: runner,
	})
	return &routeEnv{ledgerEnv: l, handler: dbtest.ValidateResponses(t, httpx.Base(mux)), tokens: tk, runner: runner}
}

// token returns an access token of an existing account. A refresh token row gives the session.
func (e *routeEnv) token(accountID string, perms ...string) string {
	e.t.Helper()
	e.seq++
	family := fmt.Sprintf("fam-leave-%d", e.seq)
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

// hr is the HR reader and adjuster of all companies. The actor account has no employee row, so it adjusts nobody's own balance.
func (e *routeEnv) hr() string {
	return e.token(e.actor, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll)
}

// scoped holds both keys and no company access: every employee is out of scope.
func (e *routeEnv) scoped() string {
	return e.token(e.actor, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust)
}

func (e *routeEnv) do(method, path, token string, body any) *httptest.ResponseRecorder {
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

// strictData decodes `data` into the contract type and fails on a field that the contract does not name.
func strictData(t testing.TB, rec *httptest.ResponseRecorder, out any) {
	t.Helper()
	var envelope struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	dec := json.NewDecoder(bytes.NewReader(envelope.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		t.Fatalf("data does not match the contract: %v\n%s", err, envelope.Data)
	}
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
}

func (e *routeEnv) activityLines() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM logging_activities`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// bodyWithoutRequestID is the response body with the requestId removed. Every request has its own id, so two answers
// to the same case differ in this one field only. Every other field stays in the comparison (S05).
func bodyWithoutRequestID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v: %s", err, rec.Body.String())
	}
	if _, ok := body["requestId"]; !ok {
		t.Fatalf("body has no requestId: %s", rec.Body.String())
	}
	delete(body, "requestId")
	out, err := json.Marshal(body) // map keys are sorted: the text is stable
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

const adjustKey1 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

func adjustBody(key, bucket string, days float64, reason string) map[string]any {
	return map[string]any{"idempotency_key": key, "bucket": bucket, "days": days, "reason": reason}
}

func TestLeaveBalanceRoutes(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	missing := "11111111-1111-4111-8111-111111111111"

	type route struct {
		method, path string
		body         any
	}
	routes := []route{
		{http.MethodGet, "/api/app/leave/balances", nil},
		{http.MethodGet, "/api/app/leave/balances/" + emp, nil},
		{http.MethodGet, "/api/app/leave/balances/" + emp + "/ledger", nil},
		{http.MethodGet, "/api/app/leave/lookups/employees", nil},
		{http.MethodPost, "/api/app/leave/balances/" + emp + "/adjustments", adjustBody(adjustKey1, "ANNUAL", 1, "Koreksi saldo awal tahun")},
	}
	for _, r := range routes {
		t.Run("401 "+r.method+" "+r.path, func(t *testing.T) {
			wantStatus(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized)
		})
		t.Run("403 "+r.method+" "+r.path, func(t *testing.T) {
			wantStatus(t, e.do(r.method, r.path, e.token(e.actor, rbac.CompanyAccessAll), r.body), http.StatusForbidden)
		})
	}
	// The read key does not open the adjustment, and the adjust key does not open the reads (separate keys).
	wantStatus(t, e.do(http.MethodPost, routes[4].path, e.token(e.actor, rbac.LeaveBalanceRead, rbac.CompanyAccessAll), routes[4].body), http.StatusForbidden)
	wantStatus(t, e.do(http.MethodGet, routes[0].path, e.token(e.actor, rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll), nil), http.StatusForbidden)

	t.Run("HR reads the list, the detail, the ledger, and the lookup", func(t *testing.T) {
		rec := e.do(http.MethodGet, routes[0].path+"?search=Pegawai&sortBy=annual_units&sortOrder=desc", e.hr(), nil)
		wantStatus(t, rec, http.StatusOK)
		var list contract.ResponseLeaveBalanceList
		strictData(t, rec, &list)
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].EmployeeId != emp || list.Items[0].AnnualUnits != 24 ||
			list.Items[0].NextExpiryOn == nil || list.Query["sortBy"] != "annual_units" {
			t.Fatalf("list = %+v", list)
		}

		rec = e.do(http.MethodGet, routes[1].path, e.hr(), nil)
		wantStatus(t, rec, http.StatusOK)
		var detail contract.ResponseLeaveBalanceDetail
		strictData(t, rec, &detail)
		if detail.EmployeeId != emp || len(detail.Balances) != 2 || detail.Balances[0].BalanceUnits != 24 || len(detail.Lots) != 1 ||
			detail.Lots[0].UnitsLeft != 24 {
			t.Fatalf("detail = %+v", detail)
		}

		rec = e.do(http.MethodGet, routes[2].path, e.hr(), nil)
		wantStatus(t, rec, http.StatusOK)
		var ledger contract.ResponseLeaveLedgerList
		strictData(t, rec, &ledger)
		if ledger.Total != 1 || len(ledger.Items) != 1 || ledger.Items[0].Kind != "GRANT" || ledger.Items[0].BalanceUnits != 24 {
			t.Fatalf("ledger = %+v", ledger)
		}

		rec = e.do(http.MethodGet, routes[3].path+"?search=pegawai", e.hr(), nil)
		wantStatus(t, rec, http.StatusOK)
		var lookup contract.ResponseLeaveEmployeeLookup
		strictData(t, rec, &lookup)
		if len(lookup.Items) != 1 || lookup.Items[0].Id != emp {
			t.Fatalf("lookup = %+v", lookup)
		}
	})

	t.Run("404 for a missing employee and for an employee out of scope, with one body", func(t *testing.T) {
		for _, path := range []string{"/api/app/leave/balances/%s", "/api/app/leave/balances/%s/ledger"} {
			gone := e.do(http.MethodGet, fmt.Sprintf(path, missing), e.hr(), nil)
			outside := e.do(http.MethodGet, fmt.Sprintf(path, emp), e.scoped(), nil)
			wantStatus(t, gone, http.StatusNotFound)
			wantStatus(t, outside, http.StatusNotFound)
			if a, b := bodyWithoutRequestID(t, gone), bodyWithoutRequestID(t, outside); a != b {
				t.Fatalf("the two 404 bodies differ:\n%s\n%s", a, b)
			}
		}
		wantStatus(t, e.do(http.MethodPost, fmt.Sprintf("/api/app/leave/balances/%s/adjustments", emp), e.scoped(),
			adjustBody(adjustKey1, "ANNUAL", 1, "Koreksi saldo awal tahun")), http.StatusNotFound)
		var n int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM leave_ledger_entries WHERE kind = 'ADJUST'`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("an out-of-scope adjustment wrote %d entries (err %v)", n, err)
		}
	})

	t.Run("the list and the lookup hold no employee outside the scope", func(t *testing.T) {
		rec := e.do(http.MethodGet, routes[0].path, e.scoped(), nil)
		wantStatus(t, rec, http.StatusOK)
		var list contract.ResponseLeaveBalanceList
		strictData(t, rec, &list)
		if list.Total != 0 || len(list.Items) != 0 {
			t.Fatalf("list = %+v", list)
		}
		rec = e.do(http.MethodGet, routes[3].path, e.scoped(), nil)
		wantStatus(t, rec, http.StatusOK)
		var lookup contract.ResponseLeaveEmployeeLookup
		strictData(t, rec, &lookup)
		if len(lookup.Items) != 0 {
			t.Fatalf("lookup = %+v", lookup)
		}
	})

	t.Run("422 for a search that is too short", func(t *testing.T) {
		wantStatus(t, e.do(http.MethodGet, routes[0].path+"?search=a", e.hr(), nil), http.StatusUnprocessableEntity)
	})
}

func TestLeaveMeRoutesOwnRows_AC24(t *testing.T) {
	e := newRouteEnv(t)
	first, second := e.employee(), e.employee()
	e.grant(first, 24, "2027-01-01")
	e.grant(second, 10, "2027-03-01")
	// Both employees hold no permission key: the two routes need none (S01 exception, plan N12).
	firstToken, secondToken := e.token(e.accountOf(first)), e.token(e.accountOf(second))

	for _, path := range []string{"/api/app/leave/me/balances", "/api/app/leave/me/ledger"} {
		wantStatus(t, e.do(http.MethodGet, path, "", nil), http.StatusUnauthorized)
	}

	var mine contract.ResponseLeaveMyBalances
	rec := e.do(http.MethodGet, "/api/app/leave/me/balances", firstToken, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &mine)
	if len(mine.Balances) != 2 || mine.Balances[0].Bucket != "ANNUAL" || mine.Balances[0].BalanceUnits != 24 || mine.Balances[0].AvailableUnits != 24 ||
		mine.Balances[1].Bucket != "COMPENSATORY" || mine.Balances[1].BalanceUnits != 0 || mine.NextExpiry == nil ||
		mine.NextExpiry.Units != 24 || mine.NextExpiry.ExpiresOn.Format(time.DateOnly) != "2027-01-01" {
		t.Fatalf("first balances = %+v", mine)
	}
	rec = e.do(http.MethodGet, "/api/app/leave/me/balances", secondToken, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &mine)
	if mine.Balances[0].BalanceUnits != 10 {
		t.Fatalf("second balances = %+v", mine)
	}

	// The ledger holds the rows of the token only. A query value for another employee changes nothing.
	var ledger contract.ResponseLeaveMyLedger
	rec = e.do(http.MethodGet, "/api/app/leave/me/ledger?employee_id="+second, firstToken, nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &ledger)
	if len(ledger.Items) != 1 || ledger.Items[0].BalanceUnits != 24 || ledger.NextCursor != nil {
		t.Fatalf("first ledger = %+v", ledger)
	}

	// An account with no employee gets empty buckets, not an error and not the rows of someone else.
	rec = e.do(http.MethodGet, "/api/app/leave/me/balances", e.token(e.actor), nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &mine)
	if len(mine.Balances) != 2 || mine.Balances[0].BalanceUnits != 0 || mine.NextExpiry != nil {
		t.Fatalf("no-employee balances = %+v", mine)
	}
	rec = e.do(http.MethodGet, "/api/app/leave/me/ledger", e.token(e.actor), nil)
	wantStatus(t, rec, http.StatusOK)
	strictData(t, rec, &ledger)
	if len(ledger.Items) != 0 {
		t.Fatalf("no-employee ledger = %+v", ledger)
	}
}

// s01-F1 (S05, BR19, AC24): an HR account whose access list holds company Y alone reads employees of Y and gets 404 for an
// employee of company X. An implementation that opens every company for any non-empty list fails here.
func TestLeaveBalanceOneCompanyScope_AC24(t *testing.T) {
	e := newRouteEnv(t)
	inX, inY := e.employee(), e.employee() // storeEnv seeds both in company X
	var companyY string
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO companies (code, legal_name, updated_at) VALUES ('LVY', 'LVY', now()) RETURNING id`).Scan(&companyY); err != nil {
		t.Fatal(err)
	}
	mustExec(t, e.pool, `UPDATE employees SET company_id = $2 WHERE id = $1`, inY, companyY)
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, e.actor, companyY)
	e.grant(inX, 24, "2027-01-01")
	e.grant(inY, 24, "2027-01-01")
	hrY := e.scoped() // both leave keys and no company:access:all: the list of the account decides

	rec := e.do(http.MethodGet, "/api/app/leave/balances", hrY, nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseLeaveBalanceList
	strictData(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].EmployeeId != inY {
		t.Fatalf("list = %+v, want only the employee of company Y", list)
	}
	rec = e.do(http.MethodGet, "/api/app/leave/lookups/employees?search=pegawai", hrY, nil)
	wantStatus(t, rec, http.StatusOK)
	var lookup contract.ResponseLeaveEmployeeLookup
	strictData(t, rec, &lookup)
	if len(lookup.Items) != 1 || lookup.Items[0].Id != inY {
		t.Fatalf("lookup = %+v, want only the employee of company Y", lookup)
	}
	for _, suffix := range []string{"", "/ledger"} {
		wantStatus(t, e.do(http.MethodGet, "/api/app/leave/balances/"+inY+suffix, hrY, nil), http.StatusOK)
		wantStatus(t, e.do(http.MethodGet, "/api/app/leave/balances/"+inX+suffix, hrY, nil), http.StatusNotFound)
	}
}

// s19-F1 (BR4): lot A is fully held and lot B has free units. The HR list and the own balance both show the date of B.
func TestLeaveNextExpirySkipsAFullyHeldLot(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 4, "2027-01-01") // A
	e.grant(emp, 4, "2028-01-01") // B
	if _, err := e.hold(emp, "s19-request", 4, "2026-06-01"); err != nil {
		t.Fatal(err)
	}

	rec := e.do(http.MethodGet, "/api/app/leave/balances", e.hr(), nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseLeaveBalanceList
	strictData(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].NextExpiryOn == nil || list.Items[0].NextExpiryOn.Format(time.DateOnly) != "2028-01-01" {
		t.Fatalf("list = %+v, want the next expiry 2028-01-01", list.Items)
	}
	rec = e.do(http.MethodGet, "/api/app/leave/me/balances", e.token(e.accountOf(emp)), nil)
	wantStatus(t, rec, http.StatusOK)
	var mine contract.ResponseLeaveMyBalances
	strictData(t, rec, &mine)
	if mine.NextExpiry == nil || mine.NextExpiry.ExpiresOn.Format(time.DateOnly) != "2028-01-01" {
		t.Fatalf("own balance next expiry = %+v, want 2028-01-01", mine.NextExpiry)
	}
}

func TestLeaveLedgerCursor(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	for i := 0; i < 5; i++ {
		e.grant(emp, 2, fmt.Sprintf("%d-01-01", 2027+i))
	}
	token := e.token(e.accountOf(emp))

	var seen []string
	path := "/api/app/leave/me/ledger?limit=2"
	for page := 0; page < 5; page++ {
		rec := e.do(http.MethodGet, path, token, nil)
		wantStatus(t, rec, http.StatusOK)
		var out contract.ResponseLeaveMyLedger
		strictData(t, rec, &out)
		for _, it := range out.Items {
			seen = append(seen, it.Id)
		}
		// s01-F2: five entries and limit 2 give the pages 2, 2, 1. The first two pages carry a cursor, the last does not.
		wantSize := []int{2, 2, 1}[page]
		if len(out.Items) != wantSize {
			t.Fatalf("page %d holds %d items, want %d", page, len(out.Items), wantSize)
		}
		if (out.NextCursor == nil) != (page == 2) {
			t.Fatalf("page %d: next cursor present = %v, want %v", page, out.NextCursor != nil, page != 2)
		}
		if out.NextCursor == nil {
			break
		}
		path = "/api/app/leave/me/ledger?limit=2&cursor=" + *out.NextCursor
	}
	if len(seen) != 5 {
		t.Fatalf("the pages hold %d entries, want 5: %v", len(seen), seen)
	}
	unique := map[string]bool{}
	for _, id := range seen {
		unique[id] = true
	}
	if len(unique) != 5 {
		t.Fatalf("the pages repeat an entry: %v", seen)
	}

	// A cursor that is not ours gives 422, never a wider read.
	wantStatus(t, e.do(http.MethodGet, "/api/app/leave/me/ledger?cursor=not-a-cursor", token, nil), http.StatusUnprocessableEntity)
	wantStatus(t, e.do(http.MethodGet, "/api/app/leave/me/ledger?limit=101", token, nil), http.StatusUnprocessableEntity)
}

// L-AB10 (QA r1 s1-F4): a reason with markup is stored and returned as plain data. The API does not strip or encode it
// for HTML: the decoded JSON string equals the text that HR typed. The web renders it as a text node
// (`leave-balance-detail.test.tsx`, "renders a reason with markup as plain text").
func TestLeaveAdjustReasonMarkupIsPlainData_AB10(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	markup := `<img src=x onerror="alert(1)"><script>alert(2)</script> & "kutip"`

	rec := e.do(http.MethodPost, fmt.Sprintf("/api/app/leave/balances/%s/adjustments", emp), e.hr(), adjustBody(adjustKey1, "ANNUAL", 1, markup))
	wantStatus(t, rec, http.StatusCreated)
	var out contract.ResponseLeaveAdjustment
	strictData(t, rec, &out)
	if len(out.Entries) != 1 || out.Entries[0].Reason == nil || *out.Entries[0].Reason != markup {
		t.Fatalf("adjustment reason = %+v, want the typed text unchanged", out.Entries)
	}

	rec = e.do(http.MethodGet, fmt.Sprintf("/api/app/leave/balances/%s/ledger", emp), e.hr(), nil)
	wantStatus(t, rec, http.StatusOK)
	var ledger contract.ResponseLeaveLedgerList
	strictData(t, rec, &ledger)
	found := false
	for _, item := range ledger.Items {
		if item.Kind == "ADJUST" {
			found = true
			if item.Reason == nil || *item.Reason != markup {
				t.Fatalf("ledger reason = %v, want the typed text unchanged", item.Reason)
			}
		}
	}
	if !found {
		t.Fatalf("no ADJUST item in %+v", ledger.Items)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q, want application/json: a markup reason is never served as HTML", ct)
	}
}

func TestLeaveAdjustActivityLog(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	path := fmt.Sprintf("/api/app/leave/balances/%s/adjustments", emp)
	before := e.activityLines()

	rec := e.do(http.MethodPost, path, e.hr(), adjustBody(adjustKey1, "ANNUAL", -1.5, "Koreksi kelebihan jatah tahun lalu"))
	wantStatus(t, rec, http.StatusCreated)
	var out contract.ResponseLeaveAdjustment
	strictData(t, rec, &out)
	if out.EmployeeId != emp || len(out.Entries) != 1 || out.Entries[0].BalanceUnits != -3 || out.Entries[0].Kind != "ADJUST" ||
		out.Entries[0].Reason == nil || out.Balances[0].BalanceUnits != 21 {
		t.Fatalf("adjustment = %+v", out)
	}
	if got := e.activityLines(); got != before+1 {
		t.Fatalf("activity lines = %d, want %d", got, before+1)
	}

	// The same key and body replay the first result with 200 and write no line (S11).
	rec = e.do(http.MethodPost, path, e.hr(), adjustBody(adjustKey1, "ANNUAL", -1.5, "Koreksi kelebihan jatah tahun lalu"))
	wantStatus(t, rec, http.StatusOK)
	var replay contract.ResponseLeaveAdjustment
	strictData(t, rec, &replay)
	if len(replay.Entries) != 1 || replay.Entries[0].Id != out.Entries[0].Id || replay.Balances[0].BalanceUnits != 21 {
		t.Fatalf("replay = %+v", replay)
	}
	if got := e.activityLines(); got != before+1 {
		t.Fatalf("a replay wrote a line: %d, want %d", got, before+1)
	}

	// The same key with another body gives 409.
	rec = e.do(http.MethodPost, path, e.hr(), adjustBody(adjustKey1, "ANNUAL", -1, "Koreksi kelebihan jatah tahun lalu"))
	wantStatus(t, rec, http.StatusConflict)
	if got := e.activityLines(); got != before+1 {
		t.Fatalf("a conflict wrote a line: %d", got)
	}
}

func TestLeaveAdjustClientFieldsRejected_AB1(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	path := fmt.Sprintf("/api/app/leave/balances/%s/adjustments", emp)
	reason := "Koreksi saldo awal tahun"
	for _, extra := range []map[string]any{{"units": 100}, {"balance": 100}, {"kind": "GRANT"}} {
		body := adjustBody("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "ANNUAL", 1, reason)
		for k, v := range extra {
			body[k] = v
		}
		wantStatus(t, e.do(http.MethodPost, path, e.hr(), body), http.StatusUnprocessableEntity)
	}
	// A step that is not 0.5, a zero, and a short reason all give 422.
	for _, body := range []map[string]any{
		adjustBody("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "ANNUAL", 0.3, reason),
		adjustBody("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "ANNUAL", 0, reason),
		adjustBody("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "ANNUAL", 1, "pendek"),
	} {
		wantStatus(t, e.do(http.MethodPost, path, e.hr(), body), http.StatusUnprocessableEntity)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM leave_ledger_entries WHERE kind = 'ADJUST'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a rejected body wrote %d entries (err %v)", n, err)
	}

	// The one operation that takes both a bucket and days still works: 0.5 day stores one half-day unit.
	rec := e.do(http.MethodPost, path, e.hr(), adjustBody("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "COMPENSATORY", 0.5, reason))
	wantStatus(t, rec, http.StatusCreated)
	var out contract.ResponseLeaveAdjustment
	strictData(t, rec, &out)
	if len(out.Entries) != 1 || out.Entries[0].BalanceUnits != 1 || out.Entries[0].Bucket != "COMPENSATORY" || out.Balances[1].BalanceUnits != 1 {
		t.Fatalf("adjustment = %+v", out)
	}
}

// An adjustment of the own balance is 403 SELF_ADJUST, and the own employee is the one of the token.
func TestLeaveAdjustSelfRoute(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	token := e.token(e.accountOf(emp), rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll)
	rec := e.do(http.MethodPost, fmt.Sprintf("/api/app/leave/balances/%s/adjustments", emp), token,
		adjustBody(adjustKey1, "ANNUAL", 1, "Koreksi saldo awal tahun"))
	wantStatus(t, rec, http.StatusForbidden)
}
