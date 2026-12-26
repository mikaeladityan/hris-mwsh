package leave

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// fixedSettings answers the Settings values with fixed numbers.
type fixedSettings struct {
	compDays int
	terms    AnnualTerms
	numbers  map[string]TypeNumbers
	// fallback answers a type that has no entry in numbers. A route test creates its types through the API, so it cannot
	// know their ids. The seeded Settings values of a real database come from the post-sync seed (plan T68, be-wire).
	fallback *TypeNumbers
}

func (f fixedSettings) typeNumbers(typeID string) TypeNumbers {
	if n, ok := f.numbers[typeID]; ok || f.fallback == nil {
		return n
	}
	return *f.fallback
}

func (f fixedSettings) AnnualTerms(context.Context, store.DBTX, string, time.Time) (AnnualTerms, error) {
	return f.terms, nil
}

// PeriodMonthsHistory is one value for all time, as the fixed terms give it.
func (f fixedSettings) PeriodMonthsHistory(context.Context, store.DBTX, string, time.Time, time.Time) ([]PeriodMonthsChange, error) {
	return []PeriodMonthsChange{{Months: f.terms.PeriodMonths}}, nil
}

func (f fixedSettings) CompExpiryDays(context.Context, store.DBTX, string, time.Time) (int, error) {
	return f.compDays, nil
}

func (f fixedSettings) TypeNumbers(_ context.Context, _ store.DBTX, typeID string, _ time.Time) (TypeNumbers, error) {
	return f.typeNumbers(typeID), nil
}

func (f fixedSettings) TypeNumbersFor(_ context.Context, _ store.DBTX, typeIDs []string, _ time.Time) (map[string]TypeNumbers, error) {
	out := make(map[string]TypeNumbers, len(typeIDs))
	for _, id := range typeIDs {
		out[id] = f.typeNumbers(id)
	}
	return out, nil
}

// ledgerEnv is a store environment with a ledger whose clock the test sets.
type ledgerEnv struct {
	*storeEnv
	ledger   *Ledger
	settings fixedSettings
	now      time.Time
}

func newLedgerEnv(t *testing.T) *ledgerEnv {
	t.Helper()
	l := &ledgerEnv{storeEnv: newStoreEnv(t), now: day("2026-06-01"), settings: fixedSettings{compDays: 90, terms: AnnualTerms{PeriodMonths: 12, ExpiryMonths: 6}}}
	l.ledger = NewLedger(l.settings, func() time.Time { return l.now }, time.UTC)
	return l
}

func (l *ledgerEnv) inTx(fn func(tx pgx.Tx) error) error {
	return db.InTx(context.Background(), l.pool, fn)
}

func (l *ledgerEnv) hold(employee, request string, units int, asOf string) ([]timeoffports.LedgerEntry, error) {
	var out []timeoffports.LedgerEntry
	err := l.inTx(func(tx pgx.Tx) (err error) {
		out, err = l.ledger.Hold(context.Background(), tx, timeoffports.HoldInput{
			RequestID: request, EmployeeID: employee, Bucket: "ANNUAL", Units: units, AsOf: day(asOf), ActorAccountID: l.actor,
		})
		return err
	})
	return out, err
}

func (l *ledgerEnv) use(request string, days ...string) ([]timeoffports.LedgerEntry, error) {
	var out []timeoffports.LedgerEntry
	err := l.inTx(func(tx pgx.Tx) (err error) {
		out, err = l.ledger.Use(context.Background(), tx, timeoffports.UseInput{RequestID: request, Days: dates(days), ActorAccountID: l.actor})
		return err
	})
	return out, err
}

func (l *ledgerEnv) release(request string) ([]timeoffports.LedgerEntry, error) {
	var out []timeoffports.LedgerEntry
	err := l.inTx(func(tx pgx.Tx) (err error) {
		out, err = l.ledger.Release(context.Background(), tx, request)
		return err
	})
	return out, err
}

func (l *ledgerEnv) reverse(source, cancellation string, days ...string) ([]timeoffports.LedgerEntry, error) {
	var out []timeoffports.LedgerEntry
	err := l.inTx(func(tx pgx.Tx) (err error) {
		out, err = l.ledger.Reverse(context.Background(), tx, timeoffports.ReverseInput{
			SourceRequestID: source, CancellationID: cancellation, Days: dates(days), ActorAccountID: l.actor,
		})
		return err
	})
	return out, err
}

func (l *ledgerEnv) balance(employee, bucket, asOf string) timeoffports.Balance {
	l.t.Helper()
	all, err := l.ledger.Balances(context.Background(), l.pool, employee, day(asOf))
	if err != nil {
		l.t.Fatalf("balances: %v", err)
	}
	for _, b := range all {
		if b.Bucket == bucket {
			return b
		}
	}
	l.t.Fatalf("no balance for bucket %s in %+v", bucket, all)
	return timeoffports.Balance{}
}

// headsEqualLedger is AC26: the head of every bucket equals the ledger summed from zero.
func (l *ledgerEnv) headsEqualLedger(employee string) {
	l.t.Helper()
	q := store.New(l.pool)
	heads, err := q.ListHeads(context.Background(), employee)
	if err != nil {
		l.t.Fatal(err)
	}
	sums, err := q.ReplayBalance(context.Background(), employee)
	if err != nil {
		l.t.Fatal(err)
	}
	if len(heads) != len(sums) {
		l.t.Fatalf("heads %d, ledger buckets %d", len(heads), len(sums))
	}
	for i := range heads {
		if heads[i].Bucket != sums[i].Bucket || heads[i].BalanceUnits != sums[i].BalanceUnits || heads[i].HeldUnits != sums[i].HeldUnits {
			l.t.Fatalf("head %+v differs from the ledger %+v", heads[i], sums[i])
		}
	}
}

func (l *ledgerEnv) countEntries(employee, kind string) int {
	l.t.Helper()
	var n int
	if err := l.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = $2`, employee, kind).Scan(&n); err != nil {
		l.t.Fatal(err)
	}
	return n
}

func dates(days []string) []time.Time {
	out := make([]time.Time, 0, len(days))
	for _, d := range days {
		out = append(out, day(d))
	}
	return out
}

func entryIDs(entries []timeoffports.LedgerEntry) []string {
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.ID)
	}
	slices.Sort(ids)
	return ids
}

func wantAppError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != status || app.Code != code {
		t.Fatalf("err = %v, want AppError %d %s", err, status, code)
	}
}

// AC7 in the service: 24 units, hold 6, use 3 days, and the released hold of a second request.
func TestLeaveHoldUseRelease(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 24, "2027-12-31")

	held, err := l.hold(emp, "req-1", 6, "2026-06-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0].Kind != "HOLD" || held[0].Units != 6 || held[0].Bucket != "ANNUAL" {
		t.Fatalf("hold entries = %+v", held)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 24 || b.Held != 6 || b.Available != 18 {
		t.Fatalf("after the hold: %+v", b)
	}

	used, err := l.use("req-1", "2026-07-01", "2026-07-02", "2026-07-03")
	if err != nil {
		t.Fatal(err)
	}
	if len(used) != 3 {
		t.Fatalf("one USE per day on one lot: %+v", used)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 18 || b.Held != 0 || b.Available != 18 {
		t.Fatalf("after the use: %+v", b)
	}

	if _, err := l.hold(emp, "req-2", 4, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	released, err := l.release("req-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(released) != 1 || released[0].Kind != "RELEASE" || released[0].Units != -4 {
		t.Fatalf("release entries = %+v", released)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 18 || b.Held != 0 || b.Available != 18 {
		t.Fatalf("after the release: %+v", b)
	}
	l.headsEqualLedger(emp)
}

// AC7: the usable balance is already net of held units. AC8: the head CHECK never lets two parallel holds overdraw.
func TestLeaveHoldParallel_AC8(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 2, "2027-12-31")

	const workers = 8
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = l.hold(emp, "req-race-"+string(rune('a'+i)), 2, "2026-06-01")
		}()
	}
	wg.Wait()

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantAppError(t, err, 422, "INSUFFICIENT_BALANCE")
	}
	if ok != 1 {
		t.Fatalf("%d holds of the last day succeeded, want 1", ok)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Available != 0 || b.Held != 2 {
		t.Fatalf("balance after the race: %+v", b)
	}
	l.headsEqualLedger(emp)
}

// AC9: Use twice for one approval writes one set of USE entries and returns the first result.
func TestLeaveUseTwice_AC9(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 10, "2027-12-31")
	if _, err := l.hold(emp, "req-1", 4, "2026-06-01"); err != nil {
		t.Fatal(err)
	}

	first, err := l.use("req-1", "2026-07-01", "2026-07-02")
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.use("req-1", "2026-07-01", "2026-07-02")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(entryIDs(first), entryIDs(second)) {
		t.Fatalf("the replay returned other entries: %v and %v", entryIDs(first), entryIDs(second))
	}
	if n := l.countEntries(emp, "USE"); n != 2 {
		t.Fatalf("%d USE entries, want 2", n)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 6 {
		t.Fatalf("balance = %d, want 6 (not used twice)", b.Balance)
	}
	l.headsEqualLedger(emp)
}

// AC10: Release frees the hold. A request that was used gives 409, and so does a Use after a Release.
func TestLeaveRelease_AC10(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 12, "2027-12-31")

	if _, err := l.hold(emp, "req-r", 6, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	first, err := l.release("req-r")
	if err != nil {
		t.Fatal(err)
	}
	again, err := l.release("req-r")
	if err != nil || !slices.Equal(entryIDs(first), entryIDs(again)) {
		t.Fatalf("a replayed release must return the stored entries: %v, %v", again, err)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Held != 0 || b.Available != 12 {
		t.Fatalf("after the release: %+v", b)
	}
	_, err = l.use("req-r", "2026-07-01", "2026-07-02", "2026-07-03")
	wantAppError(t, err, 409, "LEDGER_CONFLICT")

	if _, err := l.hold(emp, "req-u", 2, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.use("req-u", "2026-07-10"); err != nil {
		t.Fatal(err)
	}
	_, err = l.release("req-u")
	wantAppError(t, err, 409, "LEDGER_CONFLICT")
	_, err = l.release("req-unknown")
	wantAppError(t, err, 404, "HOLD_NOT_FOUND")
	l.headsEqualLedger(emp)
}

// AC27 and BR7: a replay returns the stored entries and never selects lots again. Lot A is used up by the first
// request, and the replay of its hold still names lot A, not lot B.
func TestLeaveReplayReturnsStoredEntries_AC27(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	lotA, _ := l.grant(emp, 4, "2026-12-31")
	firstHold, err := l.hold(emp, "req-1", 4, "2026-06-01")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.use("req-1", "2026-07-01", "2026-07-02"); err != nil {
		t.Fatal(err)
	}
	lotB, _ := l.grant(emp, 4, "2027-12-31")

	replay, err := l.hold(emp, "req-1", 4, "2026-06-01")
	if err != nil {
		t.Fatalf("replay of the hold: %v", err)
	}
	var lots, holdIDs []string
	rows, err := store.New(l.pool).ListEntriesByReference(context.Background(), store.ListEntriesByReferenceParams{
		EmployeeID: emp, ReferenceType: "REQUEST", ReferenceID: "req-1", Kind: "HOLD",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		lots = append(lots, r.LotID)
		holdIDs = append(holdIDs, r.ID)
	}
	if len(replay) != 1 || !slices.Equal(lots, []string{lotA}) || slices.Contains(lots, lotB) {
		t.Fatalf("replay %+v, hold lots %v: want lot %s only", replay, lots, lotA)
	}
	// s27-F1 (BR7): the replay returns the entry that the first hold made, which is the HOLD row of lot A. It is not the
	// USE entry that the approval wrote later.
	if !slices.Equal(entryIDs(firstHold), holdIDs) || !slices.Equal(entryIDs(replay), entryIDs(firstHold)) ||
		replay[0].Kind != "HOLD" || replay[0].Units != 4 {
		t.Fatalf("first hold %+v, replay %+v, stored HOLD ids %v: the replay must return the stored HOLD entry", firstHold, replay, holdIDs)
	}
	if n := l.countEntries(emp, "HOLD"); n != 1 {
		t.Fatalf("%d HOLD entries, want 1", n)
	}
	// The same request id with other units is still a replay of the first operation: the stored entries win.
	other, err := l.hold(emp, "req-1", 2, "2026-06-01")
	if err != nil || !slices.Equal(entryIDs(other), entryIDs(replay)) {
		t.Fatalf("a replay with other units must return the stored entries: %v, %v", other, err)
	}
}

// AC28 with the carry-over of tobp-r2-s2-F1: the production Reverse keys on the CancellationID. Two cancellations of one
// source request on different days are two operations. A replay of the first one returns its stored entries and
// changes no balance. The reversed units come back to the lot that has lapsed, so they are balance and not usable.
func TestLeaveReverseLapsedLot_AC28(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2027-09-10")
	if _, err := l.hold(emp, "req-1", 4, "2027-09-09"); err != nil {
		t.Fatal(err)
	}
	// The approval comes on the lapse date. The hold of 2027-09-09 still protects the units (O-L1).
	l.now = day("2027-09-10")
	if _, err := l.use("req-1", "2027-09-20", "2027-09-21"); err != nil {
		t.Fatal(err)
	}
	if b := l.balance(emp, "ANNUAL", "2027-09-10"); b.Balance != 0 {
		t.Fatalf("after the use: %+v", b)
	}

	c1, err := l.reverse("req-1", "cancel-1", "2027-09-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(c1) != 1 || c1[0].Kind != "REVERSAL" || c1[0].Units != 2 {
		t.Fatalf("first cancellation entries = %+v", c1)
	}
	if b := l.balance(emp, "ANNUAL", "2027-09-10"); b.Balance != 2 || b.Available != 0 {
		t.Fatalf("after cancellation 1 on the lapse date: balance %d available %d, want 2 and 0", b.Balance, b.Available)
	}
	if _, err := l.hold(emp, "req-new", 2, "2027-09-10"); err == nil {
		t.Fatal("a new hold took reversed units of a lapsed lot")
	} else {
		wantAppError(t, err, 422, "INSUFFICIENT_BALANCE")
	}

	l.now = day("2027-09-11")
	c2, err := l.reverse("req-1", "cancel-2", "2027-09-21")
	if err != nil {
		t.Fatalf("a second cancellation of another day is a new operation: %v", err)
	}
	if len(c2) != 1 || slices.Equal(entryIDs(c1), entryIDs(c2)) {
		t.Fatalf("cancellation 2 entries = %+v", c2)
	}
	if b := l.balance(emp, "ANNUAL", "2027-09-11"); b.Balance != 4 {
		t.Fatalf("after two cancellations: balance %d, want 4", b.Balance)
	}

	replay, err := l.reverse("req-1", "cancel-1", "2027-09-20")
	if err != nil || !slices.Equal(entryIDs(replay), entryIDs(c1)) {
		t.Fatalf("replay of cancellation 1 = %v, %v; want the stored entries %v", entryIDs(replay), err, entryIDs(c1))
	}
	if b := l.balance(emp, "ANNUAL", "2027-09-11"); b.Balance != 4 || b.Held != 0 {
		t.Fatalf("the replay moved the balance: %+v", b)
	}
	if n := l.countEntries(emp, "REVERSAL"); n != 2 {
		t.Fatalf("%d REVERSAL entries, want 2", n)
	}

	// A new cancellation id for a day that came back already has nothing to return.
	_, err = l.reverse("req-1", "cancel-3", "2027-09-20")
	wantAppError(t, err, 409, "LEDGER_CONFLICT")
	if b := l.balance(emp, "ANNUAL", "2027-09-11"); b.Balance != 4 {
		t.Fatalf("a third cancellation of a returned day moved the balance: %+v", b)
	}
	l.headsEqualLedger(emp)
}

// AC17: a credit makes a COMPENSATORY lot that lapses after leave.comp.expiry_days. A second call for the same record
// creates no second lot.
func TestLeaveCompCredit_AC17(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2027-12-31")
	l.now = day("2027-03-01")

	credit := func() (timeoffports.LedgerEntry, error) {
		var out timeoffports.LedgerEntry
		err := l.inTx(func(tx pgx.Tx) (err error) {
			out, err = l.ledger.Credit(context.Background(), tx, timeoffports.CreditInput{
				EmployeeID: emp, Units: 2, Source: "OVERTIME", RecordID: "holiday-1", ActorAccountID: l.actor,
			})
			return err
		})
		return out, err
	}
	first, err := credit()
	if err != nil {
		t.Fatal(err)
	}
	if first.Kind != "COMP_CREDIT" || first.Bucket != "COMPENSATORY" || first.Units != 2 {
		t.Fatalf("credit entry = %+v", first)
	}
	again, err := credit()
	if err != nil || again.ID != first.ID {
		t.Fatalf("replay = %+v, %v; want the first entry %s", again, err, first.ID)
	}

	var lots int
	var expires time.Time
	if err := l.pool.QueryRow(context.Background(),
		`SELECT count(*), min(expires_on) FROM leave_lots WHERE employee_id = $1 AND source = 'COMP_CREDIT'`, emp).Scan(&lots, &expires); err != nil {
		t.Fatal(err)
	}
	if lots != 1 || expires.Format(time.DateOnly) != "2027-05-30" {
		t.Fatalf("%d comp lots, expires %s; want 1 and 2027-05-30", lots, expires.Format(time.DateOnly))
	}
	comp := l.balance(emp, "COMPENSATORY", "2027-03-01")
	annual := l.balance(emp, "ANNUAL", "2027-03-01")
	if comp.Balance != 2 || annual.Balance != 4 {
		t.Fatalf("comp %+v, annual %+v", comp, annual)
	}

	// A hold on the compensatory bucket leaves the annual bucket alone.
	err = l.inTx(func(tx pgx.Tx) error {
		_, err := l.ledger.Hold(context.Background(), tx, timeoffports.HoldInput{
			RequestID: "req-comp", EmployeeID: emp, Bucket: "COMPENSATORY", Units: 2, AsOf: day("2027-03-02"), ActorAccountID: l.actor,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if b := l.balance(emp, "ANNUAL", "2027-03-02"); b.Held != 0 || b.Available != 4 {
		t.Fatalf("annual after a compensatory hold: %+v", b)
	}
	// s28-F1: the hold sits in the compensatory bucket: the 2 units are balance, held, and not available.
	if b := l.balance(emp, "COMPENSATORY", "2027-03-02"); b.Balance != 2 || b.Held != 2 || b.Available != 0 {
		t.Fatalf("compensatory after the hold: %+v, want balance 2, held 2, available 0", b)
	}
	l.headsEqualLedger(emp)
}

// AC25: an inactive employee gets no hold. The ledger stays readable.
func TestLeaveHoldInactive_AC25(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2027-12-31")
	mustExec(t, l.pool, `UPDATE employees SET status = 'INACTIVE'::employee_status WHERE id = $1`, emp)

	_, err := l.hold(emp, "req-1", 2, "2026-06-01")
	wantAppError(t, err, 422, "EMPLOYEE_INACTIVE")
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 4 || b.Held != 0 {
		t.Fatalf("the ledger must stay readable: %+v", b)
	}
}

// 00047 CHECK: a user action needs an actor, so the service refuses an empty actor before it writes.
func TestLeaveActorRequired(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2027-12-31")

	l.actor = ""
	_, err := l.hold(emp, "req-1", 2, "2026-06-01")
	if !errors.Is(err, errActorRequired) {
		t.Fatalf("hold: err = %v, want errActorRequired", err)
	}
	if n := l.countEntries(emp, "HOLD"); n != 0 {
		t.Fatalf("%d HOLD entries were written without an actor", n)
	}
}

// D12: every write waits for the employee lock of the same employee, and not for the lock of another one.
func TestLeaveEmployeeLockHeld(t *testing.T) {
	l := newLedgerEnv(t)
	a, b := l.employee(), l.employee()
	l.grant(a, 4, "2027-12-31")
	l.grant(b, 4, "2027-12-31")
	ctx := context.Background()

	holder, err := l.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if err := lockEmployeeLedger(ctx, holder, a); err != nil {
		t.Fatal(err)
	}

	var holderPID int
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatal(err)
	}
	waiting := make(chan error, 1)
	go func() {
		_, err := l.hold(a, "req-wait", 2, "2026-06-01")
		waiting <- err
	}()
	// s28-F2: wait until PostgreSQL reports that the lock holder blocks a backend. A timer cannot show that.
	blocked := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !blocked; time.Sleep(20 * time.Millisecond) {
		var n int
		if err := l.pool.QueryRow(ctx, `SELECT count(*)::int FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, holderPID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		blocked = n > 0
	}
	if !blocked {
		t.Fatal("Hold did not wait for the held employee lock")
	}
	select {
	case err := <-waiting:
		t.Fatalf("Hold finished while the employee lock was held: %v", err)
	default:
	}

	other := make(chan error, 1)
	go func() {
		_, err := l.hold(b, "req-other", 2, "2026-06-01")
		other <- err
	}()
	select {
	case err := <-other:
		if err != nil {
			t.Fatalf("another employee: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the lock of employee A blocked employee B")
	}
	// B finished while A still waits: the hold of A did not finish before the lock went.
	select {
	case err := <-waiting:
		t.Fatalf("Hold of A finished before the lock was released: %v", err)
	default:
	}

	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-waiting:
		if err != nil {
			t.Fatalf("Hold after the lock was released: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Hold did not go on after the commit")
	}
}
