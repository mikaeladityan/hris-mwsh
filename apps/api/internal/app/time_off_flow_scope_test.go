package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// towire-r1-s2-F2 (T65): the leave keys reach a role through the production RBAC route. The route refuses a key that the
// catalog lacks, and the role row keeps the keys that it accepted. This file sorts after the tests that need a database
// without the seed: the flow world writes the post-sync seed and does not remove it.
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
