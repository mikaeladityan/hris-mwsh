package overtime

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Service tests of the order create and preview (plan T55, probe C6). They run on the real test Postgres (CI only in this
// sprint). The fixture is in order_service_fixture_test.go. Week of the fixture: Monday 2027-03-08. The clock is Monday
// 2027-03-01. Local times are Asia/Jakarta (UTC+7).

const (
	mon, tue, wed, thu, fri, sat, sun = "2027-03-08", "2027-03-09", "2027-03-10", "2027-03-11", "2027-03-12", "2027-03-13", "2027-03-14"
)

// AC1, BR1: a workday order of 240 minutes is created with day type WORKDAY. It is PENDING at the step of the Atasan of
// the creator, the step has its due time, and the activity line and the notice exist. 270 minutes give OVERTIME_DAILY_LIMIT.
func TestOrderCreate_AC1(t *testing.T) {
	e := newOrderEnv(t)

	got := e.mustCreate(e.request(tue, "18:00", "22:00", ""))

	if got.Order.DayType != DayTypeWorkday || got.Order.Status != "PENDING" || got.Order.WindowMinutes.Int32 != 240 || got.Replay {
		t.Fatalf("order = %+v", got.Order)
	}
	if got.Order.WorkDate.Time.Format(time.DateOnly) != tue || got.Order.CreatedByEmployeeID != e.lead || got.Order.EmployeeID != e.emp {
		t.Fatalf("derived fields = %s created by %s for %s", got.Order.WorkDate.Time.Format(time.DateOnly), got.Order.CreatedByEmployeeID, got.Order.EmployeeID)
	}
	if got.TimeZone != "Asia/Jakarta" || len(got.Order.Reference) != 12 {
		t.Fatalf("zone %q reference %q", got.TimeZone, got.Order.Reference)
	}
	if len(got.Steps) != 1 || got.Steps[0].Status != "PENDING" || got.Steps[0].ApproverKind != "ATASAN" || !got.Steps[0].DueAt.Valid {
		t.Fatalf("steps = %+v", got.Steps)
	}
	if !got.Order.CurrentStepOrder.Valid || got.Order.CurrentStepOrder.Int32 != 1 {
		t.Fatalf("current step = %+v", got.Order.CurrentStepOrder)
	}
	var activities int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE email = $1 AND description LIKE $2`,
		e.leadEmail, "%"+got.Order.Reference+"%").Scan(&activities); err != nil || activities != 1 {
		t.Fatalf("activity rows = %d, %v", activities, err)
	}
	if len(e.note.events) != 1 || e.note.events[0].Order.ID != got.Order.ID || e.note.events[0].FirstStep.StepOrder != 1 {
		t.Fatalf("notices = %+v", e.note.events)
	}

	_, err := e.create(e.request(wed, "18:00", "22:30", "")) // 270 minutes
	appError(t, err, http.StatusUnprocessableEntity, CodeDailyLimit)
}

// liveStatuses are the statuses whose minutes count against the caps (BR5).
var liveStatuses = []string{"PENDING", "APPROVED", "ACTIVE"}

// orderInStatus creates a workday order for Reffy and moves it to a live status through the real lifecycle.
func (e *lifeEnv) orderInStatus(status, date, from, to string) store.OvertimeOrder {
	e.t.Helper()
	switch status {
	case "APPROVED":
		return e.approvedOrder(date, from, to)
	case "ACTIVE":
		return e.activeOrder(date, from, to)
	default:
		return e.mustCreate(e.request(date, from, to, "")).Order
	}
}

// AC2, BR5: 1,000 live minutes in the week, then 80 minutes give 201 (1,080). 90 minutes give OVERTIME_WEEKLY_LIMIT. The
// 1,000 minutes sit in an order of each live status, so a query that sums only PENDING orders fails the test.
func TestOrderCaps_AC2(t *testing.T) {
	for _, status := range liveStatuses {
		t.Run(status, func(t *testing.T) {
			e := newLifeEnv(t)
			for _, day := range []string{mon, tue, wed, thu} {
				e.orderInStatus(status, day, "18:00", "22:00") // 4 x 240 = 960
			}
			e.orderInStatus(status, fri, "18:00", "18:40") // 1,000

			_, err := e.create(e.request(fri, "19:00", "20:30", "")) // 90 minutes: 1,090
			appError(t, err, http.StatusUnprocessableEntity, CodeWeeklyLimit)

			if _, err := e.create(e.request(fri, "19:00", "20:20", "")); err != nil { // 80 minutes: 1,080
				t.Fatalf("80 minutes up to the cap: %v", err)
			}
		})
	}
}

// BR5, AC2: the day cap counts a live order of every status. A cancelled order frees its minutes.
func TestOrderCaps_BR5(t *testing.T) {
	for _, status := range liveStatuses {
		t.Run(status, func(t *testing.T) {
			e := newLifeEnv(t)
			first := e.orderInStatus(status, tue, "18:00", "22:00")

			_, err := e.create(e.request(tue, "22:00", "22:30", "")) // 270 on the date
			appError(t, err, http.StatusUnprocessableEntity, CodeDailyLimit)

			e.exec(`UPDATE overtime_orders SET status = 'CANCELLED', current_step_order = NULL, cancelled_at = now(), row_version = row_version + 1 WHERE id = $1`, first.ID)
			if _, err := e.create(e.request(tue, "22:00", "22:30", "")); err != nil {
				t.Fatalf("after the cancel: %v", err)
			}
		})
	}
}

// AC3, BR5: the company lowers max_minutes_per_day to 180, and a 200-minute order is refused. The catalog refusal of 300 is
// the test TestCatalogMaxima of plan task T23 (the catalog belongs to the Settings module).
func TestOrderCapsSettingChange_AC3(t *testing.T) {
	e := newOrderEnv(t)
	e.exec(`DELETE FROM settings_parameter_versions WHERE company_id = $1 AND parameter_key = $2`, e.company, KeyMaxMinutesPerDay.String())
	e.setting(KeyMaxMinutesPerDay, "180")

	_, err := e.create(e.request(tue, "18:00", "21:20", "")) // 200 minutes
	appError(t, err, http.StatusUnprocessableEntity, CodeDailyLimit)
	if _, err := e.create(e.request(tue, "18:00", "21:00", "")); err != nil { // 180 minutes
		t.Fatalf("180 minutes: %v", err)
	}
}

// AC4, BR6: a 9-hour order on Sunday (weekly rest) is created with day type WEEKLY_REST and no cap. It follows the rest day
// process with two steps (BR2).
func TestOrderWeeklyRestNoCaps_AC4(t *testing.T) {
	e := newOrderEnv(t)

	got := e.mustCreate(e.request(sun, "09:00", "18:00", CompensationCompLeave))

	if got.Order.DayType != DayTypeWeeklyRest || got.Order.Compensation != CompensationCompLeave {
		t.Fatalf("order = %+v", got.Order)
	}
	if len(got.Steps) != 2 || got.Steps[0].Status != "PENDING" || got.Steps[1].Status != "WAITING" || got.Steps[1].PermissionKey.String != "overtime:hr-step:approve" {
		t.Fatalf("steps = %+v", got.Steps)
	}
}

// AC23, BR5, BR6: a weekly rest order does not count in the cap of the week, in either order of creation.
func TestOrderCapsMixedDayTypes_AC23(t *testing.T) {
	e := newOrderEnv(t)
	e.mustCreate(e.request(sun, "09:00", "18:00", "")) // 540 minutes, weekly rest

	for _, day := range []string{mon, tue, wed, thu} {
		e.mustCreate(e.request(day, "18:00", "22:00", "")) // 960
	}
	e.mustCreate(e.request(fri, "18:00", "19:20", "")) // 80: 1,040 of workday minutes, 1,580 if rest minutes counted

	// Reverse order: the workday orders exist first, then a rest day order in a full week.
	if _, err := e.create(e.request(sat, "09:00", "18:00", "")); err != nil {
		t.Fatalf("a rest day order after the workday orders: %v", err)
	}
}

// AC21, AB4: two workday orders of 180 minutes on one date: the second gives OVERTIME_DAILY_LIMIT. Two parallel creates give
// one 201.
func TestOrderTwoOrdersSameDate_AC21(t *testing.T) {
	e := newOrderEnv(t)
	e.mustCreate(e.request(tue, "18:00", "21:00", ""))
	_, err := e.create(e.request(tue, "21:00", "00:00", "")) // 180 more: 360 over 240
	appError(t, err, http.StatusUnprocessableEntity, CodeDailyLimit)

	// Parallel: two distinct windows of 180 minutes on Wednesday, both pass the check before any insert without the lock.
	// A holder takes the employee lock first. The test waits until both creates wait for that lock, then releases it. With
	// no lock in the create, neither would wait and the test fails at the wait. With the lock, the second create reads the
	// minutes of the first one after it, so exactly one create wins (tobo-r1-s17-F3).
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	// The cleanup runs before the fixture cleanup, also after a t.Fatalf: it frees the lock first, then waits for the creates,
	// so no goroutine still uses the database when the fixture rows go (tobo-r2-r2-s7-F1).
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = holder.Rollback(ctx)
		wg.Wait()
	})
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::text))`, LockNamespaceEmployeeOrders, e.emp); err != nil {
		t.Fatalf("take lock: %v", err)
	}
	results := make([]error, 2)
	for i, win := range [][2]string{{"18:00", "21:00"}, {"21:00", "00:00"}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = e.svc.CreateOrder(e.ctx, e.ragel(), newKey(), e.request(wed, win[0], win[1], ""))
		}()
	}
	e.waitForLockWaiters(2)
	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	wg.Wait()
	wins := 0
	for _, err := range results {
		if err == nil {
			wins++
		} else {
			appError(t, err, http.StatusUnprocessableEntity, CodeDailyLimit)
		}
	}
	if wins != 1 {
		t.Fatalf("parallel creates gave %d orders, want 1 (%v)", wins, results)
	}
}

// AC8, BR3: overtime.eligible false for the position of the employee gives NOT_ELIGIBLE and writes no row.
func TestOrderEligibility_AC8(t *testing.T) {
	e := newOrderEnv(t)
	e.positionSetting(KeyEligible, "false", e.position)

	_, err := e.create(e.request(tue, "18:00", "20:00", ""))

	appError(t, err, http.StatusUnprocessableEntity, CodeNotEligible)
	if n := e.orderCount(); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// AC9, BR7: an order 19:30 to 21:00 over a live 18:00 to 20:00 order gives 422 OVERLAP. The create call does not check it
// in Go, so the exclusion constraint raises it and the service maps it. An order 20:00 to 21:00 is accepted. The preview
// reports the same overlap.
func TestOrderOverlap422_AC9(t *testing.T) {
	e := newLifeEnv(t)
	// The first order is ACTIVE: a check that ignores ACTIVE orders must fail this test (BR7).
	first := e.orderInStatus("ACTIVE", tue, "18:00", "20:00")

	_, err := e.create(e.request(tue, "19:30", "21:00", ""))
	appError(t, err, http.StatusUnprocessableEntity, CodeOverlap)
	_, err = e.svc.PreviewOrder(e.ctx, e.ragel(), e.request(tue, "19:30", "21:00", ""))
	appError(t, err, http.StatusUnprocessableEntity, CodeOverlap)

	if _, err := e.create(e.request(tue, "20:00", "21:00", "")); err != nil {
		t.Fatalf("an order that touches the first one: %v", err)
	}
	e.exec(`UPDATE overtime_orders SET status = 'CANCELLED', current_step_order = NULL, cancelled_at = now() WHERE id = $1`, first.ID)
	if _, err := e.create(e.request(tue, "18:00", "19:00", "")); err != nil {
		t.Fatalf("a cancelled order frees its window: %v", err)
	}
}

// AB1, BR1: an order for a past date gives 422 PAST_DATE and writes no row.
func TestOrderPastDate422_AB1(t *testing.T) {
	e := newOrderEnv(t)

	_, err := e.create(e.request("2027-02-26", "18:00", "20:00", "")) // Friday before the clock

	appError(t, err, http.StatusUnprocessableEntity, CodePastDate)
	if n := e.orderCount(); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// AC22, BR1: a window inside or partly inside 09:00 to 17:00 gives INSIDE_SCHEDULE. 17:00 to 19:00 gives 201.
func TestOrderInsideSchedule_AC22(t *testing.T) {
	e := newOrderEnv(t)

	for _, win := range [][2]string{{"10:00", "12:00"}, {"16:00", "19:00"}} {
		_, err := e.create(e.request(tue, win[0], win[1], ""))
		appError(t, err, http.StatusUnprocessableEntity, CodeInsideSchedule)
	}
	if _, err := e.create(e.request(tue, "17:00", "19:00", "")); err != nil {
		t.Fatalf("17:00 to 19:00: %v", err)
	}
	// The check reads every touched date and the day before the start (AC29 holds the same range).
	from, to := e.plan.lastCall()[0], e.plan.lastCall()[1]
	if from.Format(time.DateOnly) != mon || to.Format(time.DateOnly) != tue {
		t.Fatalf("planner range = %s..%s, want %s..%s", from.Format(time.DateOnly), to.Format(time.DateOnly), mon, tue)
	}
}

// AC22, BR1 (QA BB94): a client work_date that differs from the local date of the window start gives 422 WORK_DATE_MISMATCH,
// also for a plain window 17:00 to 19:00 that passes every other rule. No order row is written. The same date gives 201.
func TestOrderClientWorkDateDiffersFromWindow_AC22(t *testing.T) {
	e := newOrderEnv(t)
	req := e.request(tue, "17:00", "19:00", "")
	other, _ := time.Parse(time.DateOnly, mon)
	req.ClientWorkDate = &other

	_, err := e.create(req)
	appError(t, err, http.StatusUnprocessableEntity, CodeWorkDateMismatch)
	if n := e.orderCount(); n != 0 {
		t.Fatalf("order rows after the mismatch = %d, want 0", n)
	}

	same, _ := time.Parse(time.DateOnly, tue)
	req.ClientWorkDate = &same
	if _, err := e.create(req); err != nil {
		t.Fatalf("the same work_date: %v", err)
	}
}

// AC29, BR1: Monday is planned from 09:00 and Sunday is a rest day. An order Sunday 23:00 to Monday 11:00 gives
// INSIDE_SCHEDULE. Sunday 23:00 to Monday 08:00 gives 201.
func TestOrderInsideScheduleSundayMonday_AC29(t *testing.T) {
	e := newOrderEnv(t)

	_, err := e.create(e.request(sun, "23:00", "11:00", ""))
	appError(t, err, http.StatusUnprocessableEntity, CodeInsideSchedule)

	got, err := e.create(e.request(sun, "23:00", "08:00", ""))
	if err != nil {
		t.Fatalf("Sunday 23:00 to Monday 08:00: %v", err)
	}
	if got.Order.DayType != DayTypeWeeklyRest || got.Order.WorkDate.Time.Format(time.DateOnly) != sun {
		t.Fatalf("order = %+v", got.Order)
	}
}

// BR1, data rule 1a: the work date is the local date of the start. A body work_date that differs gives WORK_DATE_MISMATCH.
// Start 00:30 local on Wednesday is Tuesday 17:30 UTC: the UTC date is Tuesday, the work date is Wednesday.
func TestOrderWorkDateMismatch(t *testing.T) {
	e := newOrderEnv(t)
	req := e.request(wed, "00:30", "02:00", "")
	wrong, _ := time.Parse(time.DateOnly, tue)
	req.ClientWorkDate = &wrong

	_, err := e.create(req)
	appError(t, err, http.StatusUnprocessableEntity, CodeWorkDateMismatch)

	right, _ := time.Parse(time.DateOnly, wed)
	req.ClientWorkDate = &right
	got, err := e.create(req)
	if err != nil {
		t.Fatalf("a matching work_date: %v", err)
	}
	if got.Order.WorkDate.Time.Format(time.DateOnly) != wed {
		t.Fatalf("work date = %s, want %s", got.Order.WorkDate.Time.Format(time.DateOnly), wed)
	}
}

// Flow §2 rule 1: the preview runs the same checks as the create call and writes nothing.
func TestOrderPreviewSameCheck(t *testing.T) {
	e := newOrderEnv(t)
	cases := []struct {
		name string
		req  orderRequest
		code string
	}{
		{"inside the schedule", e.request(tue, "10:00", "12:00", ""), CodeInsideSchedule},
		{"over the day cap", e.request(tue, "18:00", "22:30", ""), CodeDailyLimit},
		{"past date", e.request("2027-02-26", "18:00", "20:00", ""), CodePastDate},
		{"window over 24 hours", orderRequest{EmployeeID: e.emp, WindowStart: jakartaTime(tue, "18:00"), WindowEnd: jakartaTime(tue, "18:00").Add(25 * time.Hour),
			Compensation: CompensationPay, Reason: "Pekerjaan mendesak akhir bulan"}, ""},
	}
	for _, c := range cases {
		_, perr := e.svc.PreviewOrder(e.ctx, e.ragel(), c.req)
		_, cerr := e.create(c.req)
		appError(t, perr, http.StatusUnprocessableEntity, c.code)
		appError(t, cerr, http.StatusUnprocessableEntity, c.code)
	}
	if n := e.orderCount(); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}

	// The same range goes to the planner in both calls.
	e.plan.calls = nil
	if _, err := e.svc.PreviewOrder(e.ctx, e.ragel(), e.request(tue, "18:00", "20:00", "")); err != nil {
		t.Fatalf("preview: %v", err)
	}
	previewRange := e.plan.lastCall()
	e.mustCreate(e.request(tue, "18:00", "20:00", ""))
	if e.plan.lastCall() != previewRange {
		t.Fatalf("create range = %v, preview range = %v", e.plan.lastCall(), previewRange)
	}

	got, err := e.svc.PreviewOrder(e.ctx, e.ragel(), e.request(wed, "18:00", "20:00", ""))
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if got.DayType != DayTypeWorkday || got.WindowMinutes != 120 || got.TimeZone != "Asia/Jakarta" ||
		got.DayMinutesUsed == nil || *got.DayMinutesUsed != 120 || *got.DayMinutesMax != 240 ||
		*got.WeekMinutesUsed != 240 || *got.WeekMinutesMax != 1080 {
		t.Fatalf("preview = %+v", got)
	}
}

// S05, top1-s0-F1: the first approver is the Atasan of the creator (Dimas), not the Atasan of the employee (Ragel).
func TestOrderSubjectIsCreator_S05(t *testing.T) {
	e := newOrderEnv(t)

	got := e.mustCreate(e.request(tue, "18:00", "20:00", ""))

	if got.Steps[0].ApproverEmployeeID.String != e.boss {
		t.Fatalf("step 1 approver = %q, want the Atasan of the creator %q", got.Steps[0].ApproverEmployeeID.String, e.boss)
	}
	if got.Steps[0].ApproverEmployeeID.String == e.lead {
		t.Fatal("the creator must not decide the own order")
	}
}

// BR2: a creator with no Atasan skips step 1. The order goes to the HR step and is never auto-approved.
func TestOrderNoAtasanFallsToHRStep(t *testing.T) {
	e := newOrderEnv(t)
	req := e.request(tue, "18:00", "20:00", "")
	req.EmployeeID = e.lead // Dimas orders his direct report Ragel; Dimas has no Atasan.

	got, err := e.svc.CreateOrder(e.ctx, e.dimas(), newKey(), req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if len(got.Steps) != 2 || got.Steps[0].Status != "SKIPPED" || got.Steps[1].Status != "PENDING" ||
		got.Steps[1].PermissionKey.String != "overtime:hr-step:approve" || got.Order.Status != "PENDING" {
		t.Fatalf("steps = %+v order = %+v", got.Steps, got.Order)
	}
}

// BR1, AC19: an employee who is not a direct report of the caller gives 403 NOT_DIRECT_REPORT. A caller whose company list
// excludes the company gets 404, like a missing employee.
func TestOrderNotDirectReportAndScope(t *testing.T) {
	e := newOrderEnv(t)
	req := e.request(tue, "18:00", "20:00", "")
	req.EmployeeID = e.boss // the Atasan of the creator is no direct report of the creator

	_, err := e.create(req)
	appError(t, err, http.StatusForbidden, CodeNotDirectReport)

	outside := Actor{AccountID: e.leadAcc, EmployeeID: e.lead, Scope: rbac.Scope{IDs: []string{e.company2}}}
	_, err = e.svc.CreateOrder(e.ctx, outside, newKey(), e.request(tue, "18:00", "20:00", ""))
	appError(t, err, http.StatusNotFound, "")
	if n := e.orderCount(); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// S11: the same key and body replay the first order. The same key with another body gives 409 IDEMPOTENCY_CONFLICT.
func TestOrderCreateIdempotency(t *testing.T) {
	e := newOrderEnv(t)
	key := newKey()
	req := e.request(tue, "18:00", "20:00", "")

	first, err := e.svc.CreateOrder(e.ctx, e.ragel(), key, req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	again, err := e.svc.CreateOrder(e.ctx, e.ragel(), key, req)
	if err != nil || !again.Replay || again.Order.ID != first.Order.ID || len(again.Steps) != len(first.Steps) {
		t.Fatalf("replay = %+v, %v", again, err)
	}
	other := e.request(tue, "18:00", "21:00", "")
	_, err = e.svc.CreateOrder(e.ctx, e.ragel(), key, other)
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)
	if n := e.orderCount(); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// BR2: a company with no effective workflow for the process gives 422 NO_APPROVAL_FLOW and writes no row.
func TestOrderNoWorkflow422(t *testing.T) {
	e := newOrderEnv(t)
	e.exec(`DELETE FROM workflow_versions WHERE company_id = $1 AND process_key = $2`, e.company, ProcessOrder)

	_, err := e.create(e.request(tue, "18:00", "20:00", ""))

	appError(t, err, http.StatusUnprocessableEntity, CodeNoApprovalFlow)
	if n := e.orderCount(); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// AB8: the server derives the day type, the status, and the creator. A workday order with COMP_LEAVE is refused, and a
// Sunday order gets WEEKLY_REST whatever the client believes. Unknown body fields belong to the request validator (T61).
func TestOrderCreateTamperedBody_AB8(t *testing.T) {
	e := newOrderEnv(t)

	_, err := e.create(e.request(tue, "18:00", "20:00", CompensationCompLeave))
	appError(t, err, http.StatusUnprocessableEntity, "")

	_, err = e.create(orderRequest{EmployeeID: e.emp, WindowStart: jakartaTime(tue, "18:00").Add(30 * time.Second), WindowEnd: jakartaTime(tue, "20:00"),
		Compensation: CompensationPay, Reason: "Pekerjaan mendesak akhir bulan"})
	appError(t, err, http.StatusUnprocessableEntity, "")

	got := e.mustCreate(e.request(sun, "09:00", "12:00", CompensationPay))
	if got.Order.DayType != DayTypeWeeklyRest || got.Order.Status != "PENDING" || got.Order.CreatedByAccountID != e.leadAcc {
		t.Fatalf("order = %+v", got.Order)
	}
}

// D12, AC21: the create waits for the employee lock. A transaction that holds the lock blocks the create until it ends.
func TestOrderCapsLockHeld(t *testing.T) {
	e := newOrderEnv(t)
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock($1, hashtext($2::text))`, LockNamespaceEmployeeOrders, e.emp); err != nil {
		t.Fatalf("take lock: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.svc.CreateOrder(e.ctx, e.ragel(), newKey(), e.request(tue, "18:00", "20:00", ""))
		done <- err
	}()
	// The create must show as a waiter of the employee lock. A create that skips the lock never shows, and the wait fails
	// the test (tobo-r1-s18-F1).
	e.waitForLockWaiters(1)
	select {
	case err := <-done:
		t.Fatalf("the create finished while the lock was held: %v", err)
	default:
	}
	if n := e.orderCount(); n != 0 {
		t.Fatalf("rows while blocked = %d, want 0", n)
	}

	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("create after release: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the create did not finish after the lock ended")
	}
}
