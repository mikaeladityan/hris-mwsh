package leave

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// These tests run on the real test Postgres (CI only, plan T36). The clock is fixed, so no test waits for a date.
// storeEnv.grant makes lot k for the period that starts on 2026-01-01 plus k-1 years, so the carry target of the first
// lot is 2027-01-01 and its carry lot lapses on 2028-07-01 (12 months period, 6 months expiry).

// expirySettings answers the expiry terms from a function of the employee and the date.
type expirySettings func(employeeID string, on time.Time) ExpiryTerms

func (s expirySettings) ExpiryTerms(_ context.Context, _ store.DBTX, employeeID string, on time.Time) (ExpiryTerms, error) {
	return s(employeeID, on), nil
}

type expiryEnv struct {
	*storeEnv
	terms expirySettings
	today string
	refs  int
}

func newExpiryEnv(t *testing.T, carryUnits int32) *expiryEnv {
	t.Helper()
	e := &expiryEnv{storeEnv: newStoreEnv(t)}
	e.terms = func(string, time.Time) ExpiryTerms {
		return ExpiryTerms{CarryOverUnits: carryUnits, PeriodMonths: 12, ExpiryMonths: 6}
	}
	return e
}

func (e *expiryEnv) job() *ExpiryJob {
	return NewExpiryJob(e.pool, e.terms, func() time.Time {
		d, err := time.ParseInLocation("2006-01-02 15:04", e.today+" 01:30", jakartaZone)
		if err != nil {
			e.t.Fatal(err)
		}
		return d
	}, jakartaZone, nil)
}

func (e *expiryEnv) run(today string) ExpiryResult {
	e.t.Helper()
	e.today = today
	res, err := e.job().Run(context.Background())
	if err != nil {
		e.t.Fatalf("expiry run on %s: %v", today, err)
	}
	return res
}

// post writes one entry of a request operation. The operation kind follows the entry kind.
func (e *expiryEnv) post(employee, lot, kind string, balance, held int32, occurred string) {
	e.t.Helper()
	ctx := context.Background()
	opKind := map[string]string{kindHold: "HOLD", kindUse: "USE", kindRelease: "RELEASE", kindReversal: "REVERSE"}[kind]
	e.refs++
	ref := fmt.Sprintf("expiry-test-%d", e.refs)
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, employee); err != nil {
			return err
		}
		op, err := store.New(tx).InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: opKind, EmployeeID: employee, ReferenceType: "REQUEST", ReferenceID: ref,
			ActorAccountID: db.TextOrNull(e.actor), AsOf: dateValue(day(occurred)),
		})
		if err != nil {
			return err
		}
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: employee, LotID: lot, OperationID: op.ID, Bucket: bucketAnnual, Kind: kind, BalanceUnits: balance,
			HeldUnits: held, ReferenceType: "REQUEST", ReferenceID: ref, OccurredOn: day(occurred), ActorAccountID: e.actor,
		})
		return err
	})
	if err != nil {
		e.t.Fatalf("post %s: %v", kind, err)
	}
}

// adjustLot makes an ADJUST lot (no period) of units that lapses on a date.
func (e *expiryEnv) adjustLot(employee string, units int32, expires string) string {
	e.t.Helper()
	return e.adjustLotFor(employee, units, "", expires)
}

// adjustLotFor makes an ADJUST lot that stores the period start it was dated for (s06-F1). An empty start makes the lot of
// an old adjustment, with no period.
func (e *expiryEnv) adjustLotFor(employee string, units int32, periodStart, expires string) string {
	e.t.Helper()
	return e.adjustLotAt(employee, units, periodStart, expires, "")
}

// adjustLotAt is adjustLotFor with a fixed creation day. The creation day is the fixture clock of the test (s1-F1): the
// lots table is append-only, so only the insert can set created_at. An empty day keeps the database default.
func (e *expiryEnv) adjustLotAt(employee string, units int32, periodStart, expires, created string) string {
	e.t.Helper()
	ctx := context.Background()
	var lotID string
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, employee); err != nil {
			return err
		}
		e.refs++
		ref := fmt.Sprintf("expiry-test-%d", e.refs)
		op, err := store.New(tx).InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: "ADJUST", EmployeeID: employee, ReferenceType: "ADJUST_KEY", ReferenceID: ref, RequestHash: []byte{1},
			ActorAccountID: db.TextOrNull(e.actor), AsOf: dateValue(day("2026-01-01")),
		})
		if err != nil {
			return err
		}
		params := store.InsertLotParams{
			EmployeeID: employee, Bucket: bucketAnnual, Source: "ADJUST", GrantedUnits: units, ExpiresOn: dateValue(day(expires)),
		}
		if periodStart != "" {
			params.PeriodStart = dateValue(day(periodStart))
		}
		var lot store.LeaveLot
		if created == "" {
			lot, err = store.New(tx).InsertLot(ctx, params)
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO leave_lots (employee_id, bucket, source, granted_units, period_start, expires_on, created_at)
				VALUES ($1, $2, 'ADJUST', $3, $4, $5, ($6::date + time '12:00')::timestamptz) RETURNING id`,
				employee, bucketAnnual, units, params.PeriodStart, params.ExpiresOn, created).Scan(&lot.ID)
		}
		if err != nil {
			return err
		}
		lotID = lot.ID
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: employee, LotID: lot.ID, OperationID: op.ID, Bucket: bucketAnnual, Kind: kindAdjust, BalanceUnits: units,
			ReferenceType: "ADJUST_KEY", ReferenceID: ref, OccurredOn: day("2026-01-01"), ActorAccountID: e.actor,
			Reason: "opening balance of the expiry test",
		})
		return err
	})
	if err != nil {
		e.t.Fatalf("adjust lot: %v", err)
	}
	return lotID
}

// legacyLotDay is the fixed creation day of the old ADJUST lots of the tests. It is before every date of the tests, so the
// expiry months of the creation day and the expiry months of the lapse day are two different reads (s1-F1).
const legacyLotDay = "2026-06-01"

// grantPeriod makes a GRANT lot for a period of 12 months that starts on periodStart.
func (e *expiryEnv) grantPeriod(employee string, units int32, periodStart, expires string) string {
	e.t.Helper()
	ctx := context.Background()
	var lotID string
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := lockEmployeeLedger(ctx, tx, employee); err != nil {
			return err
		}
		e.refs++
		ref := fmt.Sprintf("expiry-test-%d", e.refs)
		op, err := store.New(tx).InsertOperation(ctx, store.InsertOperationParams{
			OperationKind: opGrant, EmployeeID: employee, ReferenceType: refSystem, ReferenceID: ref, AsOf: dateValue(day(periodStart)),
		})
		if err != nil {
			return err
		}
		start := day(periodStart)
		lot, err := store.New(tx).InsertLot(ctx, store.InsertLotParams{
			EmployeeID: employee, Bucket: bucketAnnual, Source: lotSourceGrant, GrantedUnits: units,
			PeriodStart: dateValue(start), PeriodEnd: dateValue(start.AddDate(1, 0, -1)), ExpiresOn: dateValue(day(expires)),
			PeriodNo: pgtype.Int4{Int32: 1, Valid: true},
		})
		if err != nil {
			return err
		}
		lotID = lot.ID
		_, err = appendEntry(ctx, tx, entryInput{
			EmployeeID: employee, LotID: lot.ID, OperationID: op.ID, Bucket: bucketAnnual, Kind: kindGrant, BalanceUnits: units,
			ReferenceType: refSystem, ReferenceID: ref, OccurredOn: start,
		})
		return err
	})
	if err != nil {
		e.t.Fatalf("grant period: %v", err)
	}
	return lotID
}

func (e *expiryEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// sum is the signed balance units of the entries of one kind in one lot.
func (e *expiryEnv) sum(lot, kind string) int {
	return e.count(`SELECT COALESCE(SUM(balance_units), 0)::int FROM leave_ledger_entries WHERE lot_id = $1 AND kind = $2`, lot, kind)
}

func (e *expiryEnv) left(lot string) int {
	return e.count(`SELECT COALESCE(SUM(balance_units), 0)::int FROM leave_ledger_entries WHERE lot_id = $1`, lot)
}

func (e *expiryEnv) entries(employee string) int {
	return e.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1`, employee)
}

func (e *expiryEnv) balance(employee string) int {
	return e.count(`SELECT COALESCE(SUM(balance_units), 0)::int FROM leave_balance_heads WHERE employee_id = $1`, employee)
}

// replayMatchesHead asserts that the ledger summed from zero equals the head (AC26).
func (e *expiryEnv) replayMatchesHead(employee string) {
	e.t.Helper()
	rows, err := store.New(e.pool).ReplayBalance(context.Background(), employee)
	if err != nil {
		e.t.Fatal(err)
	}
	var replay int32
	for _, r := range rows {
		replay += r.BalanceUnits
	}
	if int(replay) != e.balance(employee) {
		e.t.Fatalf("replay %d, head %d", replay, e.balance(employee))
	}
}

type carryLotRow struct {
	ID, ExpiresOn, PeriodStart string
	Units                      int
}

func (e *expiryEnv) carryLots(employee string) []carryLotRow {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT id, to_char(expires_on, 'YYYY-MM-DD'), COALESCE(to_char(period_start, 'YYYY-MM-DD'), ''), granted_units
		FROM leave_lots WHERE employee_id = $1 AND source = 'CARRY' ORDER BY expires_on, id`, employee)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []carryLotRow
	for rows.Next() {
		var r carryLotRow
		if err := rows.Scan(&r.ID, &r.ExpiresOn, &r.PeriodStart, &r.Units); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	// s08-F2: an iteration error must fail the test, not look like zero carry lots.
	if err := rows.Err(); err != nil {
		e.t.Fatalf("carry lots rows: %v", err)
	}
	return out
}

// AC4: a lot of 24 units with 10 left and expires_on 2027-09-10. Nothing expires on 2027-09-09. On 2027-09-10 one EXPIRE
// of 10 units exists and the balance is 0. A second run on the same date writes nothing.
func TestExpiry_AC4(t *testing.T) {
	e := newExpiryEnv(t, 0)
	emp := e.employee()
	lot, _ := e.grant(emp, 24, "2027-09-10")
	e.post(emp, lot, kindUse, -14, 0, "2026-06-01")

	before := e.entries(emp)
	e.run("2027-09-09")
	if e.entries(emp) != before || e.left(lot) != 10 {
		t.Fatalf("a run before expires_on wrote rows: entries %d→%d, left %d", before, e.entries(emp), e.left(lot))
	}

	res := e.run("2027-09-10")
	if res.Expired != 10 || res.Carried != 0 {
		t.Fatalf("result = %+v, want 10 expired and 0 carried", res)
	}
	if e.sum(lot, kindExpire) != -10 || e.count(`SELECT count(*) FROM leave_ledger_entries WHERE lot_id = $1 AND kind = 'EXPIRE'`, lot) != 1 {
		t.Fatalf("want one EXPIRE of -10, got sum %d", e.sum(lot, kindExpire))
	}
	if e.balance(emp) != 0 || e.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = 'CARRY'`, emp) != 0 {
		t.Fatalf("balance %d, want 0 and no CARRY", e.balance(emp))
	}
	e.replayMatchesHead(emp)

	after := e.entries(emp)
	e.run("2027-09-10")
	e.run("2027-09-11")
	if e.entries(emp) != after {
		t.Fatalf("a second run wrote rows: %d→%d", after, e.entries(emp))
	}
}

// AC5: carry-over 2 days (4 units) and a lot with 10 units left. The source lot gets CARRY -4 and EXPIRE -6 and ends at
// 0. The carry lot gets CARRY +4. The balance is 4 and the replay gives 4. With carry-over 0 all 10 expire.
func TestCarry_AC5(t *testing.T) {
	e := newExpiryEnv(t, 4)
	emp := e.employee()
	lot, _ := e.grant(emp, 24, "2027-07-01")
	e.post(emp, lot, kindUse, -14, 0, "2026-06-01")

	res := e.run("2027-07-01")
	if res.Carried != 4 || res.Expired != 6 {
		t.Fatalf("result = %+v, want 4 carried and 6 expired", res)
	}
	if e.sum(lot, kindCarry) != -4 || e.sum(lot, kindExpire) != -6 || e.left(lot) != 0 {
		t.Fatalf("source lot: carry %d, expire %d, left %d", e.sum(lot, kindCarry), e.sum(lot, kindExpire), e.left(lot))
	}
	carry := e.carryLots(emp)
	if len(carry) != 1 || carry[0].Units != 4 || e.left(carry[0].ID) != 4 || e.sum(carry[0].ID, kindCarry) != 4 {
		t.Fatalf("carry lots = %+v", carry)
	}
	// The carry lot lapses with the next period: the period starts 2027-01-01, lasts 12 months, and expires 6 months later.
	if carry[0].PeriodStart != "2027-01-01" || carry[0].ExpiresOn != "2028-07-01" {
		t.Fatalf("carry lot dates = %+v, want period start 2027-01-01 and expires_on 2028-07-01", carry[0])
	}
	if e.balance(emp) != 4 {
		t.Fatalf("balance = %d, want 4", e.balance(emp))
	}
	e.replayMatchesHead(emp)

	// The pair shares one transfer id.
	if n := e.count(`SELECT count(DISTINCT transfer_id) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = 'CARRY'`, emp); n != 1 {
		t.Fatalf("transfers = %d, want 1", n)
	}
	// A second run the same day, and a run the next day, write nothing. s08-F1: after each run the balance stays 4, the
	// replay equals the head, and the count of entries stays the same.
	before := e.entries(emp)
	for _, date := range []string{"2027-07-01", "2027-07-02"} {
		e.run(date)
		if e.entries(emp) != before || e.balance(emp) != 4 || e.left(carry[0].ID) != 4 {
			t.Fatalf("run %s changed the ledger: entries %d→%d, balance %d, carry lot left %d", date, before, e.entries(emp), e.balance(emp), e.left(carry[0].ID))
		}
		e.replayMatchesHead(emp)
	}

	// With carry-over 0, every unused day expires.
	e.terms = func(string, time.Time) ExpiryTerms { return ExpiryTerms{PeriodMonths: 12, ExpiryMonths: 6} }
	other := e.employee()
	lot2, _ := e.grant(other, 24, "2027-07-01")
	e.post(other, lot2, kindUse, -14, 0, "2026-06-01")
	e.run("2027-07-01")
	if e.sum(lot2, kindExpire) != -10 || e.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = 'CARRY'`, other) != 0 || e.balance(other) != 0 {
		t.Fatalf("carry-over 0: expire %d, balance %d", e.sum(lot2, kindExpire), e.balance(other))
	}
}

// AC28: a cancellation on the expires_on date, before the job, returns 2 units. With carry quota left the job expires
// the 2 units and carries none of them.
func TestCarryReversalSameDay_AC28(t *testing.T) {
	e := newExpiryEnv(t, 8)
	emp := e.employee()
	lot, _ := e.grant(emp, 4, "2027-07-01")
	e.post(emp, lot, kindUse, -4, 0, "2027-06-01")
	e.post(emp, lot, kindReversal, 2, 0, "2027-07-01")

	res := e.run("2027-07-01")
	if res.Expired != 2 || res.Carried != 0 {
		t.Fatalf("result = %+v, want 2 expired and 0 carried", res)
	}
	if e.sum(lot, kindExpire) != -2 || e.left(lot) != 0 || len(e.carryLots(emp)) != 0 || e.balance(emp) != 0 {
		t.Fatalf("expire %d, left %d, carry lots %d, balance %d", e.sum(lot, kindExpire), e.left(lot), len(e.carryLots(emp)), e.balance(emp))
	}
	e.replayMatchesHead(emp)
}

// AC33: a lapsed lot has 4 held units and a cancellation returns 2 on expires_on. The job expires 2, carries 0, and 4 stay
// held (R = 2, E = 2). After the release, the next run carries from the 4 free units, because returned_left is 0.
func TestCarryHeldAndReturned_AC33(t *testing.T) {
	e := newExpiryEnv(t, 8)
	emp := e.employee()
	lot, _ := e.grant(emp, 4, "2027-07-01")
	e.post(emp, lot, kindHold, 0, 4, "2027-06-01")
	e.post(emp, lot, kindReversal, 2, 0, "2027-07-01")

	e.run("2027-07-01")
	if e.sum(lot, kindExpire) != -2 || e.left(lot) != 4 || len(e.carryLots(emp)) != 0 {
		t.Fatalf("first run: expire %d, left %d, carry lots %d", e.sum(lot, kindExpire), e.left(lot), len(e.carryLots(emp)))
	}

	// While the hold stays, a later run changes nothing.
	before := e.entries(emp)
	e.run("2027-07-02")
	if e.entries(emp) != before {
		t.Fatalf("a run with all units held wrote rows: %d→%d", before, e.entries(emp))
	}

	e.post(emp, lot, kindRelease, 0, -4, "2027-07-03")
	res := e.run("2027-07-04")
	if res.Carried != 4 || res.Expired != 0 {
		t.Fatalf("result after the release = %+v, want 4 carried and 0 expired", res)
	}
	if e.sum(lot, kindCarry) != -4 || e.left(lot) != 0 || e.balance(emp) != 4 {
		t.Fatalf("carry %d, left %d, balance %d", e.sum(lot, kindCarry), e.left(lot), e.balance(emp))
	}
	e.replayMatchesHead(emp)
}

// AC32: two lots carry into the same target period. The limit is 8 units before 2027-09-15 and 2 units from it. L1 lapses
// on 2027-09-10 (limit 8). L2 lapses on 2027-10-10 (limit 2, with 7 expiry months so that it has the same target start
// 2027-03-10). A second run for L1 after the hold release reads the limit on the expires_on of L1 (8), not today's.
func TestCarryLimitTwoLots_AC32(t *testing.T) {
	e := newExpiryEnv(t, 0)
	e.terms = func(_ string, on time.Time) ExpiryTerms {
		terms := ExpiryTerms{CarryOverUnits: 8, PeriodMonths: 12, ExpiryMonths: 6}
		if !on.Before(day("2027-09-15")) {
			terms.CarryOverUnits = 2
		}
		// The old lot L2 was made with 7 expiry months (s2-F1: the target follows the months of the day it was made).
		if on.Equal(day(legacyLotDay)) {
			terms.ExpiryMonths = 7
		}
		return terms
	}
	emp := e.employee()
	// L1 is the grant lot of the period 2026-03-10 to 2027-03-09, so its carry target starts on 2027-03-10 as in the AC.
	l1 := e.grantPeriod(emp, 6, "2026-03-10", "2027-09-10")
	l2 := e.adjustLotAt(emp, 4, "", "2027-10-10", legacyLotDay)
	e.post(emp, l1, kindHold, 0, 2, "2027-09-01")

	e.run("2027-09-10")
	if e.sum(l1, kindCarry) != -4 || e.left(l1) != 2 {
		t.Fatalf("L1 first run: carry %d, left %d, want -4 and 2", e.sum(l1, kindCarry), e.left(l1))
	}
	e.post(emp, l1, kindRelease, 0, -2, "2027-09-12")
	e.run("2027-09-16")
	// Limit 8, stored 4, so up to 4 more: the 2 free units carry. The lowered limit does not touch L1.
	if e.sum(l1, kindCarry) != -6 || e.left(l1) != 0 {
		t.Fatalf("L1 second run: carry %d, left %d, want -6 and 0", e.sum(l1, kindCarry), e.left(l1))
	}

	e.run("2027-10-10")
	// Limit read on 2027-10-10 is 2, the limit left is max(0, 2-6) = 0: no carry, no negative entry, and all 4 units lapse.
	if e.sum(l2, kindCarry) != 0 || e.sum(l2, kindExpire) != -4 || e.left(l2) != 0 {
		t.Fatalf("L2: carry %d, expire %d, left %d", e.sum(l2, kindCarry), e.sum(l2, kindExpire), e.left(l2))
	}
	if n := e.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = 'CARRY' AND balance_units = 0`, emp); n != 0 {
		t.Fatalf("a zero CARRY entry exists")
	}
	if e.balance(emp) != 6 {
		t.Fatalf("balance = %d, want 6 (the carried units)", e.balance(emp))
	}
	e.replayMatchesHead(emp)
}

// AC30: lot A has 4 units and a hold of 4. A grant adds lot B with 4 units. A reaches expires_on: A is not expired, and B
// stays whole. After the hold is released, A expires. The approval branch of AC30 (the approval uses A and leaves B whole)
// is TestExpiryHeldLotApprovalUsesLotA_AC30 below; the QA case BB67 cites both tests (QA r1 s0-F7).
func TestExpiryHeldLotProtected_AC30(t *testing.T) {
	e := newExpiryEnv(t, 0)
	emp := e.employee()
	a, _ := e.grant(emp, 4, "2027-09-10")
	e.post(emp, a, kindHold, 0, 4, "2027-09-01")
	b, _ := e.grant(emp, 4, "2028-09-10")

	res := e.run("2027-09-10")
	if res.Held != 1 || res.Expired != 0 {
		t.Fatalf("result = %+v, want 1 held lot and 0 expired", res)
	}
	if e.left(a) != 4 || e.left(b) != 4 || e.sum(a, kindExpire) != 0 {
		t.Fatalf("A left %d, B left %d, A expire %d", e.left(a), e.left(b), e.sum(a, kindExpire))
	}
	e.run("2027-09-11")
	if e.left(a) != 4 {
		t.Fatalf("A changed while held: left %d", e.left(a))
	}

	e.post(emp, a, kindRelease, 0, -4, "2027-09-12")
	e.run("2027-09-13")
	if e.sum(a, kindExpire) != -4 || e.left(a) != 0 || e.left(b) != 4 || e.balance(emp) != 4 {
		t.Fatalf("after the release: A expire %d, A left %d, B left %d, balance %d", e.sum(a, kindExpire), e.left(a), e.left(b), e.balance(emp))
	}
	e.replayMatchesHead(emp)
}

// s09-F1 (AC30): lot A has 4 units and a hold of 4 for a request, and lot B has 4 units. After A lapses and two job runs,
// the approval (USE) takes its 4 units from A, the hold of A goes to 0, and B stays whole.
func TestExpiryHeldLotApprovalUsesLotA_AC30(t *testing.T) {
	e := newExpiryEnv(t, 0)
	emp := e.employee()
	a, _ := e.grant(emp, 4, "2027-09-10")
	b, _ := e.grant(emp, 4, "2028-09-10")
	// The ledger clock moves past the lapse date of A before the approval, so an approval that refuses a lapsed lot by the
	// clock fails this test (s2-F2).
	ledgerNow := day("2027-09-01")
	ledger := NewLedger(fixedSettings{terms: AnnualTerms{PeriodMonths: 12, ExpiryMonths: 6}}, func() time.Time { return ledgerNow }, time.UTC)
	ctx := context.Background()
	if err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := ledger.Hold(ctx, tx, timeoffports.HoldInput{
			RequestID: "ac30-request", EmployeeID: emp, Bucket: bucketAnnual, Units: 4, AsOf: day("2027-09-01"), ActorAccountID: e.actor,
		})
		return err
	}); err != nil {
		t.Fatalf("hold: %v", err)
	}

	e.run("2027-09-10")
	e.run("2027-09-11")
	if e.left(a) != 4 || e.left(b) != 4 {
		t.Fatalf("after the runs: A left %d, B left %d, want 4 and 4", e.left(a), e.left(b))
	}
	ledgerNow = day("2027-09-14")
	if err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := ledger.Use(ctx, tx, timeoffports.UseInput{
			RequestID: "ac30-request", Days: []time.Time{day("2027-09-14"), day("2027-09-15")}, ActorAccountID: e.actor,
		})
		return err
	}); err != nil {
		t.Fatalf("use: %v", err)
	}
	if e.sum(a, kindUse) != -4 || e.left(a) != 0 || e.left(b) != 4 || e.sum(b, kindUse) != 0 {
		t.Fatalf("after the approval: A use %d, A left %d, B left %d, B use %d; want -4, 0, 4, 0", e.sum(a, kindUse), e.left(a), e.left(b), e.sum(b, kindUse))
	}
	if held := e.count(`SELECT COALESCE(SUM(held_units), 0)::int FROM leave_ledger_entries WHERE lot_id = $1`, a); held != 0 {
		t.Fatalf("hold of A = %d, want 0", held)
	}
	e.replayMatchesHead(emp)
}

// s06-F1 (BR5, AC32): an ADJUST lot stores the period start it was dated for. The expiry months change from 6 to 3
// before the lot lapses. The carry still goes to the period that starts on 2027-01-01, so the carry stored for that
// period counts the earlier transfer and the limit is not passed.
func TestCarryAdjustLotKeepsItsTarget(t *testing.T) {
	e := newExpiryEnv(t, 4)
	e.terms = func(_ string, on time.Time) ExpiryTerms {
		terms := ExpiryTerms{CarryOverUnits: 4, PeriodMonths: 12, ExpiryMonths: 6}
		if !on.Before(day("2027-07-01")) {
			terms.ExpiryMonths = 3
		}
		return terms
	}
	emp := e.employee()
	// Two lots with the same target period 2027-01-01. The first lapses on 2027-07-01 and carries its 4 units.
	l1 := e.adjustLotFor(emp, 4, "2027-01-01", "2027-07-01")
	l2 := e.adjustLotFor(emp, 4, "2027-01-01", "2027-07-02")
	e.run("2027-07-01")
	e.run("2027-07-02")
	carry := e.carryLots(emp)
	if len(carry) != 1 || carry[0].PeriodStart != "2027-01-01" || carry[0].Units != 4 {
		t.Fatalf("carry lots = %+v, want one lot of 4 units for the period 2027-01-01", carry)
	}
	if e.sum(l1, kindCarry) != -4 || e.sum(l2, kindCarry) != 0 || e.sum(l2, kindExpire) != -4 {
		t.Fatalf("L1 carry %d, L2 carry %d, L2 expire %d; want -4, 0, -4", e.sum(l1, kindCarry), e.sum(l2, kindCarry), e.sum(l2, kindExpire))
	}
	if e.balance(emp) != 4 {
		t.Fatalf("balance = %d, want 4 (the limit)", e.balance(emp))
	}
	e.replayMatchesHead(emp)
}

// s0-F2 (BR5, AC32): an old ADJUST lot has no period start. The anniversary is 31 August 2027, so the lot lapses on
// 29 February 2028 (31 August plus 6 months). Subtracting 6 months from the lapse date gives 29 August, a date that is no
// period start. The lot finds 31 August in the grant marks of the employee, so the 4 units that the 31 August target
// already holds reach the limit, and the old lot carries nothing.
func TestCarryOldAdjustLotAtAMonthEndFindsItsAnniversary(t *testing.T) {
	e := newExpiryEnv(t, 4)
	emp := e.employee()
	mustExec(t, e.pool, `INSERT INTO leave_grant_marks (employee_id, period_start, period_no, period_months, next_due_on, granted_units)
		VALUES ($1, '2027-08-31', 0, 12, '2028-08-31', 0)`, emp)
	first := e.adjustLotFor(emp, 4, "2027-08-31", "2027-09-01")
	old := e.adjustLotAt(emp, 4, "", "2028-02-29", legacyLotDay)
	e.run("2027-09-01")
	if e.sum(first, kindCarry) != -4 {
		t.Fatalf("the first lot carried %d, want -4", e.sum(first, kindCarry))
	}

	e.run("2028-02-29")
	if e.sum(old, kindCarry) != 0 || e.sum(old, kindExpire) != -4 {
		t.Fatalf("old lot carry %d, expire %d; want 0 and -4", e.sum(old, kindCarry), e.sum(old, kindExpire))
	}
	if carry := e.carryLots(emp); len(carry) != 1 || carry[0].PeriodStart != "2027-08-31" || carry[0].Units != 4 {
		t.Fatalf("carry lots = %+v, want one lot of 4 units for the period 2027-08-31", carry)
	}
	e.replayMatchesHead(emp)
}

// s0-F1 (BR5): the same old lot, but the grant job has not written the marks of the employee yet. Three start dates fit
// (29, 30, and 31 August). The job does not guess the first one. It leaves the lot whole, counts it as deferred, and does not
// fail the run. After the mark exists, the next run settles the lot against the real period start.
func TestCarryOldAdjustLotAtAMonthEndWaitsForItsMark(t *testing.T) {
	e := newExpiryEnv(t, 4)
	emp := e.employee()
	first := e.adjustLotFor(emp, 4, "2027-08-31", "2027-09-01")
	old := e.adjustLotAt(emp, 4, "", "2028-02-29", legacyLotDay)
	e.run("2027-09-01")
	if e.sum(first, kindCarry) != -4 {
		t.Fatalf("the first lot carried %d, want -4", e.sum(first, kindCarry))
	}

	res := e.run("2028-02-29")
	if res.Deferred != 1 || res.Failed != 0 {
		t.Fatalf("deferred %d, failed %d; want 1 and 0", res.Deferred, res.Failed)
	}
	if e.left(old) != 4 || e.sum(old, kindCarry) != 0 || e.sum(old, kindExpire) != 0 {
		t.Fatalf("the deferred lot changed: left %d, carry %d, expire %d", e.left(old), e.sum(old, kindCarry), e.sum(old, kindExpire))
	}

	mustExec(t, e.pool, `INSERT INTO leave_grant_marks (employee_id, period_start, period_no, period_months, next_due_on, granted_units)
		VALUES ($1, '2027-08-31', 0, 12, '2028-08-31', 0)`, emp)
	res = e.run("2028-02-29")
	if res.Deferred != 0 || e.sum(old, kindCarry) != 0 || e.sum(old, kindExpire) != -4 {
		t.Fatalf("after the mark: deferred %d, carry %d, expire %d; want 0, 0, -4", res.Deferred, e.sum(old, kindCarry), e.sum(old, kindExpire))
	}
	e.replayMatchesHead(emp)
}

// s2-F1 (BR5, AC32): an old ADJUST lot has no period start. Its target follows the expiry months of the day the lot was
// made (6), not the months in force on its lapse date (3). The January transfer already reached the limit of 4 units, so
// the old lot carries nothing.
func TestCarryOldAdjustLotUsesTheExpiryMonthsOfItsDay(t *testing.T) {
	e := newExpiryEnv(t, 4)
	e.terms = func(_ string, on time.Time) ExpiryTerms {
		terms := ExpiryTerms{CarryOverUnits: 4, PeriodMonths: 12, ExpiryMonths: 6}
		if !on.Equal(day(legacyLotDay)) && !on.Before(day("2027-07-01")) {
			terms.ExpiryMonths = 3
		}
		return terms
	}
	emp := e.employee()
	january := e.adjustLotFor(emp, 4, "2027-01-01", "2027-01-15")
	old := e.adjustLotAt(emp, 4, "", "2027-07-01", legacyLotDay)
	e.run("2027-01-15")
	if e.sum(january, kindCarry) != -4 {
		t.Fatalf("the January lot carried %d, want -4", e.sum(january, kindCarry))
	}

	e.run("2027-07-01")
	if e.sum(old, kindCarry) != 0 || e.sum(old, kindExpire) != -4 {
		t.Fatalf("old lot carry %d, expire %d; want 0 and -4", e.sum(old, kindCarry), e.sum(old, kindExpire))
	}
	if carry := e.carryLots(emp); len(carry) != 1 || carry[0].Units != 4 {
		t.Fatalf("carry lots = %+v, want one lot of 4 units", carry)
	}
	e.replayMatchesHead(emp)
}

// s06-F2 (J02): two lots of one half day each lapse on one date. The job writes one notification for the employee in the
// same run, and a repeat run writes none.
func TestExpiryWritesOneNotificationPerEmployee(t *testing.T) {
	e := newExpiryEnv(t, 0)
	emp := e.employee()
	other := e.employee()
	e.grant(emp, 1, "2027-09-10")
	e.grant(emp, 1, "2027-09-10")
	e.grant(other, 1, "2027-09-10")
	account := func(employee string) string {
		var id string
		if err := e.pool.QueryRow(context.Background(), `SELECT account_id FROM employees WHERE id = $1`, employee).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	notes := func(employee string) int {
		return e.count(`SELECT count(*) FROM notifications WHERE account_id = $1`, account(employee))
	}

	e.run("2027-09-10")
	if notes(emp) != 1 || notes(other) != 0 {
		t.Fatalf("notifications: employee %d, employee with half a day %d; want 1 and 0", notes(emp), notes(other))
	}
	e.run("2027-09-10")
	e.run("2027-09-11")
	if notes(emp) != 1 {
		t.Fatalf("a repeat run wrote a notification: %d", notes(emp))
	}
}

// s06-F3 (BR4, J03): a lot that lags two periods behind makes a carry lot that has lapsed already. One run settles the
// new lot too, and a second run on the same day writes nothing.
func TestExpiryRunSettlesLotsThatTheRunMakes(t *testing.T) {
	e := newExpiryEnv(t, 4)
	emp := e.employee()
	lot, _ := e.grant(emp, 4, "2027-07-01")

	e.run("2028-12-01")
	if e.left(lot) != 0 {
		t.Fatalf("source lot left %d, want 0", e.left(lot))
	}
	if n := e.count(`SELECT count(*) FROM leave_lots l WHERE l.employee_id = $1 AND l.expires_on <= $2::date
		AND (SELECT COALESCE(SUM(balance_units), 0) FROM leave_ledger_entries x WHERE x.lot_id = l.id) > 0`, emp, "2028-12-01"); n != 0 {
		t.Fatalf("%d lapsed lots still hold units after one run", n)
	}
	before := e.entries(emp)
	e.run("2028-12-01")
	if e.entries(emp) != before {
		t.Fatalf("a repeat run wrote rows: %d→%d", before, e.entries(emp))
	}
	e.replayMatchesHead(emp)
}

// s1-F1 (BR5, J03): the first page holds a lot that lapsed in 2022 and a lot that lapsed in 2025. The first lot makes a
// carry lot that lapsed between them, so the keyset after the page never lists it. The run settles it from the queue.
func TestExpiryRunSettlesACarryLotThatSortsBeforeThePageEnd(t *testing.T) {
	e := newExpiryEnv(t, 4)
	emp := e.employee()
	other := e.employee()
	e.terms = func(employeeID string, _ time.Time) ExpiryTerms {
		if employeeID == other {
			return ExpiryTerms{PeriodMonths: 12, ExpiryMonths: 6}
		}
		return ExpiryTerms{CarryOverUnits: 4, PeriodMonths: 12, ExpiryMonths: 6}
	}
	first := e.adjustLotFor(emp, 4, "2021-01-01", "2022-07-01")
	later := e.adjustLot(other, 4, "2025-01-01")

	res := e.run("2028-12-01")
	// The carry lots lapse one after the other, so the chain carries more than the 4 units of the first lot.
	if res.Carried < 8 {
		t.Fatalf("result = %+v, want the carry of the first lot and of the carry lot that it made", res)
	}
	if e.left(first) != 0 || e.left(later) != 0 {
		t.Fatalf("lots left %d and %d, want 0 and 0", e.left(first), e.left(later))
	}
	if n := e.count(`SELECT count(*) FROM leave_lots l WHERE l.employee_id = $1 AND l.expires_on <= $2::date
		AND (SELECT COALESCE(SUM(balance_units), 0) FROM leave_ledger_entries x WHERE x.lot_id = l.id) > 0`, emp, "2028-12-01"); n != 0 {
		t.Fatalf("%d lapsed lots still hold units after one run", n)
	}
	e.replayMatchesHead(emp)
}

// s1-F2 (BR14): the lapse total sums every bucket, so the notification text names no bucket. One day of compensatory
// leave that lapses must not read as annual leave.
func TestExpiryNotificationOfACompensatoryLotNamesNoAnnualLeave(t *testing.T) {
	e := newExpiryEnv(t, 0)
	emp := e.employee()
	ledger := NewLedger(fixedSettings{compDays: 9, terms: AnnualTerms{PeriodMonths: 12, ExpiryMonths: 6}}, func() time.Time { return day("2027-09-01") }, time.UTC)
	ctx := context.Background()
	if err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := ledger.Credit(ctx, tx, timeoffports.CreditInput{
			EmployeeID: emp, RecordID: "s1f2-overtime", Source: refOvertime, Units: 2, ActorAccountID: e.actor,
		})
		return err
	}); err != nil {
		t.Fatalf("credit: %v", err)
	}

	e.run("2027-09-10")
	var message string
	if err := e.pool.QueryRow(ctx, `SELECT n.message FROM notifications n JOIN employees m ON m.account_id = n.account_id WHERE m.id = $1`, emp).Scan(&message); err != nil {
		t.Fatalf("read the notification: %v", err)
	}
	if strings.Contains(message, "tahunan") || !strings.Contains(message, "1 hari") {
		t.Fatalf("message = %q, want a bucket-free text with 1 hari", message)
	}
}
