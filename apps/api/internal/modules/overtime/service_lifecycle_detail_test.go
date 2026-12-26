package overtime

import (
	"testing"

	"github.com/jackc/pgx/v5"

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

// towire-r1-s10-F1 (D03): Get reads only through the connection that it receives. In one snapshot, a final approval that
// commits after the snapshot began changes neither the status nor the step of the answer, so the status and can_decide
// never come from two states.
func TestSourceGetReadsOneSnapshot(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID

	snapshot, err := e.pool.BeginTx(e.ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = snapshot.Rollback(e.ctx) }()
	var one int
	if err := snapshot.QueryRow(e.ctx, `SELECT 1`).Scan(&one); err != nil { // the snapshot starts at the first statement
		t.Fatal(err)
	}
	e.approve(e.dimasCaller(), id, 1) // the final approval commits on another connection

	detail, err := e.src.Get(e.ctx, snapshot, e.dimasCaller(), id)

	if err != nil || detail.Order == nil {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	o := detail.Order
	if o.Status != "PENDING" || !o.CanDecide || o.CurrentStepOrder == nil || *o.CurrentStepOrder != 1 || o.Steps[0].Status != "PENDING" {
		t.Fatalf("detail in the old snapshot = %+v; want PENDING, can_decide, step 1 pending (one state)", o)
	}
	after, err := e.src.Get(e.ctx, e.pool, e.dimasCaller(), id)
	if err != nil || after.Order == nil || after.Order.Status != "APPROVED" || after.Order.CanDecide {
		t.Fatalf("detail after the commit = %+v, %v; want APPROVED and can_decide false", after.Order, err)
	}
}

// towire-r1-s10-F2 (S11): the replay of a decision returns the answer of the first call, also after the employee accepted
// the order. The current state is ACTIVE, and the first answer was APPROVED. The replay adds no command row.
func TestSourceDecideReplayReturnsTheFirstAnswerAfterTheOrderMovedOn(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID
	key := newKey()
	first, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key)
	if err != nil || first.Order == nil || first.Order.Status != "APPROVED" {
		t.Fatalf("first answer = %+v, %v; want APPROVED", first, err)
	}
	approved := e.order(id)
	if _, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: id, ExpectedVersion: approved.RowVersion, Key: newKey()}); err != nil {
		t.Fatal(err)
	}
	if got := e.order(id).Status; got != "ACTIVE" {
		t.Fatalf("order status after the accept = %s, want ACTIVE", got)
	}
	commands := e.commandCount(OperationDecision, id)

	replay, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key)

	if err != nil || replay.Order == nil || replay.Order.Status != "APPROVED" {
		t.Fatalf("replay = %+v, %v; want the first answer with status APPROVED", replay, err)
	}
	if replay.Order.CanDecide || replay.Order.CurrentStepOrder != nil {
		t.Fatalf("replay order = %+v; want no active step and can_decide false", replay.Order)
	}
	if got := e.commandCount(OperationDecision, id); got != commands {
		t.Fatalf("command rows after the replay = %d, want %d", got, commands)
	}
}

// towire-r2-s2-F2 (S11): a replay of a command that holds no stored answer (a command from before the answer was stored)
// answers the current state. It never stores that later state as the first answer of the key.
func TestSourceDecideReplayWithoutStoredAnswerStoresNothing(t *testing.T) {
	e := newLifeEnv(t)
	created := e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	id := created.Order.ID
	key := newKey()
	if _, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key); err != nil {
		t.Fatal(err)
	}
	// The command of the first decision loses its stored answer, as a command of an older version has none.
	if _, err := e.pool.Exec(e.ctx, `UPDATE overtime_commands SET result_ref = NULL WHERE idempotency_key = $1`, key); err != nil {
		t.Fatal(err)
	}
	approved := e.order(id)
	if _, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: id, ExpectedVersion: approved.RowVersion, Key: newKey()}); err != nil {
		t.Fatal(err)
	}

	replay, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key)

	if err != nil || replay.Order == nil || replay.Order.Status != "ACTIVE" {
		t.Fatalf("replay = %+v, %v; want the current state ACTIVE", replay, err)
	}
	var stored *string
	if err := e.pool.QueryRow(e.ctx, `SELECT result_ref FROM overtime_commands WHERE idempotency_key = $1`, key).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != nil {
		t.Fatalf("the replay stored an answer: %s", *stored)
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
	// The replay returns the first answer: active step 2, step 1 approved, and no right to decide for Dimas (towire-r1-s9-F2).
	replay, err := e.decideDetail(e.src, e.dimasCaller(), id, true, 1, key)
	if err != nil || replay.Order == nil || replay.Order.Status != "PENDING" || replay.StepOrder != 2 {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	if r := replay.Order; r.CurrentStepOrder == nil || *r.CurrentStepOrder != 2 || len(r.Steps) != 2 || r.Steps[0].Status != "APPROVED" || r.CanDecide {
		t.Fatalf("replay order = %+v; want step 2 active, step 1 APPROVED, can_decide false", r)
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
