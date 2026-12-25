package leave

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
)

const goodReason = "Koreksi saldo awal"

// adjust runs one adjustment in its own transaction. The actor is the shared actor account of the environment.
func (l *ledgerEnv) adjust(employee, bucket string, units int32, reason, key string) (AdjustResult, error) {
	return l.adjustAs(l.actor, employee, bucket, units, reason, key)
}

func (l *ledgerEnv) adjustAs(actor, employee, bucket string, units int32, reason, key string) (AdjustResult, error) {
	var out AdjustResult
	err := l.inTx(func(tx pgx.Tx) (err error) {
		out, err = l.ledger.Adjust(context.Background(), tx, AdjustInput{
			EmployeeID: employee, ActorAccountID: actor, Bucket: bucket, Units: units, Reason: reason, Key: AdjustKey(actor, key),
		})
		return err
	})
	return out, err
}

func (l *ledgerEnv) accountOf(employee string) string {
	l.t.Helper()
	var account string
	if err := l.pool.QueryRow(context.Background(), `SELECT account_id FROM employees WHERE id = $1`, employee).Scan(&account); err != nil {
		l.t.Fatal(err)
	}
	return account
}

func (l *ledgerEnv) counter(actor, on string) (count int, alerted bool) {
	l.t.Helper()
	if err := l.pool.QueryRow(context.Background(),
		`SELECT count, alerted_at IS NOT NULL FROM leave_adjust_counters WHERE actor_account_id = $1 AND day = $2`,
		actor, day(on)).Scan(&count, &alerted); err != nil {
		l.t.Fatal(err)
	}
	return count, alerted
}

// unitsByLot sums the balance units of the entries of one kind of one employee per lot.
func (l *ledgerEnv) unitsByLot(employee, kind string) map[string]int32 {
	l.t.Helper()
	rows, err := l.pool.Query(context.Background(),
		`SELECT lot_id, SUM(balance_units)::int FROM leave_ledger_entries WHERE employee_id = $1 AND kind = $2 GROUP BY lot_id`, employee, kind)
	if err != nil {
		l.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int32{}
	for rows.Next() {
		var lot string
		var units int32
		if err := rows.Scan(&lot, &units); err != nil {
			l.t.Fatal(err)
		}
		out[lot] = units
	}
	if err := rows.Err(); err != nil {
		l.t.Fatal(err)
	}
	return out
}

// AC34: lot A (expires first) has 4 units and all are held, lot B has 4 free units. An adjustment of -4 takes the
// 4 units from B and leaves A alone. An adjustment of -5 gives 422.
func TestLeaveAdjustFreeUnits_AC34(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	lotA, _ := l.grant(emp, 4, "2026-12-31")
	lotB, _ := l.grant(emp, 4, "2027-12-31")
	if _, err := l.hold(emp, "req-1", 4, "2026-06-01"); err != nil {
		t.Fatal(err)
	}

	res, err := l.adjust(emp, "ANNUAL", -4, goodReason, "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Kind != "ADJUST" || res.Entries[0].Units != -4 {
		t.Fatalf("entries = %+v, want one ADJUST of -4", res.Entries)
	}
	lots, err := loadOpenLots(context.Background(), l.pool, emp, "ANNUAL")
	if err != nil {
		t.Fatal(err)
	}
	// s21-F1: lot A must be in the open lots with 4 left and 4 held, and lot B must be gone. The ADJUST entry names lot B.
	sawA := false
	for _, lot := range lots {
		switch lot.ID {
		case lotA:
			sawA = true
			if lot.UnitsLeft != 4 || lot.HeldInLot != 4 {
				t.Fatalf("lot A = %+v, want 4 left and 4 held", lot)
			}
		case lotB:
			t.Fatalf("lot B has units left: %+v", lot)
		}
	}
	if !sawA {
		t.Fatalf("lot A is not in the open lots: %+v", lots)
	}
	if got := l.unitsByLot(emp, "ADJUST"); len(got) != 1 || got[lotB] != -4 {
		t.Fatalf("ADJUST units by lot = %v, want -4 on lot B only", got)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 4 || b.Held != 4 || b.Available != 0 {
		t.Fatalf("balance = %+v", b)
	}
	l.headsEqualLedger(emp)

	// The request that holds lot A is approved: the USE entries take the 4 units from lot A, as the hold chose.
	if _, err := l.use("req-1", "2026-06-02", "2026-06-03"); err != nil {
		t.Fatal(err)
	}
	if got := l.unitsByLot(emp, "USE"); len(got) != 1 || got[lotA] != -4 {
		t.Fatalf("USE units by lot = %v, want -4 on lot A only", got)
	}
	l.headsEqualLedger(emp)

	other := l.employee()
	l.grant(other, 4, "2026-12-31")
	l.grant(other, 4, "2027-12-31")
	if _, err := l.hold(other, "req-2", 4, "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	_, err = l.adjust(other, "ANNUAL", -5, goodReason, "k-2")
	wantAppError(t, err, 422, "INSUFFICIENT_BALANCE")
	if n := l.countEntries(other, "ADJUST"); n != 0 {
		t.Fatalf("%d ADJUST entries after a refusal", n)
	}
}

// AC18: a balance of 4 and an adjustment of -6 gives 422 with no entry. An adjustment of -4 gives balance 0.
func TestLeaveAdjustInsufficient_AC18(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2027-12-31")

	_, err := l.adjust(emp, "ANNUAL", -6, goodReason, "k-1")
	wantAppError(t, err, 422, "INSUFFICIENT_BALANCE")
	if n := l.countEntries(emp, "ADJUST"); n != 0 {
		t.Fatalf("%d ADJUST entries after a refusal", n)
	}
	if c, _ := l.counterOrZero(l.actor, "2026-06-01"); c != 0 {
		t.Fatalf("a refused adjustment moved the counter to %d", c)
	}

	if _, err := l.adjust(emp, "ANNUAL", -4, goodReason, "k-2"); err != nil {
		t.Fatal(err)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 0 {
		t.Fatalf("balance = %+v, want 0", b)
	}
	l.headsEqualLedger(emp)
}

func (l *ledgerEnv) counterOrZero(actor, on string) (int, bool) {
	l.t.Helper()
	var n int
	if err := l.pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(count), 0) FROM leave_adjust_counters WHERE actor_account_id = $1 AND day = $2`, actor, day(on)).Scan(&n); err != nil {
		l.t.Fatal(err)
	}
	return n, n > 0
}

// The same key and body replay the first entries with no second lot. The same key with another body gives 409.
func TestLeaveAdjustIdempotency(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()

	first, err := l.adjust(emp, "ANNUAL", 6, goodReason, "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if first.Replayed || len(first.Entries) != 1 || first.Entries[0].Units != 6 {
		t.Fatalf("first = %+v", first)
	}
	second, err := l.adjust(emp, "ANNUAL", 6, goodReason, "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if !second.Replayed || second.AlertRaised || len(second.Entries) != 1 || second.Entries[0].ID != first.Entries[0].ID {
		t.Fatalf("replay = %+v, first = %+v", second, first)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 6 {
		t.Fatalf("balance = %+v, want 6", b)
	}
	if c, _ := l.counter(l.actor, "2026-06-01"); c != 1 {
		t.Fatalf("counter = %d after a replay, want 1", c)
	}

	for name, call := range map[string]func() (AdjustResult, error){
		"units":    func() (AdjustResult, error) { return l.adjust(emp, "ANNUAL", 8, goodReason, "k-1") },
		"reason":   func() (AdjustResult, error) { return l.adjust(emp, "ANNUAL", 6, "Alasan lain sama sekali", "k-1") },
		"bucket":   func() (AdjustResult, error) { return l.adjust(emp, "COMPENSATORY", 6, goodReason, "k-1") },
		"employee": func() (AdjustResult, error) { return l.adjust(l.employee(), "ANNUAL", 6, goodReason, "k-1") },
	} {
		if _, err := call(); err == nil {
			t.Fatalf("%s: a changed body with the same key was accepted", name)
		} else {
			wantAppError(t, err, 409, "IDEMPOTENCY_CONFLICT")
		}
	}
	l.headsEqualLedger(emp)
}

// AC19: HR cannot adjust the balance of the own account. Another actor can.
func TestLeaveAdjustSelf403_AC19(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2027-12-31")

	_, err := l.adjustAs(l.accountOf(emp), emp, "ANNUAL", 2, goodReason, "k-1")
	wantAppError(t, err, 403, "SELF_ADJUST")
	if n := l.countEntries(emp, "ADJUST"); n != 0 {
		t.Fatalf("%d ADJUST entries after a refusal", n)
	}
	if _, err := l.adjust(emp, "ANNUAL", 2, goodReason, "k-2"); err != nil {
		t.Fatal(err)
	}
}

// AB10: the reason has 10 to 1,000 characters. No entry is written for a bad reason.
func TestLeaveAdjustReasonRequired(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	for name, reason := range map[string]string{
		"empty": "", "spaces": strings.Repeat(" ", 20), "five": "Salah", "nine": "123456789", "too long": strings.Repeat("a", 1001),
	} {
		_, err := l.adjust(emp, "ANNUAL", 2, reason, "k-"+name)
		wantAppError(t, err, 422, "INVALID_REASON")
	}
	if n := l.countEntries(emp, "ADJUST"); n != 0 {
		t.Fatalf("%d ADJUST entries after refusals", n)
	}
	for name, reason := range map[string]string{"ten": "1234567890", "limit": strings.Repeat("a", 1000), "script": "<script>x</script>"} {
		if _, err := l.adjust(emp, "ANNUAL", 2, reason, "ok-"+name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var stored string
	if err := l.pool.QueryRow(context.Background(),
		`SELECT reason FROM leave_ledger_entries WHERE employee_id = $1 AND reason LIKE '<script>%'`, emp).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "<script>x</script>" {
		t.Fatalf("stored reason = %q", stored)
	}
}

// AC27: two transactions of one actor at count 19 both apply, and exactly one raises the alert (D03).
func TestLeaveAdjustCounterConcurrent_AC27(t *testing.T) {
	l := newLedgerEnv(t)
	a, b := l.employee(), l.employee()
	mustExec(t, l.pool, `INSERT INTO leave_adjust_counters (actor_account_id, day, count) VALUES ($1, $2, 19)`, l.actor, day("2026-06-01"))

	results := make(chan AdjustResult, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i, emp := range []string{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := l.adjust(emp, "ANNUAL", 2, goodReason, "k-"+string(rune('a'+i)))
			results <- res
			errs <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	alerts := 0
	for res := range results {
		if len(res.Entries) != 1 {
			t.Fatalf("entries = %+v", res.Entries)
		}
		if res.AlertRaised {
			alerts++
		}
	}
	if alerts != 1 {
		t.Fatalf("%d alerts, want exactly 1", alerts)
	}
	if c, alerted := l.counter(l.actor, "2026-06-01"); c != 21 || !alerted {
		t.Fatalf("counter = %d, alerted = %v, want 21 and true", c, alerted)
	}
	l.headsEqualLedger(a)
	l.headsEqualLedger(b)
}

// One adjustment over two lots writes two entries and counts once (README:152).
func TestLeaveAdjustCounterTwoLots(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	l.grant(emp, 4, "2026-12-31")
	l.grant(emp, 4, "2027-12-31")

	res, err := l.adjust(emp, "ANNUAL", -6, goodReason, "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Entries[0].Units+res.Entries[1].Units != -6 {
		t.Fatalf("entries = %+v, want two entries that sum to -6", res.Entries)
	}
	if c, alerted := l.counter(l.actor, "2026-06-01"); c != 1 || alerted {
		t.Fatalf("counter = %d, alerted = %v, want 1 and false", c, alerted)
	}
	if b := l.balance(emp, "ANNUAL", "2026-06-01"); b.Balance != 2 {
		t.Fatalf("balance = %+v, want 2", b)
	}
	l.headsEqualLedger(emp)
}

// A positive adjustment makes a lot with source ADJUST. The annual lot lapses on the next anniversary plus the expiry
// months (data rule 4). The employee joined on 2026-01-01, so the first period starts on 2027-01-01.
func TestLeaveAdjustPositiveLots(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	if _, err := l.adjust(emp, "ANNUAL", 6, goodReason, "k-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.adjust(emp, "COMPENSATORY", 2, goodReason, "k-2"); err != nil {
		t.Fatal(err)
	}
	rows, err := l.pool.Query(context.Background(),
		`SELECT bucket, source, granted_units, expires_on FROM leave_lots WHERE employee_id = $1 ORDER BY bucket`, emp)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := map[string]struct {
		units   int32
		expires time.Time
	}{"ANNUAL": {6, day("2027-07-01")}, "COMPENSATORY": {2, day("2026-08-30")}}
	seen := 0
	for rows.Next() {
		var bucket, source string
		var units int32
		var expires time.Time
		if err := rows.Scan(&bucket, &source, &units, &expires); err != nil {
			t.Fatal(err)
		}
		w := want[bucket]
		if source != "ADJUST" || units != w.units || !expires.Equal(w.expires) {
			t.Fatalf("%s lot = %s %d %s, want %d %s", bucket, source, units, expires.Format(time.DateOnly), w.units, w.expires.Format(time.DateOnly))
		}
		seen++
	}
	if seen != 2 {
		t.Fatalf("%d lots, want 2", seen)
	}
	l.headsEqualLedger(emp)
}

// A missing employee is 404. The inputs are checked before any write.
func TestLeaveAdjustRefusals(t *testing.T) {
	l := newLedgerEnv(t)
	_, err := l.adjust("no-such-employee", "ANNUAL", 2, goodReason, "k-1")
	wantAppError(t, err, 404, "EMPLOYEE_NOT_FOUND")

	emp := l.employee()
	mustExec(t, l.pool, `UPDATE employees SET status = 'INACTIVE'::employee_status WHERE id = $1`, emp)
	_, err = l.adjust(emp, "ANNUAL", 2, goodReason, "k-2")
	wantAppError(t, err, 422, "EMPLOYEE_INACTIVE")

	active := l.employee()
	for name, c := range map[string]struct {
		bucket string
		units  int32
		key    string
	}{
		"zero units": {"ANNUAL", 0, "k-3"}, "bad bucket": {"OTHER", 2, "k-4"}, "too many": {"ANNUAL", maxAdjustUnits + 1, "k-5"},
		"too few": {"ANNUAL", -maxAdjustUnits - 1, "k-6"}, "no key": {"ANNUAL", 2, ""},
	} {
		_, err := l.ledger.Adjust(context.Background(), l.pool, AdjustInput{
			EmployeeID: active, ActorAccountID: l.actor, Bucket: c.bucket, Units: c.units, Reason: goodReason, Key: c.key,
		})
		if err == nil {
			t.Fatalf("%s: accepted", name)
		}
		wantAppError(t, err, 422, "INVALID_ADJUSTMENT")
	}
	if _, err := l.ledger.Adjust(context.Background(), l.pool, AdjustInput{
		EmployeeID: active, Bucket: "ANNUAL", Units: 2, Reason: goodReason, Key: "k-7",
	}); err == nil || !strings.Contains(err.Error(), "actor") {
		t.Fatalf("an adjustment with no actor: %v", err)
	}
}

// The pure rule of the next anniversary: the first anchor date plus a whole number of periods that is after today.
func TestLeaveAdjustNextPeriodStart(t *testing.T) {
	cases := []struct {
		name          string
		anchor, today string
		months        int
		want          string
		wantErr       bool
	}{
		{"anchor in the future", "2027-01-01", "2026-06-01", 12, "2027-01-01", false},
		{"anchor is today", "2026-06-01", "2026-06-01", 12, "2027-06-01", false},
		{"two periods behind", "2024-03-10", "2026-06-01", 12, "2027-03-10", false},
		{"six month period", "2026-01-01", "2026-06-01", 6, "2026-07-01", false},
		{"zero months", "2026-01-01", "2026-06-01", 0, "", true},
	}
	for _, c := range cases {
		got, err := nextPeriodStart(day(c.anchor), day(c.today), func(time.Time) (int, error) { return c.months, nil })
		if c.wantErr {
			if err == nil {
				t.Fatalf("%s: no error", c.name)
			}
			continue
		}
		if err != nil || !got.Equal(day(c.want)) {
			t.Fatalf("%s: got %s, %v, want %s", c.name, got.Format(time.DateOnly), err, c.want)
		}
	}
}

// Each period reads its own length on its start date (AC31, s20-F1): the period that starts 1 July is six months long
// even when the length changed to twelve months on 1 September and the job has not settled it yet.
func TestLeaveAdjustNextPeriodStartLengthChange(t *testing.T) {
	changeOn := day("2026-09-01")
	monthsAt := func(on time.Time) (int, error) {
		if on.Before(changeOn) {
			return 6, nil
		}
		return 12, nil
	}
	got, err := nextPeriodStart(day("2026-07-01"), day("2026-09-02"), monthsAt)
	if err != nil || !got.Equal(day("2027-01-01")) {
		t.Fatalf("got %s, %v, want 2027-01-01", got.Format(time.DateOnly), err)
	}
	// The period that starts 1 January 2027 is twelve months long.
	got, err = nextPeriodStart(day("2026-07-01"), day("2027-01-02"), monthsAt)
	if err != nil || !got.Equal(day("2028-01-01")) {
		t.Fatalf("second period: got %s, %v, want 2028-01-01", got.Format(time.DateOnly), err)
	}
	if _, err := nextPeriodStart(day("2026-07-01"), day("2026-09-02"), func(time.Time) (int, error) { return 0, nil }); err == nil {
		t.Fatal("a period of zero months gave no error")
	}
}

// periodMonthsOn gives the value of the last change on or before the date, and fails before the first change.
func TestPeriodMonthsOn(t *testing.T) {
	history := []PeriodMonthsChange{{From: day("2020-01-01"), Months: 12}, {From: day("2026-09-01"), Months: 6}}
	for on, want := range map[string]int{"2020-01-01": 12, "2026-08-31": 12, "2026-09-01": 6, "2030-01-01": 6} {
		if got, err := periodMonthsOn(history, day(on)); err != nil || got != want {
			t.Fatalf("on %s: got %d, %v, want %d", on, got, err, want)
		}
	}
	if _, err := periodMonthsOn(history, day("2019-12-31")); err == nil {
		t.Fatal("a date before the first change gave no error")
	}
}

// readCountingSettings counts the period reads of a positive annual adjustment.
type readCountingSettings struct {
	fixedSettings
	terms, history int
}

func (r *readCountingSettings) AnnualTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (AnnualTerms, error) {
	r.terms++
	return r.fixedSettings.AnnualTerms(ctx, d, employeeID, on)
}

func (r *readCountingSettings) PeriodMonthsHistory(ctx context.Context, d store.DBTX, employeeID string, from, to time.Time) ([]PeriodMonthsChange, error) {
	r.history++
	return r.fixedSettings.PeriodMonthsHistory(ctx, d, employeeID, from, to)
}

// s7-F1 (D09): an employee with no grant mark who joined 20 years ago has 240 one-month periods before today. The
// adjustment reads the Settings history once, and the number of reads does not grow with the periods.
func TestLeaveAdjustReadsThePeriodHistoryOnce(t *testing.T) {
	l := newLedgerEnv(t)
	emp := l.employee()
	mustExec(t, l.pool, `UPDATE employees SET join_date = '2006-01-01' WHERE id = $1`, emp)
	settings := &readCountingSettings{fixedSettings: fixedSettings{terms: AnnualTerms{PeriodMonths: 1, ExpiryMonths: 6}}}
	l.ledger = NewLedger(settings, func() time.Time { return l.now }, time.UTC)

	if _, err := l.adjust(emp, bucketAnnual, 2, goodReason, adjustKey1); err != nil {
		t.Fatalf("adjust: %v", err)
	}
	if settings.history != 1 || settings.terms != 1 {
		t.Fatalf("reads: history %d, terms %d; want 1 and 1", settings.history, settings.terms)
	}
	var periodStart, expiresOn string
	if err := l.pool.QueryRow(context.Background(), `SELECT to_char(period_start, 'YYYY-MM-DD'), to_char(expires_on, 'YYYY-MM-DD')
		FROM leave_lots WHERE employee_id = $1 AND source = 'ADJUST'`, emp).Scan(&periodStart, &expiresOn); err != nil {
		t.Fatal(err)
	}
	if periodStart != "2026-07-01" || expiresOn != "2027-01-01" {
		t.Fatalf("lot dates = %s, %s; want 2026-07-01 and 2027-01-01", periodStart, expiresOn)
	}
}

// The hash covers the employee, the bucket, the units, and the reason, and cannot collide on a moved separator.
func TestLeaveAdjustHash(t *testing.T) {
	base := adjustHash("e1", "ANNUAL", 2, "reason text")
	if string(base) != string(adjustHash("e1", "ANNUAL", 2, "reason text")) {
		t.Fatal("the hash is not stable")
	}
	for name, other := range map[string][]byte{
		"employee": adjustHash("e2", "ANNUAL", 2, "reason text"),
		"bucket":   adjustHash("e1", "COMPENSATORY", 2, "reason text"),
		"units":    adjustHash("e1", "ANNUAL", 3, "reason text"),
		"reason":   adjustHash("e1", "ANNUAL", 2, "reason texu"),
		"moved":    adjustHash("e1A", "NNUAL", 2, "reason text"),
	} {
		if string(base) == string(other) {
			t.Fatalf("the hash ignores the %s", name)
		}
	}
}

// The reason is trimmed and counted in characters, not bytes.
func TestLeaveAdjustCheckReason(t *testing.T) {
	if got, err := checkAdjustReason("  " + strings.Repeat("é", 10) + "  "); err != nil || got != strings.Repeat("é", 10) {
		t.Fatalf("ten two-byte characters: %q, %v", got, err)
	}
	if _, err := checkAdjustReason(strings.Repeat("é", 1001)); err == nil {
		t.Fatal("1001 characters were accepted")
	}
	if _, err := checkAdjustReason("123456789"); err == nil {
		t.Fatal("nine characters were accepted")
	}
	// s22-F1: characters, not bytes. Nine two-byte characters are 18 bytes and still too short. 1,000 two-byte
	// characters are 2,000 bytes and still allowed.
	if _, err := checkAdjustReason(strings.Repeat("é", 9)); err == nil {
		t.Fatal("nine two-byte characters were accepted")
	}
	if got, err := checkAdjustReason(strings.Repeat("é", 1000)); err != nil || got != strings.Repeat("é", 1000) {
		t.Fatalf("1,000 two-byte characters: %d bytes, %v", len(got), err)
	}
}
