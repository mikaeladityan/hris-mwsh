package overtime

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Fixture of the lifecycle tests (plan T56). It builds on the order fixture: Dimas (boss) is the Atasan of Ragel (lead, the
// creator), and Reffy (emp) is the employee of the orders. Reffy gets an account here. Sinta and Sinta2 are HR accounts
// that decide the key step. Their keys are in the Caller, as the queue builds it from the token.

const (
	queueKey  = "overtime:order:approve"
	hrStepKey = "overtime:hr-step:approve"
)

type lifeEnv struct {
	*orderEnv
	src                      *InboxSource
	empAcc, sintaAcc, sinta2 string // accounts
	accounts                 []string
}

func newLifeEnv(t *testing.T) *lifeEnv {
	t.Helper()
	e := &lifeEnv{orderEnv: newOrderEnv(t)}
	e.src = NewInboxSource(e.svc)
	role := e.prefix + "role"
	e.empAcc, e.sintaAcc, e.sinta2 = e.prefix+"acce", e.prefix+"accs", e.prefix+"accs2"
	e.accounts = []string{e.bossAcc, e.leadAcc, e.empAcc, e.sintaAcc, e.sinta2}
	for _, id := range []string{e.empAcc, e.sintaAcc, e.sinta2} {
		e.exec(`INSERT INTO accounts (id, email, password, role_id, status, updated_at) VALUES ($1::text, $1::text || '@example.test', 'x', $2, 'ACTIVE', now())`, id, role)
	}
	e.exec(`UPDATE employees SET account_id = $1 WHERE id = $2`, e.empAcc, e.emp)
	// Registered after the order cleanup, so it runs first: the rows below hold foreign keys to the accounts (L081, L494).
	t.Cleanup(e.cleanupLifecycle)
	return e
}

func (e *lifeEnv) cleanupLifecycle() {
	ctx := context.Background()
	like := e.prefix + "%"
	for _, sql := range []string{
		`DELETE FROM overtime_commands WHERE actor_account_id LIKE $1`,
		`DELETE FROM notifications WHERE account_id LIKE $1`,
		`DELETE FROM logging_activities WHERE email LIKE $1`,
	} {
		if _, err := e.pool.Exec(ctx, sql, like); err != nil {
			e.t.Errorf("cleanup: %v\n%s", err, sql)
		}
	}
}

// ctxOf is the request context of a caller: the activity writer reads the user from it.
func (e *lifeEnv) ctxOf(c approvalinbox.Caller) context.Context {
	return auth.WithUser(context.Background(), auth.User{ID: c.AccountID, Email: c.AccountID + "@example.test"})
}

// caller builds the queue caller of an account. perms are the permission keys of the token.
func (e *lifeEnv) caller(account, employee string, perms ...string) approvalinbox.Caller {
	return approvalinbox.Caller{AccountID: account, EmployeeID: employee, Permissions: perms, AllCompanies: true}
}

func (e *lifeEnv) dimasCaller() approvalinbox.Caller { return e.caller(e.bossAcc, e.boss, queueKey) }
func (e *lifeEnv) sintaCaller() approvalinbox.Caller { return e.caller(e.sintaAcc, "", hrStepKey) }

// reffy is the employee of the orders.
func (e *lifeEnv) reffy() Actor {
	return Actor{AccountID: e.empAcc, EmployeeID: e.emp, Scope: rbac.Scope{All: true}}
}

// decideAs runs Source.Decide in its own transaction, like the queue handler does.
func (e *lifeEnv) decideAs(svcSrc *InboxSource, c approvalinbox.Caller, orderID string, approve bool, step int, key string) error {
	e.t.Helper()
	_, err := e.decideDetail(svcSrc, c, orderID, approve, step, key)
	return err
}

// decideDetail is decideAs with the Detail that Source.Decide returns.
func (e *lifeEnv) decideDetail(svcSrc *InboxSource, c approvalinbox.Caller, orderID string, approve bool, step int, key string) (approvalinbox.Detail, error) {
	e.t.Helper()
	ctx := e.ctxOf(c)
	var detail approvalinbox.Detail
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		detail, err = svcSrc.Decide(ctx, tx, c, orderID, approvalinbox.Decision{Approve: approve, Reason: "Sesuai kebutuhan", StepOrder: step, IdempotencyKey: key})
		return err
	})
	return detail, err
}

func (e *lifeEnv) approve(c approvalinbox.Caller, orderID string, step int) {
	e.t.Helper()
	if err := e.decideAs(e.src, c, orderID, true, step, newKey()); err != nil {
		e.t.Fatalf("approve step %d: %v", step, err)
	}
}

// approvedOrder creates a workday order and lets Dimas approve its only step.
func (e *lifeEnv) approvedOrder(date, from, to string) store.OvertimeOrder {
	e.t.Helper()
	created := e.mustCreate(e.request(date, from, to, ""))
	e.approve(e.dimasCaller(), created.Order.ID, 1)
	return e.order(created.Order.ID)
}

// activeOrder accepts an approved order as Reffy.
func (e *lifeEnv) activeOrder(date, from, to string) store.OvertimeOrder {
	e.t.Helper()
	o := e.approvedOrder(date, from, to)
	got, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()})
	if err != nil {
		e.t.Fatalf("accept: %v", err)
	}
	return got
}

func (e *lifeEnv) order(id string) store.OvertimeOrder {
	e.t.Helper()
	o, err := store.New(e.pool).GetOrder(context.Background(), id)
	if err != nil {
		e.t.Fatalf("read order: %v", err)
	}
	return o
}

// notices counts the notifications of an account by title.
func (e *lifeEnv) notices(account, title string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE account_id = $1 AND title = $2`, account, title).Scan(&n); err != nil {
		e.t.Fatalf("count notices: %v", err)
	}
	return n
}

// allNotices counts every notification of the accounts of the test.
func (e *lifeEnv) allNotices() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE account_id = ANY($1)`, e.accounts).Scan(&n); err != nil {
		e.t.Fatalf("count notices: %v", err)
	}
	return n
}

// afterStart returns a service with a clock after the window start, for the "window has started" cases.
func (e *lifeEnv) afterStart(o store.OvertimeOrder) (*Service, *InboxSource) {
	svc := NewService(ServiceConfig{
		Pool: e.pool, Now: func() time.Time { return o.WindowStart.Time.Add(time.Minute) }, Settings: settings.NewReader(), Planner: e.plan,
		Activity: activity.New(e.pool, nil),
	})
	return svc, NewInboxSource(svc)
}

func (e *lifeEnv) cancelInput(o store.OvertimeOrder) CancelInput {
	return CancelInput{CommandInput: CommandInput{OrderID: o.ID, ExpectedVersion: o.RowVersion, Key: newKey()}, HoldsCreateKey: true}
}

func (e *lifeEnv) commandCount(operation, orderID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_commands WHERE operation = $1 AND target_id = $2`, operation, orderID).Scan(&n); err != nil {
		e.t.Fatalf("count commands: %v", err)
	}
	return n
}
