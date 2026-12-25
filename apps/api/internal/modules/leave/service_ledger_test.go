package leave

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// TestLeaveLedgerSigns: every kind accepts its own signs and refuses the others (data rule 1).
func TestLeaveLedgerSigns(t *testing.T) {
	tests := []struct {
		kind          string
		balance, held int32
		ok            bool
	}{
		{kindGrant, 24, 0, true}, {kindGrant, -2, 0, false}, {kindGrant, 24, 2, false}, {kindGrant, 0, 0, false},
		{kindCompCredit, 2, 0, true}, {kindCompCredit, 0, 2, false},
		{kindCarry, 4, 0, true}, {kindCarry, -4, 0, true}, {kindCarry, 0, 0, false}, {kindCarry, 4, 2, false},
		{kindHold, 0, 6, true}, {kindHold, 0, -6, false}, {kindHold, 6, 6, false}, {kindHold, 0, 0, false},
		{kindRelease, 0, -6, true}, {kindRelease, 0, 6, false}, {kindRelease, -2, -6, false},
		{kindUse, -6, -6, true}, {kindUse, -6, 0, true}, {kindUse, 6, 0, false}, {kindUse, -6, 2, false}, {kindUse, 0, -6, false},
		{kindExpire, -4, 0, true}, {kindExpire, 4, 0, false}, {kindExpire, -4, -2, false},
		{kindAdjust, -4, 0, true}, {kindAdjust, 4, 0, true}, {kindAdjust, 0, 0, false}, {kindAdjust, 4, 2, false},
		{kindReversal, 2, 0, true}, {kindReversal, 0, 0, false}, {kindReversal, 2, 2, false},
		{"UNKNOWN", 2, 0, false}, {"", 0, 0, false},
	}
	for _, tc := range tests {
		err := checkEntrySigns(tc.kind, tc.balance, tc.held)
		if tc.ok && err != nil {
			t.Errorf("%s %d/%d: unexpected error %v", tc.kind, tc.balance, tc.held, err)
		}
		if !tc.ok && !errors.Is(err, errBadEntrySigns) {
			t.Errorf("%s %d/%d: err = %v, want errBadEntrySigns", tc.kind, tc.balance, tc.held, err)
		}
	}
}

// TestLeaveUnitsInteger_BR2: days convert to half-day integers and back with no float; a step other than 0.5 is refused.
func TestLeaveUnitsInteger_BR2(t *testing.T) {
	good := map[string]int32{"0": 0, "1": 2, "0.5": 1, "12": 24, "12.0": 24, "12.5": 25, "-1.5": -3, "+2": 4, ".5": 1, " 3 ": 6}
	for in, want := range good {
		got, err := unitsFromDays(in)
		if err != nil || got != want {
			t.Errorf("unitsFromDays(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "10.3", "0.25", "1.55", "1e2", "1,5", "--1", "-+1.5", "++1", "+-1", "-", "+", ".", "2147483647", "9999999999", "1.5.5"} {
		if _, err := unitsFromDays(in); !errors.Is(err, errDaysFormat) {
			t.Errorf("unitsFromDays(%q) err = %v, want errDaysFormat", in, err)
		}
	}
	shown := map[int32]string{0: "0.0", 1: "0.5", 2: "1.0", 25: "12.5", -1: "-0.5", -4: "-2.0"}
	for units, want := range shown {
		if got := daysFromUnits(units); got != want {
			t.Errorf("daysFromUnits(%d) = %q, want %q", units, got, want)
		}
	}
	for u := int32(-50); u <= 50; u++ {
		back, err := unitsFromDays(daysFromUnits(u))
		if err != nil || back != u {
			t.Fatalf("round trip of %d = %d, %v", u, back, err)
		}
	}
}

// TestLeaveAllocationEarliestExpiry_AC6: lot A 4 units (expires first) and lot B 24 units; a use of 10 units takes 4 from
// A and 6 from B. The order of the input does not matter, a fully held lot is skipped, and the input stays unchanged.
func TestLeaveAllocationEarliestExpiry_AC6(t *testing.T) {
	a := openLot{ID: "lot-a", ExpiresOn: day("2027-03-10"), UnitsLeft: 4}
	b := openLot{ID: "lot-b", ExpiresOn: day("2028-03-10"), UnitsLeft: 24}
	input := []openLot{b, a}
	got, err := allocateFree(input, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []lotShare{{"lot-a", 4}, {"lot-b", 6}}; !slices.Equal(got, want) {
		t.Fatalf("shares = %v, want %v", got, want)
	}
	if input[0].ID != "lot-b" {
		t.Fatal("allocateFree changed the order of its input")
	}

	held := a
	held.HeldInLot = 4
	got, err = allocateFree([]openLot{held, b}, 4)
	if err != nil || !slices.Equal(got, []lotShare{{"lot-b", 4}}) {
		t.Fatalf("with lot A fully held: shares = %v, %v; want 4 from lot B", got, err)
	}

	tie := []openLot{{ID: "lot-2", ExpiresOn: day("2027-03-10"), UnitsLeft: 2}, {ID: "lot-1", ExpiresOn: day("2027-03-10"), UnitsLeft: 2}}
	got, err = allocateFree(tie, 3)
	if err != nil || !slices.Equal(got, []lotShare{{"lot-1", 2}, {"lot-2", 1}}) {
		t.Fatalf("equal dates: shares = %v, %v; want lot id order", got, err)
	}

	if _, err := allocateFree([]openLot{a, b}, 29); !errors.Is(err, errInsufficientBalance) {
		t.Fatalf("29 of 28 units: err = %v, want errInsufficientBalance", err)
	}
	for _, units := range []int32{0, -2} {
		if _, err := allocateFree([]openLot{a}, units); !errors.Is(err, errUnitsNotPositive) {
			t.Fatalf("units %d: err = %v, want errUnitsNotPositive", units, err)
		}
	}
}

// TestLeaveUsableBalance_AC28: a lot is usable through the day before expires_on. It is not usable on expires_on, also
// before the expiry job runs.
func TestLeaveUsableBalance_AC28(t *testing.T) {
	lots := []openLot{{ID: "lot", ExpiresOn: day("2027-09-10"), UnitsLeft: 10, HeldInLot: 4}}
	for asOf, want := range map[string]int32{"2027-09-09": 6, "2027-09-10": 0, "2027-09-11": 0} {
		// A time of day on the date changes nothing: only the business date counts.
		at := day(asOf).Add(15 * time.Minute)
		if got := usableUnitsOf(lots, at); got != want {
			t.Errorf("usable on %s = %d, want %d", asOf, got, want)
		}
	}

	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	e.grant(emp, 24, "2027-09-10")
	got, err := usableUnits(ctx, e.pool, emp, "ANNUAL", day("2027-09-09"))
	if err != nil || got != 24 {
		t.Fatalf("usable on 2027-09-09 = %d, %v; want 24", got, err)
	}
	got, err = usableUnits(ctx, e.pool, emp, "ANNUAL", day("2027-09-10"))
	if err != nil || got != 0 {
		t.Fatalf("usable on 2027-09-10 = %d, %v; want 0", got, err)
	}
	if _, err := planHold(ctx, e.pool, emp, "ANNUAL", 2, day("2027-09-10")); !errors.Is(err, errInsufficientBalance) {
		t.Fatalf("hold on the expires_on date: err = %v, want errInsufficientBalance", err)
	}
}

// writeHold writes one HOLD operation with one entry per planned share, as the hold of T33 will.
func (e *storeEnv) writeHold(emp, ref string, units int32, asOf string) error {
	ctx := context.Background()
	return db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, emp); err != nil {
			return err
		}
		shares, err := planHold(ctx, tx, emp, "ANNUAL", units, day(asOf))
		if err != nil {
			return err
		}
		op, err := store.New(tx).InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: kindHold, EmployeeID: emp, ReferenceType: "REQUEST", ReferenceID: ref,
			AsOf: dateValue(day(asOf)), ActorAccountID: db.TextOrNull(e.actor),
		})
		if err != nil {
			return err
		}
		for _, s := range shares {
			if err := checkEntrySigns(kindHold, 0, s.Units); err != nil {
				return err
			}
			if _, err := appendEntry(ctx, tx, entryInput{
				EmployeeID: emp, LotID: s.LotID, OperationID: op.ID, Bucket: "ANNUAL", Kind: kindHold, HeldUnits: s.Units,
				ReferenceType: "REQUEST", ReferenceID: ref, OccurredOn: day(asOf), ActorAccountID: e.actor,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// TestLeaveHold_AC7: 24 units and a hold of 6 leave 18 usable. A hold of 20 is refused, a second hold of 14 is
// accepted and leaves 4, and a hold of 19 is refused. The usable value is already net of held units.
func TestLeaveHold_AC7(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	e.grant(emp, 24, "2027-06-30")
	usable := func() int32 {
		t.Helper()
		n, err := usableUnits(ctx, e.pool, emp, "ANNUAL", day("2026-02-01"))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	if err := e.writeHold(emp, "req-1", 6, "2026-02-01"); err != nil {
		t.Fatal(err)
	}
	if got := usable(); got != 18 {
		t.Fatalf("usable after a hold of 6 = %d, want 18", got)
	}
	if err := e.writeHold(emp, "req-2", 20, "2026-02-01"); !errors.Is(err, errInsufficientBalance) {
		t.Fatalf("hold of 20: err = %v, want errInsufficientBalance", err)
	}
	if err := e.writeHold(emp, "req-3", 14, "2026-02-01"); err != nil {
		t.Fatalf("hold of 14: %v", err)
	}
	if got := usable(); got != 4 {
		t.Fatalf("usable after holds of 6 and 14 = %d, want 4", got)
	}
	if err := e.writeHold(emp, "req-4", 19, "2026-02-01"); !errors.Is(err, errInsufficientBalance) {
		t.Fatalf("hold of 19: err = %v, want errInsufficientBalance", err)
	}
	heads, err := store.New(e.pool).ListHeads(ctx, emp)
	if err != nil || len(heads) != 1 || heads[0].BalanceUnits != 24 || heads[0].HeldUnits != 20 {
		t.Fatalf("heads = %+v, %v; want balance 24 and held 20", heads, err)
	}
}

// s32-F1 (AC7): the same scenario through the production Hold. A hold of 6 leaves 18. A hold of 19 and a hold of 20
// are refused while 18 are available. A hold of 14 is accepted and leaves 4. A service that takes the held units twice
// would accept the 14 only by a wrong sum, and the refusals and the numbers below would differ.
func TestLeaveHoldThroughTheService_AC7(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 24, "2027-06-30")
	available := func() int { return l.balance(emp, "ANNUAL", "2026-06-01").Available }

	if _, err := l.hold(emp, "req-1", 6, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	if got := available(); got != 18 {
		t.Fatalf("available after a hold of 6 = %d, want 18", got)
	}
	_, err := l.hold(emp, "req-2", 19, "2026-06-01")
	wantAppError(t, err, 422, "INSUFFICIENT_BALANCE")
	_, err = l.hold(emp, "req-3", 20, "2026-06-01")
	wantAppError(t, err, 422, "INSUFFICIENT_BALANCE")
	if got := available(); got != 18 {
		t.Fatalf("available after two refusals = %d, want 18", got)
	}
	if _, err := l.hold(emp, "req-4", 14, "2026-06-01"); err != nil {
		t.Fatalf("hold of 14: %v", err)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 24 || b.Held != 20 || b.Available != 4 {
		t.Fatalf("balance = %+v, want 24, 20, 4", b)
	}
	l.headsEqualLedger(emp)
}

// TestLeaveHeldInLot: a hold that spans two lots writes one HOLD per lot, and each lot reports its own held units
// (data rule 3). A lot that is fully held has no free units.
func TestLeaveHeldInLot(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	later, _ := e.grant(emp, 10, "2028-01-31")
	soon, _ := e.grant(emp, 4, "2027-01-31")

	if err := e.writeHold(emp, "req-1", 6, "2026-02-01"); err != nil {
		t.Fatal(err)
	}
	lots, err := loadOpenLots(ctx, e.pool, emp, "ANNUAL")
	if err != nil {
		t.Fatal(err)
	}
	if len(lots) != 2 || lots[0].ID != soon || lots[1].ID != later {
		t.Fatalf("lots = %+v, want [%s %s]", lots, soon, later)
	}
	if lots[0].HeldInLot != 4 || lots[0].free() != 0 || lots[1].HeldInLot != 2 || lots[1].free() != 8 {
		t.Fatalf("held = %d and %d, free = %d and %d; want 4 and 2, 0 and 8", lots[0].HeldInLot, lots[1].HeldInLot, lots[0].free(), lots[1].free())
	}

	var holds int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM leave_ledger_entries WHERE kind = 'HOLD'`).Scan(&holds); err != nil || holds != 2 {
		t.Fatalf("hold entries = %d, %v; want 2 (one per lot)", holds, err)
	}
	// A new lot that appears later never takes over the protection of the older hold (AC30).
	e.grant(emp, 4, "2029-01-31")
	lots, err = loadOpenLots(ctx, e.pool, emp, "ANNUAL")
	if err != nil || len(lots) != 3 || lots[0].HeldInLot != 4 || lots[1].HeldInLot != 2 || lots[2].HeldInLot != 0 {
		t.Fatalf("lots after a new grant = %+v, %v", lots, err)
	}
}

// TestLeaveBalanceEqualsLedgerRecompute_AC26: after grants, holds, and a use, the head equals the entries summed from
// zero, and the sum of the open lots equals the head balance (top1-s0-F3).
func TestLeaveBalanceEqualsLedgerRecompute_AC26(t *testing.T) {
	e := newStoreEnv(t)
	emp := e.employee()
	ctx := context.Background()
	e.grant(emp, 10, "2028-01-31")
	e.grant(emp, 4, "2027-01-31")
	if err := e.writeHold(emp, "req-1", 6, "2026-02-01"); err != nil {
		t.Fatal(err)
	}
	if err := e.writeHold(emp, "req-2", 3, "2026-02-01"); err != nil {
		t.Fatal(err)
	}
	// USE converts the 4 held units of the first lot of req-1.
	lots, err := loadOpenLots(ctx, e.pool, emp, "ANNUAL")
	if err != nil {
		t.Fatal(err)
	}
	err = db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, emp); err != nil {
			return err
		}
		op, err := store.New(tx).InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: kindUse, EmployeeID: emp, ReferenceType: "REQUEST", ReferenceID: "req-1",
			AsOf: dateValue(day("2026-02-02")), ActorAccountID: db.TextOrNull(e.actor),
		})
		if err != nil {
			return err
		}
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: emp, LotID: lots[0].ID, OperationID: op.ID, Bucket: "ANNUAL", Kind: kindUse,
			BalanceUnits: -4, HeldUnits: -4, ReferenceType: "REQUEST", ReferenceID: "req-1",
			OccurredOn: day("2026-02-02"), ActorAccountID: e.actor,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	q := store.New(e.pool)
	heads, err := q.ListHeads(ctx, emp)
	if err != nil || len(heads) != 1 {
		t.Fatalf("heads = %v, %v; want one", heads, err)
	}
	sums, err := q.ReplayBalance(ctx, emp)
	if err != nil || len(sums) != 1 {
		t.Fatalf("replay = %v, %v; want one", sums, err)
	}
	if heads[0].BalanceUnits != sums[0].BalanceUnits || heads[0].HeldUnits != sums[0].HeldUnits {
		t.Fatalf("head %d/%d differs from replay %d/%d", heads[0].BalanceUnits, heads[0].HeldUnits, sums[0].BalanceUnits, sums[0].HeldUnits)
	}
	if heads[0].BalanceUnits != 10 || heads[0].HeldUnits != 5 {
		t.Fatalf("head = %d/%d, want 10/5", heads[0].BalanceUnits, heads[0].HeldUnits)
	}
	// s32-F2 (AC26): the balance read service gives the same numbers: balance 10 and held 5 as the replay says, and 5
	// available. A read that shows the available units as the balance would show 5 here.
	read := NewLedger(fixedSettings{}, func() time.Time { return day("2026-02-01") }, time.UTC)
	balances, err := read.Balances(ctx, e.pool, emp, day("2026-02-01"))
	if err != nil {
		t.Fatal(err)
	}
	var annual *timeoffports.Balance
	for i := range balances {
		if balances[i].Bucket == "ANNUAL" {
			annual = &balances[i]
		}
	}
	if annual == nil || annual.Balance != int(sums[0].BalanceUnits) || annual.Held != int(sums[0].HeldUnits) || annual.Available != 5 {
		t.Fatalf("balance read = %+v, want balance %d, held %d, available 5", annual, sums[0].BalanceUnits, sums[0].HeldUnits)
	}
	lots, err = loadOpenLots(ctx, e.pool, emp, "ANNUAL")
	if err != nil {
		t.Fatal(err)
	}
	var left, held int32
	for _, l := range lots {
		left += l.UnitsLeft
		held += l.HeldInLot
	}
	if left != heads[0].BalanceUnits || held != heads[0].HeldUnits {
		t.Fatalf("lots sum %d/%d, head %d/%d", left, held, heads[0].BalanceUnits, heads[0].HeldUnits)
	}
}
