package leave

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// storeEnv is a clean database with one company, one actor account, and employees on demand.
type storeEnv struct {
	t       *testing.T
	pool    *pgxpool.Pool
	company string
	actor   string
	seq     int
	grants  map[string]int // GRANT lots written per employee: the period of the next lot follows from it
}

func newStoreEnv(t *testing.T) *storeEnv {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	// The CASCADE of this statement reaches the leave ledger through its foreign keys (migration 00047).
	dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
	// The kind row of the list "leave_type" comes from the post-sync seed of cmd/migrate (plan T68, track be-wire), which
	// the migrated template does not hold. A test registers it, and starts without the items of an earlier test. The
	// CASCADE of the item delete removes the leave_types rows.
	mustExec(t, pool, `DELETE FROM reference_list_items WHERE kind = 'leave_type'`)
	mustExec(t, pool, `INSERT INTO reference_list_kinds (kind, managed_by_module) VALUES ('leave_type', true) ON CONFLICT (kind) DO NOTHING`)
	mustExec(t, pool, `DELETE FROM locations`)
	mustExec(t, pool, `DELETE FROM companies`)
	dbtest.SeedBase(t, pool, nil)
	e := &storeEnv{t: t, pool: pool, actor: "acc-leave-actor", grants: map[string]int{}}
	dbtest.SeedAccount(t, pool, e.actor, "ACTIVE", "role")
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO companies (code, legal_name, updated_at) VALUES ('LVS', 'LVS', now()) RETURNING id`).Scan(&e.company); err != nil {
		t.Fatalf("seed company: %v", err)
	}
	return e
}

func mustExec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// employee inserts an ACTIVE employee and returns its id.
func (e *storeEnv) employee() string {
	e.t.Helper()
	e.seq++
	account := fmt.Sprintf("acc-leave-%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	var id string
	err := e.pool.QueryRow(context.Background(), `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE'::employee_status, 'Pegawai Cuti', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMP20260101%04d", e.seq), e.company, account).Scan(&id)
	if err != nil {
		e.t.Fatalf("seed employee: %v", err)
	}
	return id
}

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

// grant writes an operation, a GRANT lot of units half-days, and its entry through the store layer.
func (e *storeEnv) grant(employee string, units int, expires string) (lotID, operationID string) {
	e.t.Helper()
	ctx := context.Background()
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, employee); err != nil {
			return err
		}
		q := store.New(tx)
		// One GRANT lot per period start (BR3): every call for the same employee moves its period one year on.
		// The count is per employee, so the period start of a later employee never passes its expiry date
		// (leave_lots_expires_on_check, data.md). The count is also in the reference id: the operation key is unique
		// per reference, and two lots of one employee may lapse on one date.
		e.grants[employee]++
		op, err := q.InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: "GRANT", EmployeeID: employee, ReferenceType: "SYSTEM",
			ReferenceID: fmt.Sprintf("%s:%s:%d", employee, expires, e.grants[employee]), AsOf: dateValue(day("2026-01-01")),
		})
		if err != nil {
			return err
		}
		operationID = op.ID
		start := day("2026-01-01").AddDate(e.grants[employee]-1, 0, 0)
		lot, err := q.InsertLot(ctx, store.InsertLotParams{
			EmployeeID: employee, Bucket: "ANNUAL", Source: "GRANT", GrantedUnits: int32(units),
			PeriodStart: dateValue(start), PeriodEnd: dateValue(start.AddDate(1, 0, -1)), ExpiresOn: dateValue(day(expires)),
			PeriodNo: pgtype.Int4{Int32: int32(e.grants[employee]), Valid: true},
		})
		if err != nil {
			return err
		}
		lotID = lot.ID
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: employee, LotID: lot.ID, OperationID: op.ID, Bucket: "ANNUAL", Kind: "GRANT",
			BalanceUnits: int32(units), ReferenceType: "SYSTEM", ReferenceID: op.ReferenceID, OccurredOn: day("2026-01-01"),
		})
		return err
	})
	if err != nil {
		e.t.Fatalf("grant: %v", err)
	}
	return lotID, operationID
}

// TestLeaveStoreLockOrder: two writers that lock the same two employees in opposite order of the id list both finish,
// because lockEmployeesLedger sorts the ids and takes the locks in ascending order (D14).
func TestLeaveStoreLockOrder(t *testing.T) {
	e := newStoreEnv(t)
	a, b := e.employee(), e.employee()
	errs := make(chan error, 2)
	run := func(ids []string) {
		errs <- db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
			if err := lockEmployeesLedger(context.Background(), tx, ids); err != nil {
				return err
			}
			time.Sleep(100 * time.Millisecond) // keep the locks long enough for the other writer to start
			return nil
		})
	}
	for i := 0; i < 20; i++ {
		go run([]string{a, b})
		go run([]string{b, a})
		for j := 0; j < 2; j++ {
			select {
			case err := <-errs:
				if err != nil {
					t.Fatalf("round %d: %v", i, err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("two writers did not finish: possible deadlock")
			}
		}
	}
}

// s34-F1 (D14): a control transaction holds the lock with the larger key. lockEmployeesLedger gets the ids in descending
// order and must take the smaller key first, so while it waits for the larger key it already holds the smaller one.
// A function that took the locks in input order would wait on the larger key and hold nothing.
func TestLeaveStoreLocksTheSmallerKeyFirst(t *testing.T) {
	e := newStoreEnv(t)
	ctx := context.Background()
	a, b := e.employee(), e.employee()
	var keyA, keyB int32
	if err := e.pool.QueryRow(ctx, `SELECT hashtext($1), hashtext($2)`, a, b).Scan(&keyA, &keyB); err != nil {
		t.Fatal(err)
	}
	small, large, smallKey := a, b, keyA
	if keyB < keyA {
		small, large, smallKey = b, a, keyB
	}

	control, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Rollback(ctx) }()
	if err := lockEmployeeLedger(ctx, control, large); err != nil {
		t.Fatal(err)
	}
	var controlPID int
	if err := control.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&controlPID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
			return lockEmployeesLedger(ctx, tx, []string{large, small}) // descending input
		})
	}()
	blocked := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !blocked; time.Sleep(20 * time.Millisecond) {
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT count(*)::int FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, controlPID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		blocked = n > 0
	}
	if !blocked {
		t.Fatal("lockEmployeesLedger did not wait for the control lock")
	}
	// A third connection cannot take the smaller key: the waiting transaction already holds it.
	var got bool
	if err := e.pool.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(7312001, $1)`, smallKey).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got { // the statement ends its own transaction, so the probe lock is already gone
		t.Fatal("the smaller key was free while the larger key was held: the locks were not taken in key order")
	}
	if err := control.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// s18-F1 (D14): two ids can share one hashtext. The statement locks each distinct hash once, in hash order, so the chunks
// [A, B] and [B, C] with hash(A) = hash(C) take the same advisory locks in the same order and never deadlock.
func TestLeaveStoreLockOrderWithEqualHashes(t *testing.T) {
	e := newStoreEnv(t)
	ctx := context.Background()
	// Find two ids with one hashtext. 300000 names make about ten pairs, and hashtext is deterministic.
	rows, err := e.pool.Query(ctx, `SELECT min('x' || n), max('x' || n) FROM generate_series(1, 300000) AS n
		GROUP BY hashtext('x' || n) HAVING count(*) > 1 LIMIT 50`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var a, b, c string
	for rows.Next() {
		var p, q string
		if err := rows.Scan(&p, &q); err != nil {
			t.Fatal(err)
		}
		if p > q {
			p, q = q, p
		}
		// B sits between them in byte order, and it has another hash.
		if mid := p + "~"; mid < q && !strings.HasPrefix(q, p) {
			a, b, c = p, mid, q
			break
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if a == "" {
		t.Fatal("no two ids with one hash and an id between them")
	}

	// One transaction that locks [A, B, C] holds two distinct advisory locks of the namespace, not three.
	err = db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeesLedger(ctx, tx, []string{c, b, a}); err != nil {
			return err
		}
		var held int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid = 7312001 AND pid = pg_backend_pid() AND granted`).Scan(&held); err != nil {
			return err
		}
		if held != 2 {
			t.Errorf("advisory locks held = %d, want 2 (A and C share one hash)", held)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// s12-F1: the order of the locks is the order of the hash, not the order of the id. A control transaction holds the
	// highest key. The chunk blocks on it, and by then it must hold the lowest key. A pair is tested apart for [A, B] and
	// [B, C]: the id order and the hash order differ in one of them, because hash(A) = hash(C) and hash(B) is another.
	for _, ids := range [][]string{{a, b}, {b, c}} {
		assertLowestKeyFirst(t, e, ids)
	}
}

// assertLowestKeyFirst holds the highest advisory key of ids in a control transaction, starts a chunk that locks ids,
// waits until the chunk is blocked, and checks that it holds the lowest key by then.
func assertLowestKeyFirst(t *testing.T, e *storeEnv, ids []string) {
	t.Helper()
	ctx := context.Background()
	var k0, k1 int32
	if err := e.pool.QueryRow(ctx, `SELECT hashtext($1), hashtext($2)`, ids[0], ids[1]).Scan(&k0, &k1); err != nil {
		t.Fatal(err)
	}
	low, high := min(k0, k1), max(k0, k1)
	if low == high {
		t.Fatalf("ids %v share one hash", ids)
	}
	control, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = control.Rollback(ctx) }()
	if _, err := control.Exec(ctx, `SELECT pg_advisory_xact_lock(7312001, $1)`, high); err != nil {
		t.Fatal(err)
	}
	// The worker reads its own backend PID before it locks. The test then looks at the locks of that PID only, so a test of
	// another database in the same cluster cannot give a PID (s3-F2).
	done := make(chan error, 1)
	workerPID := make(chan int, 1)
	go func() {
		done <- db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
			var pid int
			if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
				return err
			}
			workerPID <- pid
			return lockEmployeesLedger(ctx, tx, ids)
		})
	}()
	var waiter int
	select {
	case waiter = <-workerPID:
	case err := <-done:
		t.Fatalf("the chunk %v ended before it read its backend PID: %v", ids, err)
	case <-time.After(10 * time.Second):
		t.Fatalf("the chunk %v never started", ids)
	}

	// pg_locks shows a two-int advisory key as classid and objid; objid is the unsigned form of the second int.
	const keyOf = `(($1::bigint) + 4294967296) % 4294967296`
	blocked := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !blocked; time.Sleep(20 * time.Millisecond) {
		err := e.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND classid = 7312001 AND objid::bigint = `+keyOf+` AND NOT granted AND pid = $2
			  AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`, high, waiter).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !blocked {
		t.Fatalf("the chunk %v never waited for the highest key", ids)
	}
	var holdsLow bool
	if err := e.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND classid = 7312001
		AND objid::bigint = `+keyOf+` AND granted AND pid = $2
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`, low, waiter).Scan(&holdsLow); err != nil {
		t.Fatal(err)
	}
	if !holdsLow {
		t.Fatalf("the chunk %v waits for the highest key and holds not the lowest key: the lock order is not the hash order", ids)
	}
	if err := control.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("the chunk %v did not finish after the control transaction ended", ids)
	}
}

// s11-F1: the business date of a batch entry is its calendar date. One instant that reads as two dates is a mismatch, and
// two instants of one date are not.
func TestLeaveStoreBatchSharesTheBusinessDate(t *testing.T) {
	jakarta := time.FixedZone("WIB", 7*60*60)
	first := entryInput{EmployeeID: "e", OperationID: "o", ReferenceType: "SYSTEM", ReferenceID: "r", OccurredOn: time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)}
	next := first
	next.OccurredOn = time.Date(2026, 12, 25, 0, 0, 0, 0, jakarta) // the same instant, the next calendar date
	if !first.OccurredOn.Equal(next.OccurredOn) {
		t.Fatal("setup: the two values are not one instant")
	}
	if sharesBatchFields(first, next) {
		t.Fatal("two calendar dates of one instant count as one business date")
	}
	same := first
	same.OccurredOn = time.Date(2026, 12, 24, 23, 59, 0, 0, time.UTC) // another instant of the same date
	if !sharesBatchFields(first, same) {
		t.Fatal("two instants of one calendar date count as two business dates")
	}
}

// The id list is sorted and deduplicated before the lock statement runs.
func TestLeaveStoreOrderedIDs(t *testing.T) {
	got := orderedEmployeeIDs([]string{"c", "a", "b", "a", "c"})
	if want := []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Fatalf("orderedEmployeeIDs = %v, want %v", got, want)
	}
	if got := orderedEmployeeIDs(nil); len(got) != 0 {
		t.Fatalf("orderedEmployeeIDs(nil) = %v, want empty", got)
	}
}

// TestLeaveStoreEmployeeLockHeld: a writer that holds the employee lock makes a second writer of the same employee
// wait, and it blocks no other employee. The second writer goes on after the first commits.
func TestLeaveStoreEmployeeLockHeld(t *testing.T) {
	e := newStoreEnv(t)
	a, b := e.employee(), e.employee()
	ctx := context.Background()

	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if err := lockEmployeeLedger(ctx, holder, a); err != nil {
		t.Fatal(err)
	}

	waiting := make(chan error, 1)
	go func() {
		waiting <- db.InTx(ctx, e.pool, func(tx pgx.Tx) error { return lockEmployeeLedger(ctx, tx, a) })
	}()
	select {
	case err := <-waiting:
		t.Fatalf("the second writer did not wait for the held lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	other := make(chan error, 1)
	go func() {
		other <- db.InTx(ctx, e.pool, func(tx pgx.Tx) error { return lockEmployeeLedger(ctx, tx, b) })
	}()
	select {
	case err := <-other:
		if err != nil {
			t.Fatalf("another employee: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the lock of employee A blocked employee B")
	}

	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-waiting:
		if err != nil {
			t.Fatalf("second writer: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second writer did not go on after the commit")
	}
}

// TestLeaveStoreHeadsMatchEntries (AC26): after a grant, a hold, a use, a release, and an adjustment, the head of the
// bucket equals the sum of the entries replayed from zero.
func TestLeaveStoreHeadsMatchEntries(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	lot, _ := e.grant(emp, 24, "2027-06-30")

	// s34-F2: after each step the head, the replay, and the expected pair agree. A head that always stores 0 held units
	// fails at the first step.
	wantAfter := func(step string, balance, held int32) {
		t.Helper()
		q := store.New(e.pool)
		heads, err := q.ListHeads(ctx, emp)
		if err != nil || len(heads) != 1 {
			t.Fatalf("%s: heads = %v, %v; want one", step, heads, err)
		}
		sums, err := q.ReplayBalance(ctx, emp)
		if err != nil || len(sums) != 1 {
			t.Fatalf("%s: replay = %v, %v; want one", step, sums, err)
		}
		if heads[0].BalanceUnits != balance || heads[0].HeldUnits != held || sums[0].BalanceUnits != balance || sums[0].HeldUnits != held {
			t.Fatalf("%s: head %d/%d, replay %d/%d, want %d/%d", step, heads[0].BalanceUnits, heads[0].HeldUnits,
				sums[0].BalanceUnits, sums[0].HeldUnits, balance, held)
		}
	}
	wantAfter("grant", 24, 0)
	step := func(kind string, balance, held int32, ref string) {
		t.Helper()
		err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
			if err := lockEmployeeLedger(ctx, tx, emp); err != nil {
				return err
			}
			q := store.New(tx)
			op, err := q.InsertOperation(ctx, store.InsertOperationParams{
				OperationKind: kind, EmployeeID: emp,
				ReferenceType: "REQUEST", ReferenceID: ref, AsOf: dateValue(day("2026-02-01")), ActorAccountID: db.TextOrNull(e.actor),
			})
			if err != nil {
				return err
			}
			_, err = appendEntry(ctx, tx, entryInput{
				EmployeeID: emp, LotID: lot, OperationID: op.ID, Bucket: "ANNUAL", Kind: kind,
				BalanceUnits: balance, HeldUnits: held, ReferenceType: "REQUEST", ReferenceID: ref,
				OccurredOn: day("2026-02-01"), ActorAccountID: e.actor,
			})
			return err
		})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	step("HOLD", 0, 6, "req-1")
	wantAfter("hold 6", 24, 6)
	step("USE", -6, -6, "req-1")
	wantAfter("use 6", 18, 0)
	step("HOLD", 0, 4, "req-2")
	wantAfter("hold 4", 18, 4)
	step("RELEASE", 0, -4, "req-2")
	wantAfter("release 4", 18, 0)

	heads, err := store.New(e.pool).ListHeads(ctx, emp)
	if err != nil || len(heads) != 1 {
		t.Fatalf("heads = %v, %v; want one", heads, err)
	}
	sums, err := store.New(e.pool).ReplayBalance(ctx, emp)
	if err != nil || len(sums) != 1 {
		t.Fatalf("replay = %v, %v; want one", sums, err)
	}
	if heads[0].BalanceUnits != sums[0].BalanceUnits || heads[0].HeldUnits != sums[0].HeldUnits {
		t.Fatalf("head %d/%d differs from replay %d/%d", heads[0].BalanceUnits, heads[0].HeldUnits, sums[0].BalanceUnits, sums[0].HeldUnits)
	}
	if heads[0].BalanceUnits != 18 || heads[0].HeldUnits != 0 {
		t.Fatalf("head = %d/%d, want 18/0", heads[0].BalanceUnits, heads[0].HeldUnits)
	}
}

// The head CHECKs refuse an entry that would overdraw the bucket, and the entry is not stored: the transaction rolls back.
func TestLeaveStoreHeadRefusesOverdraw(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	lot, _ := e.grant(emp, 4, "2027-06-30")
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		op, err := q.InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: "HOLD", EmployeeID: emp, ReferenceType: "REQUEST", ReferenceID: "req-over", AsOf: dateValue(day("2026-02-01")), ActorAccountID: db.TextOrNull(e.actor),
		})
		if err != nil {
			return err
		}
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: emp, LotID: lot, OperationID: op.ID, Bucket: "ANNUAL", Kind: "HOLD", HeldUnits: 6,
			ReferenceType: "REQUEST", ReferenceID: "req-over", OccurredOn: day("2026-02-01"), ActorAccountID: e.actor,
		})
		return err
	})
	if !errors.Is(err, errHeadInvariant) {
		t.Fatalf("err = %v, want errHeadInvariant", err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM leave_ledger_entries WHERE kind = 'HOLD'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("hold entries = %d, %v; want 0", n, err)
	}
}

// ListOpenLots returns the lots with units left first-expiring-first, with the held units per lot. UsableBalance is
// net of held units and ignores a lot that is past its expires_on on the business date.
func TestLeaveStoreOpenLotsAndUsable(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	later, _ := e.grant(emp, 10, "2028-01-31")
	soon, _ := e.grant(emp, 4, "2027-01-31")

	q := store.New(e.pool)
	lots, err := q.ListOpenLots(ctx, store.ListOpenLotsParams{EmployeeID: emp, Bucket: "ANNUAL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lots) != 2 || lots[0].ID != soon || lots[1].ID != later {
		t.Fatalf("lots = %+v, want [%s %s]", lots, soon, later)
	}
	if lots[0].UnitsLeft != 4 || lots[1].UnitsLeft != 10 {
		t.Fatalf("units left = %d, %d; want 4, 10", lots[0].UnitsLeft, lots[1].UnitsLeft)
	}

	usable, err := q.UsableBalance(ctx, store.UsableBalanceParams{EmployeeID: emp, Bucket: "ANNUAL", AsOf: dateValue(day("2026-06-01"))})
	if err != nil || usable != 14 {
		t.Fatalf("usable = %d, %v; want 14", usable, err)
	}
	usable, err = q.UsableBalance(ctx, store.UsableBalanceParams{EmployeeID: emp, Bucket: "ANNUAL", AsOf: dateValue(day("2027-01-31"))})
	if err != nil || usable != 10 {
		t.Fatalf("usable on the expires_on date = %d, %v; want 10 (the lot lapses from 00:00 of expires_on)", usable, err)
	}

	// s34-F3: two units are held on the lot that expires last. UsableBalance is net of them: 12 before the first lot
	// lapses and 8 on its expires_on date. A query that ignores held units still gives 14 and 10.
	err = db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, emp); err != nil {
			return err
		}
		op, err := store.New(tx).InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: "HOLD", EmployeeID: emp, ReferenceType: "REQUEST", ReferenceID: "req-net", AsOf: dateValue(day("2026-06-01")),
			ActorAccountID: db.TextOrNull(e.actor),
		})
		if err != nil {
			return err
		}
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: emp, LotID: later, OperationID: op.ID, Bucket: "ANNUAL", Kind: "HOLD", HeldUnits: 2,
			ReferenceType: "REQUEST", ReferenceID: "req-net", OccurredOn: day("2026-06-01"), ActorAccountID: e.actor,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	lots, err = q.ListOpenLots(ctx, store.ListOpenLotsParams{EmployeeID: emp, Bucket: "ANNUAL"})
	if err != nil || len(lots) != 2 || lots[0].HeldInLot != 0 || lots[1].HeldInLot != 2 {
		t.Fatalf("held per lot = %+v, %v; want 0 on the first lot and 2 on the last", lots, err)
	}
	for asOf, want := range map[string]int32{"2026-06-01": 12, "2027-01-31": 8} {
		usable, err = q.UsableBalance(ctx, store.UsableBalanceParams{EmployeeID: emp, Bucket: "ANNUAL", AsOf: dateValue(day(asOf))})
		if err != nil || usable != want {
			t.Fatalf("usable on %s with 2 held = %d, %v; want %d", asOf, usable, err, want)
		}
	}
}

// GetOperation finds the idempotency row by its unique key, and a second insert with the same key is a 23505.
func TestLeaveStoreOperationKey(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	_, opID := e.grant(emp, 4, "2027-06-30")
	q := store.New(e.pool)
	ref := fmt.Sprintf("%s:%s:%d", emp, "2027-06-30", 1) // the grant helper adds the lot count of the employee
	got, err := q.GetOperation(ctx, store.GetOperationParams{ReferenceType: "SYSTEM", ReferenceID: ref, OperationKind: "GRANT"})
	if err != nil || got.ID != opID {
		t.Fatalf("operation = %+v, %v; want %s", got, err, opID)
	}
	entries, err := q.ListOperationEntries(ctx, store.ListOperationEntriesParams{OperationID: opID, EmployeeID: emp})
	if err != nil || len(entries) != 1 || entries[0].Kind != "GRANT" {
		t.Fatalf("entries = %+v, %v; want one GRANT", entries, err)
	}
	_, err = q.InsertOperation(ctx, store.InsertOperationParams{OperationKind: "GRANT", EmployeeID: emp, ReferenceType: "SYSTEM", ReferenceID: ref, AsOf: dateValue(day("2026-01-01"))})
	if !isUniqueViolation(err) {
		t.Fatalf("second insert err = %v, want a unique violation", err)
	}
	if _, err := q.GetOperation(ctx, store.GetOperationParams{ReferenceType: "SYSTEM", ReferenceID: "none", OperationKind: "GRANT"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing operation err = %v, want pgx.ErrNoRows", err)
	}
}
