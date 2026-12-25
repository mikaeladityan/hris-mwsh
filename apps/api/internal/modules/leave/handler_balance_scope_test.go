package leave

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// A page after the last page has no row, and the total stays right (s23-F3, s24-F1).
func TestLeaveBalancePagesAfterTheLastKeepTheTotal(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")

	rec := e.do(http.MethodGet, "/api/app/leave/balances/"+emp+"/ledger?page=2&take=25", e.hr(), nil)
	wantStatus(t, rec, http.StatusOK)
	var ledger contract.ResponseLeaveLedgerList
	strictData(t, rec, &ledger)
	if len(ledger.Items) != 0 || ledger.Total != 1 || ledger.Page != 2 {
		t.Fatalf("ledger page 2 = %+v, want no item and total 1", ledger)
	}

	rec = e.do(http.MethodGet, "/api/app/leave/balances?page=3&take=10", e.hr(), nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseLeaveBalanceList
	strictData(t, rec, &list)
	if len(list.Items) != 0 || list.Total != 1 {
		t.Fatalf("balance page 3 = %+v, want no item and total 1", list)
	}
}

// waitForLockWait polls until one backend waits for a row lock of the employees table. It fails after a bounded wait.
func (e *routeEnv) waitForLockWait() {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query ILIKE '%FROM employees%FOR SHARE%'`).Scan(&n); err != nil {
			e.t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatal("the adjustment never waited for the employee row")
}

// s24-F2 (S05): the employee moves out of the company of the actor while the adjustment starts. The scope check holds a
// share lock on the employee row, so the adjustment waits for the move, reads the new company, and answers 404. It
// writes no entry.
func TestLeaveAdjustWaitsForACompanyMove(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee() // company X
	e.grant(emp, 24, "2027-01-01")
	var companyX, companyY string
	if err := e.pool.QueryRow(context.Background(), `SELECT company_id FROM employees WHERE id = $1`, emp).Scan(&companyX); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO companies (code, legal_name, updated_at) VALUES ('LVM', 'LVM', now()) RETURNING id`).Scan(&companyY); err != nil {
		t.Fatal(err)
	}
	mustExec(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, e.actor, companyX)
	hrX := e.scoped()

	move, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = move.Rollback(context.Background()) }()
	if _, err := move.Exec(context.Background(), `UPDATE employees SET company_id = $2 WHERE id = $1`, emp, companyY); err != nil {
		t.Fatal(err)
	}

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- e.do(http.MethodPost, "/api/app/leave/balances/"+emp+"/adjustments", hrX, adjustBody(adjustKey1, "ANNUAL", 1, "Koreksi saldo awal tahun"))
	}()
	e.waitForLockWait()
	select {
	case rec := <-done:
		t.Fatalf("the adjustment finished before the move committed: %d %s", rec.Code, rec.Body.String())
	default:
	}
	if err := move.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := <-done
	wantStatus(t, rec, http.StatusNotFound)
	if n := e.countEntries(emp, "ADJUST"); n != 0 {
		t.Fatalf("an adjustment after the move wrote %d entries", n)
	}
}

// s21-F2 (AC27, BR18): two adjustments of one actor at count 19 pass the threshold together. Exactly one alert line is
// written, and the actor, the day, and the two adjustment lines are the other lines.
func TestLeaveAdjustAlertLineWrittenOnce_AC27(t *testing.T) {
	e := newRouteEnv(t)
	a, b := e.employee(), e.employee()
	e.grant(a, 24, "2027-01-01")
	e.grant(b, 24, "2027-01-01")
	mustExec(t, e.pool, `INSERT INTO leave_adjust_counters (actor_account_id, day, count) VALUES ($1, $2, 19)`, e.actor, day("2026-06-01"))
	// The activity table is shared by the tests of the package, and TestAdjustImportChunkRetry_AC27 counts every alert line.
	t.Cleanup(func() { mustExec(t, e.pool, `DELETE FROM logging_activities WHERE description LIKE 'Peringatan:%'`) })
	before := e.activityLines()
	hr := e.hr()

	done := make(chan *httptest.ResponseRecorder, 2)
	for i, emp := range []string{a, b} {
		key := fmt.Sprintf("cccccccc-cccc-4ccc-8ccc-cccccccccc0%d", i)
		go func() {
			done <- e.do(http.MethodPost, "/api/app/leave/balances/"+emp+"/adjustments", hr, adjustBody(key, "ANNUAL", 1, "Koreksi saldo awal tahun"))
		}()
	}
	for range 2 {
		wantStatus(t, <-done, http.StatusCreated)
	}
	if got := e.activityLines() - before; got != 3 {
		t.Fatalf("activity lines = %d, want 3 (two adjustments and one alert)", got)
	}
	var alerts int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Peringatan:%'`).Scan(&alerts); err != nil {
		t.Fatal(err)
	}
	if alerts != 1 {
		t.Fatalf("alert lines = %d, want exactly 1", alerts)
	}
}

// s24-F3 (D03): the response of an adjustment holds the balances right after that adjustment.
func TestLeaveAdjustResponseHoldsTheBalanceOfItsOwnWrite(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	for i, c := range []struct {
		key  string
		days float64
		want int
	}{
		{adjustKey1, 1, 26},
		{"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 2, 30},
	} {
		rec := e.do(http.MethodPost, "/api/app/leave/balances/"+emp+"/adjustments", e.hr(), adjustBody(c.key, "ANNUAL", c.days, "Koreksi saldo awal tahun"))
		if rec.Code != http.StatusCreated {
			t.Fatalf("adjustment %d: %d %s", i, rec.Code, rec.Body.String())
		}
		var out contract.ResponseLeaveAdjustment
		strictData(t, rec, &out)
		if out.Balances[0].BalanceUnits != c.want {
			t.Fatalf("adjustment %d: annual balance = %d, want %d", i, out.Balances[0].BalanceUnits, c.want)
		}
	}
}
