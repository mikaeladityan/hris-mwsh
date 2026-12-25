package overtime

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Fixture of the holiday work decision tests (plan T88). It builds on the holiday fixture: the record comes from the real
// propose job, and the credit goes to a fake of the CompCreditor port. Sinta is the HR account (no employee).

// fakeCreditor records each Credit call. txStatus is the status that the record had inside the transaction of the call: a
// value other than the stored one proves that the credit runs in the transaction of the decision (BR13, AC16).
type fakeCreditor struct {
	mu       sync.Mutex
	calls    []timeoffports.CreditInput
	err      error
	txStatus string
}

func (c *fakeCreditor) Credit(ctx context.Context, tx timeoffports.DBTX, in timeoffports.CreditInput) (timeoffports.LedgerEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, in)
	if c.err != nil {
		return timeoffports.LedgerEntry{}, c.err
	}
	if err := tx.QueryRow(ctx, `SELECT status FROM overtime_holiday_work WHERE id = $1`, in.RecordID).Scan(&c.txStatus); err != nil {
		return timeoffports.LedgerEntry{}, err
	}
	return timeoffports.LedgerEntry{}, nil
}

func (c *fakeCreditor) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

func (c *fakeCreditor) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

type decideEnv struct {
	*holidayEnv
	credit  *fakeCreditor
	decider *Service
}

func newDecideEnv(t *testing.T) *decideEnv {
	t.Helper()
	e := &decideEnv{holidayEnv: newHolidayEnv(t), credit: &fakeCreditor{}}
	e.decider = NewService(ServiceConfig{
		Pool: e.pool, Now: func() time.Time { return orderNow }, Settings: settings.NewReader(), Planner: e.plan,
		Activity: activity.New(e.pool, nil), Creditor: e.credit,
	})
	return e
}

// hrActor is the HR actor with the all-companies scope. She is no employee, so she owns no record.
func (e *decideEnv) hrActor() Actor {
	return Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{All: true}}
}

// hrOwn is an HR account that is also the employee of the records (Reffy): the own-record case of AC17.
func (e *decideEnv) hrOwn() Actor {
	return Actor{AccountID: e.sintaAcc, EmployeeID: e.emp, Scope: rbac.Scope{All: true}}
}

// rosterRecord commits a ROSTER record of 2 units: 480 of 480 minutes. It is always ready.
func (e *decideEnv) rosterRecord() holidayRow {
	e.t.Helper()
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	e.run()
	row, ok := e.record(holidayDate)
	if !ok || row.Units != 2 {
		e.t.Fatalf("roster record = %+v, ok = %v, want 2 units", row, ok)
	}
	return row
}

func (e *decideEnv) decide(actor Actor, id, decision, note string, revision int32, key string) (HolidayDecisionResult, error) {
	e.t.Helper()
	return e.decider.DecideHolidayWork(e.ctxOf(e.caller(actor.AccountID, actor.EmployeeID)), actor, HolidayDecisionInput{
		RecordID: id, Decision: decision, Note: note, ExpectedProposalRevision: revision, Key: key,
	})
}

func (e *decideEnv) commands(id string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM overtime_commands WHERE operation = 'HOLIDAY_WORK_DECISION' AND target_id = $1`, id).Scan(&n); err != nil {
		e.t.Fatalf("count commands: %v", err)
	}
	return n
}

// waitForLockWait polls pg_stat_activity until one backend of this database waits on a lock while it runs a statement that
// matches the LIKE pattern. It proves that a call blocks on the held lock before the test releases it, which a sleep does
// not (tobo-r1-s23-F2, s36-F2).
func waitForLockWait(t *testing.T, pool *pgxpool.Pool, pattern string) {
	t.Helper()
	// One 10 second limit holds for the whole poll, also when the pool has no free connection (tobo-r2-r2-s8-F2).
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		var n int
		err := pool.QueryRow(ctx,
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE $1`,
			pattern).Scan(&n)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			t.Fatalf("read pg_stat_activity: %v", err)
		}
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no backend waited on a lock with a statement like %q", pattern)
}

// errNoLeave is the failure of the fake port.
var errNoLeave = errors.New("leave is down")
