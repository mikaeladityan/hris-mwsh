package organization_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
)

// contractTypeRow inserts a contract type of the category and returns its id.
func (e *env) contractTypeRow(name, category string, months *int) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO contract_types (name, category, default_months, updated_at)
		VALUES ($1, $2, $3, now()) RETURNING id`, name, category, months)
}

// contractIn is a contract add with a fresh key and number.
func contractIn(typeID, start string, last *string) organization.ContractInput {
	in := organization.ContractInput{
		IdempotencyKey: newKey(), ContractTypeID: typeID, ContractNumber: "C-" + newKey()[30:], StartDate: date(start),
	}
	if last != nil {
		in.LastDay = ptr(date(*last))
	}
	return in
}

func (e *env) mustAddContract(emp string, in organization.ContractInput) string {
	e.t.Helper()
	out, err := e.svc.AddContract(e.hr(), emp, in)
	if err != nil {
		e.t.Fatalf("add contract %+v: %v", in, err)
	}
	return out.Id
}

func (e *env) liveContracts(emp string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM employee_contracts WHERE employee_id = $1 AND cancelled_at IS NULL`, emp)
}

// lastDayOf returns the last day included of the row, or "open".
func (e *env) lastDayOf(id string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT COALESCE((upper(period) - 1)::text, 'open') FROM employee_contracts WHERE id = $1`, id)
}

// O-AC24 (BR17): C1 runs 2026-01-01 to 2026-12-31. C2 from 2026-12-01 overlaps it and answers 409. C2 from
// 2027-01-01 is accepted. The day after the last day of C1 is free.
func TestO_AC24_AContractThatOverlapsALiveContractAnswers409(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	e.mustAddContract(emp, contractIn(fixed, "2026-01-01", ptr("2026-12-31")))

	_, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2026-12-01", ptr("2027-06-30")))
	wantApp(t, err, http.StatusConflict, "CONTRACT_OVERLAP")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts after the 409 = %d, want 1", n)
	}

	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2027-01-01", ptr("2027-06-30"))); err != nil {
		t.Fatalf("C2 from 2027-01-01: %v", err)
	}
	if n := e.liveContracts(emp); n != 2 {
		t.Fatalf("live contracts = %d, want 2", n)
	}
}

// O-AC25 (BR17): a FIXED_TERM contract with no end date answers 422. A PERMANENT contract with an end date answers 422.
func TestO_AC25_TheEndDateRuleOfTheCategoryAnswers422(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	permanent := e.contractTypeRow("PKWTT", "PERMANENT", nil)

	_, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2026-01-01", nil))
	wantApp(t, err, http.StatusUnprocessableEntity, "END_DATE_RULE")
	_, err = e.svc.AddContract(e.hr(), emp, contractIn(permanent, "2026-01-01", ptr("2026-12-31")))
	wantApp(t, err, http.StatusUnprocessableEntity, "END_DATE_RULE")
	_, err = e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2026-03-01", ptr("2026-02-28")))
	wantApp(t, err, http.StatusUnprocessableEntity, "END_DATE_RULE")
	if n := e.liveContracts(emp); n != 0 {
		t.Fatalf("rows after three refusals = %d, want 0", n)
	}
}

// O-AC25 and O-AC26 (BR18): a FIXED_TERM type with default_months fills the end date when the body has none.
// 12 months from 2026-01-01 end on 2026-12-31. A date in the body wins.
func TestO_AC26_TheDefaultMonthsOfTheTypeFillTheEndDate(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT 12", "FIXED_TERM", ptr(12))

	id := e.mustAddContract(emp, contractIn(fixed, "2026-01-01", nil))
	if got := e.lastDayOf(id); got != "2026-12-31" {
		t.Fatalf("last day = %s, want 2026-12-31", got)
	}
	id2 := e.mustAddContract(emp, contractIn(fixed, "2027-01-01", ptr("2027-03-31")))
	if got := e.lastDayOf(id2); got != "2027-03-31" {
		t.Fatalf("last day with a date in the body = %s, want 2027-03-31", got)
	}
}

// wideEnv has a backdate limit of 100 years, so a test can add rows on any past date.
func wideEnv(t *testing.T) *env {
	t.Helper()
	policy := defaultPolicy()
	policy.backdate = 36500
	return newEnvAt(t, "2026-12-22", policy)
}

// capEnv is an employee with the type, and the policy limit L = 5.
func capEnv(t *testing.T) (*env, string, string) {
	t.Helper()
	e := newEnv(t)
	return e, e.employee(e.companyA, "ACTIVE"), e.contractTypeRow("PKWT", "FIXED_TERM", nil)
}

// O-AC27 (BR19): L = 5. A runs 2024-01-01 to 2027-12-31 (1461 days). B runs 2028-01-01 to 2028-12-31 (366 days).
// The total 1827 equals the limit of 1827 days from 2024-01-01 to 2029-01-01, so B is accepted.
func TestO_AC27_ATotalEqualToTheLimitIsAccepted(t *testing.T) {
	e, emp, fixed := capEnv(t)
	e.mustAddContract(emp, contractIn(fixed, "2024-01-01", ptr("2027-12-31")))

	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2028-01-01", ptr("2028-12-31"))); err != nil {
		t.Fatalf("B at the limit: %v", err)
	}
	if n := e.liveContracts(emp); n != 2 {
		t.Fatalf("live contracts = %d, want 2", n)
	}
}

// O-AC28 (BR19): B runs 2028-01-01 to 2029-01-01 (367 days). The total 1828 is over 1827, so B answers 422 and
// no row is written.
func TestO_AC28_ATotalOverTheLimitAnswers422(t *testing.T) {
	e, emp, fixed := capEnv(t)
	e.mustAddContract(emp, contractIn(fixed, "2024-01-01", ptr("2027-12-31")))

	_, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2028-01-01", ptr("2029-01-01")))
	wantApp(t, err, http.StatusUnprocessableEntity, "FIXED_TERM_LIMIT")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts after the 422 = %d, want 1", n)
	}
	if n := e.requestCount("hr"); n != 1 {
		t.Fatalf("request rows = %d, want 1: a refused request keeps no key row", n)
	}
}

// O-AC29 (BR19): a PERMANENT or OTHER contract B is accepted and the total of the FIXED_TERM rows does not change.
func TestO_AC29_OtherCategoriesAreOutsideTheCap(t *testing.T) {
	e, emp, fixed := capEnv(t)
	other := e.contractTypeRow("Magang", "OTHER", nil)
	permanent := e.contractTypeRow("PKWTT", "PERMANENT", nil)
	e.mustAddContract(emp, contractIn(fixed, "2024-01-01", ptr("2027-12-31")))

	// OTHER may have an end date (A9) and sits inside the five-year window of A without a count.
	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(other, "2028-01-01", ptr("2030-12-31"))); err != nil {
		t.Fatalf("OTHER: %v", err)
	}
	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(permanent, "2031-01-01", nil)); err != nil {
		t.Fatalf("PERMANENT: %v", err)
	}
	days := queryInt(t, e.pool, `SELECT COALESCE(sum(upper(period) - lower(period)), 0)::int FROM employee_contracts
		WHERE employee_id = $1 AND category = 'FIXED_TERM' AND cancelled_at IS NULL`, emp)
	if days != 1461 {
		t.Fatalf("FIXED_TERM days = %d, want 1461", days)
	}
}

// A cancelled FIXED_TERM row leaves the total, so the room it held is free again (BR19 counts live rows).
func TestACancelledFixedTermRowLeavesTheCap(t *testing.T) {
	e, emp, fixed := capEnv(t)
	a := e.mustAddContract(emp, contractIn(fixed, "2024-01-01", ptr("2027-12-31")))
	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2028-01-01", ptr("2029-01-01"))); err == nil {
		t.Fatal("B over the limit was accepted")
	}
	if _, err := e.svc.CancelContract(e.hr(), a, "Salah input"); err != nil {
		t.Fatalf("cancel A: %v", err)
	}
	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(fixed, "2028-01-01", ptr("2029-01-01"))); err != nil {
		t.Fatalf("B after the cancel of A: %v", err)
	}
}

// O-AC40 (BR20): C1 is PERMANENT from 2026-01-01 with no end. C2 from 2026-07-01 replaces it. The last day of C1
// becomes 2026-06-30. A read as of 2026-03-01 returns C1. A cancel without a reason answers 422.
func TestO_AC40_ANewContractClosesTheOpenOneTheDayBefore(t *testing.T) {
	e := newEnvAt(t, "2026-07-01", defaultPolicy()) // C2 starts today
	emp := e.employee(e.companyA, "ACTIVE")
	permanent := e.contractTypeRow("PKWTT", "PERMANENT", nil)
	other := e.contractTypeRow("Lain", "OTHER", nil)
	c1 := e.mustAddContract(emp, contractIn(permanent, "2026-01-01", nil))
	if got := e.lastDayOf(c1); got != "open" {
		t.Fatalf("C1 last day before C2 = %s, want open", got)
	}

	c2, err := e.svc.AddContract(e.hr(), emp, contractIn(other, "2026-07-01", nil))
	if err != nil {
		t.Fatalf("C2: %v", err)
	}
	if got := e.lastDayOf(c1); got != "2026-06-30" {
		t.Fatalf("C1 last day = %s, want 2026-06-30", got)
	}
	if c2.LastDay != nil {
		t.Fatalf("C2 last day = %v, want none", c2.LastDay)
	}

	rows, err := e.svc.ListContracts(e.hr(), emp, ptr(date("2026-03-01")))
	if err != nil || len(rows) != 1 || rows[0].Id != c1 {
		t.Fatalf("read as of 2026-03-01 = %+v, err = %v; want C1 only", rows, err)
	}
	if rows[0].LastDay == nil || dateText(*rows[0].LastDay) != "2026-06-30" {
		t.Fatalf("C1 last day in the read = %v, want 2026-06-30", rows[0].LastDay)
	}

	_, err = e.svc.CancelContract(e.hr(), c2.Id, "  ")
	wantApp(t, err, http.StatusUnprocessableEntity, "")
	if _, err := e.svc.CancelContract(e.hr(), c2.Id, "Salah"); err != nil {
		t.Fatalf("cancel C2: %v", err)
	}
	_, err = e.svc.CancelContract(e.hr(), c2.Id, "Salah")
	wantApp(t, err, http.StatusConflict, "")
}

// The list holds every row, live and cancelled, newest start first (api.md).
func TestTheContractListHoldsEveryRowNewestStartFirst(t *testing.T) {
	e := wideEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	a := e.mustAddContract(emp, contractIn(fixed, "2026-01-01", ptr("2026-03-31")))
	b := e.mustAddContract(emp, contractIn(fixed, "2026-04-01", ptr("2026-06-30")))
	if _, err := e.svc.CancelContract(e.hr(), b, "Salah"); err != nil {
		t.Fatal(err)
	}

	rows, err := e.svc.ListContracts(e.hr(), emp, nil)
	if err != nil || len(rows) != 2 || rows[0].Id != b || rows[1].Id != a {
		t.Fatalf("list = %+v, err = %v; want [b, a]", rows, err)
	}
	if rows[0].Cancelled == nil || rows[0].Cancelled.Reason != "Salah" || rows[1].Cancelled != nil {
		t.Fatalf("cancel info = %+v / %+v", rows[0].Cancelled, rows[1].Cancelled)
	}
	if rows[1].ContractType.Name != "PKWT" || string(rows[1].Category) != "FIXED_TERM" || dateText(rows[1].StartDate) != "2026-01-01" {
		t.Fatalf("row a = %+v", rows[1])
	}
}

// BR9 for contracts: the first contract starts on any past date. A later row starts at most N = 90 days back.
func TestTheBackdateLimitAppliesToLaterContractsOnly(t *testing.T) {
	e := newEnv(t) // today 2026-12-22, N = 90: 2026-09-23 is the earliest day
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)

	e.mustAddContract(emp, contractIn(other, "2020-01-01", ptr("2020-12-31"))) // first row: no limit
	_, err := e.svc.AddContract(e.hr(), emp, contractIn(other, "2026-09-22", ptr("2026-12-31")))
	wantApp(t, err, http.StatusUnprocessableEntity, "BACKDATE_LIMIT")
	if _, err := e.svc.AddContract(e.hr(), emp, contractIn(other, "2026-09-23", ptr("2026-12-31"))); err != nil {
		t.Fatalf("on the limit: %v", err)
	}
}

// BR14: a final employee answers 409 EMPLOYEE_FINAL and no row is written.
func TestAFinalEmployeeAnswers409OnAContractAdd(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "INACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)

	_, err := e.svc.AddContract(e.hr(), emp, contractIn(other, "2026-12-01", nil))
	wantApp(t, err, http.StatusConflict, "EMPLOYEE_FINAL")
	if n := e.liveContracts(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// BR17 references: an unknown or inactive type answers 422 INACTIVE_REFERENCE.
func TestAnUnknownOrInactiveContractTypeAnswers422(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	off := e.contractTypeRow("Off", "OTHER", nil)
	mustExec(t, e.pool, `UPDATE contract_types SET active = false WHERE id = $1`, off)

	_, err := e.svc.AddContract(e.hr(), emp, contractIn(off, "2026-12-01", nil))
	wantApp(t, err, http.StatusUnprocessableEntity, "INACTIVE_REFERENCE")
	_, err = e.svc.AddContract(e.hr(), emp, contractIn("00000000-0000-4000-8000-00000000ffff", "2026-12-01", nil))
	wantApp(t, err, http.StatusUnprocessableEntity, "INACTIVE_REFERENCE")
}

// A duplicate contract number of the employee answers 409 and no row is written.
func TestADuplicateContractNumberAnswers409(t *testing.T) {
	e := wideEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	first := contractIn(fixed, "2026-01-01", ptr("2026-03-31"))
	e.mustAddContract(emp, first)

	second := contractIn(fixed, "2026-04-01", ptr("2026-06-30"))
	second.ContractNumber = first.ContractNumber
	_, err := e.svc.AddContract(e.hr(), emp, second)
	wantApp(t, err, http.StatusConflict, "")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// O-AC33: an actor outside the company scope gets 404 on every contract call, and nothing changes.
func TestO_AC33_AnActorOutsideTheCompanyScopeGets404OnContracts(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyB, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := queryString(t, e.pool, `INSERT INTO employee_contracts (employee_id, contract_type_id, category, contract_number, period, updated_at)
		VALUES ($1, $2, 'OTHER', 'X-1', daterange('2026-01-01', NULL, '[]'), now()) RETURNING id`, emp, other)
	scoped := e.hrOf("hr2", e.companyA)

	_, err := e.svc.AddContract(scoped, emp, contractIn(other, "2026-12-01", nil))
	wantApp(t, err, http.StatusNotFound, "")
	_, err = e.svc.ListContracts(scoped, emp, nil)
	wantApp(t, err, http.StatusNotFound, "")
	_, err = e.svc.CancelContract(scoped, id, "Salah")
	wantApp(t, err, http.StatusNotFound, "")
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("live contracts = %d, want 1", n)
	}
}

// S11: the same key and body replay the first result. One row, one key row.
func TestAContractReplayReturnsTheFirstResult(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	fixed := e.contractTypeRow("PKWT", "FIXED_TERM", nil)
	in := contractIn(fixed, "2026-01-01", ptr("2026-12-31"))

	first, err := e.svc.AddContract(e.hr(), emp, in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.AddContract(e.hr(), emp, in)
	if err != nil || again.Id != first.Id {
		t.Fatalf("replay id = %q, err = %v; want %q", again.Id, err, first.Id)
	}
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}

	changed := in
	changed.ContractNumber = "OTHER-NUMBER"
	_, err = e.svc.AddContract(e.hr(), emp, changed)
	wantApp(t, err, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}

// A replay answers before a rule: after the employee became final, the first result still returns (L232).
func TestAContractReplayAnswersBeforeTheFinalRule(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	in := contractIn(other, "2026-12-01", nil)
	first := e.mustAddContract(emp, in)
	mustExec(t, e.pool, `UPDATE employees SET status = 'INACTIVE' WHERE id = $1`, emp)

	again, err := e.svc.AddContract(e.hr(), emp, in)
	if err != nil || again.Id != first {
		t.Fatalf("replay = %q, err = %v; want %q", again.Id, err, first)
	}
}

// S02: an add and a cancel each write one activity log line with the employee number.
func TestAContractWriteLogsOneActivityLine(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	count := func() int {
		return queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE $1`,
			fmt.Sprintf("Kontrak %% karyawan %s %%", e.numberOf(emp)))
	}
	before := count()
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))
	if got := count() - before; got != 1 {
		t.Fatalf("activity lines after the add = %d, want 1", got)
	}
	if _, err := e.svc.CancelContract(e.hr(), id, "Salah"); err != nil {
		t.Fatal(err)
	}
	if got := count() - before; got != 2 {
		t.Fatalf("activity lines after the cancel = %d, want 2", got)
	}
}

// N6: the cap is not a constraint of the database. Ten parallel adds of one-year contracts for one employee with
// L = 5 give exactly five rows, and the other five answer 422 FIXED_TERM_LIMIT. The employee row lock and the sum
// in one transaction hold the cap.
func TestN6_TheCapHoldsUnderParallelWritesWithoutAConstraint(t *testing.T) {
	e := wideEnv(t)
	emp, fixed := e.employee(e.companyA, "ACTIVE"), e.contractTypeRow("PKWT", "FIXED_TERM", nil)

	const writers = 10
	errs := make([]error, writers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range writers {
		in := contractIn(fixed, fmt.Sprintf("%d-01-01", 2020+i), ptr(fmt.Sprintf("%d-12-31", 2020+i)))
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = e.svc.AddContract(e.hr(), emp, in)
		}()
	}
	close(start)
	wg.Wait()

	ok, refused := 0, 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantApp(t, err, http.StatusUnprocessableEntity, "FIXED_TERM_LIMIT")
		refused++
	}
	// The window is five years from the earliest start, so the five-year total is the most that the rows hold.
	days := queryInt(t, e.pool, `SELECT COALESCE(sum(upper(period) - lower(period)), 0)::int FROM employee_contracts
		WHERE employee_id = $1 AND category = 'FIXED_TERM' AND cancelled_at IS NULL`, emp)
	earliest := queryString(t, e.pool, `SELECT min(lower(period))::text FROM employee_contracts WHERE employee_id = $1`, emp)
	limit := queryInt(t, e.pool, `SELECT (($1::date + interval '5 years')::date - $1::date)`, earliest)
	if days > limit {
		t.Fatalf("total %d days over the limit %d: the cap broke under parallel writes", days, limit)
	}
	if ok+refused != writers || ok == 0 || refused == 0 {
		t.Fatalf("ok = %d, refused = %d; want both above 0 and a sum of %d", ok, refused, writers)
	}
	if n := e.liveContracts(emp); n != ok {
		t.Fatalf("rows = %d, want %d", n, ok)
	}
}

// D14, lock step 1: while another transaction holds the request lock of (actor, key), the add waits, then writes.
func TestTheRequestLockHeldByAnotherTransactionBlocksTheContractAdd(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	in := contractIn(other, "2026-12-01", nil)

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
		_, err := e.svc.AddContract(e.hr(), emp, in)
		return err
	}, 400*time.Millisecond)
	if quick {
		t.Fatal("the add finished while the request lock was held")
	}
	if n := e.liveContracts(emp); n != 0 {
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
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// D14, lock step 3 (N2, N6): while another transaction holds the employee row, the add waits, then writes.
func TestTheEmployeeRowLockHeldByAnotherTransactionBlocksTheContractAdd(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)

	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) })
	if _, err := holder.Exec(context.Background(), `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, emp); err != nil {
		t.Fatal(err)
	}

	result, quick := finishesWithin(func() error {
		_, err := e.svc.AddContract(e.hr(), emp, contractIn(other, "2026-12-01", nil))
		return err
	}, 400*time.Millisecond)
	if quick {
		t.Fatal("the add finished while the employee row was locked")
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
	if n := e.liveContracts(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// D14: a cancel takes the employee row first, so a held employee lock blocks it.
func TestTheEmployeeRowLockHeldByAnotherTransactionBlocksTheContractCancel(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, "ACTIVE")
	other := e.contractTypeRow("Lain", "OTHER", nil)
	id := e.mustAddContract(emp, contractIn(other, "2026-12-01", nil))

	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) })
	if _, err := holder.Exec(context.Background(), `SELECT id FROM employees WHERE id = $1 FOR UPDATE`, emp); err != nil {
		t.Fatal(err)
	}

	result, quick := finishesWithin(func() error {
		_, err := e.svc.CancelContract(e.hr(), id, "Salah")
		return err
	}, 400*time.Millisecond)
	if quick {
		t.Fatal("the cancel finished while the employee row was locked")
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
