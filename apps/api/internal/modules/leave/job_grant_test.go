package leave

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
)

// These tests run on the real test Postgres (CI only, plan T35). The clock is fixed, so no test waits for a date.

var jakartaZone = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err)
	}
	return loc
}()

// grantSettings answers the grant terms from a function of the employee and the date.
type grantSettings func(employeeID string, on time.Time) GrantTerms

func (g grantSettings) GrantTerms(_ context.Context, _ store.DBTX, employeeID string, on time.Time) (GrantTerms, error) {
	return g(employeeID, on), nil
}

// grantEnv is a store environment with a grant job whose clock the test sets (01:00 local time of the date).
type grantEnv struct {
	*storeEnv
	terms  grantSettings
	today  string
	reason string
}

func newGrantEnv(t *testing.T) *grantEnv {
	t.Helper()
	g := &grantEnv{storeEnv: newStoreEnv(t)}
	g.terms = func(string, time.Time) GrantTerms {
		return GrantTerms{Units: 24, PeriodMonths: 12, ExpiryMonths: 6, Eligible: true}
	}
	g.setGrantFrom("2026-01-01")
	mustExec(t, g.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('status_change_reason') ON CONFLICT DO NOTHING`)
	mustExec(t, g.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('status_change_reason', 'TEST_REASON', 'TEST_REASON', true, now()) ON CONFLICT (kind, code) DO NOTHING`)
	if err := g.pool.QueryRow(context.Background(),
		`SELECT id FROM reference_list_items WHERE kind = 'status_change_reason' AND code = 'TEST_REASON'`).Scan(&g.reason); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *grantEnv) setGrantFrom(date string) {
	g.t.Helper()
	mustExec(g.t, g.pool, `INSERT INTO leave_cursors (name, grant_from) VALUES ('annual_grant', $1)
		ON CONFLICT (name) DO UPDATE SET grant_from = EXCLUDED.grant_from`, day(date))
}

// employeeJoined makes an ACTIVE employee with a join date.
func (g *grantEnv) employeeJoined(join string) string {
	g.t.Helper()
	id := g.employee()
	mustExec(g.t, g.pool, `UPDATE employees SET join_date = $2 WHERE id = $1`, id, day(join))
	return id
}

func (g *grantEnv) setStatus(employee, status string) {
	g.t.Helper()
	mustExec(g.t, g.pool, `UPDATE employees SET status = $2::employee_status WHERE id = $1`, employee, status)
}

// transition appends one status history row. at is a local time in Asia/Jakarta.
func (g *grantEnv) transition(employee, from, to, at string) {
	g.t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04", at, jakartaZone)
	if err != nil {
		g.t.Fatal(err)
	}
	mustExec(g.t, g.pool, `INSERT INTO employee_status_history (employee_id, from_status, to_status, reason_id, actor_name, created_at)
		VALUES ($1, $2::employee_status, $3::employee_status, $4, 'HR Tester', $5)`, employee, from, to, g.reason, ts)
}

func (g *grantEnv) job() *GrantJob {
	return NewGrantJob(g.pool, g.terms, func() time.Time {
		d, err := time.ParseInLocation("2006-01-02 15:04", g.today+" 01:00", jakartaZone)
		if err != nil {
			g.t.Fatal(err)
		}
		return d
	}, jakartaZone, nil)
}

// run runs the job on a date.
func (g *grantEnv) run(today string) GrantResult {
	g.t.Helper()
	g.today = today
	res, err := g.job().Run(context.Background())
	if err != nil {
		g.t.Fatalf("grant run on %s: %v", today, err)
	}
	return res
}

func (g *grantEnv) count(sql string, args ...any) int {
	g.t.Helper()
	var n int
	if err := g.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		g.t.Fatal(err)
	}
	return n
}

func (g *grantEnv) lots(employee string) int {
	return g.count(`SELECT count(*) FROM leave_lots WHERE employee_id = $1`, employee)
}

func (g *grantEnv) marks(employee string) int {
	return g.count(`SELECT count(*) FROM leave_grant_marks WHERE employee_id = $1`, employee)
}

func (g *grantEnv) zeroMarks(employee string) int {
	return g.count(`SELECT count(*) FROM leave_grant_marks WHERE employee_id = $1 AND period_no > 0 AND granted_units = 0 AND lot_id IS NULL`, employee)
}

type lotRow struct {
	PeriodStart, PeriodEnd, ExpiresOn string
	Units                             int
	PeriodNo                          int
}

func (g *grantEnv) lotRows(employee string) []lotRow {
	g.t.Helper()
	rows, err := g.pool.Query(context.Background(), `SELECT to_char(period_start, 'YYYY-MM-DD'), to_char(period_end, 'YYYY-MM-DD'),
		to_char(expires_on, 'YYYY-MM-DD'), granted_units, period_no FROM leave_lots WHERE employee_id = $1 ORDER BY period_start`, employee)
	if err != nil {
		g.t.Fatal(err)
	}
	defer rows.Close()
	var out []lotRow
	for rows.Next() {
		var r lotRow
		if err := rows.Scan(&r.PeriodStart, &r.PeriodEnd, &r.ExpiresOn, &r.Units, &r.PeriodNo); err != nil {
			g.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// noWrite asserts that a second run on the same date writes nothing for the employee.
func (g *grantEnv) noWrite(employee, today string) {
	g.t.Helper()
	lots, entries, marks := g.lots(employee), g.countEntriesAll(employee), g.marks(employee)
	g.run(today)
	if g.lots(employee) != lots || g.countEntriesAll(employee) != entries || g.marks(employee) != marks {
		g.t.Fatalf("a second run on %s wrote rows: lots %d→%d, entries %d→%d, marks %d→%d", today,
			lots, g.lots(employee), entries, g.countEntriesAll(employee), marks, g.marks(employee))
	}
}

func (g *grantEnv) countEntries(employee, kind string) int {
	return g.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1 AND kind = $2`, employee, kind)
}

func (g *grantEnv) countEntriesAll(employee string) int {
	return g.count(`SELECT count(*) FROM leave_ledger_entries WHERE employee_id = $1`, employee)
}

// AC1: join 2025-03-10, the job runs on 2026-03-10, then one GRANT of 24 units. The lot lapses on 2027-09-10 (the next
// anniversary 2027-03-10 plus 6 months). A second run on the same day writes nothing.
func TestGrantJob_AC1(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2025-03-10")

	g.run("2026-03-10")
	got := g.lotRows(emp)
	want := lotRow{PeriodStart: "2026-03-10", PeriodEnd: "2027-03-09", ExpiresOn: "2027-09-10", Units: 24, PeriodNo: 1}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("lots = %+v, want [%+v]", got, want)
	}
	if n := g.countEntries(emp, "GRANT"); n != 1 {
		t.Fatalf("%d GRANT entries, want 1", n)
	}
	var opKind, refType, refID string
	if err := g.pool.QueryRow(context.Background(),
		`SELECT operation_kind, reference_type, reference_id FROM leave_operations WHERE employee_id = $1`, emp).Scan(&opKind, &refType, &refID); err != nil {
		t.Fatal(err)
	}
	if opKind != "GRANT" || refType != "SYSTEM" || refID != emp+":2026-03-10" {
		t.Fatalf("operation = %s %s %s", opKind, refType, refID)
	}
	heads, err := store.New(g.pool).ListHeads(context.Background(), emp)
	if err != nil || len(heads) != 1 || heads[0].BalanceUnits != 24 || heads[0].HeldUnits != 0 {
		t.Fatalf("heads = %+v, %v", heads, err)
	}
	(&ledgerEnv{storeEnv: g.storeEnv}).headsEqualLedger(emp)
	g.noWrite(emp, "2026-03-10")
}

// AC2: on 2026-03-09 (11 months and 29 days) no grant exists.
func TestGrantJobTooEarly_AC2(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2025-03-10")

	g.run("2026-03-09")
	if n := g.lots(emp); n != 0 {
		t.Fatalf("%d lots on 2026-03-09, want 0", n)
	}
	if n := g.countEntriesAll(emp); n != 0 {
		t.Fatalf("%d entries on 2026-03-09, want 0", n)
	}
	g.noWrite(emp, "2026-03-09")
	// The next day the period is due.
	g.run("2026-03-10")
	if n := g.lots(emp); n != 1 {
		t.Fatalf("%d lots on 2026-03-10, want 1", n)
	}
}

// AC3: an employee type that is not eligible gets a mark and no lot. The period is selected, and a second run writes
// nothing. An eligible colleague on the same day still gets the grant.
func TestGrantJobEligibility_AC3(t *testing.T) {
	g := newGrantEnv(t)
	magang := g.employeeJoined("2025-03-10")
	staff := g.employeeJoined("2025-03-10")
	g.terms = func(employeeID string, _ time.Time) GrantTerms {
		return GrantTerms{Units: 24, PeriodMonths: 12, ExpiryMonths: 6, Eligible: employeeID != magang}
	}

	g.run("2026-03-10")
	if g.lots(magang) != 0 || g.countEntriesAll(magang) != 0 || g.zeroMarks(magang) != 1 {
		t.Fatalf("not eligible: lots %d, entries %d, zero marks %d", g.lots(magang), g.countEntriesAll(magang), g.zeroMarks(magang))
	}
	if g.lots(staff) != 1 {
		t.Fatalf("eligible employee has %d lots, want 1", g.lots(staff))
	}
	g.noWrite(magang, "2026-03-10")
}

// AC29: leave.annual.days is 0 on the anniversary. A mark exists, no lot and no entry exist, and the next run does not
// select the period again (the employee is not due until the next anniversary).
func TestGrantMarks_AC29(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2025-03-10")
	g.terms = func(string, time.Time) GrantTerms {
		return GrantTerms{Units: 0, PeriodMonths: 12, ExpiryMonths: 6, Eligible: true}
	}

	g.run("2026-03-10")
	if g.lots(emp) != 0 || g.countEntriesAll(emp) != 0 || g.zeroMarks(emp) != 1 {
		t.Fatalf("zero grant: lots %d, entries %d, zero marks %d", g.lots(emp), g.countEntriesAll(emp), g.zeroMarks(emp))
	}
	due, err := store.New(g.pool).DueAnniversaries(context.Background(), store.DueAnniversariesParams{
		After: "", Today: dateValue(day("2026-03-10")), Take: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 0 {
		t.Fatalf("the settled period is selected again: %v", due)
	}
	g.noWrite(emp, "2026-03-10")
	// A later Settings change to 12 days grants on the next anniversary.
	g.terms = func(string, time.Time) GrantTerms {
		return GrantTerms{Units: 24, PeriodMonths: 12, ExpiryMonths: 6, Eligible: true}
	}
	g.run("2027-03-10")
	if g.lots(emp) != 1 {
		t.Fatalf("%d lots after the next anniversary, want 1", g.lots(emp))
	}
}

// AC31: join 2026-01-01, a length of 6 months, and a change to 12 months on 2026-09-01. Grants fall on 2026-07-01,
// 2027-01-01, and 2028-01-01: three grants, none skipped, none doubled. A second run on each date writes nothing.
func TestGrantPeriodChange_AC31(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2026-01-01")
	g.terms = func(_ string, on time.Time) GrantTerms {
		months := int32(6)
		if !on.Before(day("2026-09-01")) {
			months = 12
		}
		return GrantTerms{Units: 24, PeriodMonths: months, ExpiryMonths: 6, Eligible: true}
	}

	// s12-F1: right after each run, the lots and GRANT entries that must exist by that date exist, so a job that skips July
	// and makes two lots in January fails at the first run.
	wantStarts := map[string][]string{
		"2026-07-01": {"2026-07-01"},
		"2027-01-01": {"2026-07-01", "2027-01-01"},
		"2028-01-01": {"2026-07-01", "2027-01-01", "2028-01-01"},
	}
	for _, date := range []string{"2026-07-01", "2027-01-01", "2028-01-01"} {
		g.run(date)
		var got []string
		for _, r := range g.lotRows(emp) {
			got = append(got, r.PeriodStart)
		}
		if !slices.Equal(got, wantStarts[date]) || g.countEntries(emp, "GRANT") != len(wantStarts[date]) {
			t.Fatalf("after the run of %s: lot starts %v, GRANT entries %d; want %v", date, got, g.countEntries(emp, "GRANT"), wantStarts[date])
		}
		g.noWrite(emp, date)
	}
	var starts []string
	for _, r := range g.lotRows(emp) {
		starts = append(starts, r.PeriodStart)
	}
	if len(starts) != 3 || starts[0] != "2026-07-01" || starts[1] != "2027-01-01" || starts[2] != "2028-01-01" {
		t.Fatalf("grant starts = %v", starts)
	}
	rows := g.lotRows(emp)
	if rows[0].PeriodEnd != "2026-12-31" || rows[1].PeriodEnd != "2027-12-31" {
		t.Fatalf("period ends = %s, %s", rows[0].PeriodEnd, rows[1].PeriodEnd)
	}
}

// The job catches up a missed day: the employee is settled from its own next_due_on, so a run two days late grants the
// period that fell due. The go-live date holds back the anniversaries before it.
func TestGrantCatchUpAndGoLive(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2023-03-10")
	g.setGrantFrom("2026-01-01")

	g.run("2026-03-12")
	rows := g.lotRows(emp)
	if len(rows) != 1 || rows[0].PeriodStart != "2026-03-10" {
		t.Fatalf("lots = %+v, want one grant for 2026-03-10", rows)
	}
	// The anniversaries of 2024 and 2025 are before grant_from: marks without a grant (the opening balance comes from
	// the adjustment upload).
	if n := g.zeroMarks(emp); n != 2 {
		t.Fatalf("%d zero marks, want 2", n)
	}
}

// AC35 case A: active on the grant date 10 March, inactive on 11 March, active again on 12 March, the job delayed to
// 12 March. The 10 March period is granted.
func TestGrantInactiveSkip_AC35(t *testing.T) {
	t.Run("A active on the due date before reactivation", func(t *testing.T) {
		g := newGrantEnv(t)
		emp := g.employeeJoined("2025-03-10")
		// s12-F2: every transition is recorded before the job run (the job runs at 01:00), and employees.status follows the
		// history at each run.
		g.transition(emp, "ACTIVE", "SUSPENDED", "2026-03-11 00:30")
		g.transition(emp, "SUSPENDED", "ACTIVE", "2026-03-12 00:30")

		g.run("2026-03-12")
		rows := g.lotRows(emp)
		if len(rows) != 1 || rows[0].PeriodStart != "2026-03-10" || g.zeroMarks(emp) != 0 {
			t.Fatalf("lots = %+v, zero marks %d", rows, g.zeroMarks(emp))
		}
		g.noWrite(emp, "2026-03-12")
	})

	t.Run("B inactive on the due date, active again later", func(t *testing.T) {
		g := newGrantEnv(t)
		emp := g.employeeJoined("2025-03-10")
		g.setStatus(emp, "SUSPENDED")
		g.transition(emp, "ACTIVE", "SUSPENDED", "2026-03-01 00:30")

		// Before reactivation the job selects nothing: no mark, no lot.
		g.run("2026-03-15")
		if g.marks(emp) != 0 || g.lots(emp) != 0 {
			t.Fatalf("inactive employee: marks %d, lots %d", g.marks(emp), g.lots(emp))
		}
		// The reactivation is recorded before the run of 20 March (01:00). The 10 March period is a skip mark: no lot, no entry.
		g.transition(emp, "SUSPENDED", "ACTIVE", "2026-03-20 00:30")
		g.setStatus(emp, "ACTIVE")
		g.run("2026-03-20")
		if g.lots(emp) != 0 || g.countEntriesAll(emp) != 0 || g.zeroMarks(emp) != 1 {
			t.Fatalf("skip: lots %d, entries %d, zero marks %d", g.lots(emp), g.countEntriesAll(emp), g.zeroMarks(emp))
		}
		g.noWrite(emp, "2026-03-20")
		// The next grant falls on its own date.
		g.run("2027-03-10")
		rows := g.lotRows(emp)
		if len(rows) != 1 || rows[0].PeriodStart != "2027-03-10" {
			t.Fatalf("lots = %+v, want one grant for 2027-03-10", rows)
		}
	})

	t.Run("C the job missed the due date, inactive in between", func(t *testing.T) {
		g := newGrantEnv(t)
		emp := g.employeeJoined("2025-03-10")
		g.transition(emp, "ACTIVE", "SUSPENDED", "2026-03-11 00:30")

		// The run of 11 March skips the employee (not active now) and writes nothing.
		g.setStatus(emp, "SUSPENDED")
		g.run("2026-03-11")
		if g.marks(emp) != 0 || g.lots(emp) != 0 {
			t.Fatalf("run of 11 March: marks %d, lots %d", g.marks(emp), g.lots(emp))
		}
		// The run of 12 March writes exactly one grant, for 10 March.
		g.transition(emp, "SUSPENDED", "ACTIVE", "2026-03-12 00:30")
		g.setStatus(emp, "ACTIVE")
		g.run("2026-03-12")
		rows := g.lotRows(emp)
		if len(rows) != 1 || rows[0].PeriodStart != "2026-03-10" || g.countEntries(emp, "GRANT") != 1 {
			t.Fatalf("lots = %+v", rows)
		}
		g.noWrite(emp, "2026-03-12")
	})
}

// s10-F2 (BR3): the batch selected an active employee, but the employee was deactivated before the settle transaction. The
// transaction reads the status again under the lock and writes no mark and no lot.
func TestGrantSettleSkipsEmployeeDeactivatedAfterSelection(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2025-03-10")
	g.setStatus(emp, "SUSPENDED")
	g.today = "2026-03-10"

	out, err := g.job().settleEmployee(context.Background(), emp, day("2026-01-01"), day("2026-03-10"))
	if err != nil {
		t.Fatal(err)
	}
	if out != (settled{}) || g.marks(emp) != 0 || g.lots(emp) != 0 || g.countEntriesAll(emp) != 0 {
		t.Fatalf("an inactive employee: settled %+v, marks %d, lots %d, entries %d; want nothing", out, g.marks(emp), g.lots(emp), g.countEntriesAll(emp))
	}
}

// s10-F1 (J03): a unique violation is a race only when the due period is settled. With no mark the job reports a failure,
// so River tries again.
func TestGrantRaceNeedsASettledPeriod(t *testing.T) {
	g := newGrantEnv(t)
	emp := g.employeeJoined("2025-03-10")
	g.today = "2026-03-10"
	job := g.job()
	ctx := context.Background()

	if job.settledAfterRace(ctx, emp, day("2026-03-10")) {
		t.Fatal("an employee with no mark counts as settled")
	}
	g.run("2026-03-10")
	if !job.settledAfterRace(ctx, emp, day("2026-03-10")) {
		t.Fatal("an employee whose due period has a mark does not count as settled")
	}
	if job.settledAfterRace(ctx, emp, day("2027-03-10")) {
		t.Fatal("an employee with a period due on the date counts as settled")
	}
}

// AB9: two workers run on the same day. Each employee gets one grant per period. The unique keys and the re-check under
// the employee lock make the second worker write nothing.
func TestGrantTwoWorkers_AB9(t *testing.T) {
	g := newGrantEnv(t)
	var employees []string
	for i := 0; i < 6; i++ {
		employees = append(employees, g.employeeJoined("2025-03-10"))
	}
	g.today = "2026-03-10"

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := g.job().Run(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a worker failed: %v", err)
		}
	}
	for _, emp := range employees {
		if g.lots(emp) != 1 || g.countEntries(emp, "GRANT") != 1 || g.marks(emp) != 2 {
			t.Fatalf("employee %s: lots %d, GRANT entries %d, marks %d", emp, g.lots(emp), g.countEntries(emp, "GRANT"), g.marks(emp))
		}
		(&ledgerEnv{storeEnv: g.storeEnv}).headsEqualLedger(emp)
	}
}
