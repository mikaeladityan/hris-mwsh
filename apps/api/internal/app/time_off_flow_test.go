package app

// The cross-module scenario tests of the time off feature (plan T69, W3). They call the seed-atasan command in the setup
// and run each flow through the real handler. They assert the response and the database state.

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const permohonanPath = "/api/app/permohonan"

// create sends a request of the employee through the own create route.
func (w *flowWorld) create(as *flowPerson, body map[string]any) contract.ResponsePermohonanRequest {
	w.t.Helper()
	body["idempotency_key"] = flowKey()
	rec := w.do(as, http.MethodPost, permohonanPath+"/me/requests", body)
	flowWant(w.t, rec, http.StatusCreated, "")
	var out contract.ResponsePermohonanRequest
	flowData(w.t, rec, &out)
	return out
}

// decide sends one decision on a permohonan request and returns the raw response.
func (w *flowWorld) decide(as *flowPerson, id string, step int, decision string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.do(as, http.MethodPost, permohonanPath+"/requests/"+id+"/decisions", map[string]any{
		"idempotency_key": flowKey(), "step_order": step, "decision": decision,
	})
}

// request reads one request as HR.
func (w *flowWorld) request(hr *flowPerson, id string) contract.ResponsePermohonanRequest {
	w.t.Helper()
	rec := w.do(hr, http.MethodGet, permohonanPath+"/requests/"+id, nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var out contract.ResponsePermohonanRequest
	flowData(w.t, rec, &out)
	return out
}

// firstFutureDate is the first date at least days ahead that falls on the weekday.
func (w *flowWorld) firstFutureDate(days int, weekday time.Weekday) time.Time {
	return nextWeekday(w.today.AddDate(0, 0, days), weekday)
}

func dayChangeBody(date time.Time) map[string]any {
	return map[string]any{"kind": "DAY_CHANGE", "work_date": dateText(date), "change_kind": "DAY_OFF", "reason": "Keperluan keluarga"}
}

func (w *flowWorld) attendanceBody() map[string]any {
	// Yesterday, so the proposed time is never in the future: 09:00 in Jakarta, written in UTC.
	yesterday := w.today.AddDate(0, 0, -1)
	in := yesterday.Add(2 * time.Hour)
	return map[string]any{
		"kind": "ATTENDANCE", "work_date": dateText(yesterday), "attendance_kind": "FORGOT_CLOCK_IN",
		"proposed_in": in.Format(time.RFC3339), "reason": "Lupa absen masuk",
	}
}

func stepStatuses(r contract.ResponsePermohonanRequest) []string {
	out := make([]string, 0, len(r.Steps))
	for _, s := range r.Steps {
		out = append(out, string(s.ApproverKind)+":"+string(s.Status))
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// AC32 (fixed to the real behavior): before seed-atasan the three permohonan processes hold no version. A create answers
// 422 NO_APPROVAL_FLOW and writes no row. A version that HR stores with an HR step only runs HR only: the Atasan of the
// requester cannot decide it, and the holder of the HR key decides it.
func TestDefaultWorkflowsHROnly_AC32(t *testing.T) {
	w := newFlowWorld(t, false)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	date := w.firstFutureDate(7, time.Wednesday)

	body := dayChangeBody(date)
	body["idempotency_key"] = flowKey()
	flowWant(t, w.do(reffy, http.MethodPost, permohonanPath+"/me/requests", body), http.StatusUnprocessableEntity, "NO_APPROVAL_FLOW")
	attendance := w.attendanceBody()
	attendance["idempotency_key"] = flowKey()
	flowWant(t, w.do(reffy, http.MethodPost, permohonanPath+"/me/requests", attendance), http.StatusUnprocessableEntity, "NO_APPROVAL_FLOW")
	if n := w.count(`SELECT count(*) FROM permohonan_requests`); n != 0 {
		t.Fatalf("%d requests after the refused creates, want 0", n)
	}

	// HR stores one HR step for the day change (what the step editor offered before the Atasan step existed).
	version := w.str(`INSERT INTO workflow_versions (process_key, effective_from, updated_at) VALUES ('permohonan.day_change', $1, now()) RETURNING id`, w.today)
	w.exec(`INSERT INTO workflow_steps (version_id, step_order, approver_kind, approver_permission, escalation_permission, time_limit_hours)
		VALUES ($1, 1, 'PERMISSION', $2, $3, 72)`, version, rbac.PermohonanHrStepApprove, rbac.CompanyAccessAll)

	created := w.create(reffy, dayChangeBody(date))
	if got := stepStatuses(created); created.Status != contract.PermohonanStatusPENDING || !equalStrings(got, []string{"KEY:WAITING"}) {
		t.Fatalf("status %s steps %v, want PENDING with one waiting HR step", created.Status, got)
	}
	flowWant(t, w.decide(ragel, created.Id, 1, "APPROVE"), http.StatusForbidden, "")
	if after := w.request(hr, created.Id); after.Status != contract.PermohonanStatusPENDING {
		t.Fatalf("status after the Atasan tried = %s, want PENDING", after.Status)
	}
	flowWant(t, w.decide(hr, created.Id, 1, "APPROVE"), http.StatusOK, "")
	if final := w.request(hr, created.Id); final.Status != contract.PermohonanStatusAPPROVED {
		t.Fatalf("status after HR = %s, want APPROVED", final.Status)
	}
}

// AC32: after seed-atasan the day change and the attendance correction reach their final status after the Atasan approves.
// No HR step is stored, and none is added at run time.
func TestAtasanOnlyProcessesFinishAfterAtasan_AC32(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	boss := w.person("Boss", "", atasanKeys...)
	ragel := w.person("Ragel", boss.EmployeeID, atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)

	forms := map[string]map[string]any{
		"permohonan.day_change": dayChangeBody(w.firstFutureDate(7, time.Wednesday)),
		"permohonan.attendance": w.attendanceBody(),
	}
	for process, form := range forms {
		created := w.create(reffy, form)
		if got := stepStatuses(created); created.Status != contract.PermohonanStatusPENDING || !equalStrings(got, []string{"ATASAN:WAITING"}) {
			t.Fatalf("%s: status %s steps %v, want PENDING with one waiting ATASAN step", process, created.Status, got)
		}
		flowWant(t, w.decide(hr, created.Id, 1, "APPROVE"), http.StatusForbidden, "")
		flowWant(t, w.decide(ragel, created.Id, 1, "APPROVE"), http.StatusOK, "")
		final := w.request(hr, created.Id)
		if got := stepStatuses(final); final.Status != contract.PermohonanStatusAPPROVED || !equalStrings(got, []string{"ATASAN:APPROVED"}) {
			t.Fatalf("%s: status %s steps %v, want APPROVED after the Atasan alone", process, final.Status, got)
		}
		if n := w.count(`SELECT count(*) FROM permohonan_steps WHERE request_id = $1`, created.Id); n != 1 {
			t.Fatalf("%s: %d step rows, want 1", process, n)
		}
	}

	// overtime.order: Ragel creates the order for Reffy, and the Atasan of Ragel (Boss) decides. After the approval the order
	// is APPROVED with no HR step. The accept of Reffy moves it to ACTIVE (overtime flow.md, top3-s3-F1).
	order := w.createOrder(ragel, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))
	if got := orderSteps(order); order.Status != contract.OvertimeOrderStatusPENDING || !equalStrings(got, []string{"ATASAN:PENDING"}) {
		t.Fatalf("overtime.order: status %s steps %v, want PENDING with the ATASAN step pending", order.Status, got)
	}
	flowWant(t, w.decideOrder(ragel, order.Id, 1, "APPROVE"), http.StatusForbidden, "")
	flowWant(t, w.decideOrder(boss, order.Id, 1, "APPROVE"), http.StatusOK, "")
	approved := w.order(hr, order.Id)
	if got := orderSteps(approved); approved.Status != contract.OvertimeOrderStatusAPPROVED || !equalStrings(got, []string{"ATASAN:APPROVED"}) {
		t.Fatalf("overtime.order after the Atasan: status %s steps %v, want APPROVED and no HR step", approved.Status, got)
	}
	if n := w.count(`SELECT count(*) FROM overtime_order_steps WHERE order_id = $1`, order.Id); n != 1 {
		t.Fatalf("overtime.order: %d step rows, want 1", n)
	}
	flowWant(t, w.accept(reffy, order.Id), http.StatusOK, "")
	if active := w.order(hr, order.Id); active.Status != contract.OvertimeOrderStatusACTIVE {
		t.Fatalf("overtime.order after the accept: status %s, want ACTIVE", active.Status)
	}
}

// AC32: an employee with no Atasan on the submit date skips the first step. The HR fallback step is added at run time
// and the request shows in the HR queue.
func TestAtasanOnlyProcessesFallBackToHR_AC32(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	loner := w.person("Tanpa Atasan", "")

	forms := map[string]map[string]any{
		"permohonan.day_change": dayChangeBody(w.firstFutureDate(7, time.Wednesday)),
		"permohonan.attendance": w.attendanceBody(),
	}
	for process, form := range forms {
		if n := w.count(`SELECT count(*) FROM workflow_steps s JOIN workflow_versions v ON v.id = s.version_id WHERE v.process_key = $1`, process); n != 1 {
			t.Fatalf("%s: the seed stored %d steps, want 1", process, n)
		}
		created := w.create(loner, form)
		if got := stepStatuses(created); created.Status != contract.PermohonanStatusPENDING || !equalStrings(got, []string{"ATASAN:SKIPPED", "KEY:WAITING"}) {
			t.Fatalf("%s: status %s steps %v, want a skipped ATASAN step and a waiting HR step", process, created.Status, got)
		}
		rec := w.do(hr, http.MethodGet, permohonanPath+"/inbox", nil)
		flowWant(t, rec, http.StatusOK, "")
		var inbox contract.ResponsePermohonanInbox
		flowData(t, rec, &inbox)
		found := false
		for _, item := range inbox.Items {
			found = found || item.Id == created.Id
		}
		if !found {
			t.Fatalf("%s: the request is not in the HR queue %+v", process, inbox.Items)
		}
		flowWant(t, w.decide(ragel, created.Id, 2, "APPROVE"), http.StatusForbidden, "")
		flowWant(t, w.decide(hr, created.Id, 2, "APPROVE"), http.StatusOK, "")
		if final := w.request(hr, created.Id); final.Status != contract.PermohonanStatusAPPROVED {
			t.Fatalf("%s: status after HR = %s, want APPROVED", process, final.Status)
		}
	}

	// overtime.order: the fallback depends on the creator. Reffy stays a subordinate of Ragel, and Ragel (the creator) has no
	// Atasan on the order date, so the ATASAN step is skipped and the order waits for HR (overtime README, top3-s5-F3).
	reffy := w.person("Reffy", ragel.EmployeeID)
	if n := w.count(`SELECT count(*) FROM workflow_steps s JOIN workflow_versions v ON v.id = s.version_id WHERE v.process_key = 'overtime.order'`); n != 1 {
		t.Fatalf("overtime.order: the seed stored %d steps, want 1", n)
	}
	order := w.createOrder(ragel, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))
	if got := orderSteps(order); order.Status != contract.OvertimeOrderStatusPENDING || !equalStrings(got, []string{"ATASAN:SKIPPED", "PERMISSION:PENDING"}) {
		t.Fatalf("overtime.order: status %s steps %v, want a skipped ATASAN step and a pending HR step", order.Status, got)
	}
	if !w.inQueue(hr, order.Id) {
		t.Fatal("overtime.order: the order is not in the HR queue")
	}
	flowWant(t, w.decideOrder(ragel, order.Id, 2, "APPROVE"), http.StatusForbidden, "")
	flowWant(t, w.decideOrder(hr, order.Id, 2, "APPROVE"), http.StatusOK, "")
	if final := w.order(hr, order.Id); final.Status != contract.OvertimeOrderStatusAPPROVED {
		t.Fatalf("overtime.order: status after HR = %s, want APPROVED", final.Status)
	}
}

// top2-s2-F1: permohonan.time_off waits for HR after the Atasan, with a stored second step.
func TestSeedAtasanThenHRStepForTwoProcesses(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)

	monday := w.firstFutureDate(14, time.Monday)
	created := w.create(reffy, map[string]any{
		"kind": "TIME_OFF", "leave_type_id": w.leaveTypeID("ANNUAL"), "start_date": dateText(monday),
	})
	if got := stepStatuses(created); !equalStrings(got, []string{"ATASAN:WAITING", "KEY:WAITING"}) {
		t.Fatalf("time_off steps %v, want the Atasan step then the HR step", got)
	}
	flowWant(t, w.decide(ragel, created.Id, 1, "APPROVE"), http.StatusOK, "")
	mid := w.request(hr, created.Id)
	if got := stepStatuses(mid); mid.Status != contract.PermohonanStatusPENDING || !equalStrings(got, []string{"ATASAN:APPROVED", "KEY:WAITING"}) {
		t.Fatalf("after the Atasan: status %s steps %v, want PENDING and the HR step waiting", mid.Status, got)
	}
	flowWant(t, w.decide(hr, created.Id, 2, "APPROVE"), http.StatusOK, "")
	if final := w.request(hr, created.Id); final.Status != contract.PermohonanStatusAPPROVED {
		t.Fatalf("after HR: status %s, want APPROVED", final.Status)
	}

	// overtime.order_rest_day: an order on a weekly rest day (Sunday) waits for HR after the Atasan of the creator.
	boss := w.person("Boss", "", atasanKeys...)
	lead := w.person("Lead", boss.EmployeeID, atasanKeys...)
	member := w.person("Anggota", lead.EmployeeID)
	order := w.createOrder(lead, orderBody(member, w.firstFutureDate(7, time.Sunday), 9, 13, "COMP_LEAVE"))
	if order.DayType != contract.WEEKLYREST {
		t.Fatalf("day type = %s, want WEEKLY_REST", order.DayType)
	}
	if got := orderSteps(order); !equalStrings(got, []string{"ATASAN:PENDING", "PERMISSION:WAITING"}) {
		t.Fatalf("order_rest_day steps %v, want the Atasan step pending and the HR step waiting", got)
	}
	flowWant(t, w.decideOrder(boss, order.Id, 1, "APPROVE"), http.StatusOK, "")
	midOrder := w.order(hr, order.Id)
	if got := orderSteps(midOrder); midOrder.Status != contract.OvertimeOrderStatusPENDING || !equalStrings(got, []string{"ATASAN:APPROVED", "PERMISSION:PENDING"}) {
		t.Fatalf("order_rest_day after the Atasan: status %s steps %v, want PENDING and the HR step pending", midOrder.Status, got)
	}
	flowWant(t, w.decideOrder(hr, order.Id, 2, "APPROVE"), http.StatusOK, "")
	if final := w.order(hr, order.Id); final.Status != contract.OvertimeOrderStatusAPPROVED {
		t.Fatalf("order_rest_day after HR: status %s, want APPROVED", final.Status)
	}
}

// annualBalance reads the ANNUAL bucket of the person through the own balance route.
func (w *flowWorld) annualBalance(p *flowPerson) contract.LeaveBucketBalance {
	w.t.Helper()
	rec := w.do(p, http.MethodGet, "/api/app/leave/me/balances", nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var out contract.ResponseLeaveMyBalances
	flowData(w.t, rec, &out)
	for _, b := range out.Balances {
		if b.Bucket == contract.LeaveBucketANNUAL {
			return b
		}
	}
	w.t.Fatalf("no ANNUAL bucket in %+v", out.Balances)
	return contract.LeaveBucketBalance{}
}

// ledgerKinds lists the ledger entries of the employee as "KIND:balance:held", sorted.
func (w *flowWorld) ledgerKinds(employee string) []string {
	w.t.Helper()
	rows, err := w.pool.Query(w.ctx, `SELECT kind || ':' || balance_units || ':' || held_units FROM leave_ledger_entries WHERE employee_id = $1`, employee)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// approveAll approves every waiting step of the request in order: the Atasan first, then the HR holder.
func (w *flowWorld) approveAll(r contract.ResponsePermohonanRequest, ragel, hr *flowPerson) {
	w.t.Helper()
	for _, s := range r.Steps {
		if s.Status != contract.PermohonanStepStatusWAITING {
			continue
		}
		by := hr
		if s.ApproverKind == contract.PermohonanApproverKindATASAN {
			by = ragel
		}
		flowWant(w.t, w.decide(by, r.Id, s.StepOrder, "APPROVE"), http.StatusOK, "")
	}
}

const overtimePath = "/api/app/overtime"

// orderBody is the create body of an order for the employee. The window is written in Jakarta wall hours of the date.
func orderBody(employee *flowPerson, date time.Time, fromHour, toHour int, compensation string) map[string]any {
	jakarta := func(hour int) string { return date.Add(time.Duration(hour-7) * time.Hour).Format(time.RFC3339) }
	return map[string]any{
		"employee_id": employee.EmployeeID, "window_start": jakarta(fromHour), "window_end": jakarta(toHour),
		"reason": "Menyelesaikan pekerjaan mendesak", "compensation": compensation, "idempotency_key": flowKey(),
	}
}

// createOrder files an order as the creator and returns it.
func (w *flowWorld) createOrder(creator *flowPerson, body map[string]any) contract.ResponseOvertimeOrder {
	w.t.Helper()
	rec := w.do(creator, http.MethodPost, overtimePath+"/orders", body)
	flowWant(w.t, rec, http.StatusCreated, "")
	var out contract.ResponseOvertimeOrder
	flowData(w.t, rec, &out)
	return out
}

// order reads one order as a reader of the overtime keys.
func (w *flowWorld) order(as *flowPerson, id string) contract.ResponseOvertimeOrder {
	w.t.Helper()
	rec := w.do(as, http.MethodGet, overtimePath+"/orders/"+id, nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var out contract.ResponseOvertimeOrder
	flowData(w.t, rec, &out)
	return out
}

// decideOrder decides one step of an order through the shared approval queue.
func (w *flowWorld) decideOrder(as *flowPerson, id string, step int, decision string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.do(as, http.MethodPost, permohonanPath+"/inbox/overtime-orders/"+id+"/decisions", map[string]any{
		"idempotency_key": flowKey(), "step_order": step, "decision": decision,
	})
}

// accept lets the employee accept the own order.
func (w *flowWorld) accept(employee *flowPerson, id string) *httptest.ResponseRecorder {
	w.t.Helper()
	rec := w.do(employee, http.MethodGet, overtimePath+"/me/orders/"+id, nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var mine contract.ResponseOvertimeMyOrder
	flowData(w.t, rec, &mine)
	return w.do(employee, http.MethodPost, overtimePath+"/me/orders/"+id+"/accept", map[string]any{
		"idempotency_key": flowKey(), "expected_version": mine.RowVersion,
	})
}

func orderSteps(o contract.ResponseOvertimeOrder) []string {
	out := make([]string, 0, len(o.Steps))
	for _, s := range o.Steps {
		out = append(out, string(s.ApproverKind)+":"+string(s.Status))
	}
	return out
}

// inQueue reports whether the person sees the overtime order in the shared approval queue.
func (w *flowWorld) inQueue(as *flowPerson, id string) bool {
	w.t.Helper()
	rec := w.do(as, http.MethodGet, permohonanPath+"/inbox", nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var inbox contract.ResponsePermohonanInbox
	flowData(w.t, rec, &inbox)
	for _, item := range inbox.Items {
		if item.Id == id {
			return true
		}
	}
	return false
}

// insertJob puts one job in the queue with the insert-only client of the API, as a periodic job or a handler would.
func (w *flowWorld) insertJob(args river.JobArgs) {
	w.t.Helper()
	if _, err := w.p.Jobs.Insert(w.ctx, args, nil); err != nil {
		w.t.Fatalf("insert job %s: %v", args.Kind(), err)
	}
}

// moveOrderToThePast moves the window of an order to the date, so the realization job finds it due. It writes the same
// local hours as the create call did (Jakarta wall time).
func (w *flowWorld) moveOrderToThePast(orderID string, date time.Time, fromHour, toHour int) {
	w.t.Helper()
	jakarta := func(hour int) time.Time { return date.Add(time.Duration(hour-7) * time.Hour) }
	w.exec(`UPDATE overtime_orders SET work_date = $2, window_start = $3, window_end = $4 WHERE id = $1`,
		orderID, date, jakarta(fromHour), jakarta(toHour))
}

// bucketBalance reads one bucket of the own balance route.
func (w *flowWorld) bucketBalance(p *flowPerson, bucket contract.LeaveBucket) contract.LeaveBucketBalance {
	w.t.Helper()
	rec := w.do(p, http.MethodGet, "/api/app/leave/me/balances", nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var out contract.ResponseLeaveMyBalances
	flowData(w.t, rec, &out)
	for _, b := range out.Balances {
		if b.Bucket == bucket {
			return b
		}
	}
	return contract.LeaveBucketBalance{Bucket: bucket}
}

// realizationOf finds the realization of an order in the HR list.
func (w *flowWorld) realizationOf(hr *flowPerson, orderID string) contract.OvertimeRealizationRow {
	w.t.Helper()
	rec := w.do(hr, http.MethodGet, overtimePath+"/realizations", nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var list contract.ResponseOvertimeRealizationList
	flowData(w.t, rec, &list)
	for _, row := range list.Items {
		if row.OrderId == orderID {
			return row
		}
	}
	w.t.Fatalf("no proposed realization of order %s in %+v", orderID, list.Items)
	return contract.OvertimeRealizationRow{}
}

// realization reads one realization with its verifications.
func (w *flowWorld) realization(hr *flowPerson, id string) contract.ResponseOvertimeRealization {
	w.t.Helper()
	rec := w.do(hr, http.MethodGet, overtimePath+"/realizations/"+id, nil)
	flowWant(w.t, rec, http.StatusOK, "")
	var out contract.ResponseOvertimeRealization
	flowData(w.t, rec, &out)
	return out
}

// verify sends the first verification of a realization with the proposed minutes.
func (w *flowWorld) verify(hr *flowPerson, id string, minutes int) {
	w.t.Helper()
	rec := w.do(hr, http.MethodPost, overtimePath+"/realizations/"+id+"/verifications", map[string]any{
		"idempotency_key": flowKey(), "verified_minutes": minutes, "expected_revision": 0,
	})
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		w.t.Fatalf("verify: %d %s", rec.Code, rec.Body.String())
	}
}

// approvedActiveOrder files an order, lets the approvers decide every pending step, and lets the employee accept it.
func (w *flowWorld) approvedActiveOrder(creator, employee, boss, hr *flowPerson, body map[string]any) contract.ResponseOvertimeOrder {
	w.t.Helper()
	order := w.createOrder(creator, body)
	for _, s := range order.Steps {
		if s.Status != contract.OvertimeStepStatusPENDING && s.Status != contract.OvertimeStepStatusWAITING {
			continue
		}
		by := hr
		if s.ApproverKind == contract.WorkflowApproverKindATASAN {
			by = boss
		}
		flowWant(w.t, w.decideOrder(by, order.Id, s.StepOrder, "APPROVE"), http.StatusOK, "")
	}
	flowWant(w.t, w.accept(employee, order.Id), http.StatusOK, "")
	active := w.order(hr, order.Id)
	if active.Status != contract.OvertimeOrderStatusACTIVE {
		w.t.Fatalf("order status = %s, want ACTIVE", active.Status)
	}
	return active
}

// TestTimeOffEndToEnd_Overtime: a paid workday order and a rest-day order for compensation leave, end to end. Each order is
// approved, accepted, realized from the punches, and verified by HR. The approved holiday work record then credits
// compensatory leave into the ledger of leave, in the transaction of the decision (overtime BR8, BR11, BR13).
func TestTimeOffEndToEnd_Overtime(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	boss := w.person("Boss", "", atasanKeys...)
	lead := w.person("Lead", boss.EmployeeID, atasanKeys...)
	reffy := w.person("Reffy", lead.EmployeeID)
	rita := w.person("Rita", lead.EmployeeID)

	// A workday order of two hours after the planned end. Reffy clocked in at 09:00 and out at 20:00 on the day.
	paid := w.approvedActiveOrder(lead, reffy, boss, hr, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))
	workDay := w.lastWorkDay()
	w.moveOrderToThePast(paid.Id, workDay, 18, 20)
	w.attendanceRecord(reffy.EmployeeID, workDay, "COMPLETE", dateText(workDay)+" 09:00:00", dateText(workDay)+" 20:00:00")

	// A rest-day order of four hours for compensatory leave. Rita worked 09:00 to 13:00 on the last Sunday.
	lastSunday := w.today.AddDate(0, 0, -1)
	for lastSunday.Weekday() != time.Sunday {
		lastSunday = lastSunday.AddDate(0, 0, -1)
	}
	rest := w.approvedActiveOrder(lead, rita, boss, hr, orderBody(rita, w.firstFutureDate(7, time.Sunday), 9, 13, "COMP_LEAVE"))
	w.moveOrderToThePast(rest.Id, lastSunday, 9, 13)
	w.attendanceRecord(rita.EmployeeID, lastSunday, "COMPLETE", dateText(lastSunday)+" 09:00:00", dateText(lastSunday)+" 13:00:00")

	// The realization job reads the punches after the window end (BR8). HR sees one proposal per order.
	w.insertJob(overtime.RealizationArgs{})
	w.runJobs()
	for _, c := range []struct {
		order   contract.ResponseOvertimeOrder
		minutes int
	}{{paid, 120}, {rest, 240}} {
		row := w.realizationOf(hr, c.order.Id)
		if row.ProposedMinutes != c.minutes || row.Status != contract.OvertimeRealizationStatusPROPOSED {
			t.Fatalf("realization of %s = %d minutes %s, want %d and PROPOSED", c.order.Reference, row.ProposedMinutes, row.Status, c.minutes)
		}
		w.verify(hr, row.Id, c.minutes)
		if after := w.realization(hr, row.Id); after.Status != contract.OvertimeRealizationStatusVERIFIED || after.VerifiedMinutes == nil || *after.VerifiedMinutes != c.minutes {
			t.Fatalf("realization of %s after the verification = %+v, want VERIFIED with %d minutes", c.order.Reference, after, c.minutes)
		}
	}
	// A paid order moves no leave balance.
	if got := w.ledgerKinds(reffy.EmployeeID); len(got) != 0 {
		t.Fatalf("ledger of the paid order = %v, want no entry", got)
	}

	// The holiday work job makes one record for the rest-day order: 240 of 240 reference minutes give 2 units, one day.
	w.insertJob(overtime.ProposeHolidayArgs{})
	w.runJobs()
	rec := w.do(hr, http.MethodGet, overtimePath+"/holiday-work", nil)
	flowWant(t, rec, http.StatusOK, "")
	var list contract.ResponseOvertimeHolidayWorkList
	flowData(t, rec, &list)
	if len(list.Items) != 1 {
		t.Fatalf("%d holiday work records, want 1: %+v", len(list.Items), list.Items)
	}
	record := list.Items[0]
	if record.EmployeeId != rita.EmployeeID || record.Source != contract.ORDER || record.ProposedUnits != 2 || !record.Ready || record.Status != contract.OvertimeHolidayStatusPROPOSED {
		t.Fatalf("record = %+v, want an ORDER record of Rita with 2 units, ready and PROPOSED", record)
	}
	if b := w.bucketBalance(rita, contract.LeaveBucketCOMPENSATORY); b.BalanceUnits != 0 {
		t.Fatalf("compensatory balance before the decision = %+v, want 0", b)
	}

	decide := func(key string, rev int) *httptest.ResponseRecorder {
		return w.do(hr, http.MethodPost, overtimePath+"/holiday-work/"+record.Id+"/decisions", map[string]any{
			"idempotency_key": key, "decision": "APPROVE", "expected_proposal_revision": rev,
		})
	}
	firstKey := flowKey()
	flowWant(t, decide(firstKey, record.ProposalRevision), http.StatusOK, "")
	if b := w.bucketBalance(rita, contract.LeaveBucketCOMPENSATORY); b.BalanceUnits != 2 || b.HeldUnits != 0 || b.AvailableUnits != 2 {
		t.Fatalf("compensatory balance after the decision = %+v, want 2 / 0 / 2", b)
	}
	if got := w.ledgerKinds(rita.EmployeeID); !slices.Equal(got, []string{"COMP_CREDIT:2:0"}) {
		t.Fatalf("ledger of Rita = %v, want one COMP_CREDIT of 2 units", got)
	}
	// The credit has an actor (the HR verifier).
	if n := w.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = 'COMP_CREDIT' AND actor_account_id = $2`, rita.EmployeeID, hr.AccountID); n != 1 {
		t.Fatalf("%d credit entries of the HR actor, want 1", n)
	}
	// The lot expires after leave.comp.expiry_days from the business date: the post-sync seed gives 90 (BR14).
	wantExpiry := dateText(w.today.AddDate(0, 0, 90))
	if got := w.str(`SELECT expires_on::text FROM leave_lots WHERE employee_id = $1 AND source = 'COMP_CREDIT'`, rita.EmployeeID); got != wantExpiry {
		t.Fatalf("expires_on of the credit lot = %s, want %s (the business date plus 90 days)", got, wantExpiry)
	}
	// A second decision with a new key is refused (S11): the record is decided. A replay of the first key answers the same
	// success. Neither credits twice.
	flowWant(t, decide(flowKey(), record.ProposalRevision), http.StatusConflict, "ALREADY_DECIDED")
	flowWant(t, decide(firstKey, record.ProposalRevision), http.StatusOK, "")
	if got := w.ledgerKinds(rita.EmployeeID); !slices.Equal(got, []string{"COMP_CREDIT:2:0"}) {
		t.Fatalf("ledger of Rita after the second decision and the replay = %v, want one COMP_CREDIT of 2 units", got)
	}
	if b := w.bucketBalance(rita, contract.LeaveBucketCOMPENSATORY); b.BalanceUnits != 2 {
		t.Fatalf("compensatory balance after a second decision = %+v, want 2", b)
	}
}

// notices counts the notifications of the account with the title.
func (w *flowWorld) notices(account, title string) int {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title = $2`, account, title)
}

// noticesOfItem counts the notifications of the account with the title whose link names the item.
func (w *flowWorld) noticesOfItem(account, title, itemID string) int {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title = $2 AND link LIKE '%' || $3`, account, title, itemID)
}

// TestTimeOffEndToEnd_Expiry: the daily expiry jobs. A pending leave whose day has passed expires, releases its hold, and
// tells the requester (permohonan BR18). A pending order whose window has started expires and tells its creator and the
// employee (overtime BR4). A request that the Atasan decided before stays as it is.
func TestTimeOffEndToEnd_Expiry(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	boss := w.person("Boss", "", atasanKeys...)
	lead := w.person("Lead", boss.EmployeeID, atasanKeys...)
	reffy := w.person("Reffy", lead.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)

	// A one-day annual leave that nobody decided. The day moves to the past, with a submit date two weeks before it.
	pending := w.create(reffy, map[string]any{
		"kind": "TIME_OFF", "leave_type_id": w.leaveTypeID("ANNUAL"), "start_date": dateText(w.firstFutureDate(14, time.Monday)),
	})
	if b := w.annualBalance(reffy); b.HeldUnits != 2 || b.AvailableUnits != 22 {
		t.Fatalf("balance with the hold = %+v, want 2 held and 22 available", b)
	}
	day := w.lastWorkDay()
	w.exec(`UPDATE permohonan_time_off SET start_date = $2, end_date = $2 WHERE request_id = $1`, pending.Id, day)
	w.exec(`UPDATE permohonan_day_claims SET work_date = $2 WHERE request_id = $1`, pending.Id, day)
	w.exec(`UPDATE permohonan_requests SET submit_date = $2 WHERE id = $1`, pending.Id, day.AddDate(0, 0, -14))

	// A pending order whose window has started. The window moves to the past (the create call refuses a past window).
	order := w.createOrder(lead, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))
	w.moveOrderToThePast(order.Id, day, 18, 20)

	w.insertJob(permohonan.ExpireArgs{})
	w.insertJob(overtime.ExpireArgs{})
	w.runJobs()

	if after := w.request(hr, pending.Id); after.Status != contract.PermohonanStatusEXPIRED {
		t.Fatalf("leave status after the job = %s, want EXPIRED", after.Status)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 24 || b.HeldUnits != 0 || b.AvailableUnits != 24 {
		t.Fatalf("balance after the expiry = %+v, want the hold released: 24 / 0 / 24", b)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); !slices.Equal(got, []string{"ADJUST:24:0", "HOLD:0:2", "RELEASE:0:-2"}) {
		t.Fatalf("ledger after the expiry = %v, want the hold and its release", got)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND status = 'WAITING'`, pending.Id); n != 0 {
		t.Fatalf("%d steps still wait after the expiry, want 0", n)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, pending.Id); n != 0 {
		t.Fatalf("%d live claims after the expiry, want 0", n)
	}
	// Each item sends exactly one notice to each recipient (permohonan BR18, overtime BR4): Reffy gets one for the leave
	// and one for the order, and the creator of the order gets only the order notice.
	for _, c := range []struct {
		who, title, item string
		want             int
	}{
		{reffy.AccountID, "Pengajuan kedaluwarsa", pending.Id, 1},
		{reffy.AccountID, "Perintah lembur kedaluwarsa", order.Id, 1},
		{lead.AccountID, "Perintah lembur kedaluwarsa", order.Id, 1},
		{lead.AccountID, "Pengajuan kedaluwarsa", pending.Id, 0},
	} {
		if n := w.noticesOfItem(c.who, c.title, c.item); n != c.want {
			t.Fatalf("%d notices %q of item %s for %s, want %d", n, c.title, c.item, c.who, c.want)
		}
	}
	if expired := w.order(hr, order.Id); expired.Status != contract.OvertimeOrderStatusEXPIRED {
		t.Fatalf("order status after the job = %s, want EXPIRED", expired.Status)
	}
	if n := w.notices(lead.AccountID, "Perintah lembur kedaluwarsa"); n != 1 {
		t.Fatalf("%d order expiry notices for the creator, want 1", n)
	}
}

// TestTimeOffEndToEnd_Escalation: a step past its time limit notifies the holders of its escalation key once. The job never
// decides the step and never changes the request (permohonan BR21, overtime BR7).
func TestTimeOffEndToEnd_Escalation(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	boss := w.person("Boss", "", atasanKeys...)
	lead := w.person("Lead", boss.EmployeeID, atasanKeys...)
	reffy := w.person("Reffy", lead.EmployeeID)

	leave := w.create(reffy, dayChangeBody(w.firstFutureDate(7, time.Wednesday)))
	order := w.createOrder(lead, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))
	w.exec(`UPDATE permohonan_steps SET due_at = now() - interval '1 hour' WHERE request_id = $1 AND step_order = 1`, leave.Id)
	w.exec(`UPDATE overtime_order_steps SET activated_at = now() - interval '3 hours', due_at = now() - interval '1 hour'
		WHERE order_id = $1 AND step_order = 1`, order.Id)

	// The escalation key of the seeded steps is company:access:all, and HR holds it: one notice for each escalated item
	// (towire-r1-s5-F2). Count by title and by item, so a duplicate of one source cannot hide a missing notice of the other.
	assertEscalationNotices := func(when string) {
		t.Helper()
		for _, c := range []struct{ title, item string }{
			{"Persetujuan melewati batas waktu", leave.Id},
			{"Persetujuan lembur melewati batas waktu", order.Id},
		} {
			if n := w.noticesOfItem(hr.AccountID, c.title, c.item); n != 1 {
				t.Fatalf("%s: HR got %d notices %q of item %s, want 1", when, n, c.title, c.item)
			}
		}
		if n := w.noticesOfItem(hr.AccountID, "Persetujuan lembur melewati batas waktu", leave.Id) +
			w.noticesOfItem(hr.AccountID, "Persetujuan melewati batas waktu", order.Id); n != 0 {
			t.Fatalf("%s: HR got %d notices of one source for the item of the other", when, n)
		}
	}
	w.insertJob(permohonan.EscalateArgs{})
	w.insertJob(overtime.EscalateArgs{})
	w.runJobs()

	if n := w.count(`SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND step_order = 1 AND escalated_at IS NOT NULL AND status = 'WAITING'`, leave.Id); n != 1 {
		t.Fatalf("the leave step is not marked as escalated and still waiting")
	}
	if n := w.count(`SELECT count(*) FROM overtime_order_steps WHERE order_id = $1 AND step_order = 1 AND escalated_at IS NOT NULL AND status = 'PENDING'`, order.Id); n != 1 {
		t.Fatalf("the order step is not marked as escalated and still pending")
	}
	assertEscalationNotices("first run")
	if after := w.request(hr, leave.Id); after.Status != contract.PermohonanStatusPENDING {
		t.Fatalf("request status after the escalation = %s, want PENDING", after.Status)
	}
	if after := w.order(hr, order.Id); after.Status != contract.OvertimeOrderStatusPENDING {
		t.Fatalf("order status after the escalation = %s, want PENDING", after.Status)
	}

	// A second run adds no notice: the mark holds.
	w.exec(`DELETE FROM river_job`)
	w.insertJob(permohonan.EscalateArgs{})
	w.insertJob(overtime.EscalateArgs{})
	w.runJobs()
	assertEscalationNotices("second run")
}

// TestTimeOffEndToEnd_Rejudge: sick leave end to end for a day that has passed (permohonan AC12, AC27; attendance delta §3).
// The day was judged ABSENT. The approval of the retro leave inserts the rejudge job with the approval itself, and the
// job judges the day again as EXCUSED. Sick leave deducts no balance, so the ledger stays empty.
func TestTimeOffEndToEnd_Rejudge(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	day := w.lastWorkDay()
	w.attendanceRecord(reffy.EmployeeID, day, "ABSENT", "", "")

	created := w.create(reffy, map[string]any{"kind": "TIME_OFF", "leave_type_id": w.leaveTypeID("SICK"), "start_date": dateText(day)})
	if created.Status != contract.PermohonanStatusPENDING || created.TimeOff == nil || created.TimeOff.Deducts != contract.LeaveDeductsNONE {
		t.Fatalf("created = %s %+v, want a PENDING sick request that deducts nothing", created.Status, created.TimeOff)
	}
	if n := w.count(`SELECT count(*) FROM river_job WHERE kind = 'attendance_rejudge'`); n != 0 {
		t.Fatalf("%d rejudge jobs before the approval, want 0", n)
	}
	status := func() string {
		return w.str(`SELECT daily_status::text FROM attendance_records WHERE employee_id = $1 AND work_date = $2`, reffy.EmployeeID, day)
	}

	w.approveAll(created, ragel, hr)
	if final := w.request(hr, created.Id); final.Status != contract.PermohonanStatusAPPROVED {
		t.Fatalf("status after both steps = %s, want APPROVED", final.Status)
	}
	// The job exists because the approval committed (J02), and it has not run: the record is still ABSENT.
	if n := w.count(`SELECT count(*) FROM river_job WHERE kind = 'attendance_rejudge' AND args::text LIKE '%' || $1 || '%'`, reffy.EmployeeID); n != 1 {
		t.Fatalf("%d rejudge jobs for Reffy after the approval, want 1", n)
	}
	if got := status(); got != "ABSENT" {
		t.Fatalf("status before the job = %s, want ABSENT", got)
	}

	w.runJobs()
	if got := status(); got != "EXCUSED" {
		t.Fatalf("status after the rejudge job = %s, want EXCUSED", got)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); len(got) != 0 {
		t.Fatalf("ledger of a sick leave = %v, want no entry", got)
	}
}

// TestTimeOffEndToEnd_Leave: annual leave end to end. The create holds the units, the approval of the Atasan and of HR turns
// the hold into usage, and the approved cancellation of one day gives its units back (leave BR8, permohonan AC1, AC17, AC27).
func TestTimeOffEndToEnd_Leave(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)
	if b := w.annualBalance(reffy); b.BalanceUnits != 24 || b.HeldUnits != 0 || b.AvailableUnits != 24 {
		t.Fatalf("balance after the grant = %+v, want 24 / 0 / 24", b)
	}

	monday := w.firstFutureDate(14, time.Monday)
	tuesday := monday.AddDate(0, 0, 1)
	created := w.create(reffy, map[string]any{
		"kind": "TIME_OFF", "leave_type_id": w.leaveTypeID("ANNUAL"), "start_date": dateText(monday), "end_date": dateText(tuesday),
	})
	if created.Status != contract.PermohonanStatusPENDING || created.TimeOff == nil || created.TimeOff.Units != 4 {
		t.Fatalf("created = %s %+v, want PENDING with 4 units", created.Status, created.TimeOff)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 24 || b.HeldUnits != 4 || b.AvailableUnits != 20 {
		t.Fatalf("balance with the hold = %+v, want 24 / 4 / 20", b)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); !slices.Equal(got, []string{"ADJUST:24:0", "HOLD:0:4"}) {
		t.Fatalf("ledger after the create = %v", got)
	}

	w.approveAll(created, ragel, hr)
	if final := w.request(hr, created.Id); final.Status != contract.PermohonanStatusAPPROVED {
		t.Fatalf("status after both steps = %s, want APPROVED", final.Status)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 20 || b.HeldUnits != 0 || b.AvailableUnits != 20 {
		t.Fatalf("balance after the approval = %+v, want 20 / 0 / 20: the hold became usage", b)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, created.Id); n != 2 {
		t.Fatalf("%d live claims, want 2", n)
	}

	// The cancellation of Tuesday runs the same workflow and gives 2 units back, never 4.
	rec := w.do(reffy, http.MethodPost, permohonanPath+"/me/requests/"+created.Id+"/cancellations", map[string]any{
		"idempotency_key": flowKey(), "days": []map[string]any{{"work_date": dateText(tuesday), "day_part": "FULL"}},
	})
	flowWant(t, rec, http.StatusCreated, "")
	var cancellation contract.ResponsePermohonanRequest
	flowData(t, rec, &cancellation)
	if cancellation.Kind != contract.PermohonanKindCANCELLATION || cancellation.Status != contract.PermohonanStatusPENDING {
		t.Fatalf("cancellation = %s %s, want a PENDING CANCELLATION", cancellation.Kind, cancellation.Status)
	}
	w.approveAll(cancellation, ragel, hr)
	if final := w.request(hr, cancellation.Id); final.Status != contract.PermohonanStatusAPPROVED {
		t.Fatalf("cancellation status = %s, want APPROVED", final.Status)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 22 || b.HeldUnits != 0 || b.AvailableUnits != 22 {
		t.Fatalf("balance after the cancellation = %+v, want 22 / 0 / 22", b)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); !slices.Equal(got, []string{"ADJUST:24:0", "HOLD:0:4", "REVERSAL:2:0", "USE:-2:-2", "USE:-2:-2"}) {
		t.Fatalf("ledger after the cancellation = %v", got)
	}
	live := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL AND work_date = $2`, created.Id, tuesday)
	kept := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL AND work_date = $2`, created.Id, monday)
	if live != 0 || kept != 1 {
		t.Fatalf("claims of Tuesday %d and Monday %d, want 0 and 1", live, kept)
	}
}
