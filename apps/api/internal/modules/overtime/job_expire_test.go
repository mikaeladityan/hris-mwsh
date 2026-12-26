package overtime

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

func TestOvertimeJobKinds(t *testing.T) {
	if (ExpireArgs{}).Kind() != jobs.KindOvertimeOrderExpire || jobs.KindOvertimeOrderExpire != "overtime_order_expire" {
		t.Fatalf("expire kind = %q", (ExpireArgs{}).Kind())
	}
	if (RealizationArgs{}).Kind() != jobs.KindOvertimeRealization || jobs.KindOvertimeRealization != "overtime_realization" {
		t.Fatalf("realization kind = %q", (RealizationArgs{}).Kind())
	}
	for _, opts := range []int{(ExpireArgs{}).InsertOpts().MaxAttempts, (RealizationArgs{}).InsertOpts().MaxAttempts} {
		if opts != 3 {
			t.Fatalf("max attempts = %d, want 3", opts)
		}
	}
}

// flow.md section 4: the job expires the PENDING and APPROVED orders whose window has started, closes the steps that wait,
// and tells the creator and the employee. An ACTIVE order never expires, and an order whose window has not started stays.
func TestOrderExpireJob(t *testing.T) {
	e := newJobEnv(t)
	pending := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order
	approved := e.approvedOrder("2027-03-10", "18:00", "20:00")
	active := e.activeOrder("2027-03-11", "18:00", "20:00")
	future := e.mustCreate(e.request("2027-03-12", "18:00", "20:00", "")).Order

	// 23:00 on Thursday 2027-03-11: the windows of Tuesday, Wednesday, and Thursday started. Friday has not.
	svc := e.jobsAt(jakartaTime("2027-03-11", "23:00"))
	got, err := svc.expireOrders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Expired != 2 {
		t.Fatalf("expired = %d, want 2", got.Expired)
	}

	for id, want := range map[string]string{pending.ID: "EXPIRED", approved.ID: "EXPIRED", active.ID: "ACTIVE", future.ID: "PENDING"} {
		if status := e.order(id).Status; status != want {
			t.Errorf("order %s status = %s, want %s", id, status, want)
		}
	}
	if steps := e.stepStatuses(pending.ID); len(steps) != 1 || steps[0] != "SKIPPED" {
		t.Errorf("steps of the pending order = %v, want [SKIPPED]", steps)
	}
	if !e.order(pending.ID).ExpiredAt.Valid {
		t.Error("expired_at is empty")
	}
	// The creator (Ragel) and the employee (Reffy) get one notice for each expired order.
	if n := e.notices(e.leadAcc, titleOrderExpired); n != 2 {
		t.Errorf("creator notices = %d, want 2", n)
	}
	if n := e.notices(e.empAcc, titleOrderExpired); n != 2 {
		t.Errorf("employee notices = %d, want 2", n)
	}

	// A second run finds nothing: the version stays and no notice is added.
	version := e.order(pending.ID).RowVersion
	again, err := svc.expireOrders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again.Expired != 0 || e.order(pending.ID).RowVersion != version || e.notices(e.leadAcc, titleOrderExpired) != 2 {
		t.Errorf("second run expired %d orders, version %d, notices %d", again.Expired, e.order(pending.ID).RowVersion, e.notices(e.leadAcc, titleOrderExpired))
	}
}

// AC27: a decision after the job gives 409 and the order stays EXPIRED. The queue source reads the same rows.
func TestOrderExpireJobClosesTheQueueItem(t *testing.T) {
	e := newJobEnv(t)
	order := e.mustCreate(e.request("2027-03-09", "18:00", "20:00", "")).Order
	if _, err := e.jobsAt(jakartaTime("2027-03-09", "18:00")).expireOrders(context.Background()); err != nil {
		t.Fatal(err)
	}
	err := e.decideAs(e.src, e.dimasCaller(), order.ID, true, 1, newKey())
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != http.StatusConflict {
		t.Fatalf("decision after the expiry job = %v, want a 409 AppError", err)
	}
	if status := e.order(order.ID).Status; status != "EXPIRED" {
		t.Fatalf("status = %s, want EXPIRED", status)
	}
}
