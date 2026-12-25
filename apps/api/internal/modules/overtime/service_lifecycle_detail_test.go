package overtime

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
)

// The order fields of the queue detail (integration task: approvalinbox). They run on the real test Postgres. The fixture
// is in service_lifecycle_fixture_test.go.

// Get fills the order fields. can_decide is true for the approver of the current step and false for the creator, who may
// read the order but never decides it (S10, S14).
func TestSourceGetFillsOrderFields(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID
	row, err := store.New(e.pool).GetOrderView(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := e.src.Get(e.ctx, e.pool, e.dimasCaller(), id)
	if err != nil || detail.Order == nil {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	o := detail.Order
	if o.EmployeeName != row.EmployeeName || o.EmployeeName == "" || o.CreatedByName != row.CreatedByName || o.CreatedByName == "" {
		t.Fatalf("names = %q, %q; want %q, %q", o.EmployeeName, o.CreatedByName, row.EmployeeName, row.CreatedByName)
	}
	if o.Status != "PENDING" || o.DayType != row.DayType || o.Compensation != row.Compensation || o.TimeZone == "" {
		t.Fatalf("order fields = %+v", o)
	}
	if !o.WindowStart.Equal(row.WindowStart.Time) || !o.WindowEnd.Equal(row.WindowEnd.Time) {
		t.Fatalf("window = %v to %v, want %v to %v", o.WindowStart, o.WindowEnd, row.WindowStart.Time, row.WindowEnd.Time)
	}
	if o.CurrentStepOrder == nil || *o.CurrentStepOrder != 1 || len(o.Steps) != 1 || o.Steps[0].Status != "PENDING" || o.Steps[0].DueAt == nil {
		t.Fatalf("steps = %+v, current = %v", o.Steps, o.CurrentStepOrder)
	}
	if !o.CanDecide {
		t.Fatal("the approver of the current step has can_decide = false")
	}

	creator, err := e.src.Get(e.ctx, e.pool, e.caller(e.leadAcc, e.lead, queueKey), id)
	if err != nil || creator.Order == nil || creator.Order.CanDecide {
		t.Fatalf("creator detail = %+v, %v; want can_decide = false", creator, err)
	}
}

// Decide returns the order after the decision, inside the same transaction. A rest-day order moves to the HR step: Dimas
// then sees can_decide = false and Sinta sees true. A replay of the key returns the current item.
func TestSourceDecideReturnsDetail(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(sat, "10:00", "14:00", "COMP_LEAVE"))
	id := created.Order.ID

	key := newKey()
	detail, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key)
	if err != nil || detail.Order == nil {
		t.Fatalf("decide = %+v, %v", detail, err)
	}
	o := detail.Order
	if o.Status != "PENDING" || o.CurrentStepOrder == nil || *o.CurrentStepOrder != 2 || detail.StepOrder != 2 || o.CanDecide {
		t.Fatalf("after step 1: %+v (step %d)", o, detail.StepOrder)
	}
	if len(o.Steps) != 2 || o.Steps[0].Status != "APPROVED" || o.Steps[0].DecidedAt == nil || o.Steps[1].Status != "PENDING" || o.Steps[1].DueAt == nil {
		t.Fatalf("steps = %+v", o.Steps)
	}
	if replay, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key); err != nil || replay.Order == nil || replay.Order.Status != "PENDING" {
		t.Fatalf("replay = %+v, %v", replay, err)
	}

	hr, err := e.src.Get(e.ctx, e.pool, e.sintaCaller(), id)
	if err != nil || hr.Order == nil || !hr.Order.CanDecide {
		t.Fatalf("HR detail = %+v, %v; want can_decide = true", hr, err)
	}
	final, err := e.decideDetail(e.src, e.sintaCaller(), id, true, 2, newKey())
	if err != nil || final.Order == nil || final.Order.Status != "APPROVED" || final.Order.CurrentStepOrder != nil || final.Order.CanDecide || final.StepOrder != 0 {
		t.Fatalf("final = %+v, %v", final, err)
	}
}
