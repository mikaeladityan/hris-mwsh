package app

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// towire-r1-s2-F2 (T65): the leave keys reach a role through the production RBAC route. The route refuses a key that the
// catalog lacks, and the role row keeps the keys that it accepted. The result does not depend on the test order: the
// flow world resets its own data, and a test that needs a database without the seed removes the values itself.
func TestLeavePermissionKeysThroughTheRBACRoute(t *testing.T) {
	w := newFlowWorld(t, false)
	admin := w.person("Admin", "", rbac.SystemRoleManage, rbac.CompanyAccessAll, rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust)
	// The route and its response schema need GUID ids, and the world roles have text ids: add a role with GUID ids.
	const divisionID, positionID, roleID = "d1a00000-0000-4000-8000-000000000001", "d1a00000-0000-4000-8000-000000000002", "d1a00000-0000-4000-8000-000000000003"
	dbtest.SeedDivision(t, w.pool, divisionID, "")
	dbtest.SeedPosition(t, w.pool, positionID, nil, false)
	dbtest.SeedRole(t, w.pool, roleID, divisionID, positionID, nil)

	rec := w.do(admin, http.MethodPut, "/api/app/rbac/roles/"+roleID+"/permissions", map[string]any{
		"permissions": []string{rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust},
	})
	flowWant(t, rec, http.StatusOK, "")

	for _, key := range []string{rbac.LeaveBalanceRead, rbac.LeaveBalanceAdjust} {
		if n := w.count(`SELECT count(*) FROM roles WHERE id = $1 AND $2 = ANY(permissions)`, roleID, key); n != 1 {
			t.Errorf("the role does not hold %s after the update", key)
		}
	}
	flowWant(t, w.do(admin, http.MethodPut, "/api/app/rbac/roles/"+roleID+"/permissions", map[string]any{
		"permissions": []string{"leave:not-a-key"},
	}), http.StatusUnprocessableEntity, "")
}

// revokeAtBegin is a pgx query tracer. When it is armed, it runs revoke once, on another connection, right before the
// first BEGIN of a transaction on a traced connection starts. The company scope read of the old code ran before that BEGIN
// and the read of the new code runs after it, so only the new code sees the revocation (towire-r2-s0-F1).
type revokeAtBegin struct {
	armed  atomic.Bool
	fired  atomic.Bool
	revoke func()
}

func (r *revokeAtBegin) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(data.SQL)), "begin") && r.armed.CompareAndSwap(true, false) {
		r.revoke()
		r.fired.Store(true)
	}
	return ctx
}

func (*revokeAtBegin) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// towire-r1-s12-F1 (S05, BR15, AC28): an approver whose company access was revoked gets 404 on the queue read and on the
// decision, and the step keeps waiting. The decision reads the access list inside its own transaction, so the list that
// the decision uses is the list that holds when it writes. The first part revokes before the request. The second part
// revokes between the start of the request and the BEGIN of the decision transaction: a scope read before the
// transaction would still hold the old list and would let the decision through.
func TestOvertimeQueueDecisionNeedsTheCompanyAccessNow(t *testing.T) {
	w := newFlowWorld(t, true)
	boss := w.person("Boss", "", rbac.OvertimeOrderApprove, rbac.PermohonanApprove) // no company:access:all: the access list decides
	lead := w.person("Lead", boss.EmployeeID, atasanKeys...)
	reffy := w.person("Reffy", lead.EmployeeID)
	w.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, boss.AccountID, w.company)
	order := w.createOrder(lead, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))
	path := permohonanPath + "/inbox/overtime-orders/" + order.Id

	flowWant(t, w.do(boss, http.MethodGet, path, nil), http.StatusOK, "")

	w.exec(`DELETE FROM account_companies WHERE account_id = $1`, boss.AccountID)

	flowWant(t, w.do(boss, http.MethodGet, path, nil), http.StatusNotFound, "")
	flowWant(t, w.decideOrder(boss, order.Id, 1, "APPROVE"), http.StatusNotFound, "")
	if n := w.count(`SELECT count(*) FROM overtime_order_steps WHERE order_id = $1 AND step_order = 1 AND status = 'PENDING'`, order.Id); n != 1 {
		t.Fatalf("the step does not wait after the refused decision")
	}
	if got := w.order(lead, order.Id).Status; got != "PENDING" {
		t.Fatalf("order status after the refused decision = %s, want PENDING", got)
	}
}

// towire-r2-s0-F1 (S05, BR15): the access list is read inside the transaction of the decision. The test revokes the access
// after the request reached the service and before the decision transaction begins. The decision must answer 404 and
// change nothing. The code that read the list before the transaction fails this test: it decides with the old list.
func TestOvertimeQueueDecisionReadsTheScopeInsideTheTransaction(t *testing.T) {
	w := newFlowWorld(t, true)
	boss := w.person("Boss", "", rbac.OvertimeOrderApprove, rbac.PermohonanApprove)
	lead := w.person("Lead", boss.EmployeeID, atasanKeys...)
	reffy := w.person("Reffy", lead.EmployeeID)
	w.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, boss.AccountID, w.company)
	order := w.createOrder(lead, orderBody(reffy, w.firstFutureDate(7, time.Monday), 18, 20, "PAY"))

	// A second handler runs over a pool whose connections carry the tracer. The revocation uses the first pool.
	tracer := &revokeAtBegin{revoke: func() {
		w.exec(`DELETE FROM account_companies WHERE account_id = $1`, boss.AccountID)
	}}
	cfg := w.pool.Config().Copy()
	cfg.ConnConfig.Tracer = tracer
	traced, err := pgxpool.NewWithConfig(w.ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(traced.Close)
	p := w.p
	p.Pool = traced
	h, _, err := buildHandler(p)
	if err != nil {
		t.Fatal(err)
	}
	w.h = dbtest.ValidateResponses(t, h)

	tracer.armed.Store(true)
	flowWant(t, w.decideOrder(boss, order.Id, 1, "APPROVE"), http.StatusNotFound, "")
	if !tracer.fired.Load() {
		t.Fatal("the revocation did not run: the decision opened no transaction")
	}
	if n := w.count(`SELECT count(*) FROM overtime_order_steps WHERE order_id = $1 AND step_order = 1 AND status = 'PENDING'`, order.Id); n != 1 {
		t.Fatalf("the step does not wait after the refused decision")
	}
	if got := w.order(lead, order.Id).Status; got != "PENDING" {
		t.Fatalf("order status after the refused decision = %s, want PENDING", got)
	}
}
