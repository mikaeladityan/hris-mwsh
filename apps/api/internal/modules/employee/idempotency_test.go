package employee_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// requestLockNamespace is the first key of the idempotency lock (the number of the registry in backend-database).
const requestLockNamespace int32 = 7_307_001

// holdRequestLock takes the idempotency lock of the actor and key in a separate transaction and returns the
// function that commits it. The caller starts the requests, waits, then calls release.
func (e *env) holdRequestLock(key string) (release func()) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	// A test that fails before release must not leave the transaction open.
	e.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`, requestLockNamespace, e.actor.ID+":"+strings.ToLower(key)); err != nil {
		e.t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			e.t.Fatal(err)
		}
	}
}

// waitForLockWaiters blocks until n sessions of this database wait on an advisory lock.
func (e *env) waitForLockWaiters(n int) {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got := queryInt(e.t, e.pool, `SELECT count(*)::int FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted
			  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
		if got >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("fewer than %d sessions wait on the advisory lock", n)
}

// ---- E-AC13: replay and reuse ---------------------------------------------------------------------------------------

func TestE_AC13_AReplayWithTheSameKeyReturnsTheSameEmployeeAndAnotherPayloadAnswers409(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	first := e.created(in)
	before := e.rows()
	counter := e.counter(e.companyMDL)

	again, err := e.create(in)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !reflect.DeepEqual(first, again) {
		t.Fatalf("replay = %+v, want the first result %+v", again, first)
	}
	e.wantNothingSaved(before)
	if got := e.counter(e.companyMDL); got != counter {
		t.Fatalf("counter = %d, want %d (a replay takes no number)", got, counter)
	}

	other := in
	other.FullName = "Siti Aminah"
	_, err = e.create(other)
	wantCode(t, err, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
	e.wantNothingSaved(before)
}

func TestE_AC13_TheKeyBelongsToTheActor(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	e.created(in)

	// Another actor with the same key makes a new employee: the scope of a key is the pair (actor, key).
	mustExec(t, e.pool, `INSERT INTO accounts (id, email, password, status, role_id, updated_at) VALUES ('acc2', 'acc2@example.test', 'x', 'ACTIVE', 'role', now())`)
	e.actor.ID, e.actor.Email = "acc2", "acc2@example.test"
	in.Email = emailOf("other-actor@test.local")
	second, err := e.create(in)
	if err != nil {
		t.Fatalf("second actor: %v", err)
	}
	if second.EmployeeNumber != "MDL202612220002" {
		t.Fatalf("number = %s, want MDL202612220002", second.EmployeeNumber)
	}
}

// ---- E-AC43: a held request lock ---------------------------------------------------------------------------------------

func TestE_AC43_ASecondRequestWithTheSameKeyWaitsForTheFirstThenReplaysIt(t *testing.T) {
	e := newEnv(t)
	in := e.body()
	release := e.holdRequestLock(in.IdempotencyKey)

	results := make([]contract.ResponseEmployee, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = e.create(in)
		}()
	}
	e.waitForLockWaiters(2)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); n != 0 {
		t.Fatalf("%d employees while the lock is held, want 0 (both requests wait)", n)
	}
	release()
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
	if results[0].Id != results[1].Id || !reflect.DeepEqual(results[0], results[1]) {
		t.Fatalf("results differ: %+v and %+v; want the same status and body", results[0], results[1])
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employees`); n != 1 {
		t.Fatalf("%d employees, want 1", n)
	}
	if got := e.counter(e.companyMDL); got != 1 {
		t.Fatalf("counter = %d, want 1 (one number for two requests)", got)
	}
}

func TestE_AC43_AFailedFirstRequestLeavesNoKeyRowAndTheRetryRunsAsNew(t *testing.T) {
	e := newEnv(t)
	taken := e.body()
	e.created(taken)

	in := e.body()
	in.Email = taken.Email // the first request fails with 409 after the number and the records of the tx
	_, err := e.create(in)
	wantCode(t, err, http.StatusConflict, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_create_requests WHERE idempotency_key = $1`, strings.ToLower(in.IdempotencyKey)); n != 0 {
		t.Fatalf("%d key rows after a failed create, want 0", n)
	}

	// The same key with a fixed body runs as a new request, not as a reuse (the hash row does not exist).
	in.Email = emailOf("fixed@test.local")
	out, err := e.create(in)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if out.EmployeeNumber != "MDL202612220002" {
		t.Fatalf("number = %s, want MDL202612220002 (the failed attempt gave its number back)", out.EmployeeNumber)
	}
}
