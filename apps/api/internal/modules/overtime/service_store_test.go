package overtime

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// TestOvertimeStore* prove the queries of queries.sql on the real migrated tables (plan T54, probe C6). Each test runs
// in one rolled-back transaction (store_fixture_test.go). No test mocks the database (T04).

// AC9, BR7: an order 19:30 to 21:00 over a live 18:00 to 20:00 order (Jakarta clock) is refused by the exclusion constraint,
// and the service answers it as 422 OVERLAP. An order 20:00 to 21:00 touches the first one and is accepted.
func TestOvertimeStoreOverlap_AC9(t *testing.T) {
	e := newStoreEnv(t)
	first := e.mustOrder(orderIn{start: "2027-03-02T11:00:00Z", end: "2027-03-02T13:00:00Z"})
	e.setStatus(first.ID, "ACTIVE")

	_, err := e.insertOrder(orderIn{start: "2027-03-02T12:30:00Z", end: "2027-03-02T14:00:00Z"})
	mapped := mapOrderWriteError(err)

	var app *httpx.AppError
	if !errors.As(mapped, &app) || app.Status != http.StatusUnprocessableEntity || app.Code != CodeOverlap {
		t.Fatalf("overlap error = %v, want 422 %s", mapped, CodeOverlap)
	}
	if _, err := e.insertOrder(orderIn{start: "2027-03-02T13:00:00Z", end: "2027-03-02T14:00:00Z"}); err != nil {
		t.Fatalf("an order that touches the first one: %v", err)
	}
	if _, err := e.insertOrder(orderIn{employee: e.empB, start: "2027-03-02T12:30:00Z", end: "2027-03-02T14:00:00Z"}); err != nil {
		t.Fatalf("the same window for another employee: %v", err)
	}
}

// BR7: only a live order blocks. A cancelled order frees its window.
func TestOvertimeStoreOverlapIgnoresACancelledOrder(t *testing.T) {
	e := newStoreEnv(t)
	first := e.mustOrder(orderIn{})
	if n, err := e.q.CancelOrder(e.ctx, store.CancelOrderParams{ID: first.ID, ExpectedVersion: 1, Now: ts("2027-03-01T00:00:00Z")}); err != nil || n != 1 {
		t.Fatalf("cancel = %d, %v", n, err)
	}

	if _, err := e.insertOrder(orderIn{}); err != nil {
		t.Fatalf("the same window after a cancel: %v", err)
	}
}

// D03, S11: the unique violations of the create map to the sentinels, and the stored order answers a replay.
func TestOvertimeStoreCreateUniqueViolations(t *testing.T) {
	e := newStoreEnv(t)
	first := e.mustOrder(orderIn{key: "k-1"})
	base := store.InsertOrderParams{
		Reference: first.Reference, EmployeeID: e.empB, CompanyID: e.companyA, CreatedByEmployeeID: e.lead,
		CreatedByAccountID: e.acc1, WorkDate: day("2027-03-02"), WindowStart: ts("2027-03-02T11:00:00Z"),
		WindowEnd: ts("2027-03-02T13:00:00Z"), DayType: "WORKDAY", Compensation: "PAY", Reason: "Pekerjaan mendesak akhir bulan",
		CurrentStepOrder: 1, WorkflowVersionID: e.workflowVersion, IdempotencyKey: "k-other", RequestHash: "hash",
		Now: ts("2027-01-01T00:00:00Z"),
	}

	err := e.probe(func(q *store.Queries) error { _, err := q.InsertOrder(e.ctx, base); return err })
	if got := mapOrderWriteError(err); !errors.Is(got, ErrReferenceTaken) {
		t.Fatalf("same reference: %v, want ErrReferenceTaken", got)
	}

	base.Reference, base.IdempotencyKey = "LMB-0000BEEF", "k-1"
	err = e.probe(func(q *store.Queries) error { _, err := q.InsertOrder(e.ctx, base); return err })
	if got := mapOrderWriteError(err); !errors.Is(got, ErrCreateKeyTaken) {
		t.Fatalf("same account and key: %v, want ErrCreateKeyTaken", got)
	}

	stored, err := e.q.GetOrderByCreateKey(e.ctx, store.GetOrderByCreateKeyParams{CreatedByAccountID: e.acc1, IdempotencyKey: "k-1"})
	if err != nil || stored.ID != first.ID {
		t.Fatalf("replay read = %v, %v; want order %s", stored.ID, err, first.ID)
	}
	base.CreatedByAccountID, base.IdempotencyKey = e.acc2, "k-1"
	base.Reference = "LMB-0000BEE0"
	if err := e.probe(func(q *store.Queries) error { _, err := q.InsertOrder(e.ctx, base); return err }); err != nil {
		t.Fatalf("the same key for another account: %v", err)
	}
}

// BR5, BR6: the daily and weekly sums count live WORKDAY orders only, for the local date and the given week, and leave
// out the order that is being checked.
func TestOvertimeStoreDayWeekMinutes(t *testing.T) {
	e := newStoreEnv(t)
	tuesday := e.mustOrder(orderIn{date: "2027-03-02"})                                                                             // 120
	e.mustOrder(orderIn{date: "2027-03-03", start: "2027-03-03T11:00:00Z", end: "2027-03-03T12:00:00Z"})                            // 60
	e.mustOrder(orderIn{date: "2027-03-04", start: "2027-03-04T14:00:00Z", end: "2027-03-04T15:00:00Z", dayType: "PUBLIC_HOLIDAY"}) // not counted
	e.mustOrder(orderIn{date: "2027-03-09", start: "2027-03-09T11:00:00Z", end: "2027-03-09T12:00:00Z"})                            // next week
	cancelled := e.mustOrder(orderIn{date: "2027-03-05", start: "2027-03-05T11:00:00Z", end: "2027-03-05T12:00:00Z"})               // cancelled below
	e.mustOrder(orderIn{employee: e.empB, date: "2027-03-02"})                                                                      // another employee
	// tobo-r1-s33-F2: APPROVED and ACTIVE orders count too, not only PENDING ones (BR5, BR6).
	approved := e.mustOrder(orderIn{date: "2027-03-02", start: "2027-03-02T14:00:00Z", end: "2027-03-02T14:30:00Z"}) // 30
	active := e.mustOrder(orderIn{date: "2027-03-02", start: "2027-03-02T15:00:00Z", end: "2027-03-02T16:15:00Z"})   // 75
	e.setStatus(approved.ID, "APPROVED")
	e.setStatus(active.ID, "ACTIVE")
	if n, err := e.q.CancelOrder(e.ctx, store.CancelOrderParams{ID: cancelled.ID, ExpectedVersion: 1, Now: ts("2027-03-01T00:00:00Z")}); err != nil || n != 1 {
		t.Fatalf("cancel = %d, %v", n, err)
	}
	params := store.DayWeekMinutesParams{EmployeeID: e.empA, WorkDate: day("2027-03-02"), WeekFrom: day("2027-03-01"), WeekTo: day("2027-03-07")}

	got, err := e.q.DayWeekMinutes(e.ctx, params)
	if err != nil {
		t.Fatalf("DayWeekMinutes: %v", err)
	}
	if got.DayMinutes != 225 || got.WeekMinutes != 285 {
		t.Fatalf("day, week = %d, %d; want 225, 285 (PENDING 120, APPROVED 30, ACTIVE 75 on the day)", got.DayMinutes, got.WeekMinutes)
	}

	params.ExcludeOrderID = txt(tuesday.ID)
	got, err = e.q.DayWeekMinutes(e.ctx, params)
	if err != nil {
		t.Fatalf("DayWeekMinutes excluding: %v", err)
	}
	if got.DayMinutes != 105 || got.WeekMinutes != 165 {
		t.Fatalf("day, week without the order = %d, %d; want 105, 165", got.DayMinutes, got.WeekMinutes)
	}
}

// BR10: only ACTIVE orders of the employee on the date, ordered by start.
func TestOvertimeStoreActiveOrderWindows(t *testing.T) {
	e := newStoreEnv(t)
	late := e.mustOrder(orderIn{date: "2027-03-06", start: "2027-03-06T06:00:00Z", end: "2027-03-06T08:00:00Z", dayType: "WEEKLY_REST"})
	early := e.mustOrder(orderIn{date: "2027-03-06", start: "2027-03-06T01:00:00Z", end: "2027-03-06T05:00:00Z", dayType: "WEEKLY_REST"})
	pending := e.mustOrder(orderIn{date: "2027-03-06", start: "2027-03-06T11:00:00Z", end: "2027-03-06T12:00:00Z", dayType: "WEEKLY_REST"})
	other := e.mustOrder(orderIn{employee: e.empB, date: "2027-03-06", dayType: "WEEKLY_REST"})
	e.setStatus(late.ID, "ACTIVE")
	e.setStatus(early.ID, "ACTIVE")
	e.setStatus(other.ID, "ACTIVE")

	rows, err := e.q.ActiveOrderWindows(e.ctx, store.ActiveOrderWindowsParams{EmployeeID: e.empA, WorkDate: day("2027-03-06")})
	if err != nil {
		t.Fatalf("ActiveOrderWindows: %v", err)
	}
	got := make([]string, 0, len(rows))
	for _, r := range rows {
		got = append(got, r.ID)
	}
	if want := []string{early.ID, late.ID}; !slices.Equal(got, want) {
		t.Fatalf("windows = %v, want %v (pending %s must not appear)", got, want, pending.ID)
	}
}

// AC6 (ui.md): a PENDING order whose window has not started shows under "all" only. At the start it moves to "done"
// (tobo-r1-s20-F1).
func TestOvertimeStoreListOwnOrdersDoneChip_AC6(t *testing.T) {
	e := newStoreEnv(t)
	pending := e.mustOrder(orderIn{}) // window 2027-03-02 18:00 to 20:00 Jakarta (11:00 to 13:00 UTC)
	list := func(chip, now string) []string {
		t.Helper()
		rows, err := e.q.ListOwnOrders(e.ctx, store.ListOwnOrdersParams{EmployeeID: e.empA, Chip: chip, Now: ts(now), PageLimit: 50})
		if err != nil {
			t.Fatalf("ListOwnOrders %s: %v", chip, err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.ID)
		}
		return out
	}

	before := "2027-03-02T10:59:59Z"
	if got := list("all", before); !slices.Equal(got, []string{pending.ID}) {
		t.Fatalf("all before the start = %v, want the order", got)
	}
	if got := list("done", before); len(got) != 0 {
		t.Fatalf("done before the start = %v, want none: a PENDING order with a future start shows only under all", got)
	}
	start := "2027-03-02T11:00:00Z"
	if got := list("all", start); !slices.Equal(got, []string{pending.ID}) {
		t.Fatalf("all at the start = %v, want the order", got)
	}
	if got := list("done", start); !slices.Equal(got, []string{pending.ID}) {
		t.Fatalf("done at the start = %v, want the order", got)
	}
}

func listParams() store.ListOrdersParams {
	return store.ListOrdersParams{
		SortBy: "work_date", SortOrder: "desc", PageLimit: 50, TreeDate: day("2027-03-02"),
		CompanyIds: []string{}, StepPermissionKeys: []string{},
	}
}

// BR15, AC28: each access path is cut by the company access list, the paths are merged without duplicates, and the
// count follows the merged set. A hidden row never changes the total.
func TestOvertimeStoreListOrdersUnion(t *testing.T) {
	e := newStoreEnv(t)
	o1 := e.mustOrder(orderIn{employee: e.empA, date: "2027-03-02"})
	o2 := e.mustOrder(orderIn{employee: e.empB, date: "2027-03-03"})
	o3 := e.mustOrder(orderIn{employee: e.empC, date: "2027-03-04"})
	e.step(o2.ID, 1, "PERMISSION", "", "overtime:order:approve", "PENDING")
	e.step(o1.ID, 1, "ATASAN", e.lead, "", "PENDING")

	list := func(mutate func(*store.ListOrdersParams)) ([]string, int64) {
		t.Helper()
		p := listParams()
		mutate(&p)
		rows, err := e.q.ListOrders(e.ctx, p)
		if err != nil {
			t.Fatalf("ListOrders: %v", err)
		}
		var total int64
		if len(rows) > 0 {
			total = rows[0].Total
		}
		return ids(rows), total
	}
	check := func(name string, got []string, total int64, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) || total != int64(len(want)) {
			t.Fatalf("%s = %v (total %d), want %v", name, got, total, want)
		}
	}

	got, total := list(func(p *store.ListOrdersParams) {})
	check("no path", got, total)

	got, total = list(func(p *store.ListOrdersParams) { p.HasHrPath, p.ScopeAll = true, true })
	check("HR, all companies", got, total, o3.ID, o2.ID, o1.ID)

	got, total = list(func(p *store.ListOrdersParams) { p.HasHrPath, p.CompanyIds = true, []string{e.companyA} })
	check("HR, company A only: the order of company B stays hidden", got, total, o2.ID, o1.ID)

	got, total = list(func(p *store.ListOrdersParams) { p.TreeManagerID, p.ScopeAll = txt(e.lead), true })
	check("tree of lead", got, total, o2.ID, o1.ID)

	got, total = list(func(p *store.ListOrdersParams) { p.TreeManagerID, p.ScopeAll = txt(e.boss), true })
	check("tree of boss reaches every level", got, total, o3.ID, o2.ID, o1.ID)

	got, total = list(func(p *store.ListOrdersParams) { p.TreeManagerID, p.CompanyIds = txt(e.boss), []string{e.companyA} })
	check("tree of boss cut by company A", got, total, o2.ID, o1.ID)

	got, total = list(func(p *store.ListOrdersParams) {
		p.StepPermissionKeys, p.ScopeAll = []string{"overtime:order:approve"}, true
	})
	check("step path by key", got, total, o2.ID)

	got, total = list(func(p *store.ListOrdersParams) { p.StepEmployeeID, p.ScopeAll = txt(e.lead), true })
	check("step path by approver employee", got, total, o1.ID)

	// tobo-r1-s33-F1: the step of lead sits in company A, so a list cut to company B hides it (BR15).
	got, total = list(func(p *store.ListOrdersParams) { p.StepEmployeeID, p.CompanyIds = txt(e.lead), []string{e.companyB} })
	check("step path by approver employee with the wrong company list", got, total)

	got, total = list(func(p *store.ListOrdersParams) {
		p.HasHrPath, p.CompanyIds = true, []string{e.companyA}
		p.TreeManagerID = txt(e.lead)
		p.StepPermissionKeys = []string{"overtime:order:approve"}
	})
	check("three paths reach o1 and o2: each appears once", got, total, o2.ID, o1.ID)

	got, total = list(func(p *store.ListOrdersParams) {
		p.StepPermissionKeys, p.CompanyIds = []string{"overtime:order:approve"}, []string{e.companyB}
	})
	check("step path with the wrong company list", got, total)
}

// BR15, AC28, tobo-r1-s31-F1: the detail asks the list predicate for one id. The id passes only when the list shows it, and
// a page cut of the list cannot hide it. Cancelled orders reuse the window of a live one (BR7).
func TestOvertimeStoreListOrdersByID(t *testing.T) {
	e := newStoreEnv(t)
	for range 5 {
		old := e.mustOrder(orderIn{})
		if n, err := e.q.CancelOrder(e.ctx, store.CancelOrderParams{ID: old.ID, ExpectedVersion: 1, Now: ts("2027-03-01T00:00:00Z")}); err != nil || n != 1 {
			t.Fatalf("cancel = %d, %v", n, err)
		}
	}
	target := e.mustOrder(orderIn{})
	other := e.mustOrder(orderIn{employee: e.empC, date: "2027-03-04"})

	p := listParams()
	p.HasHrPath, p.ScopeAll = true, true
	p.OrderID, p.PageLimit = txt(target.ID), 1
	if rows, err := e.q.ListOrders(e.ctx, p); err != nil || len(rows) != 1 || rows[0].ID != target.ID {
		t.Fatalf("ListOrders by id = %v, %v; want only %s", ids(rows), err, target.ID)
	}
	p.OrderID, p.ScopeAll, p.CompanyIds = txt(other.ID), false, []string{e.companyA}
	if rows, err := e.q.ListOrders(e.ctx, p); err != nil || len(rows) != 0 {
		t.Fatalf("ListOrders by id of company B with the list of company A = %v, %v; want none (BR15)", ids(rows), err)
	}
}

// The filters, the sort, and the paging run on the merged set (BR15).
func TestOvertimeStoreListOrdersFiltersSortAndPaging(t *testing.T) {
	e := newStoreEnv(t)
	o1 := e.mustOrder(orderIn{employee: e.empA, date: "2027-03-02"})
	o2 := e.mustOrder(orderIn{employee: e.empB, date: "2027-03-03"})
	o3 := e.mustOrder(orderIn{employee: e.empC, date: "2027-03-04", dayType: "WEEKLY_REST"})
	e.setStatus(o2.ID, "APPROVED")
	base := listParams()
	base.HasHrPath, base.ScopeAll = true, true

	run := func(mutate func(*store.ListOrdersParams)) ([]store.ListOrdersRow, int64) {
		t.Helper()
		p := base
		mutate(&p)
		rows, err := e.q.ListOrders(e.ctx, p)
		if err != nil {
			t.Fatalf("ListOrders: %v", err)
		}
		var total int64
		if len(rows) > 0 {
			total = rows[0].Total
		}
		return rows, total
	}

	rows, _ := run(func(p *store.ListOrdersParams) { p.SortOrder = "asc" })
	if want := []string{o1.ID, o2.ID, o3.ID}; !slices.Equal(ids(rows), want) {
		t.Fatalf("work_date asc = %v, want %v", ids(rows), want)
	}
	rows, total := run(func(p *store.ListOrdersParams) { p.PageLimit, p.PageOffset = 1, 1 })
	if want := []string{o2.ID}; !slices.Equal(ids(rows), want) || total != 3 {
		t.Fatalf("page 2 of size 1 = %v (total %d), want %v (total 3)", ids(rows), total, want)
	}
	rows, _ = run(func(p *store.ListOrdersParams) { p.Status = txt("APPROVED") })
	if want := []string{o2.ID}; !slices.Equal(ids(rows), want) {
		t.Fatalf("status filter = %v, want %v", ids(rows), want)
	}
	rows, _ = run(func(p *store.ListOrdersParams) { p.DayType = txt("WEEKLY_REST") })
	if want := []string{o3.ID}; !slices.Equal(ids(rows), want) {
		t.Fatalf("day type filter = %v, want %v", ids(rows), want)
	}
	rows, _ = run(func(p *store.ListOrdersParams) { p.EmployeeID = txt(e.empB) })
	if want := []string{o2.ID}; !slices.Equal(ids(rows), want) {
		t.Fatalf("employee filter = %v, want %v", ids(rows), want)
	}
	rows, _ = run(func(p *store.ListOrdersParams) { p.FromDate, p.ToDate = day("2027-03-03"), day("2027-03-03") })
	if want := []string{o2.ID}; !slices.Equal(ids(rows), want) {
		t.Fatalf("date range filter = %v, want %v", ids(rows), want)
	}
	rows, _ = run(func(p *store.ListOrdersParams) { p.Search = txt("CITRA") })
	if len(rows) != 1 || rows[0].ID != o3.ID || rows[0].EmployeeName != "Citra Cabang" {
		t.Fatalf("search by name = %v, want order %s with the employee name", ids(rows), o3.ID)
	}
}

// AC27, flow.md section 3: every transition checks the stored status, the version the caller saw, and the window start.
func TestOvertimeStoreOrderTransitionGuards(t *testing.T) {
	e := newStoreEnv(t)
	order := e.mustOrder(orderIn{})
	before, after := ts("2027-03-01T00:00:00Z"), ts("2027-03-02T11:00:01Z")

	if n, err := e.q.AcceptOrder(e.ctx, store.AcceptOrderParams{ID: order.ID, AccountID: e.acc2, ExpectedVersion: 1, Now: before}); err != nil || n != 0 {
		t.Fatalf("accept a PENDING order = %d, %v; want 0 rows", n, err)
	}
	if n, err := e.q.ApproveOrder(e.ctx, store.ApproveOrderParams{ID: order.ID, Now: after}); err != nil || n != 0 {
		t.Fatalf("approve after the window start = %d, %v; want 0 rows (AC27)", n, err)
	}
	if n, err := e.q.ApproveOrder(e.ctx, store.ApproveOrderParams{ID: order.ID, Now: before}); err != nil || n != 1 {
		t.Fatalf("approve = %d, %v; want 1 row", n, err)
	}
	if n, _ := e.q.ApproveOrder(e.ctx, store.ApproveOrderParams{ID: order.ID, Now: before}); n != 0 {
		t.Fatalf("a second approve changed %d rows, want 0", n)
	}
	approved, _ := e.q.GetOrder(e.ctx, order.ID)
	if approved.Status != "APPROVED" || approved.RowVersion != 2 || approved.CurrentStepOrder.Valid || !approved.DecidedAt.Valid {
		t.Fatalf("approved order = %+v", approved)
	}

	if n, _ := e.q.AcceptOrder(e.ctx, store.AcceptOrderParams{ID: order.ID, AccountID: e.acc2, ExpectedVersion: 1, Now: before}); n != 0 {
		t.Fatalf("accept with a stale version changed %d rows, want 0", n)
	}
	if n, _ := e.q.AcceptOrder(e.ctx, store.AcceptOrderParams{ID: order.ID, AccountID: e.acc2, ExpectedVersion: 2, Now: after}); n != 0 {
		t.Fatalf("accept after the window start changed %d rows, want 0", n)
	}
	if n, err := e.q.AcceptOrder(e.ctx, store.AcceptOrderParams{ID: order.ID, AccountID: e.acc2, ExpectedVersion: 2, Now: before}); err != nil || n != 1 {
		t.Fatalf("accept = %d, %v; want 1 row", n, err)
	}
	active, _ := e.q.GetOrder(e.ctx, order.ID)
	if active.Status != "ACTIVE" || active.RowVersion != 3 || active.AcceptedByAccountID.String != e.acc2 {
		t.Fatalf("active order = %+v", active)
	}

	if n, _ := e.q.DeclineOrder(e.ctx, store.DeclineOrderParams{ID: order.ID, ExpectedVersion: 3, Now: before}); n != 0 {
		t.Fatalf("decline of an ACTIVE order changed %d rows, want 0", n)
	}
	if n, _ := e.q.CancelOrder(e.ctx, store.CancelOrderParams{ID: order.ID, ExpectedVersion: 2, Now: before}); n != 0 {
		t.Fatalf("cancel with a stale version (AB9) changed %d rows, want 0", n)
	}
	if n, err := e.q.CancelOrder(e.ctx, store.CancelOrderParams{ID: order.ID, ExpectedVersion: 3, Now: before}); err != nil || n != 1 {
		t.Fatalf("cancel = %d, %v; want 1 row", n, err)
	}
	cancelled, _ := e.q.GetOrder(e.ctx, order.ID)
	if cancelled.Status != "CANCELLED" || cancelled.RowVersion != 4 || !cancelled.AcceptedAt.Valid || !cancelled.CancelledAt.Valid {
		t.Fatalf("cancelled order = %+v (the accepted columns stay)", cancelled)
	}
}

func TestOvertimeStoreDeclineAndReject(t *testing.T) {
	e := newStoreEnv(t)
	declined := e.mustOrder(orderIn{})
	rejected := e.mustOrder(orderIn{employee: e.empB})
	before := ts("2027-03-01T00:00:00Z")
	if n, _ := e.q.RejectOrder(e.ctx, store.RejectOrderParams{ID: rejected.ID, Now: before}); n != 1 {
		t.Fatalf("reject changed %d rows, want 1", n)
	}
	if n, _ := e.q.ApproveOrder(e.ctx, store.ApproveOrderParams{ID: declined.ID, Now: before}); n != 1 {
		t.Fatalf("approve changed %d rows, want 1", n)
	}

	if n, err := e.q.DeclineOrder(e.ctx, store.DeclineOrderParams{ID: declined.ID, ExpectedVersion: 2, Now: before}); err != nil || n != 1 {
		t.Fatalf("decline = %d, %v; want 1 row", n, err)
	}
	got, _ := e.q.GetOrder(e.ctx, declined.ID)
	if got.Status != "DECLINED" || got.AcceptedAt.Valid {
		t.Fatalf("declined order = %+v", got)
	}
	if got, _ := e.q.GetOrder(e.ctx, rejected.ID); got.Status != "REJECTED" || got.CurrentStepOrder.Valid {
		t.Fatalf("rejected order = %+v", got)
	}
}

// J01 to J03: the expiry job selects PENDING and APPROVED orders whose window started, never an ACTIVE one, in a batch.
func TestOvertimeStoreDueExpiry(t *testing.T) {
	e := newStoreEnv(t)
	due := e.mustOrder(orderIn{employee: e.empA, date: "2027-03-02"})
	approved := e.mustOrder(orderIn{employee: e.empB, date: "2027-03-02"})
	active := e.mustOrder(orderIn{employee: e.empC, date: "2027-03-02"})
	future := e.mustOrder(orderIn{employee: e.empA, date: "2027-03-05", start: "2027-03-05T11:00:00Z", end: "2027-03-05T13:00:00Z"})
	e.setStatus(approved.ID, "APPROVED")
	e.setStatus(active.ID, "ACTIVE")
	now := ts("2027-03-02T11:00:01Z")

	rows, err := e.q.DueExpiry(e.ctx, store.DueExpiryParams{Now: now, BatchSize: 10})
	if err != nil {
		t.Fatalf("DueExpiry: %v", err)
	}
	got := []string{}
	for _, r := range rows {
		got = append(got, r.ID)
	}
	slices.Sort(got)
	want := []string{due.ID, approved.ID}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("due = %v, want %v (active %s and future %s stay)", got, want, active.ID, future.ID)
	}
	if one, _ := e.q.DueExpiry(e.ctx, store.DueExpiryParams{Now: now, BatchSize: 1}); len(one) != 1 {
		t.Fatalf("a batch of 1 returned %d rows", len(one))
	}

	if n, err := e.q.ExpireOrder(e.ctx, store.ExpireOrderParams{ID: due.ID, Now: now}); err != nil || n != 1 {
		t.Fatalf("expire = %d, %v; want 1 row", n, err)
	}
	if n, _ := e.q.ExpireOrder(e.ctx, store.ExpireOrderParams{ID: active.ID, Now: now}); n != 0 {
		t.Fatalf("an ACTIVE order expired (%d rows)", n)
	}
	if n, _ := e.q.ExpireOrder(e.ctx, store.ExpireOrderParams{ID: future.ID, Now: now}); n != 0 {
		t.Fatalf("an order before its window start expired (%d rows)", n)
	}
	if got, _ := e.q.GetOrder(e.ctx, due.ID); got.Status != "EXPIRED" || !got.ExpiredAt.Valid || got.RowVersion != 2 {
		t.Fatalf("expired order = %+v", got)
	}
}

// BR2: the steps of an order. A step is decided once, a later step gets its due time when it turns PENDING, and a close
// skips the steps that wait.
func TestOvertimeStoreSteps(t *testing.T) {
	e := newStoreEnv(t)
	order := e.mustOrder(orderIn{})
	now := ts("2027-03-01T00:00:00Z")
	e.step(order.ID, 1, "ATASAN", e.lead, "", "PENDING")
	e.step(order.ID, 2, "PERMISSION", "", "overtime:hr-step:approve", "WAITING")
	e.step(order.ID, 3, "PERMISSION", "", "overtime:order:approve", "WAITING")

	if n, _ := e.q.DecideStep(e.ctx, store.DecideStepParams{OrderID: order.ID, StepOrder: 1, Status: "FOO", AccountID: e.acc1, Now: now}); n != 0 {
		t.Fatalf("a status outside APPROVED and REJECTED changed %d rows, want 0", n)
	}
	if n, _ := e.q.DecideStep(e.ctx, store.DecideStepParams{OrderID: order.ID, StepOrder: 2, Status: "APPROVED", AccountID: e.acc1, Now: now}); n != 0 {
		t.Fatalf("a WAITING step was decided (%d rows)", n)
	}
	if n, err := e.q.DecideStep(e.ctx, store.DecideStepParams{OrderID: order.ID, StepOrder: 1, Status: "APPROVED", AccountID: e.acc1, Now: now}); err != nil || n != 1 {
		t.Fatalf("decide = %d, %v; want 1 row", n, err)
	}
	if n, _ := e.q.DecideStep(e.ctx, store.DecideStepParams{OrderID: order.ID, StepOrder: 1, Status: "REJECTED", AccountID: e.acc2, Now: now}); n != 0 {
		t.Fatalf("a decided step was decided again (%d rows)", n)
	}
	if n, err := e.q.ActivateStep(e.ctx, store.ActivateStepParams{OrderID: order.ID, StepOrder: 2, DueAt: ts("2027-03-02T00:00:00Z"), Now: now}); err != nil || n != 1 {
		t.Fatalf("activate = %d, %v; want 1 row", n, err)
	}
	// tobo-r1-s34-F1: the activation stores the status and the due time that the escalation reads.
	second, err := e.q.ListOrderSteps(e.ctx, order.ID)
	if err != nil || len(second) < 2 || second[1].Status != "PENDING" || !second[1].DueAt.Valid || !second[1].DueAt.Time.Equal(ts("2027-03-02T00:00:00Z").Time) {
		t.Fatalf("step 2 after activation = %+v, %v; want PENDING with due_at 2027-03-02T00:00:00Z", second, err)
	}
	if n, _ := e.q.ActivateStep(e.ctx, store.ActivateStepParams{OrderID: order.ID, StepOrder: 2, DueAt: ts("2027-03-02T00:00:00Z"), Now: now}); n != 0 {
		t.Fatalf("a PENDING step was activated again (%d rows)", n)
	}
	if n, err := e.q.SkipStep(e.ctx, store.SkipStepParams{OrderID: order.ID, StepOrder: 3, Now: now}); err != nil || n != 1 {
		t.Fatalf("skip = %d, %v; want 1 row", n, err)
	}
	if n, err := e.q.SkipOpenSteps(e.ctx, store.SkipOpenStepsParams{OrderID: order.ID, Now: now}); err != nil || n != 1 {
		t.Fatalf("skip open steps = %d, %v; want only step 2", n, err)
	}

	steps, err := e.q.ListOrderSteps(e.ctx, order.ID)
	if err != nil {
		t.Fatalf("ListOrderSteps: %v", err)
	}
	var statuses []string
	for _, s := range steps {
		statuses = append(statuses, s.Status)
	}
	if want := []string{"APPROVED", "SKIPPED", "SKIPPED"}; !slices.Equal(statuses, want) {
		t.Fatalf("statuses = %v, want %v", statuses, want)
	}
	if page, _ := e.q.ListStepsOfOrders(e.ctx, []string{order.ID}); len(page) != 3 {
		t.Fatalf("ListStepsOfOrders = %d rows, want 3", len(page))
	}
}

// flow.md section 4: the escalation job takes PENDING steps past their due time that have no mark, and marks each once.
func TestOvertimeStoreDueEscalation(t *testing.T) {
	e := newStoreEnv(t)
	order := e.mustOrder(orderIn{})
	late := e.step(order.ID, 1, "ATASAN", e.lead, "", "PENDING") // due 2027-01-02
	e.step(order.ID, 2, "PERMISSION", "", "overtime:hr-step:approve", "WAITING")
	now := ts("2027-01-03T00:00:00Z")

	rows, err := e.q.DueEscalation(e.ctx, store.DueEscalationParams{Now: now, BatchSize: 10})
	if err != nil || len(rows) != 1 || rows[0].ID != late.ID {
		t.Fatalf("DueEscalation = %v, %v; want only step %s", rows, err, late.ID)
	}
	if early, err := e.q.DueEscalation(e.ctx, store.DueEscalationParams{Now: ts("2027-01-01T12:00:00Z"), BatchSize: 10}); err != nil || len(early) != 0 {
		t.Fatalf("a step before its due time was selected: %v, %v", early, err)
	}
	// tobo-r1-s19-F1: at the window start the approval queue hides the order and the expiry job closes it, so the escalation
	// must not select the step (the order window starts 2027-03-02T11:00:00Z).
	if started, err := e.q.DueEscalation(e.ctx, store.DueEscalationParams{Now: ts("2027-03-02T11:00:00Z"), BatchSize: 10}); err != nil || len(started) != 0 {
		t.Fatalf("a step of an order that started was selected at the window start: %v, %v", started, err)
	}
	if justBefore, err := e.q.DueEscalation(e.ctx, store.DueEscalationParams{Now: ts("2027-03-02T10:59:59Z"), BatchSize: 10}); err != nil || len(justBefore) != 1 {
		t.Fatalf("DueEscalation one second before the window start = %v, %v; want the step", justBefore, err)
	}
	if n, err := e.q.MarkStepEscalated(e.ctx, store.MarkStepEscalatedParams{ID: late.ID, Now: now}); err != nil || n != 1 {
		t.Fatalf("mark = %d, %v; want 1 row", n, err)
	}
	if n, err := e.q.MarkStepEscalated(e.ctx, store.MarkStepEscalatedParams{ID: late.ID, Now: now}); err != nil || n != 0 {
		t.Fatalf("a second mark = %d rows, err %v; want 0 rows and no error", n, err)
	}
	if again, err := e.q.DueEscalation(e.ctx, store.DueEscalationParams{Now: now, BatchSize: 10}); err != nil || len(again) != 0 {
		t.Fatalf("a marked step was selected again: %v, %v", again, err)
	}
}

const intervals90 = `[{"in":"2027-03-02T11:00:00Z","out":"2027-03-02T12:30:00Z"}]`

// BR8: DueRealization waits for the window end plus the delay, skips an order that has a realization, and the unique
// order_id makes a second insert a no-op (flow.md section 10).
func TestOvertimeStoreRealization(t *testing.T) {
	e := newStoreEnv(t)
	order := e.mustOrder(orderIn{})
	pending := e.mustOrder(orderIn{employee: e.empB})
	e.setStatus(order.ID, "ACTIVE")
	due := store.DueRealizationParams{DelayMinutes: 120, BatchSize: 10, Now: ts("2027-03-02T14:59:00Z")}

	if rows, err := e.q.DueRealization(e.ctx, due); err != nil || len(rows) != 0 {
		t.Fatalf("before window end + delay: %d rows, err %v, want 0 (pending order %s is not ACTIVE)", len(rows), err, pending.ID)
	}
	due.Now = ts("2027-03-02T15:00:00Z")
	rows, err := e.q.DueRealization(e.ctx, due)
	if err != nil || len(rows) != 1 || rows[0].ID != order.ID {
		t.Fatalf("DueRealization = %v, %v; want order %s", rows, err, order.ID)
	}

	created, err := e.q.InsertRealization(e.ctx, store.InsertRealizationParams{OrderID: order.ID, ProposedMinutes: 90, WorkedIntervals: []byte(intervals90), Now: due.Now})
	if err != nil || created.Status != "PROPOSED" || created.ProposedMinutes != 90 {
		t.Fatalf("InsertRealization = %+v, %v", created, err)
	}
	if _, err := e.q.InsertRealization(e.ctx, store.InsertRealizationParams{OrderID: order.ID, ProposedMinutes: 10, WorkedIntervals: []byte(`[]`), Now: due.Now}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("second InsertRealization error = %v, want pgx.ErrNoRows", err)
	}
	if got, _ := e.q.GetRealizationOfOrder(e.ctx, order.ID); got.ProposedMinutes != 90 {
		t.Fatalf("the snapshot changed: %d minutes", got.ProposedMinutes)
	}
	if rows, err := e.q.DueRealization(e.ctx, due); err != nil || len(rows) != 0 {
		t.Fatalf("an order with a realization is due again: %d rows, err %v", len(rows), err)
	}
	if locked, err := e.q.LockRealization(e.ctx, created.ID); err != nil || locked.ID != created.ID {
		t.Fatalf("LockRealization = %v, %v", locked.ID, err)
	}
}

// BR8, BR14, S13: verification rows are append-only revisions. The current value is the largest revision_no, a revision
// number is used once, and the HR list follows the realization status and the company access list.
func TestOvertimeStoreVerifications(t *testing.T) {
	e := newStoreEnv(t)
	order := e.mustOrder(orderIn{})
	e.setStatus(order.ID, "ACTIVE")
	r, err := e.q.InsertRealization(e.ctx, store.InsertRealizationParams{OrderID: order.ID, ProposedMinutes: 90, WorkedIntervals: []byte(intervals90), Now: ts("2027-03-02T15:00:00Z")})
	if err != nil {
		t.Fatalf("InsertRealization: %v", err)
	}
	verify := func(revision, minutes int32, reason, key string) error {
		return e.probe(func(q *store.Queries) error {
			_, err := q.InsertVerification(e.ctx, store.InsertVerificationParams{
				RealizationID: r.ID, RevisionNo: revision, VerifiedMinutes: minutes, Reason: reason,
				VerifiedByAccountID: e.acc2, IdempotencyKey: key, RequestHash: "h",
			})
			return err
		})
	}

	if n, _ := e.q.CurrentRevisionNo(e.ctx, r.ID); n != 0 {
		t.Fatalf("revision before any verification = %d, want 0", n)
	}
	// tobo-r1-s31-F3: one statement gives the status, the revision, and the minutes of the detail.
	if got, err := e.q.GetRealizationWithCurrent(e.ctx, order.ID); err != nil || got.Status != "PROPOSED" || got.CurrentRevisionNo != 0 {
		t.Fatalf("GetRealizationWithCurrent before a verification = %+v, %v; want PROPOSED at revision 0", got, err)
	}
	if err := verify(1, 90, "Sesuai usulan", "v-1"); err != nil {
		t.Fatalf("revision 1: %v", err)
	}
	if n, _ := e.q.CurrentRevisionNo(e.ctx, r.ID); n != 1 {
		t.Fatalf("revision after one row = %d, want 1", n)
	}
	if err := verify(2, 60, "Koreksi setelah cek ulang absensi", "v-2"); err != nil {
		t.Fatalf("revision 2: %v", err)
	}
	if err := verify(2, 30, "Revisi yang sama dua kali", "v-3"); err == nil {
		t.Fatal("a repeated revision_no was accepted")
	}

	if got, err := e.q.GetRealizationWithCurrent(e.ctx, order.ID); err != nil || got.CurrentRevisionNo != 2 || got.CurrentVerifiedMinutes != 60 {
		t.Fatalf("GetRealizationWithCurrent after two verifications = %+v, %v; want revision 2 with 60 minutes", got, err)
	}
	current, err := e.q.CurrentVerifications(e.ctx, []string{r.ID})
	if err != nil || len(current) != 1 || current[0].RevisionNo != 2 || current[0].VerifiedMinutes != 60 {
		t.Fatalf("CurrentVerifications = %+v, %v; want revision 2 with 60 minutes", current, err)
	}
	history, _ := e.q.ListVerifications(e.ctx, r.ID)
	if len(history) != 2 || history[0].RevisionNo != 2 || history[1].RevisionNo != 1 {
		t.Fatalf("history = %+v, want revisions 2 then 1", history)
	}
	if got, err := e.q.GetVerificationByKey(e.ctx, store.GetVerificationByKeyParams{VerifiedByAccountID: e.acc2, IdempotencyKey: "v-1"}); err != nil || got.RevisionNo != 1 {
		t.Fatalf("replay read = %+v, %v", got, err)
	}

	list := func(status string, p store.ListRealizationsParams) []store.ListRealizationsRow {
		t.Helper()
		p.Status, p.PageLimit, p.CompanyIds = status, 10, nonNil(p.CompanyIds)
		rows, err := e.q.ListRealizations(e.ctx, p)
		if err != nil {
			t.Fatalf("ListRealizations: %v", err)
		}
		return rows
	}
	if rows := list("PROPOSED", store.ListRealizationsParams{ScopeAll: true}); len(rows) != 1 || rows[0].EmployeeName != "Andi Anggota" || rows[0].Total != 1 {
		t.Fatalf("pending tab = %+v", rows)
	}
	if n, err := e.q.SetRealizationVerified(e.ctx, store.SetRealizationVerifiedParams{ID: r.ID, Now: ts("2027-03-03T00:00:00Z")}); err != nil || n != 1 {
		t.Fatalf("SetRealizationVerified = %d, %v", n, err)
	}
	if rows := list("PROPOSED", store.ListRealizationsParams{ScopeAll: true}); len(rows) != 0 {
		t.Fatalf("pending tab after verify = %d rows, want 0", len(rows))
	}
	if rows := list("VERIFIED", store.ListRealizationsParams{CompanyIds: []string{e.companyA}}); len(rows) != 1 {
		t.Fatalf("done tab, company A = %d rows, want 1", len(rows))
	}
	if rows := list("VERIFIED", store.ListRealizationsParams{CompanyIds: []string{e.companyB}}); len(rows) != 0 {
		t.Fatalf("done tab, company B = %d rows, want 0 (BR15)", len(rows))
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// S11: one key per actor and operation. The stored hash comes back for the comparison, and a parallel replay gets 23505.
func TestOvertimeStoreCommands(t *testing.T) {
	e := newStoreEnv(t)
	order := e.mustOrder(orderIn{})
	insertAs := func(actor, op string, hash []byte) error {
		return e.probe(func(q *store.Queries) error {
			_, err := q.InsertCommand(e.ctx, store.InsertCommandParams{ActorAccountID: actor, Operation: op, IdempotencyKey: "cmd-1", RequestHash: hash, TargetID: order.ID})
			return err
		})
	}
	insert := func(op string, hash []byte) error { return insertAs(e.acc1, op, hash) }

	if _, err := e.q.GetCommand(e.ctx, store.GetCommandParams{ActorAccountID: e.acc1, Operation: "CANCEL", IdempotencyKey: "cmd-1"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing command error = %v, want pgx.ErrNoRows", err)
	}
	if err := insert("CANCEL", []byte{1, 2, 3}); err != nil {
		t.Fatalf("InsertCommand: %v", err)
	}
	// tobo-r1-s34-F2: the duplicate is a unique violation (23505), and another actor may reuse the key.
	var pgErr *pgconn.PgError
	if err := insert("CANCEL", []byte{9}); !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("the same actor, operation, and key: error = %v, want SQLSTATE 23505", err)
	}
	if err := insertAs(e.acc2, "CANCEL", []byte{7}); err != nil {
		t.Fatalf("the same operation and key for another actor: %v", err)
	}
	if err := insert("DECLINE", []byte{4}); err != nil {
		t.Fatalf("the same key on another operation: %v", err)
	}
	got, err := e.q.GetCommand(e.ctx, store.GetCommandParams{ActorAccountID: e.acc1, Operation: "CANCEL", IdempotencyKey: "cmd-1"})
	if err != nil || !slices.Equal(got.RequestHash, []byte{1, 2, 3}) || got.TargetID != order.ID {
		t.Fatalf("GetCommand = %+v, %v", got, err)
	}
}

type holidayFixture struct {
	order1, order2 store.OvertimeOrder
}

// holidayOrders makes the two COMP_LEAVE rest-day orders of AC30: 08:00 to 12:00 (240 min) and 13:00 to 15:00 (120 min).
func (e *storeEnv) holidayOrders() holidayFixture {
	e.t.Helper()
	f := holidayFixture{
		order1: e.mustOrder(orderIn{date: "2027-03-06", start: "2027-03-06T01:00:00Z", end: "2027-03-06T05:00:00Z", dayType: "WEEKLY_REST", compensation: "COMP_LEAVE"}),
		order2: e.mustOrder(orderIn{date: "2027-03-06", start: "2027-03-06T06:00:00Z", end: "2027-03-06T08:00:00Z", dayType: "WEEKLY_REST", compensation: "COMP_LEAVE"}),
	}
	e.setStatus(f.order1.ID, "ACTIVE")
	e.setStatus(f.order2.ID, "ACTIVE")
	return f
}

func (e *storeEnv) realize(orderID string, minutes int32) {
	e.t.Helper()
	if _, err := e.q.InsertRealization(e.ctx, store.InsertRealizationParams{OrderID: orderID, ProposedMinutes: minutes, WorkedIntervals: []byte(`[]`), Now: ts("2027-03-07T00:00:00Z")}); err != nil {
		e.t.Fatalf("realization of %s: %v", orderID, err)
	}
}

func (e *storeEnv) ready(recordID string) bool {
	e.t.Helper()
	rows, err := e.q.HolidayWorkReady(e.ctx, []string{recordID})
	if err != nil || len(rows) != 1 {
		e.t.Fatalf("HolidayWorkReady = %v, %v", rows, err)
	}
	return rows[0].Ready
}

func (e *storeEnv) candidates() []store.OrderHolidayCandidatesRow {
	e.t.Helper()
	rows, err := e.q.OrderHolidayCandidates(e.ctx, store.OrderHolidayCandidatesParams{
		AfterDate: day("0001-01-01"), AfterEmployeeID: "", BatchSize: 50,
	})
	if err != nil {
		e.t.Fatalf("OrderHolidayCandidates: %v", err)
	}
	return rows
}

// A page that starts after the cursor skips the groups before it (tobo-r2-r2-s10-F1): the job walks the pages with it.
func TestOvertimeStoreHolidayCandidatesCursor(t *testing.T) {
	e := newStoreEnv(t)
	f := e.holidayOrders()
	e.realize(f.order1.ID, 240)
	all := e.candidates()
	if len(all) == 0 {
		t.Fatal("the fixture has no candidate")
	}
	last := all[len(all)-1]

	rest, err := e.q.OrderHolidayCandidates(e.ctx, store.OrderHolidayCandidatesParams{
		AfterDate: last.WorkDate, AfterEmployeeID: last.EmployeeID, BatchSize: 50,
	})

	if err != nil {
		t.Fatalf("OrderHolidayCandidates after the cursor: %v", err)
	}
	if len(rest) != 0 {
		t.Fatalf("groups after the last group = %d, want 0", len(rest))
	}
}

// tobo-r3-r3-s5-F1: two employees with a candidate on the same date. The cursor must compare (work_date, employee_id) as a
// pair: a predicate on the date alone would skip the second employee, and the walk with BatchSize 1 would lose a candidate.
func TestOvertimeStoreHolidayCandidatesCursorSameDate(t *testing.T) {
	e := newStoreEnv(t)
	for _, emp := range []string{e.empA, e.empB} {
		o := e.mustOrder(orderIn{employee: emp, date: "2027-03-06", start: "2027-03-06T01:00:00Z", end: "2027-03-06T05:00:00Z", dayType: "WEEKLY_REST", compensation: "COMP_LEAVE"})
		e.setStatus(o.ID, "ACTIVE")
		e.realize(o.ID, 240)
	}
	want := []string{e.empA, e.empB}
	slices.Sort(want)
	page := func(afterDate pgtype.Date, afterEmployee string) []store.OrderHolidayCandidatesRow {
		t.Helper()
		rows, err := e.q.OrderHolidayCandidates(e.ctx, store.OrderHolidayCandidatesParams{AfterDate: afterDate, AfterEmployeeID: afterEmployee, BatchSize: 1})
		if err != nil {
			t.Fatalf("OrderHolidayCandidates: %v", err)
		}
		return rows
	}

	first := page(day("0001-01-01"), "")
	if len(first) != 1 || first[0].EmployeeID != want[0] {
		t.Fatalf("first page = %+v, want the employee %s", first, want[0])
	}
	second := page(first[0].WorkDate, first[0].EmployeeID)
	if len(second) != 1 || second[0].EmployeeID != want[1] || !second[0].WorkDate.Time.Equal(first[0].WorkDate.Time) {
		t.Fatalf("second page = %+v, want the employee %s on the same date", second, want[1])
	}
	if third := page(second[0].WorkDate, second[0].EmployeeID); len(third) != 0 {
		t.Fatalf("third page = %+v, want empty", third)
	}
}

// AC30, BR11, BR12: two COMP_LEAVE orders of one date. ready starts from the orders, so a second order with no
// realization keeps the record not ready; the candidate query recomputes a PROPOSED ORDER record while an order has no
// link row; the proposal revision moves only when a value changes; a decided record is final.
func TestOvertimeStoreHolidayWorkReadyAndCandidates_AC30(t *testing.T) {
	e := newStoreEnv(t)
	f := e.holidayOrders()
	e.realize(f.order1.ID, 240)

	first := e.candidates()
	if len(first) != 1 || first[0].EmployeeID != e.empA || first[0].HolidayWorkID.Valid || first[0].ReferenceMinutes != 240 ||
		first[0].WorkedMinutes != 240 || !slices.Equal(first[0].OrderIds, []string{f.order1.ID}) {
		t.Fatalf("first candidates = %+v; want one group of order 1 with no record", first)
	}

	record, err := e.q.InsertHolidayWork(e.ctx, store.InsertHolidayWorkParams{
		EmployeeID: e.empA, WorkDate: day("2027-03-06"), Source: "ORDER", ReferenceMinutes: 240, WorkedMinutes: 240, ProposedUnits: 2, Now: ts("2027-03-07T03:00:00Z"),
	})
	if err != nil || record.ProposalRevision != 1 {
		t.Fatalf("InsertHolidayWork = %+v, %v", record, err)
	}
	link := func(orderID string) {
		t.Helper()
		if err := e.q.InsertHolidayWorkLink(e.ctx, store.InsertHolidayWorkLinkParams{HolidayWorkID: record.ID, OrderID: orderID, EmployeeID: e.empA, WorkDate: day("2027-03-06")}); err != nil {
			t.Fatalf("link %s: %v", orderID, err)
		}
	}
	link(f.order1.ID)
	if e.ready(record.ID) {
		t.Fatal("ready = true while order 2 has no realization (AC30)")
	}
	if got := e.candidates(); len(got) != 0 {
		t.Fatalf("candidates with every realization linked = %+v, want none", got)
	}
	if _, err := e.q.InsertHolidayWork(e.ctx, store.InsertHolidayWorkParams{EmployeeID: e.empA, WorkDate: day("2027-03-06"), Source: "ROSTER", ReferenceMinutes: 480, WorkedMinutes: 1, ProposedUnits: 0, Now: ts("2027-03-07T03:00:00Z")}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a second record for the same employee and date: %v, want pgx.ErrNoRows (AC15)", err)
	}

	e.realize(f.order2.ID, 100)
	if e.ready(record.ID) {
		t.Fatal("ready = true while the realization of order 2 is not linked")
	}
	late := e.candidates()
	if len(late) != 1 || !late[0].HolidayWorkID.Valid || late[0].HolidayWorkID.String != record.ID || late[0].ReferenceMinutes != 360 ||
		late[0].WorkedMinutes != 340 || !slices.Equal(late[0].OrderIds, []string{f.order1.ID, f.order2.ID}) {
		t.Fatalf("late candidates = %+v; want the group of both orders for record %s", late, record.ID)
	}

	if _, err := e.q.LockHolidayWork(e.ctx, record.ID); err != nil {
		t.Fatalf("LockHolidayWork: %v", err)
	}
	recompute := store.RecomputeHolidayWorkParams{ID: record.ID, ReferenceMinutes: 360, WorkedMinutes: 340, ProposedUnits: 1, Now: ts("2027-03-08T03:00:00Z")}
	if n, err := e.q.RecomputeHolidayWork(e.ctx, recompute); err != nil || n != 1 {
		t.Fatalf("recompute = %d, %v; want 1 row", n, err)
	}
	link(f.order2.ID)
	if n, _ := e.q.RecomputeHolidayWork(e.ctx, recompute); n != 0 {
		t.Fatalf("a recompute with the same values changed %d rows, want 0", n)
	}
	recomputed, _ := e.q.GetHolidayWork(e.ctx, record.ID)
	if recomputed.ProposalRevision != 2 || recomputed.ProposedUnits != 1 || recomputed.WorkedMinutes != 340 {
		t.Fatalf("recomputed record = %+v; want revision 2, 1 unit, 340 minutes", recomputed)
	}
	if !e.ready(record.ID) {
		t.Fatal("ready = false after both orders have a realization and a link row")
	}
	if got := e.candidates(); len(got) != 0 {
		t.Fatalf("candidates after the links = %+v, want none", got)
	}

	decide := store.DecideHolidayWorkParams{ID: record.ID, Status: "APPROVED", AccountID: e.acc2, ExpectedProposalRevision: 1, Now: ts("2027-03-08T04:00:00Z")}
	if n, _ := e.q.DecideHolidayWork(e.ctx, decide); n != 0 {
		t.Fatalf("a decision on a stale proposal revision changed %d rows, want 0", n)
	}
	decide.ExpectedProposalRevision = 2
	if n, err := e.q.DecideHolidayWork(e.ctx, decide); err != nil || n != 1 {
		t.Fatalf("decision = %d, %v; want 1 row", n, err)
	}
	if n, _ := e.q.DecideHolidayWork(e.ctx, decide); n != 0 {
		t.Fatalf("a second decision changed %d rows, want 0", n)
	}
	recompute.WorkedMinutes = 10
	if n, _ := e.q.RecomputeHolidayWork(e.ctx, recompute); n != 0 {
		t.Fatalf("a decided record was recomputed (%d rows)", n)
	}
	if ids, _ := e.q.ListHolidayWorkOrderIDs(e.ctx, record.ID); !slices.Equal(ids, sorted(f.order1.ID, f.order2.ID)) {
		t.Fatalf("linked orders = %v", ids)
	}
}

func sorted(values ...string) []string {
	slices.Sort(values)
	return values
}

// to3-s1-F4: a ROSTER record is always ready and is never recomputed. A refusal needs the note and the right status.
func TestOvertimeStoreHolidayWorkRosterAndRefusal(t *testing.T) {
	e := newStoreEnv(t)
	roster, err := e.q.InsertHolidayWork(e.ctx, store.InsertHolidayWorkParams{EmployeeID: e.empA, WorkDate: day("2027-03-06"), Source: "ROSTER", ReferenceMinutes: 480, WorkedMinutes: 480, ProposedUnits: 2, Now: ts("2027-03-07T03:00:00Z")})
	if err != nil {
		t.Fatalf("roster record: %v", err)
	}
	other, err := e.q.InsertHolidayWork(e.ctx, store.InsertHolidayWorkParams{EmployeeID: e.empC, WorkDate: day("2027-03-06"), Source: "ROSTER", ReferenceMinutes: 480, WorkedMinutes: 100, ProposedUnits: 0, Now: ts("2027-03-07T03:00:00Z")})
	if err != nil {
		t.Fatalf("second record: %v", err)
	}

	rows, err := e.q.HolidayWorkReady(e.ctx, []string{roster.ID, other.ID})
	if err != nil || len(rows) != 2 || !rows[0].Ready || !rows[1].Ready {
		t.Fatalf("HolidayWorkReady of ROSTER records = %+v, %v; want both ready", rows, err)
	}
	if n, _ := e.q.RecomputeHolidayWork(e.ctx, store.RecomputeHolidayWorkParams{ID: roster.ID, ReferenceMinutes: 480, WorkedMinutes: 10, ProposedUnits: 0, Now: ts("2027-03-08T00:00:00Z")}); n != 0 {
		t.Fatalf("a ROSTER record was recomputed (%d rows)", n)
	}
	if got := e.candidates(); len(got) != 0 {
		t.Fatalf("a ROSTER record appeared as a candidate: %+v", got)
	}

	refuse := store.DecideHolidayWorkParams{ID: other.ID, Status: "REFUSED", AccountID: e.acc2, Note: txt("Tidak sesuai data absensi"), ExpectedProposalRevision: 1, Now: ts("2027-03-08T00:00:00Z")}
	refuse.Status = "BOGUS"
	if n, _ := e.q.DecideHolidayWork(e.ctx, refuse); n != 0 {
		t.Fatalf("a status outside APPROVED and REFUSED changed %d rows, want 0", n)
	}
	refuse.Status = "REFUSED"
	if n, err := e.q.DecideHolidayWork(e.ctx, refuse); err != nil || n != 1 {
		t.Fatalf("refusal = %d, %v; want 1 row", n, err)
	}

	list := func(tab string, p store.ListHolidayWorkParams) []store.ListHolidayWorkRow {
		t.Helper()
		p.Tab, p.PageLimit, p.CompanyIds = tab, 10, nonNil(p.CompanyIds)
		out, err := e.q.ListHolidayWork(e.ctx, p)
		if err != nil {
			t.Fatalf("ListHolidayWork: %v", err)
		}
		return out
	}
	if got := list("pending", store.ListHolidayWorkParams{ScopeAll: true}); len(got) != 1 || got[0].ID != roster.ID || got[0].EmployeeName != "Andi Anggota" {
		t.Fatalf("pending tab = %+v", got)
	}
	if got := list("done", store.ListHolidayWorkParams{ScopeAll: true}); len(got) != 1 || got[0].ID != other.ID || got[0].Total != 1 {
		t.Fatalf("done tab = %+v", got)
	}
	if got := list("done", store.ListHolidayWorkParams{CompanyIds: []string{e.companyA}}); len(got) != 0 {
		t.Fatalf("done tab, company A = %+v; the record of company B must stay hidden (BR15)", got)
	}
}

// AC21, flow.md section 2, rule 5: the employee lock is held until the transaction ends and blocks only the same employee.
func TestOvertimeStoreEmployeeLockHeld(t *testing.T) {
	e := newStoreEnv(t)
	if err := e.q.LockEmployeeOrders(e.ctx, e.empA); err != nil {
		t.Fatalf("LockEmployeeOrders: %v", err)
	}
	try := func(employeeID string) bool {
		t.Helper()
		other, err := dbtest.Pool(t).Begin(context.Background())
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = other.Rollback(context.Background()) }()
		var got bool
		if err := other.QueryRow(context.Background(), `SELECT pg_try_advisory_xact_lock($1::int, hashtext($2::text))`, LockNamespaceEmployeeOrders, employeeID).Scan(&got); err != nil {
			t.Fatalf("try lock: %v", err)
		}
		return got
	}

	if try(e.empA) {
		t.Fatal("another transaction took the lock of employee A while it was held")
	}
	if !try(e.empB) {
		t.Fatal("the lock of employee A blocked employee B")
	}
	if err := e.tx.Rollback(e.ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if !try(e.empA) {
		t.Fatal("the lock was not released with the transaction")
	}
}
