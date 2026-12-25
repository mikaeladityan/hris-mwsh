package overtime

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The production OvertimeWindowReader (plan T60, BR10, BR14). Every test here uses the reader of this module on the test
// Postgres, never a fake: a fake could not show that a cancel removes the window (top2-s2-F3, top2-s5-F4).

var _ attendanceports.OvertimeWindowReader = windowReader{}

func (e *lifeEnv) windows(date string) []attendanceports.OvertimeOrder {
	e.t.Helper()
	return e.windowsOf(e.emp, date)
}

func (e *lifeEnv) windowsOf(employeeID, date string) []attendanceports.OvertimeOrder {
	e.t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		e.t.Fatalf("date: %v", err)
	}
	got, err := NewWindowReader().ActiveOrderWindows(context.Background(), e.pool, employeeID, d)
	if err != nil {
		e.t.Fatalf("ActiveOrderWindows: %v", err)
	}
	return got
}

// BR10, T60, tobo-r1-s18-F2: the reader answers the windows of the employee that it is asked for. A second employee has an
// ACTIVE order on the same date with the same window. Each reader call holds only the order of its own employee, so a reader
// that drops the employee filter fails here.
func TestActiveOrderWindowsAreOfOneEmployee(t *testing.T) {
	e := newLifeEnv(t)
	reffyOrder := e.activeOrder(tue, "18:00", "19:00")

	// Dimas orders his direct report Ragel. Dimas has no Atasan, so the HR step decides (BR2).
	req := e.request(tue, "18:00", "19:00", "")
	req.EmployeeID = e.lead
	created, err := e.svc.CreateOrder(e.ctx, e.dimas(), newKey(), req)
	if err != nil {
		t.Fatalf("create for Ragel: %v", err)
	}
	e.approve(e.sintaCaller(), created.Order.ID, 2)
	approved := e.order(created.Order.ID)
	ragelActor := Actor{AccountID: e.leadAcc, EmployeeID: e.lead, Scope: rbac.Scope{All: true}}
	ragelOrder, err := e.svc.AcceptOrder(e.ctx, ragelActor, CommandInput{OrderID: approved.ID, ExpectedVersion: approved.RowVersion, Key: newKey()})
	if err != nil {
		t.Fatalf("accept by Ragel: %v", err)
	}

	forReffy := e.windowsOf(e.emp, tue)
	if len(forReffy) != 1 || forReffy[0].OrderID != reffyOrder.ID {
		t.Fatalf("windows of Reffy = %+v, want only %s", forReffy, reffyOrder.ID)
	}
	forRagel := e.windowsOf(e.lead, tue)
	if len(forRagel) != 1 || forRagel[0].OrderID != ragelOrder.ID {
		t.Fatalf("windows of Ragel = %+v, want only %s", forRagel, ragelOrder.ID)
	}
}

// AC13, BR10: an ACTIVE order opens the window of its date. The instants are the stored window.
func TestActiveOrderWindowsList_AC13(t *testing.T) {
	e := newLifeEnv(t)
	o := e.activeOrder(tue, "18:00", "22:00")

	got := e.windows(tue)
	if len(got) != 1 || !got[0].StartsAt.Equal(o.WindowStart.Time) || !got[0].EndsAt.Equal(o.WindowEnd.Time) {
		t.Fatalf("windows = %+v, want the window of %s", got, o.ID)
	}
	if other := e.windows(wed); len(other) != 0 {
		t.Fatalf("windows of another date = %+v", other)
	}
}

// AB10: only an ACTIVE order opens a window. PENDING, APPROVED, and DECLINED orders do not (CANCELLED has its own test).
func TestActiveOrderWindowsOnlyActive(t *testing.T) {
	e := newLifeEnv(t)
	e.mustCreate(e.request(tue, "18:00", "19:00", "")) // PENDING
	e.approvedOrder(tue, "19:30", "20:30")             // APPROVED, not accepted
	declined := e.approvedOrder(tue, "21:00", "22:00") // DECLINED
	if _, err := e.svc.DeclineOrder(e.ctx, e.reffy(), DeclineInput{CommandInput: CommandInput{OrderID: declined.ID, ExpectedVersion: declined.RowVersion, Key: newKey()}}); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if got := e.windows(tue); len(got) != 0 {
		t.Fatalf("windows = %+v, want none", got)
	}
}

// AC24, BR10: two ACTIVE orders of one date give two windows, ordered by start.
func TestActiveOrderWindowsTwoOrders_AC24(t *testing.T) {
	e := newLifeEnv(t)
	late := e.activeOrder(tue, "20:30", "21:30")
	early := e.activeOrder(tue, "18:00", "19:00")

	got := e.windows(tue)
	if len(got) != 2 {
		t.Fatalf("windows = %+v, want two", got)
	}
	if !got[0].StartsAt.Equal(early.WindowStart.Time) || !got[0].EndsAt.Equal(early.WindowEnd.Time) ||
		!got[1].StartsAt.Equal(late.WindowStart.Time) || !got[1].EndsAt.Equal(late.WindowEnd.Time) {
		t.Fatalf("windows = %+v, want %v then %v", got, early.ID, late.ID)
	}
}

// Amendment A7: every window carries the id of its order. Two live orders of one date give their own ids. A replacement
// order with an identical window, made after a cancel (the exclusion constraint allows no two live orders that overlap),
// gives a different id, so attendance can tell their occurrence records apart.
func TestActiveOrderWindowsFillOrderID_A7(t *testing.T) {
	e := newLifeEnv(t)
	early := e.activeOrder(tue, "18:00", "19:00")
	late := e.activeOrder(tue, "20:30", "21:30")

	got := e.windows(tue)
	if len(got) != 2 || got[0].OrderID != early.ID || got[1].OrderID != late.ID {
		t.Fatalf("windows = %+v, want OrderID %s then %s", got, early.ID, late.ID)
	}

	if _, err := e.svc.CancelOrder(e.ctx, e.ragel(), e.cancelInput(early)); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	replacement := e.activeOrder(tue, "18:00", "19:00")
	got = e.windows(tue)
	if len(got) != 2 || got[0].OrderID != replacement.ID || replacement.ID == early.ID {
		t.Fatalf("windows = %+v, want OrderID %s (a new id, not %s) first", got, replacement.ID, early.ID)
	}
}

// AC18, BR14: the creator cancels an ACTIVE order through the service. After the commit the reader of this module lists
// no window. The test fails when a cancel leaves the window open.
func TestActiveOrderWindowsRevokedAfterCancel_AC18(t *testing.T) {
	e := newLifeEnv(t)
	o := e.activeOrder(tue, "18:00", "22:00")
	if got := e.windows(tue); len(got) != 1 {
		t.Fatalf("windows before cancel = %+v, want one", got)
	}

	if _, err := e.svc.CancelOrder(e.ctx, e.ragel(), e.cancelInput(o)); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := e.windows(tue); len(got) != 0 {
		t.Fatalf("windows after cancel = %+v, want none", got)
	}
}
