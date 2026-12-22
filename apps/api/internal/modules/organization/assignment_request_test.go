package organization_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
)

// S11 (T08): the same key and the same payload replay the first result. One row, one key row.
func TestAnIdempotentReplayReturnsTheFirstResultAndWritesNoSecondRow(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")

	first, err := e.svc.AddAssignment(e.hr(), emp, in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	again, err := e.svc.AddAssignment(e.hr(), emp, in)

	if err != nil || again.Id != first.Id {
		t.Fatalf("replay id = %q, err = %v; want %q", again.Id, err, first.Id)
	}
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	if n := e.requestCount("hr"); n != 1 {
		t.Fatalf("request rows = %d, want 1", n)
	}
}

// S11: the replay answers the first result even when a rule would refuse the request now (L232).
func TestAReplayStillAnswersAfterTheEmployeeBecameFinal(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")
	first := e.mustAdd(e.hr(), emp, in)
	mustExec(t, e.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, emp)

	again, err := e.svc.AddAssignment(e.hr(), emp, in)

	if err != nil || again.Id != first {
		t.Fatalf("replay id = %q, err = %v; want %q", again.Id, err, first)
	}
}

// S11: the same key with another payload answers 409 IDEMPOTENCY_KEY_REUSED and writes nothing.
func TestTheSameKeyWithAnotherPayloadAnswers409(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")
	e.mustAdd(e.hr(), emp, in)
	other := in
	other.LocationID = e.locA2

	_, err := e.svc.AddAssignment(e.hr(), emp, other)

	wantApp(t, err, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// S11: the same key on another employee is another operation: 409.
func TestTheSameKeyOnAnotherEmployeeAnswers409(t *testing.T) {
	e := newEnv(t)
	first := e.employee(e.companyA, "ACTIVE")
	second := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")
	e.mustAdd(e.hr(), first, in)

	_, err := e.svc.AddAssignment(e.hr(), second, in)

	wantApp(t, err, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	if n := e.rowCount(second); n != 0 {
		t.Fatalf("rows of the second employee = %d, want 0", n)
	}
}

// S11 (T08): the key belongs to the actor. Another actor with the same key runs its own request.
func TestTheKeyIsPerActor(t *testing.T) {
	e := newEnv(t)
	first := e.employee(e.companyA, "ACTIVE")
	second := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")
	a := e.mustAdd(e.hr(), first, in)

	other := e.hrOf("hr2", e.companyA)
	b, err := e.svc.AddAssignment(other, second, in)

	if err != nil || b.Id == a {
		t.Fatalf("second actor: id = %q, err = %v; want a new row", b.Id, err)
	}
}

// S11: a failed request leaves no key row, so a retry with the same key runs as a new request.
func TestAFailedRequestLeavesTheKeyFree(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	bad := e.input("2026-06-01")
	bad.LocationID = e.locB // a location of another company: 422

	_, err := e.svc.AddAssignment(e.hr(), emp, bad)
	wantApp(t, err, http.StatusUnprocessableEntity, "")
	if n := e.requestCount("hr"); n != 0 {
		t.Fatalf("request rows after the failure = %d, want 0", n)
	}

	bad.LocationID = e.locA
	out, err := e.svc.AddAssignment(e.hr(), emp, bad)
	if err != nil || out.Id == "" {
		t.Fatalf("retry with the same key: %v", err)
	}
}

// S11 (T08): parallel requests with the same key and payload give one effect and the same result.
func TestParallelRequestsWithTheSameKeyHaveOneEffect(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")

	const n = 4
	outs := make([]contract.ResponseAssignment, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			outs[i], errs[i] = e.svc.AddAssignment(e.hr(), emp, in)
		}()
	}
	close(start)
	wg.Wait()

	for i := range outs {
		if errs[i] != nil {
			t.Fatalf("request %d: %v", i, errs[i])
		}
		if outs[i].Id != outs[0].Id {
			t.Fatalf("request %d id = %q, want %q", i, outs[i].Id, outs[0].Id)
		}
	}
	if rows := e.rowCount(emp); rows != 1 {
		t.Fatalf("rows = %d, want 1", rows)
	}
	if rows := e.requestCount("hr"); rows != 1 {
		t.Fatalf("request rows = %d, want 1", rows)
	}
}

// holdUntilBlocked starts add in a goroutine and reports whether it finished within the wait. A request
// that waits on a held lock must not finish.
func finishesWithin(add func() error, wait time.Duration) (finished <-chan error, quick bool) {
	ch := make(chan error, 1)
	go func() { ch <- add() }()
	select {
	case err := <-ch:
		done := make(chan error, 1)
		done <- err
		return done, true
	case <-time.After(wait):
		return ch, false
	}
}

// D14, lock step 1: while another transaction holds the request lock of (actor, key), the add waits. After the
// holder commits, it runs and writes one row. A waiting request has written nothing.
func TestTheRequestLockHeldByAnotherTransactionBlocksTheAdd(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	in := e.input("2026-06-01")

	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) })
	_, err = holder.Exec(context.Background(), `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`,
		organization.RequestLockNamespace, fmt.Sprintf("hr:%s", in.IdempotencyKey))
	if err != nil {
		t.Fatal(err)
	}

	result, quick := finishesWithin(func() error {
		_, err := e.svc.AddAssignment(e.hr(), emp, in)
		return err
	}, 400*time.Millisecond)
	if quick {
		t.Fatalf("the add finished while the request lock was held")
	}
	if n := e.rowCount(emp); n != 0 {
		t.Fatalf("rows while waiting = %d, want 0", n)
	}
	if err := holder.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("add after the release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the add did not finish after the request lock was released")
	}
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// D14, lock step 3: while another transaction holds the employee row, the add waits, then writes its row.
func TestTheEmployeeRowLockHeldByAnotherTransactionBlocksTheAdd(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")

	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) })
	if _, err := holder.Exec(context.Background(), `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, emp); err != nil {
		t.Fatal(err)
	}

	result, quick := finishesWithin(func() error {
		_, err := e.svc.AddAssignment(e.hr(), emp, e.input("2026-06-01"))
		return err
	}, 400*time.Millisecond)
	if quick {
		t.Fatalf("the add finished while the employee row was locked")
	}
	if err := holder.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("add after the release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the add did not finish after the employee row was released")
	}
	if n := e.rowCount(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// D14: a cancel takes the employee row (step 3) before it updates the row, so a held employee lock blocks it.
func TestTheEmployeeRowLockHeldByAnotherTransactionBlocksTheCancel(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	id := e.mustAdd(e.hr(), emp, e.input("2026-06-01"))

	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) })
	if _, err := holder.Exec(context.Background(), `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, emp); err != nil {
		t.Fatal(err)
	}

	result, quick := finishesWithin(func() error {
		_, err := e.svc.CancelAssignment(e.hr(), id, "Salah")
		return err
	}, 400*time.Millisecond)
	if quick {
		t.Fatalf("the cancel finished while the employee row was locked")
	}
	if err := holder.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("cancel after the release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancel did not finish after the release")
	}
}
