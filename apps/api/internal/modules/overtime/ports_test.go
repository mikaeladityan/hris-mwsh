package overtime

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// The production OvertimeWindowReader (plan T60, BR10, BR14). Every test here uses the reader of this module on the test
// Postgres, never a fake: a fake could not show that a cancel removes the window (top2-s2-F3, top2-s5-F4).

var _ attendanceports.OvertimeWindowReader = windowReader{}

func (e *lifeEnv) windows(date string) []attendanceports.OvertimeOrder {
	e.t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		e.t.Fatalf("date: %v", err)
	}
	got, err := NewWindowReader().ActiveOrderWindows(context.Background(), e.pool, e.emp, d)
	if err != nil {
		e.t.Fatalf("ActiveOrderWindows: %v", err)
	}
	return got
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
