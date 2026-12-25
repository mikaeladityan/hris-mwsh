package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// towire-r1-s12-F1 (S05, BR15, AC28): an approver whose company access was revoked gets 404 on the queue read and on the
// decision, and the step keeps waiting. The decision reads the access list inside its own transaction, so the list that
// the decision uses is the list that holds when it writes.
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
