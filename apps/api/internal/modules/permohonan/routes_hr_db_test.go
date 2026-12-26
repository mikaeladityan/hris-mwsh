package permohonan

// The route tests of the HR and approver routes (plan T51). They mount the real routes with the real Guard, the real
// request validator, and the response validator of the spec, over the services of the create tests. CI only.
//
// The fixture employees get GUID ids first: the request validator holds employee_id to the GUID pattern of the contract.

import (
	"context"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const (
	emp1ID       = "e0000000-0000-4000-8000-000000000001"
	emp2ID       = "e0000000-0000-4000-8000-000000000002"
	allCompanies = "company:access:all"
	peekPrefix   = "Membuka lampiran%"
)

// guidReads answers the employee of any id with the facts of the fixture employee under that id.
type guidReads struct{ validationReads }

func (g guidReads) Employee(ctx context.Context, id string) (employeeFacts, error) {
	facts, err := g.validationReads.Employee(ctx, id)
	facts.ID = id
	return facts, err
}

func newHRRouteEnv(t *testing.T) *routeEnv {
	t.Helper()
	return newRouteEnv(t, "test")
}

// holder seeds an account with one role of the keys and returns its token. It has no employee.
func (e *routeEnv) holder(t *testing.T, name string, keys ...string) string {
	t.Helper()
	seedRoleOf(t, e.pool, "role-"+name, keys)
	dbtest.SeedAccount(t, e.pool, "acc-"+name, "ACTIVE", "role-"+name)
	return e.token("acc-"+name, nil)
}

func onBehalfBody(employee, key string) map[string]any {
	body := annualBody(key)
	body["employee_id"] = employee
	body["on_behalf_reason"] = "Karyawan sakit mendadak, diajukan oleh HR"
	return body
}

func decisionRequest(key string, step int, decision string) map[string]any {
	return map[string]any{"decision": decision, "step_order": step, "idempotency_key": key}
}

// sickWithFile creates a one-day sick request with one PNG through the own multipart route.
func (e *routeEnv) sickWithFile(t *testing.T, token, key, date string) contract.ResponsePermohonanRequest {
	t.Helper()
	payload := payloadJSON(t, map[string]any{"kind": "TIME_OFF", "leave_type_id": typeSick, "start_date": date, "idempotency_key": key})
	rec := e.multipartCreate(token, func(w *multipart.Writer) {
		addPayload(w, payload)
		addFile(w, "surat dokter.png", "image/png", pngBytes)
	})
	wantHTTP(t, rec, http.StatusCreated, "")
	var out contract.ResponsePermohonanRequest
	decodeData(t, rec, &out)
	if len(out.Attachments) != 1 {
		t.Fatalf("attachments = %+v", out.Attachments)
	}
	return out
}

func (e *routeEnv) activityRows(t *testing.T) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM logging_activities WHERE description LIKE $1`, peekPrefix)
}

// hrRoutes are the nine HR and approver routes with a body that passes the request validator.
func hrRoutes() []struct {
	method, path string
	body         any
} {
	return []struct {
		method, path string
		body         any
	}{
		{"GET", "/inbox", nil},
		{"GET", "/requests", nil},
		{"POST", "/requests", onBehalfBody(emp1ID, routeKey1)},
		{"POST", "/requests/preview", map[string]any{"kind": "TIME_OFF", "employee_id": emp1ID, "leave_type_id": typeAnnual, "start_date": "2027-01-18"}},
		{"GET", "/requests/" + unknownID, nil},
		{"GET", "/requests/" + unknownID + "/attachments/" + unknownID, nil},
		{"POST", "/requests/" + unknownID + "/decisions", decisionRequest(routeKey1, 1, "APPROVE")},
		{"GET", "/form-options?employee_id=" + emp1ID, nil},
		{"GET", "/lookups/employees", nil},
	}
}

// S01, T02: each of the nine routes answers 401 with no session and 403 for an active account with no key. A request
// outside the company access list is 404 for a reader, and the on-behalf routes answer 404 for an employee outside it.
func TestPermohonanHRRoutes(t *testing.T) {
	e := newHRRouteEnv(t)
	plain := e.holder(t, "plain")
	reader := e.holder(t, "reader", rbac.PermohonanRead, allCompanies)
	scopedReader := e.holder(t, "scopedreader", rbac.PermohonanRead)
	onBehalf := e.holder(t, "onbehalf", rbac.PermohonanCreateOnbehalf, allCompanies)
	scopedOnBehalf := e.holder(t, "scopedonbehalf", rbac.PermohonanCreateOnbehalf)

	for _, r := range hrRoutes() {
		wantHTTP(t, e.do(r.method, basePath+r.path, "", r.body), http.StatusUnauthorized, "")
		wantHTTP(t, e.do(r.method, basePath+r.path, plain, r.body), http.StatusForbidden, "")
	}

	own := e.token("acc-emp1", nil)
	created := e.createOwn(t, own, routeKey1)

	// The reader sees the request in the list and in the detail, with no right to decide.
	var list contract.ResponsePermohonanRequestList
	rec := e.do(http.MethodGet, basePath+"/requests?status=PENDING&kind=TIME_OFF&sortBy=start_date&sortOrder=asc", reader, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != created.Id || list.Query["sortBy"] != "start_date" {
		t.Fatalf("HR list = %+v", list)
	}
	rec = e.do(http.MethodGet, basePath+"/requests/"+created.Id, reader, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var detail contract.ResponsePermohonanRequest
	decodeData(t, rec, &detail)
	if detail.Id != created.Id || detail.CanDecide || detail.CanCancel || len(detail.Steps) != 2 {
		t.Fatalf("HR detail = %+v", detail)
	}
	wantHTTP(t, e.do(http.MethodGet, basePath+"/requests?from=2027-02-01&to=2027-01-01", reader, nil), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Out of the company access list: an empty list, and one 404 for a foreign request and a missing one (AB5).
	rec = e.do(http.MethodGet, basePath+"/requests", scopedReader, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &list)
	if list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("scoped list = %+v", list)
	}
	foreign := e.do(http.MethodGet, basePath+"/requests/"+created.Id, scopedReader, nil)
	wantHTTP(t, foreign, http.StatusNotFound, "NOT_FOUND")
	missing := e.do(http.MethodGet, basePath+"/requests/"+unknownID, scopedReader, nil)
	wantHTTP(t, missing, http.StatusNotFound, "NOT_FOUND")
	if stripRequestID(foreign.Body.String()) != stripRequestID(missing.Body.String()) {
		t.Fatalf("a foreign request and a missing one differ:\n%s\n%s", foreign.Body.String(), missing.Body.String())
	}

	// On behalf: a new request, its replay, a short reason, an employee outside the list, an unknown employee.
	rec = e.do(http.MethodPost, basePath+"/requests", onBehalf, onBehalfBody(emp2ID, routeKey2))
	wantHTTP(t, rec, http.StatusCreated, "")
	var filed contract.ResponsePermohonanRequest
	decodeData(t, rec, &filed)
	if filed.EmployeeId != emp2ID || filed.OnBehalfReason == nil || filed.CanDecide || filed.CanCancel {
		t.Fatalf("on-behalf request = %+v", filed)
	}
	rec = e.do(http.MethodPost, basePath+"/requests", onBehalf, onBehalfBody(emp2ID, routeKey2))
	wantHTTP(t, rec, http.StatusOK, "")
	var replay contract.ResponsePermohonanRequest
	decodeData(t, rec, &replay)
	if replay.Id != filed.Id {
		t.Fatalf("replay gave %s, want %s", replay.Id, filed.Id)
	}
	short := onBehalfBody(emp2ID, routeKey3)
	short["on_behalf_reason"] = "pendek"
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests", onBehalf, short), http.StatusUnprocessableEntity, "")
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests", scopedOnBehalf, onBehalfBody(emp1ID, routeKey4)), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests", onBehalf, onBehalfBody(unknownID, routeKey4)), http.StatusNotFound, "NOT_FOUND")
	unknown := onBehalfBody(emp2ID, routeKey5)
	unknown["status"] = "APPROVED"
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests", onBehalf, unknown), http.StatusUnprocessableEntity, "")
	// HR cannot file for the own account (BR11).
	execSQL(t, e.pool, `UPDATE accounts SET role_id = 'role-onbehalf' WHERE id = 'acc-emp2'`)
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests", e.token("acc-emp2", nil), onBehalfBody(emp2ID, routeKey5)), http.StatusForbidden, "")

	// The preview inspects the form of the employee and writes nothing.
	before := e.count(t, `SELECT count(*) FROM permohonan_requests`)
	preview := map[string]any{"kind": "TIME_OFF", "employee_id": emp1ID, "leave_type_id": typeAnnual, "start_date": "2027-02-01", "end_date": "2027-02-02"}
	rec = e.do(http.MethodPost, basePath+"/requests/preview", onBehalf, preview)
	wantHTTP(t, rec, http.StatusOK, "")
	var out contract.ResponsePermohonanPreview
	decodeData(t, rec, &out)
	if out.Units != 4 || !out.HoldOk {
		t.Fatalf("preview = %+v", out)
	}
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests/preview", scopedOnBehalf, preview), http.StatusNotFound, "NOT_FOUND")
	if after := e.count(t, `SELECT count(*) FROM permohonan_requests`); after != before {
		t.Fatalf("%d requests after the preview, want %d", after, before)
	}

	// The picker lists inside the access list only, and matches the number.
	var lookup contract.ResponsePermohonanEmployeeLookup
	rec = e.do(http.MethodGet, basePath+"/lookups/employees?search=1001&take=5", onBehalf, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &lookup)
	if len(lookup.Items) != 1 || lookup.Items[0].Id != emp2ID {
		t.Fatalf("lookup = %+v", lookup)
	}
	rec = e.do(http.MethodGet, basePath+"/lookups/employees", scopedOnBehalf, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &lookup)
	if len(lookup.Items) != 0 {
		t.Fatalf("scoped lookup = %+v", lookup)
	}
}

// A2: the HR form options come from the same port as the own ones, with the zone of the work date. The employee must be
// inside the company access list.
func TestFormOptionsRoutes(t *testing.T) {
	e := newHRRouteEnv(t)
	onBehalf := e.holder(t, "onbehalf", rbac.PermohonanCreateOnbehalf, allCompanies)
	scopedOnBehalf := e.holder(t, "scopedonbehalf", rbac.PermohonanCreateOnbehalf)
	own := e.token("acc-emp1", nil)
	// Two types with different limits. Both responses must carry the id and the limit of each fixture type, so a route
	// that answers a fixed limit fails (tobp2-r1-r1-s14-F3).
	fixture := []timeoffports.LeaveType{
		{ID: typeAnnual, Code: "ANNUAL", Deducts: timeoffports.DeductsAnnual, CountBasis: timeoffports.CountWorkDays, AllowsHalfDay: true, MaxDaysPerRequest: 12},
		{ID: typeSick, Code: "SICK", Deducts: timeoffports.DeductsNone, CountBasis: timeoffports.CountWorkDays, MaxDaysPerRequest: 14},
	}
	e.svc.Types.(*fakeTypes).options = fixture

	var hr, mine contract.ResponsePermohonanFormOptions
	rec := e.do(http.MethodGet, basePath+"/form-options?employee_id="+emp1ID, onBehalf, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &hr)
	rec = e.do(http.MethodGet, meBase+"/form-options", own, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &mine)
	if len(hr.Types) == 0 || len(hr.Types) != len(mine.Types) || hr.DayChangeAllowed != mine.DayChangeAllowed {
		t.Fatalf("HR options %+v differ from the own options %+v", hr, mine)
	}
	if len(hr.Types) != len(fixture) {
		t.Fatalf("HR options %+v, want the %d fixture types", hr.Types, len(fixture))
	}
	for i, want := range fixture {
		for who, got := range map[string]contract.PermohonanTypeOption{"HR": hr.Types[i], "own": mine.Types[i]} {
			if got.Id != want.ID || got.MaxDaysPerRequest != want.MaxDaysPerRequest {
				t.Fatalf("type %d: %s answers %+v, want id %s and limit %d", i, who, got, want.ID, want.MaxDaysPerRequest)
			}
		}
	}

	wantHTTP(t, e.do(http.MethodGet, basePath+"/form-options", onBehalf, nil), http.StatusUnprocessableEntity, "")
	wantHTTP(t, e.do(http.MethodGet, basePath+"/form-options?employee_id="+emp1ID+"&work_date=abc", onBehalf, nil), http.StatusUnprocessableEntity, "")
	wantHTTP(t, e.do(http.MethodGet, basePath+"/form-options?employee_id="+unknownID, onBehalf, nil), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodGet, basePath+"/form-options?employee_id="+emp1ID, scopedOnBehalf, nil), http.StatusNotFound, "NOT_FOUND")
}

// A2, toa2-r1-r1-s0-F2: with an old work date the zone is the one before the transfer; without it, the zone of today.
func TestFormOptionsZoneBeforeTransferHR(t *testing.T) {
	e := newHRRouteEnv(t)
	onBehalf := e.holder(t, "onbehalf", rbac.PermohonanCreateOnbehalf, allCompanies)
	zoneOf := func(query string) string {
		rec := e.do(http.MethodGet, basePath+"/form-options?employee_id="+emp1ID+query, onBehalf, nil)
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
	if got := zoneOf("&work_date=2026-12-01"); got != "Asia/Makassar" {
		t.Fatalf("zone before the transfer = %s, want Asia/Makassar", got)
	}
}

// BR20, S01: each of the four keys opens the queue; a caller with none gets 403. The tab "team" needs permohonan:approve
// on the server, so a holder of another key gets 403 there.
func TestInboxRoutesAnyOfFourKeys(t *testing.T) {
	e := newHRRouteEnv(t)
	keys := []string{rbac.PermohonanApprove, rbac.PermohonanHrStepApprove, rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove}
	for i, key := range keys {
		token := e.holder(t, "inbox"+string(rune('a'+i)), key, allCompanies)
		rec := e.do(http.MethodGet, basePath+"/inbox", token, nil)
		wantHTTP(t, rec, http.StatusOK, "")
		var out contract.ResponsePermohonanInbox
		decodeData(t, rec, &out)
		if out.Tab != contract.PermohonanInboxTab("waiting") || out.Partial {
			t.Fatalf("key %s: inbox = %+v", key, out)
		}
		if (key == rbac.PermohonanApprove) != (out.TeamCount != nil) {
			t.Fatalf("key %s: team_count = %v", key, out.TeamCount)
		}
		team := e.do(http.MethodGet, basePath+"/inbox?tab=team", token, nil)
		if key == rbac.PermohonanApprove {
			wantHTTP(t, team, http.StatusOK, "")
		} else {
			wantHTTP(t, team, http.StatusForbidden, "FORBIDDEN")
		}
	}
	wantHTTP(t, e.do(http.MethodGet, basePath+"/inbox", e.holder(t, "inboxnone", allCompanies), nil), http.StatusForbidden, "")
	wantHTTP(t, e.do(http.MethodGet, basePath+"/inbox?page=41&take=25", e.holder(t, "inboxdeep", rbac.PermohonanApprove, allCompanies), nil), http.StatusUnprocessableEntity, CodePageTooDeep)
}

// AC37, AC31, S10: a holder of the HR-step key alone reads a request only while its current HR step waits for the key
// and the request is inside the company access list. can_decide follows the decision rule. The HR holder decides the HR
// step, and the read closes when the step is done.
func TestRequestDetailHRStepScope_AC37(t *testing.T) {
	e := newHRRouteEnv(t)
	hrOnly := e.holder(t, "hrstep", rbac.PermohonanHrStepApprove, allCompanies)
	seedRoleOf(t, e.pool, "role-approve", []string{rbac.PermohonanApprove, allCompanies})
	execSQL(t, e.pool, `UPDATE accounts SET role_id = 'role-approve' WHERE id = 'acc-mgr'`)
	atasan := e.token("acc-mgr", nil)
	own := e.token("acc-emp1", nil)
	created := e.createOwn(t, own, routeKey1)
	path := basePath + "/requests/" + created.Id

	// Step 1 is the Atasan step: the HR holder reads nothing yet, and the Atasan reads and may decide.
	wantHTTP(t, e.do(http.MethodGet, path, hrOnly, nil), http.StatusNotFound, "NOT_FOUND")
	rec := e.do(http.MethodGet, path, atasan, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var detail contract.ResponsePermohonanRequest
	decodeData(t, rec, &detail)
	if !detail.CanDecide {
		t.Fatalf("the Atasan of step 1 has can_decide = false: %+v", detail)
	}
	// AB13 (tobp2-r1-r1-s14-F2): an act-as token of the authorized Atasan, with a valid decision for the active step,
	// is refused by forbid-act-as and the step stays WAITING. The Atasan holds the key, so only the guard can refuse.
	rank := 10
	dbtest.SeedPosition(t, e.pool, "pos-mgr-as", &rank, false)
	dbtest.SeedPosition(t, e.pool, "pos-system-as", nil, true)
	dbtest.SeedRole(t, e.pool, "role-mgr-as", "div", "pos-mgr-as", []string{rbac.PermohonanApprove, allCompanies})
	dbtest.SeedRole(t, e.pool, "role-system-as", "div", "pos-system-as", nil)
	execSQL(t, e.pool, `UPDATE accounts SET role_id = 'role-mgr-as' WHERE id = 'acc-mgr'`)
	dbtest.SeedAccount(t, e.pool, "acc-actor-as", "ACTIVE", "role-system-as")
	session, _, err := rbac.NewActAsStore(e.redis).Start(context.Background(), "acc-actor-as", "acc-mgr", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	actAs := e.token("acc-mgr", &auth.ActClaim{Sub: "acc-actor-as", Email: "acc-actor-as@example.test", SID: session.SID})
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", actAs, decisionRequest(routeKey2, 1, "APPROVE")), http.StatusForbidden, "ACT_AS_BLOCKED")
	if n := e.count(t, `SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND step_order = 1 AND status = 'WAITING'`, created.Id); n != 1 {
		t.Fatalf("step 1 is not WAITING after the blocked act-as decision (%d waiting rows)", n)
	}

	// The HR key does not decide an Atasan step (403), and a body with an unknown field is 422.
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", hrOnly, decisionRequest(routeKey2, 1, "APPROVE")), http.StatusForbidden, "")
	bad := decisionRequest(routeKey2, 1, "APPROVE")
	bad["status"] = "APPROVED"
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", atasan, bad), http.StatusUnprocessableEntity, "")
	empty := decisionRequest(routeKey2, 1, "APPROVE")
	empty["note"] = ""
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", atasan, empty), http.StatusUnprocessableEntity, "")
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", atasan, decisionRequest(routeKey2, 2, "APPROVE")), http.StatusConflict, CodeStaleStep)

	rec = e.do(http.MethodPost, path+"/decisions", atasan, decisionRequest(routeKey3, 1, "APPROVE"))
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &detail)
	if detail.CurrentStepOrder == nil || *detail.CurrentStepOrder != 2 || detail.CanDecide {
		t.Fatalf("after the Atasan: %+v", detail)
	}
	// A replay of the key answers 200 again (S11).
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", atasan, decisionRequest(routeKey3, 1, "APPROVE")), http.StatusOK, "")

	// Step 2 waits for the HR key. A holder of the key with no access to the company of the request reads nothing
	// (404, S05, AC37); only the company scope can refuse this caller (tobp2-r1-r1-s14-F1).
	scopedHR := e.holder(t, "hrstepscoped", rbac.PermohonanHrStepApprove)
	wantHTTP(t, e.do(http.MethodGet, path, scopedHR, nil), http.StatusNotFound, "NOT_FOUND")

	// Step 2 waits for the HR key: the holder reads it and may decide.
	rec = e.do(http.MethodGet, path, hrOnly, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &detail)
	if !detail.CanDecide {
		t.Fatalf("the HR holder of step 2 has can_decide = false: %+v", detail)
	}
	rec = e.do(http.MethodPost, path+"/decisions", hrOnly, decisionRequest(routeKey4, 2, "REJECT"))
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &detail)
	if detail.Status != contract.PermohonanStatus("REJECTED") || detail.CanDecide {
		t.Fatalf("after the HR rejection: %+v", detail)
	}
	// The step is done: the HR-step read closes (AC37).
	wantHTTP(t, e.do(http.MethodGet, path, hrOnly, nil), http.StatusNotFound, "NOT_FOUND")
}

// AB11, S05: an attachment opens only for the owner or a reader inside the read scope. Another employee, a reader
// outside the company access list, an approver with no link to the request, and an attachment id of another request
// all give 404 (403 for a caller with no key).
func TestAttachmentIDOR_AB11(t *testing.T) {
	e := newHRRouteEnv(t)
	own, other := e.token("acc-emp1", nil), e.token("acc-emp2", nil)
	first := e.sickWithFile(t, own, routeKey1, "2027-01-18")
	second := e.sickWithFile(t, other, routeKey2, "2027-01-19")
	url := func(request, attachment string) string {
		return basePath + "/requests/" + request + "/attachments/" + attachment
	}

	scopedReader := e.holder(t, "scopedreader", rbac.PermohonanRead)
	reader := e.holder(t, "reader", rbac.PermohonanRead, allCompanies)
	stranger := e.holder(t, "stranger", rbac.PermohonanApprove, allCompanies)
	plain := e.holder(t, "plain")

	wantHTTP(t, e.do(http.MethodGet, meBase+"/requests/"+first.Id+"/attachments/"+first.Attachments[0].Id, other, nil), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodGet, url(first.Id, first.Attachments[0].Id), plain, nil), http.StatusForbidden, "")
	wantHTTP(t, e.do(http.MethodGet, url(first.Id, first.Attachments[0].Id), scopedReader, nil), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodGet, url(first.Id, first.Attachments[0].Id), stranger, nil), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodGet, url(first.Id, second.Attachments[0].Id), reader, nil), http.StatusNotFound, "NOT_FOUND")
	wantHTTP(t, e.do(http.MethodGet, url(unknownID, first.Attachments[0].Id), reader, nil), http.StatusNotFound, "NOT_FOUND")
	if n := e.activityRows(t); n != 0 {
		t.Fatalf("%d peek lines after refused reads, want 0", n)
	}
}

// AB15, BR22: a reader who is not the owner gets the URL and one activity line for every URL issued. The own read and
// the read of the owner through the HR route write none.
func TestAttachmentPeekLogged_AB15(t *testing.T) {
	e := newHRRouteEnv(t)
	own := e.token("acc-emp1", nil)
	created := e.sickWithFile(t, own, routeKey1, "2027-01-18")
	path := basePath + "/requests/" + created.Id + "/attachments/" + created.Attachments[0].Id
	reader := e.holder(t, "reader", rbac.PermohonanRead, allCompanies)

	for want := 1; want <= 2; want++ {
		rec := e.do(http.MethodGet, path, reader, nil)
		wantHTTP(t, rec, http.StatusOK, "")
		var out contract.ResponsePermohonanAttachmentUrl
		decodeData(t, rec, &out)
		if !strings.HasPrefix(out.Url, "https://files.example.test/") {
			t.Fatalf("url = %q", out.Url)
		}
		if n := e.activityRows(t); n != want {
			t.Fatalf("%d peek lines after %d reads, want %d", n, want, want)
		}
	}
	wantHTTP(t, e.do(http.MethodGet, meBase+"/requests/"+created.Id+"/attachments/"+created.Attachments[0].Id, own, nil), http.StatusOK, "")
	if n := e.activityRows(t); n != 2 {
		t.Fatalf("the own read wrote a line: %d, want 2", n)
	}
}

// BR22: the owner who also holds a read key opens the own attachment through the HR route with no line, and the line of
// a reader names the reference of the request and the id of the attachment. Two attachments of one request give two
// different lines (tobp2-r1 s34).
func TestAttachmentAudit_BR22(t *testing.T) {
	e := newHRRouteEnv(t)
	own := e.token("acc-emp1", nil)
	payload := payloadJSON(t, map[string]any{"kind": "TIME_OFF", "leave_type_id": typeSick, "start_date": "2027-01-18", "idempotency_key": routeKey1})
	rec := e.multipartCreate(own, func(w *multipart.Writer) {
		addPayload(w, payload)
		addFile(w, "surat dokter.png", "image/png", pngBytes)
		addFile(w, "resep.png", "image/png", pngBytes)
	})
	wantHTTP(t, rec, http.StatusCreated, "")
	var created contract.ResponsePermohonanRequest
	decodeData(t, rec, &created)
	if len(created.Attachments) != 2 {
		t.Fatalf("attachments = %+v, want 2", created.Attachments)
	}
	path := basePath + "/requests/" + created.Id + "/attachments/" + created.Attachments[0].Id

	seedRoleOf(t, e.pool, "role-owner-reader", []string{rbac.PermohonanRead, allCompanies})
	execSQL(t, e.pool, `UPDATE accounts SET role_id = 'role-owner-reader' WHERE id = 'acc-emp1'`)
	wantHTTP(t, e.do(http.MethodGet, path, e.token("acc-emp1", nil), nil), http.StatusOK, "")
	if n := e.activityRows(t); n != 0 {
		t.Fatalf("the owner's read wrote %d lines, want 0", n)
	}

	reader := e.holder(t, "reader", rbac.PermohonanRead, allCompanies)
	// After each read exactly one new line appears, and it names the attachment just opened (tobp2-r2-r2-s5-F1).
	for i, a := range created.Attachments {
		before := e.activityRows(t)
		wantHTTP(t, e.do(http.MethodGet, basePath+"/requests/"+created.Id+"/attachments/"+a.Id, reader, nil), http.StatusOK, "")
		if got := e.activityRows(t); got != before+1 {
			t.Fatalf("read %d wrote %d new lines, want 1", i+1, got-before)
		}
		if n := e.count(t, `SELECT count(*) FROM logging_activities WHERE description LIKE $1`,
			"Membuka lampiran "+a.Id+" pengajuan "+created.Reference+"%"); n != 1 {
			t.Fatalf("%d lines name the attachment %s of %s after its read, want 1", n, a.Id, created.Reference)
		}
	}
}
