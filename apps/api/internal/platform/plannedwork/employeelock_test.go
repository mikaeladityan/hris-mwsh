package plannedwork_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

const lockNamespace = 7311001

func begin(t *testing.T, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

// tryLock asks the lock of the employee without waiting: true when the lock is free for that mode.
func tryLock(t *testing.T, tx pgx.Tx, employee string, shared bool) bool {
	t.Helper()
	sql := `SELECT pg_try_advisory_xact_lock($1::int, hashtext($2::text))`
	if shared {
		sql = `SELECT pg_try_advisory_xact_lock_shared($1::int, hashtext($2::text))`
	}
	var got bool
	if err := tx.QueryRow(context.Background(), sql, lockNamespace, employee).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func advisoryLocks(t *testing.T, tx pgx.Tx) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid()`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// AC145 (S3, BR34): the helper takes the namespace 7311001 with hashtext(employee id); a shared lock does not block
// another shared lock of the same employee; an exclusive lock blocks a shared and an exclusive lock of the same
// employee and nothing of another employee.
func TestAC145_SharedAndExclusiveLocksOfOneEmployee(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()

	shared := begin(t, pool)
	if err := plannedwork.LockEmployeeShared(ctx, shared, "emp-a"); err != nil {
		t.Fatal(err)
	}
	other := begin(t, pool)
	if !tryLock(t, other, "emp-a", true) {
		t.Fatal("a second shared lock of the same employee must not wait")
	}
	if tryLock(t, begin(t, pool), "emp-a", false) {
		t.Fatal("an exclusive lock must wait for a shared holder of the same employee")
	}
	if !tryLock(t, begin(t, pool), "emp-c", false) {
		t.Fatal("a shared lock of emp-a must not block an exclusive lock of another employee")
	}
	_ = shared.Rollback(ctx)
	_ = other.Rollback(ctx)

	excl := begin(t, pool)
	if err := plannedwork.LockEmployeeExclusive(ctx, excl, "emp-a"); err != nil {
		t.Fatal(err)
	}
	if tryLock(t, begin(t, pool), "emp-a", true) {
		t.Fatal("a shared lock must wait for an exclusive holder of the same employee")
	}
	if tryLock(t, begin(t, pool), "emp-a", false) {
		t.Fatal("an exclusive lock must wait for an exclusive holder of the same employee")
	}
	probe := begin(t, pool)
	if !tryLock(t, probe, "emp-b", true) {
		t.Fatal("an exclusive lock of emp-a must not block a shared lock of emp-b")
	}
	_ = probe.Rollback(ctx)
	if !tryLock(t, begin(t, pool), "emp-b", false) {
		t.Fatal("an exclusive lock of emp-a must not block an exclusive lock of emp-b")
	}
}

// AC145: an empty list takes no lock; a duplicate id is locked once.
func TestAC145_EmptyListAndDuplicates(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()

	empty := begin(t, pool)
	if err := plannedwork.LockEmployeesExclusive(ctx, empty, nil); err != nil {
		t.Fatal(err)
	}
	if n := advisoryLocks(t, empty); n != 0 {
		t.Fatalf("an empty list took %d locks, want 0", n)
	}

	dup := begin(t, pool)
	if err := plannedwork.LockEmployeesExclusive(ctx, dup, []string{"emp-b", "emp-a", "emp-b"}); err != nil {
		t.Fatal(err)
	}
	if n := advisoryLocks(t, dup); n != 2 {
		t.Fatalf("locks = %d, want 2 (a duplicate id is locked once)", n)
	}
	if tryLock(t, begin(t, pool), "emp-a", false) || tryLock(t, begin(t, pool), "emp-b", false) {
		t.Fatal("both employees must be locked")
	}
}

// AC144 (lock order): two writers that lock the same employees in opposite order of the id list both finish.
func TestAC145_OppositeOrderOfIdsDoesNotDeadlock(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, ids := range [][]string{{"emp-a", "emp-b"}, {"emp-b", "emp-a"}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			for i := 0; i < 20; i++ {
				if err := plannedwork.LockEmployeesExclusive(ctx, tx, ids); err != nil {
					errs <- err
					return
				}
			}
			errs <- tx.Commit(ctx)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a writer failed: %v", err)
		}
	}
}
