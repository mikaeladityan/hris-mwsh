package overtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Route tests of the overtime module (plan T61). They run on the real database of the package and are CI only.

const unknownID = "00000000-0000-4000-8000-00000000dead"

// S01 (N12): the four /me/orders pairs have no permission key and answer 401 with no session.
func TestOvertimeMeRoutes401(t *testing.T) {
	e := newRouteEnv(t)
	body := map[string]any{"expected_version": 1, "idempotency_key": newKey()}
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/me/orders", nil},
		{"GET", "/me/orders/" + unknownID, nil},
		{"POST", "/me/orders/" + unknownID + "/accept", body},
		{"POST", "/me/orders/" + unknownID + "/decline", body},
	} {
		wantStatus(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized, "")
	}
}

// backofficeRoutes lists the eleven back-office pairs. Each mutation names an object that exists and carries a valid
// payload, so a missing guard changes a row and a missing permission check shows in the state that the callers read.
type backofficeObjects struct {
	order       store.OvertimeOrder
	realization store.OvertimeRealization
	holidayID   string
}

func (e *routeEnv) backofficeObjects() backofficeObjects {
	e.t.Helper()
	return backofficeObjects{
		order:       e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order,
		realization: e.realization("2027-03-10", "18:00", "20:00", 120),
		holidayID:   e.holidayRecord(),
	}
}

type backofficeRoute struct {
	method, path string
	body         any
}

func (e *routeEnv) backofficeRoutes(o backofficeObjects) []backofficeRoute {
	create := e.createBody("2027-03-11", "18:00", "20:00")
	return []backofficeRoute{
		{"GET", "/orders", nil},
		{"GET", "/orders/" + o.order.ID, nil},
		{"POST", "/orders/preview", map[string]any{"employee_id": e.emp, "window_start": create["window_start"], "window_end": create["window_end"]}},
		{"POST", "/orders", create},
		{"POST", "/orders/" + o.order.ID + "/cancel", map[string]any{"expected_version": o.order.RowVersion, "idempotency_key": newKey()}},
		{"GET", "/lookups/employees?work_date=2027-03-11", nil},
		{"GET", "/realizations", nil},
		{"GET", "/realizations/" + o.realization.ID, nil},
		{"POST", "/realizations/" + o.realization.ID + "/verifications", map[string]any{"verified_minutes": 60, "reason": "Sesuai kehadiran", "expected_revision": 0, "idempotency_key": newKey()}},
		{"GET", "/holiday-work", nil},
		{"POST", "/holiday-work/" + o.holidayID + "/decisions", map[string]any{"decision": "APPROVE", "expected_proposal_revision": 1, "idempotency_key": newKey()}},
	}
}

// requireUntouched fails when a refused call changed the order (status and version), the realization (revisions and
// status), the holiday work proposal (status and revision), or the count of orders.
func (e *routeEnv) requireUntouched(o backofficeObjects, orders int) {
	e.t.Helper()
	if got := e.order(o.order.ID); got.Status != o.order.Status || got.RowVersion != o.order.RowVersion {
		e.t.Fatalf("order = %s v%d after the refused calls, want %s v%d", got.Status, got.RowVersion, o.order.Status, o.order.RowVersion)
	}
	if got := e.orderRowCount(); got != orders {
		e.t.Fatalf("orders = %d after the refused calls, want %d", got, orders)
	}
	if n := e.verificationCount(o.realization.ID); n != 0 {
		e.t.Fatalf("verification revisions = %d after the refused calls, want 0", n)
	}
	if status := e.str(`SELECT status FROM overtime_realizations WHERE id = $1`, o.realization.ID); status != o.realization.Status {
		e.t.Fatalf("realization status = %s, want %s", status, o.realization.Status)
	}
	if status, revision := e.holidayStatus(o.holidayID); status != "PROPOSED" || revision != 1 {
		e.t.Fatalf("holiday work = %s r%d after the refused calls, want PROPOSED r1", status, revision)
	}
}

// S01: the other eleven pairs answer 401 with no session, and no mutation changes an order, a realization, or a proposal.
func TestOvertimeBackofficeRoutes401(t *testing.T) {
	e := newRouteEnv(t)
	objects := e.backofficeObjects()
	orders := e.orderRowCount()

	for _, r := range e.backofficeRoutes(objects) {
		wantStatus(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized, "")
	}
	e.requireUntouched(objects, orders)
}

// S01, T02: an active token with no key gets 403 on each of the eleven pairs, and no mutation changes a row. This pins the
// permission check of the preview, the realization detail, the verification, and the holiday work decision (tobo-r1-s4-F1).
func TestOvertimeBackofficeRoutes403WithoutKey(t *testing.T) {
	e := newRouteEnv(t)
	objects := e.backofficeObjects()
	orders := e.orderRowCount()
	none := e.tokenOf(e.leadAcc)

	for _, r := range e.backofficeRoutes(objects) {
		wantStatus(t, e.do(r.method, r.path, none, r.body), http.StatusForbidden, "")
	}
	e.requireUntouched(objects, orders)
}

// S01, T02: a token with no key gets 403 on each back-office route. The me routes need no key.
func TestOvertimeRoutes(t *testing.T) {
	e := newRouteEnv(t)
	created := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", ""))
	none := e.tokenOf(e.leadAcc)

	for _, r := range []struct{ method, path string }{
		{"GET", "/orders"}, {"GET", "/orders/" + created.Order.ID}, {"GET", "/lookups/employees?work_date=2027-03-10"},
		{"GET", "/realizations"}, {"GET", "/holiday-work"},
	} {
		wantStatus(t, e.do(r.method, r.path, none, nil), http.StatusForbidden, "")
	}
	wantStatus(t, e.do("POST", "/orders", none, e.createBody("2027-03-10", "18:00", "20:00")), http.StatusForbidden, "")
	wantStatus(t, e.do("GET", "/me/orders", none, nil), http.StatusOK, "")

	// 200 for the list, 404 for a missing detail.
	creator := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll)
	rec := e.do("GET", "/orders", creator, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var list contract.ResponseOvertimeOrderList
	data(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != created.Order.ID {
		t.Fatalf("list = %+v", list)
	}
	wantStatus(t, e.do("GET", "/orders/"+unknownID, creator, nil), http.StatusNotFound, "")
	wantStatus(t, e.do("GET", "/orders/not-a-guid", creator, nil), http.StatusUnprocessableEntity, "")

	// GET /holiday-work returns proposal_revision and ready on every row (api.md, to4-s0-F8).
	e.exec(`INSERT INTO overtime_holiday_work (employee_id, work_date, source, reference_minutes, worked_minutes, proposed_units, updated_at)
		VALUES ($1, '2027-03-07', 'ROSTER', 480, 480, 2, now())`, e.emp)
	t.Cleanup(func() { e.exec(`DELETE FROM overtime_holiday_work WHERE employee_id = $1`, e.emp) })
	rec = e.do("GET", "/holiday-work", e.tokenOf(e.leadAcc, rbac.OvertimeHolidayWorkValidate, rbac.CompanyAccessAll), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var holiday contract.ResponseOvertimeHolidayWorkList
	data(t, rec, &holiday)
	if len(holiday.Items) != 1 || holiday.Items[0].ProposalRevision != 1 || !holiday.Items[0].Ready || holiday.Items[0].ProposedUnits != 2 {
		t.Fatalf("holiday work = %+v", holiday.Items)
	}
}

// AB6, S05: the own list holds the own rows only, and another employee gets 404 on detail, accept, and decline.
func TestOvertimeMeListOwnRows(t *testing.T) {
	e := newRouteEnv(t)
	o := e.approvedOrder("2027-03-09", "18:00", "20:00")
	reffy, ragel := e.tokenOf(e.empAcc), e.tokenOf(e.leadAcc)

	var mine contract.ResponseOvertimeMyOrderList
	rec := e.do("GET", "/me/orders", reffy, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &mine)
	if len(mine.Items) != 1 || mine.Items[0].Id != o.ID || mine.Items[0].TimeZone == nil || *mine.Items[0].TimeZone != "Asia/Jakarta" {
		t.Fatalf("own list = %+v", mine.Items)
	}

	var other contract.ResponseOvertimeMyOrderList
	rec = e.do("GET", "/me/orders", ragel, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &other)
	if len(other.Items) != 0 {
		t.Fatalf("Ragel sees the orders of Reffy: %+v", other.Items)
	}
}

// A8: the decline route stores the note on the order. A decline without a note stores NULL. The empty note is 422.
func TestOvertimeMeDeclineStoresNote_A8(t *testing.T) {
	e := newRouteEnv(t)
	reffy := e.tokenOf(e.empAcc)

	withNote := e.approvedOrder("2027-03-09", "18:00", "20:00")
	body := map[string]any{"expected_version": withNote.RowVersion, "idempotency_key": newKey(), "note": "Ada acara keluarga"}
	wantStatus(t, e.do("POST", "/me/orders/"+withNote.ID+"/decline", reffy, body), http.StatusOK, "")
	if got := e.order(withNote.ID); got.Status != "DECLINED" || !got.DeclineNote.Valid || got.DeclineNote.String != "Ada acara keluarga" {
		t.Fatalf("declined order = %s, note %+v", got.Status, got.DeclineNote)
	}

	noNote := e.approvedOrder("2027-03-10", "18:00", "20:00")
	body = map[string]any{"expected_version": noNote.RowVersion, "idempotency_key": newKey()}
	wantStatus(t, e.do("POST", "/me/orders/"+noNote.ID+"/decline", reffy, body), http.StatusOK, "")
	if got := e.order(noNote.ID); got.Status != "DECLINED" || got.DeclineNote.Valid {
		t.Fatalf("declined order = %s, note %+v", got.Status, got.DeclineNote)
	}

	empty := e.approvedOrder("2027-03-11", "18:00", "20:00")
	body = map[string]any{"expected_version": empty.RowVersion, "idempotency_key": newKey(), "note": ""}
	wantStatus(t, e.do("POST", "/me/orders/"+empty.ID+"/decline", reffy, body), http.StatusUnprocessableEntity, "")
	if got := e.order(empty.ID); got.Status != "APPROVED" || got.DeclineNote.Valid {
		t.Fatalf("an empty note changed the order: %s, %+v", got.Status, got.DeclineNote)
	}
}

func TestOvertimeMeForeignOrder404(t *testing.T) {
	e := newRouteEnv(t)
	o := e.approvedOrder("2027-03-09", "18:00", "20:00")
	ragel := e.tokenOf(e.leadAcc)
	body := map[string]any{"expected_version": o.RowVersion, "idempotency_key": newKey()}

	wantStatus(t, e.do("GET", "/me/orders/"+o.ID, ragel, nil), http.StatusNotFound, "")
	wantStatus(t, e.do("POST", "/me/orders/"+o.ID+"/accept", ragel, body), http.StatusNotFound, "")
	wantStatus(t, e.do("POST", "/me/orders/"+o.ID+"/decline", ragel, body), http.StatusNotFound, "")
	if got := e.order(o.ID); got.Status != "APPROVED" || got.RowVersion != o.RowVersion {
		t.Fatalf("the order changed: %s v%d", got.Status, got.RowVersion)
	}

	// The owner reads the detail with the zone and accepts it.
	reffy := e.tokenOf(e.empAcc)
	var detail contract.ResponseOvertimeMyOrder
	rec := e.do("GET", "/me/orders/"+o.ID, reffy, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &detail)
	if detail.RowVersion != int(o.RowVersion) || detail.TimeZone == nil || *detail.TimeZone != "Asia/Jakarta" || len(detail.Steps) == 0 {
		t.Fatalf("detail = %+v", detail)
	}
	wantStatus(t, e.do("POST", "/me/orders/"+o.ID+"/accept", reffy, body), http.StatusOK, "")
	if got := e.order(o.ID); got.Status != "ACTIVE" {
		t.Fatalf("status = %s, want ACTIVE", got.Status)
	}
}

// AC19, BR15: a manager reads the orders of the whole subordinate tree. Reffy has no reports and reads none.
func TestOvertimeTreeRead_AC19(t *testing.T) {
	e := newRouteEnv(t)
	created := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", ""))

	var list contract.ResponseOvertimeOrderList
	rec := e.do("GET", "/orders", e.tokenOf(e.bossAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 1 || list.Items[0].Id != created.Order.ID {
		t.Fatalf("Dimas sees %+v, want the order of Reffy two levels down", list.Items)
	}

	rec = e.do("GET", "/orders", e.tokenOf(e.empAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("Reffy sees %+v, want none", list.Items)
	}
	wantStatus(t, e.do("GET", "/orders/"+created.Order.ID, e.tokenOf(e.empAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll), nil), http.StatusNotFound, "")
}

// AC28, BR15: the union of the rights. The read key reads the company, the approve key reads the orders with a step for
// the caller, and a key with no matching path reads nothing.
func TestOvertimeSplitAccess_AC28(t *testing.T) {
	e := newRouteEnv(t)
	created := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", ""))
	count := func(token string) int {
		rec := e.do("GET", "/orders", token, nil)
		wantStatus(t, rec, http.StatusOK, "")
		var list contract.ResponseOvertimeOrderList
		data(t, rec, &list)
		return list.Total
	}
	if got := count(e.tokenOf(e.sintaAcc, rbac.OvertimeRead, rbac.CompanyAccessAll)); got != 1 {
		t.Errorf("read key sees %d orders, want 1", got)
	}
	// Dimas is the Atasan of the first step: the approve key opens the step path.
	if got := count(e.tokenOf(e.bossAcc, rbac.OvertimeOrderApprove, rbac.CompanyAccessAll)); got != 1 {
		t.Errorf("approve key of the Atasan sees %d orders, want 1", got)
	}
	// Sinta holds the approve key, but no step of this order is hers (the first step is the Atasan).
	if got := count(e.tokenOf(e.sintaAcc, rbac.OvertimeOrderApprove, rbac.CompanyAccessAll)); got != 0 {
		t.Errorf("approve key with no step sees %d orders, want 0", got)
	}
	// Reffy holds the create key and has no report.
	if got := count(e.tokenOf(e.empAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll)); got != 0 {
		t.Errorf("create key without reports sees %d orders, want 0", got)
	}
	var detail contract.ResponseOvertimeOrder
	rec := e.do("GET", "/orders/"+created.Order.ID, e.tokenOf(e.bossAcc, rbac.OvertimeOrderApprove, rbac.CompanyAccessAll), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &detail)
	if detail.MyStepOrder == nil || *detail.MyStepOrder != 1 {
		t.Fatalf("my_step_order = %v, want 1 for the Atasan", detail.MyStepOrder)
	}
	if detail.TimeZone == nil || *detail.TimeZone != "Asia/Jakarta" {
		t.Fatalf("time_zone = %v, want Asia/Jakarta (amendment A1)", detail.TimeZone)
	}
}

// withoutRequestID is the body of an error answer without its request id, which differs for every request.
func withoutRequestID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode the error body: %v\n%s", err, rec.Body.String())
	}
	delete(body, "requestId")
	out, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// AB7: an order outside the company access list gives the same 404 as a missing order, and the list hides it.
func TestOvertimeCrossScope404_AB7(t *testing.T) {
	e := newRouteEnv(t)
	created := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", ""))
	e.grantCompanies(e.sintaAcc, e.company2)
	token := e.tokenOf(e.sintaAcc, rbac.OvertimeRead)

	missing := e.do("GET", "/orders/"+unknownID, token, nil)
	hidden := e.do("GET", "/orders/"+created.Order.ID, token, nil)
	wantStatus(t, missing, http.StatusNotFound, "")
	wantStatus(t, hidden, http.StatusNotFound, "")
	if withoutRequestID(t, missing) != withoutRequestID(t, hidden) {
		t.Fatalf("404 bodies differ:\n%s\n%s", missing.Body.String(), hidden.Body.String())
	}
	var list contract.ResponseOvertimeOrderList
	rec := e.do("GET", "/orders", token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 0 {
		t.Fatalf("total = %d, want 0 (a hidden row never changes the count)", list.Total)
	}
}

// S02: a mutation writes one activity line.
func TestOvertimeActivityLog(t *testing.T) {
	e := newRouteEnv(t)
	creator := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll)

	rec := e.do("POST", "/orders", creator, e.createBody("2027-03-09", "18:00", "20:00"))
	wantStatus(t, rec, http.StatusCreated, "")
	var created contract.ResponseOvertimeOrder
	data(t, rec, &created)
	if got := e.activityCount(e.leadEmail, created.Reference); got != 1 {
		t.Fatalf("create wrote %d activity lines, want 1", got)
	}

	wantStatus(t, e.do("POST", "/orders/"+created.Id+"/cancel", creator, map[string]any{"expected_version": created.RowVersion, "idempotency_key": newKey()}), http.StatusOK, "")
	if got := e.activityCount(e.leadEmail, created.Reference); got != 2 {
		t.Fatalf("cancel left %d activity lines, want 2", got)
	}
}

// BR14, amendment A2: a creator who lost the create key gets can_cancel=false on the detail and 403 on cancel.
func TestOvertimeCanCancelKeyRevoked(t *testing.T) {
	e := newRouteEnv(t)
	created := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", ""))
	holds := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll)
	revoked := e.tokenOf(e.leadAcc, rbac.OvertimeRead, rbac.CompanyAccessAll)

	var detail contract.ResponseOvertimeOrder
	rec := e.do("GET", "/orders/"+created.Order.ID, holds, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &detail)
	if detail.CanCancel == nil || !*detail.CanCancel {
		t.Fatalf("can_cancel = %v with the key, want true", detail.CanCancel)
	}

	rec = e.do("GET", "/orders/"+created.Order.ID, revoked, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &detail)
	if detail.CanCancel == nil || *detail.CanCancel {
		t.Fatalf("can_cancel = %v without the key, want false", detail.CanCancel)
	}
	wantStatus(t, e.do("POST", "/orders/"+created.Order.ID+"/cancel", revoked, map[string]any{"expected_version": created.Order.RowVersion, "idempotency_key": newKey()}), http.StatusForbidden, "")
	if got := e.order(created.Order.ID); got.Status != "PENDING" {
		t.Fatalf("status = %s, want PENDING", got.Status)
	}
}

// S11, AC26, tobo-r1-s1-F1: a replay of key A after a correction answers 200 with revision 1 and 60 minutes, not the
// current revision 2 with 90 minutes.
func TestOvertimeVerifyReplayAnswersTheFirstRevision_AC26(t *testing.T) {
	e := newRouteEnv(t)
	r := e.realization("2027-03-09", "18:00", "20:00", 90)
	hr := e.tokenOf(e.sintaAcc, rbac.OvertimeVerify, rbac.CompanyAccessAll)
	path := "/realizations/" + r.ID + "/verifications"
	keyA := newKey()
	first := map[string]any{"verified_minutes": 60, "reason": "Presensi pulang lebih awal", "expected_revision": 0, "idempotency_key": keyA}
	correction := map[string]any{"verified_minutes": 90, "reason": "Koreksi sesudah cek ulang", "expected_revision": 1, "idempotency_key": newKey()}

	wantStatus(t, e.do("POST", path, hr, first), http.StatusCreated, "")
	wantStatus(t, e.do("POST", path, hr, correction), http.StatusCreated, "")

	rec := e.do("POST", path, hr, first)
	wantStatus(t, rec, http.StatusOK, "")
	var got contract.ResponseOvertimeRealization
	data(t, rec, &got)
	if got.RevisionNo != 1 || got.VerifiedMinutes == nil || *got.VerifiedMinutes != 60 || len(got.Verifications) != 1 {
		t.Fatalf("replay = revision %d, minutes %v, %d history rows; want revision 1, 60 minutes, 1 row", got.RevisionNo, got.VerifiedMinutes, len(got.Verifications))
	}
	if n := e.verificationCount(r.ID); n != 2 {
		t.Fatalf("revisions = %d after the replay, want 2", n)
	}
	// The detail route still answers the current value.
	rec = e.do("GET", "/realizations/"+r.ID, hr, nil)
	data(t, rec, &got)
	if got.RevisionNo != 2 || *got.VerifiedMinutes != 90 {
		t.Fatalf("detail = revision %d, minutes %v, want 2 and 90", got.RevisionNo, got.VerifiedMinutes)
	}
}

// AC28, BR15, S05, tobo-r1-s4-F3: Dimas holds the create key (the subordinate path) and the approve key (the step path), so
// the order of Reffy matches both paths. The list holds it once, with a unique total. An order in another company is hidden
// from the list and the detail (404) and from the decision (404), also when both paths match it.
func TestOvertimeOverlappingAccessCountsOnce_AC28(t *testing.T) {
	e := newRouteEnv(t)
	visible := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order
	hidden := e.mustCreate(e.request("2027-03-10", "18:00", "20:00", "")).Order
	e.exec(`UPDATE overtime_orders SET company_id = $2 WHERE id = $1`, hidden.ID, e.company2)
	e.grantCompanies(e.bossAcc, e.company)
	token := e.tokenOf(e.bossAcc, rbac.OvertimeOrderCreate, rbac.OvertimeOrderApprove)

	rec := e.do("GET", "/orders?page=1&take=1", token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var list contract.ResponseOvertimeOrderList
	data(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != visible.ID {
		t.Fatalf("page 1 = total %d, items %+v; want total 1 and only %s", list.Total, list.Items, visible.ID)
	}
	rec = e.do("GET", "/orders?page=2&take=1", token, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 0 {
		t.Fatalf("page 2 = total %d, %d items; want total 1 and no item (no duplicate row)", list.Total, len(list.Items))
	}

	wantStatus(t, e.do("GET", "/orders/"+visible.ID, token, nil), http.StatusOK, "")
	missing := e.do("GET", "/orders/"+unknownID, token, nil)
	hiddenDetail := e.do("GET", "/orders/"+hidden.ID, token, nil)
	wantStatus(t, hiddenDetail, http.StatusNotFound, "")
	if withoutRequestID(t, missing) != withoutRequestID(t, hiddenDetail) {
		t.Fatalf("404 bodies differ:\n%s\n%s", missing.Body.String(), hiddenDetail.Body.String())
	}

	// The decision of the hidden order runs through the queue source with the same company list: it is a 404 too.
	caller := approvalinbox.Caller{AccountID: e.bossAcc, EmployeeID: e.boss, Permissions: []string{queueKey}, CompanyIDs: []string{e.company}}
	err := e.decideAs(e.src, caller, hidden.ID, true, 1, newKey())
	appError(t, err, http.StatusNotFound, "")
	if got := e.order(hidden.ID); got.Status != "PENDING" || got.RowVersion != hidden.RowVersion {
		t.Fatalf("the hidden order changed: %s v%d", got.Status, got.RowVersion)
	}
}

// AB8, AC22, S10 (QA O-AB8): the create route refuses a body field that the server derives, and a work_date that differs from
// the local date of the window start. Each refused call writes no order row. The same body without the extra field gives 201.
func TestOvertimeCreateRefusesForbiddenFieldsAndWorkDateMismatch_AB8(t *testing.T) {
	e := newRouteEnv(t)
	creator := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate, rbac.CompanyAccessAll)

	forbidden := map[string]any{
		"day_type": "WEEKLY_REST", "status": "APPROVED", "credit_units": 2, "proposed_minutes": 120, "created_by_account_id": e.bossAcc,
		// The HR verification alone sets the verified minutes (toqa-r2 s1-F4).
		"verified_minutes": 120,
	}
	for field, value := range forbidden {
		body := e.createBody("2027-03-10", "18:00", "20:00")
		body[field] = value
		wantStatus(t, e.do("POST", "/orders", creator, body), http.StatusUnprocessableEntity, "")
	}
	if n := e.orderRowCount(); n != 0 {
		t.Fatalf("order rows after the forbidden fields = %d, want 0", n)
	}

	body := e.createBody("2027-03-10", "18:00", "20:00")
	body["work_date"] = "2027-03-09"
	wantStatus(t, e.do("POST", "/orders", creator, body), http.StatusUnprocessableEntity, CodeWorkDateMismatch)
	if n := e.orderRowCount(); n != 0 {
		t.Fatalf("order rows after the work_date mismatch = %d, want 0", n)
	}

	body = e.createBody("2027-03-10", "18:00", "20:00")
	body["work_date"] = "2027-03-10"
	wantStatus(t, e.do("POST", "/orders", creator, body), http.StatusCreated, "")
	if n := e.orderRowCount(); n != 1 {
		t.Fatalf("order rows after the clean create = %d, want 1", n)
	}
}
