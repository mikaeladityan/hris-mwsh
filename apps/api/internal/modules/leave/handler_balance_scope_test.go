package leave

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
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
	// This test counts only the alert lines of its own actor after its first row id, and its cleanup removes only them.
	actorEmail := e.actor + "@example.test"
	var firstID int
	if err := e.pool.QueryRow(context.Background(), `SELECT COALESCE(max(id), 0)::int FROM logging_activities`).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mustExec(t, e.pool, `DELETE FROM logging_activities WHERE description LIKE 'Peringatan:%' AND email = $1 AND id > $2`, actorEmail, firstID)
	})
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
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Peringatan:%' AND email = $1 AND id > $2`, actorEmail, firstID).Scan(&alerts); err != nil {
		t.Fatal(err)
	}
	if alerts != 1 {
		t.Fatalf("alert lines = %d, want exactly 1", alerts)
	}
}

// txTracer records, for each statement, the transaction that its connection ran it in. A sequential test cannot tell a
// read inside the transaction from a read after the commit. The tracer numbers each transaction from its BEGIN statement
// to its COMMIT or ROLLBACK, so two statements of one transaction share a number and a read in a later transaction does
// not (s0-F1). The tracer reads no id from the server: a traced connection cannot run a second statement inside a callback.
type txTracer struct {
	mu   sync.Mutex
	runs []tracedStatement
	next int
	open map[uint32]int // backend PID → number of the open transaction
}

type tracedStatement struct {
	sql string
	pid uint32
	tx  int // 0 outside a transaction
}

func (tr *txTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.open == nil {
		tr.open = map[uint32]int{}
	}
	pid := conn.PgConn().PID()
	word := strings.ToLower(strings.TrimSpace(data.SQL))
	if strings.HasPrefix(word, "begin") {
		tr.next++
		tr.open[pid] = tr.next
	}
	tx := tr.open[pid]
	// The server state must agree with the number: a statement inside a number runs in a transaction.
	if inServerTx := conn.PgConn().TxStatus() == 'T'; (tx != 0) != (inServerTx || strings.HasPrefix(word, "begin")) {
		tx = -1
	}
	tr.runs = append(tr.runs, tracedStatement{sql: data.SQL, pid: pid, tx: tx})
	if strings.HasPrefix(word, "commit") || strings.HasPrefix(word, "rollback") {
		delete(tr.open, pid)
	}
	return ctx
}

func (tr *txTracer) TraceQueryEnd(_ context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {}

// requireInTx fails unless at least one statement holds fragment and every such statement ran inside a transaction.
func (tr *txTracer) requireInTx(t *testing.T, fragment string) {
	t.Helper()
	tr.mu.Lock()
	defer tr.mu.Unlock()
	found := 0
	for _, r := range tr.runs {
		if !strings.Contains(r.sql, fragment) {
			continue
		}
		found++
		if r.tx <= 0 {
			t.Fatalf("a statement with %q ran outside a transaction", fragment)
		}
	}
	if found == 0 {
		t.Fatalf("no statement with %q ran", fragment)
	}
}

// txOf is the number of the one transaction in which every statement with fragment ran. It fails when no statement holds
// fragment, when one ran outside a transaction, or when the statements ran in more than one transaction.
func (tr *txTracer) txOf(t *testing.T, fragment string) int {
	t.Helper()
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tx := 0
	for _, r := range tr.runs {
		if !strings.Contains(r.sql, fragment) {
			continue
		}
		if r.tx <= 0 {
			t.Fatalf("a statement with %q ran outside a transaction", fragment)
		}
		if tx != 0 && r.tx != tx {
			t.Fatalf("the statements with %q ran in transactions %d and %d", fragment, tx, r.tx)
		}
		tx = r.tx
	}
	if tx == 0 {
		t.Fatalf("no statement with %q ran", fragment)
	}
	return tx
}

// pidOf is the backend PID of the one transaction in which every statement with fragment ran.
func (tr *txTracer) pidOf(t *testing.T, fragment string) uint32 {
	t.Helper()
	tx := tr.txOf(t, fragment)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for _, r := range tr.runs {
		if r.tx == tx {
			return r.pid
		}
	}
	t.Fatalf("no statement in transaction %d", tx)
	return 0
}

// requireSameTx fails unless the statements with first and the statements with second all ran in one transaction.
func (tr *txTracer) requireSameTx(t *testing.T, first, second string) {
	t.Helper()
	if a, b := tr.txOf(t, first), tr.txOf(t, second); a != b {
		t.Fatalf("%q ran in transaction %d and %q ran in transaction %d, want one transaction", first, a, second, b)
	}
}

// requireBegin fails unless the transaction of the statements with fragment began with the text in beginText.
func (tr *txTracer) requireBegin(t *testing.T, fragment, beginText string) {
	t.Helper()
	tx := tr.txOf(t, fragment)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for _, r := range tr.runs {
		if r.tx == tx && strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.sql)), "begin") {
			if !strings.Contains(strings.ToLower(r.sql), beginText) {
				t.Fatalf("transaction %d began with %q, want %q in it", tx, r.sql, beginText)
			}
			return
		}
	}
	t.Fatalf("no BEGIN statement for transaction %d", tx)
}

// count is the number of statements that hold fragment.
func (tr *txTracer) count(fragment string) int {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	n := 0
	for _, r := range tr.runs {
		if strings.Contains(r.sql, fragment) {
			n++
		}
	}
	return n
}

// tracedPool is a second pool of the same database. The pool records the transaction state of every statement.
func (e *storeEnv) tracedPool() (*pgxpool.Pool, *txTracer) {
	e.t.Helper()
	cfg := e.pool.Config().Copy()
	tr := &txTracer{}
	cfg.ConnConfig.Tracer = tr
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(pool.Close)
	return pool, tr
}

// tracedBalances is the balance service on the traced pool.
func (e *routeEnv) tracedBalances() (*Balances, *txTracer) {
	e.t.Helper()
	pool, tr := e.tracedPool()
	return NewBalances(pool, e.ledger, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return e.now }, time.UTC), tr
}

// s0-F1 (D03): the balances of an adjustment response are read inside the transaction of the write, under the employee
// ledger lock. A read after the commit could see a later adjustment of the same employee.
func TestLeaveAdjustReadsTheBalanceInsideItsTransaction(t *testing.T) {
	e := newRouteEnv(t)
	emp := e.employee()
	e.grant(emp, 24, "2027-01-01")
	b, tr := e.tracedBalances()
	user := auth.User{ID: e.actor, Email: e.actor + "@example.test", Perms: []string{rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust, rbac.CompanyAccessAll}}
	ctx := auth.WithUser(context.Background(), user)
	if _, _, err := b.Adjust(ctx, user, emp, AdjustRequest{IdempotencyKey: adjustKey1, Bucket: "ANNUAL", Days: 1, Reason: "Koreksi saldo awal tahun"}); err != nil {
		t.Fatal(err)
	}
	// One transaction holds the write and the balance read. A read in a new transaction after the commit fails here (s0-F1).
	tr.requireInTx(t, "FROM (VALUES ('ANNUAL'), ('COMPENSATORY')) AS b(bucket)")
	tr.requireSameTx(t, "INSERT INTO leave_ledger_entries", "FROM (VALUES ('ANNUAL'), ('COMPENSATORY')) AS b(bucket)")
}

// s8-F1 (S05): the company access list of the HR list is read in the snapshot of the rows, not before it.
func TestLeaveBalanceListReadsTheScopeInsideItsSnapshot_S05(t *testing.T) {
	e := newRouteEnv(t)
	b, tr := e.tracedBalances()
	user := auth.User{ID: e.actor, Perms: []string{rbac.LeaveBalanceRead}}
	if _, err := b.List(context.Background(), user, ListBalancesInput{}); err != nil {
		t.Fatal(err)
	}
	tr.requireInTx(t, "FROM account_companies WHERE account_id")
	// The scope read and the row read share one transaction, and it is a repeatable-read one (s0-F1).
	tr.requireSameTx(t, "FROM account_companies WHERE account_id", "AS annual_units")
	tr.requireBegin(t, "FROM account_companies WHERE account_id", "repeatable read")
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
