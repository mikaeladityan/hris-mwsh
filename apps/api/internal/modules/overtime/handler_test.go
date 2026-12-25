package overtime

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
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

// S01: the other eleven pairs answer 401 with no session, and a mutation changes no row.
func TestOvertimeBackofficeRoutes401(t *testing.T) {
	e := newRouteEnv(t)
	e.mustCreate(e.request("2027-03-09", "18:00", "20:00", ""))
	orders := e.rowCount("overtime_orders")
	create := e.createBody("2027-03-10", "18:00", "20:00")
	routes := []struct {
		method, path string
		body         any
	}{
		{"GET", "/orders", nil},
		{"GET", "/orders/" + unknownID, nil},
		{"POST", "/orders/preview", map[string]any{"employee_id": e.emp, "window_start": create["window_start"], "window_end": create["window_end"]}},
		{"POST", "/orders", create},
		{"POST", "/orders/" + unknownID + "/cancel", map[string]any{"expected_version": 1, "idempotency_key": newKey()}},
		{"GET", "/lookups/employees?work_date=2027-03-10", nil},
		{"GET", "/realizations", nil},
		{"GET", "/realizations/" + unknownID, nil},
		{"POST", "/realizations/" + unknownID + "/verifications", map[string]any{"verified_minutes": 60, "expected_revision": 0, "idempotency_key": newKey()}},
		{"GET", "/holiday-work", nil},
		{"POST", "/holiday-work/" + unknownID + "/decisions", map[string]any{"decision": "APPROVE", "expected_proposal_revision": 1, "idempotency_key": newKey()}},
	}
	for _, r := range routes {
		wantStatus(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized, "")
	}
	if got := e.rowCount("overtime_orders"); got != orders {
		t.Fatalf("orders = %d after the 401 calls, want %d", got, orders)
	}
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
	creator := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate)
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
		VALUES ($1, '2027-03-07', 'ROSTER', 0, 480, 2, now())`, e.emp)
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
	rec := e.do("GET", "/orders", e.tokenOf(e.bossAcc, rbac.OvertimeOrderCreate), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 1 || list.Items[0].Id != created.Order.ID {
		t.Fatalf("Dimas sees %+v, want the order of Reffy two levels down", list.Items)
	}

	rec = e.do("GET", "/orders", e.tokenOf(e.empAcc, rbac.OvertimeOrderCreate), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("Reffy sees %+v, want none", list.Items)
	}
	wantStatus(t, e.do("GET", "/orders/"+created.Order.ID, e.tokenOf(e.empAcc, rbac.OvertimeOrderCreate), nil), http.StatusNotFound, "")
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
	if missing.Body.String() != hidden.Body.String() {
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
	creator := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate)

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
	holds := e.tokenOf(e.leadAcc, rbac.OvertimeOrderCreate)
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
