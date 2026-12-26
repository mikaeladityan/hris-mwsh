package permohonan

// Route tests for two gaps of the QA report of Time off: Q1 (AC20, BR20) and Q11 (AC5, BR5). They use the real routes,
// the real Guard, the request validator, and the response validator of the spec. CI only.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// QA Q1, AC20, BR20: an Atasan with permohonan:approve reads the request of an indirect report (a subordinate of a
// subordinate) but may not decide it; a request of an employee outside the subordinate tree is 404, and so is a request
// of the tree when the caller has no company access. The step of the request names the direct Atasan, not the caller, so
// only the tree branch of canRead can open the read.
func TestRequestDetailSubordinateTree_AC20(t *testing.T) {
	e := newHRRouteEnv(t)
	ragel := e.holder(t, "ragel", rbac.PermohonanApprove, allCompanies)
	scopedRagel := e.holder(t, "scopedragel", rbac.PermohonanApprove)
	execSQL(t, e.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('ragel', 'PMH202601011007', 'co1', 'acc-ragel', 'ACTIVE', 'Ragel', '2026-01-01', now()),
		       ('ragel-scoped', 'PMH202601011008', 'co1', 'acc-scopedragel', 'ACTIVE', 'Ragel Tanpa Akses', '2026-01-01', now())`)
	// Ragel manages mgr (depth 1), and mgr manages emp1 (depth 2). emp2 is outside the tree.
	tree := []placement.Subordinate{{EmployeeID: "mgr", Depth: 1}, {EmployeeID: emp1ID, Depth: 2}}
	e.svc.Subordinates = func(_ context.Context, _ placement.DBTX, managerID string, _ time.Time) ([]placement.Subordinate, error) {
		if managerID == "ragel" || managerID == "ragel-scoped" {
			return tree, nil
		}
		return nil, nil
	}

	indirect := e.createOwn(t, e.token("acc-emp1", nil), routeKey1)
	rec := e.do(http.MethodPost, meBase+"/requests", e.token("acc-emp2", nil), annualBody(routeKey2))
	wantHTTP(t, rec, http.StatusCreated, "")
	var outside contract.ResponsePermohonanRequest
	decodeData(t, rec, &outside)
	if n := e.count(t, `SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND resolved_approver_employee_id = 'ragel'`, indirect.Id); n != 0 {
		t.Fatalf("a step of the indirect request names Ragel (%d rows): the test would not reach the tree branch", n)
	}

	// The indirect report: 200, and the read grants no right to decide.
	rec = e.do(http.MethodGet, basePath+"/requests/"+indirect.Id, ragel, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var detail contract.ResponsePermohonanRequest
	decodeData(t, rec, &detail)
	if detail.Id != indirect.Id || detail.EmployeeId != emp1ID || detail.CanDecide {
		t.Fatalf("indirect detail = %+v", detail)
	}
	wantHTTP(t, e.do(http.MethodPost, basePath+"/requests/"+indirect.Id+"/decisions", ragel, decisionRequest(routeKey3, 1, "APPROVE")), http.StatusForbidden, "")
	if n := e.count(t, `SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND step_order = 1 AND status = 'WAITING'`, indirect.Id); n != 1 {
		t.Fatalf("step 1 is not WAITING after the refused decision (%d rows)", n)
	}

	// An employee outside the tree, and an id that does not exist, give the same 404.
	foreign := e.do(http.MethodGet, basePath+"/requests/"+outside.Id, ragel, nil)
	wantHTTP(t, foreign, http.StatusNotFound, "NOT_FOUND")
	missing := e.do(http.MethodGet, basePath+"/requests/"+unknownID, ragel, nil)
	wantHTTP(t, missing, http.StatusNotFound, "NOT_FOUND")
	if stripRequestID(foreign.Body.String()) != stripRequestID(missing.Body.String()) {
		t.Fatalf("a request outside the tree and a missing one differ:\n%s\n%s", foreign.Body.String(), missing.Body.String())
	}

	// The tree is not enough without the company access list (AC31).
	wantHTTP(t, e.do(http.MethodGet, basePath+"/requests/"+indirect.Id, scopedRagel, nil), http.StatusNotFound, "NOT_FOUND")
}

// QA Q11, BR5, AC5: the account that filed a request on behalf of an employee does not decide it, even when it holds
// the key of the HR step and the requester is another account. The refusal comes from the creator rule: a second holder
// of the same key decides the same step.
func TestDecideCreatorOnBehalf403_AC5(t *testing.T) {
	e := newHRRouteEnv(t)
	creator := e.holder(t, "creator", rbac.PermohonanCreateOnbehalf, rbac.PermohonanHrStepApprove, allCompanies)
	otherHR := e.holder(t, "otherhr", rbac.PermohonanHrStepApprove, allCompanies)
	atasan := e.token("acc-mgr", nil)

	rec := e.do(http.MethodPost, basePath+"/requests", creator, onBehalfBody(emp1ID, routeKey1))
	wantHTTP(t, rec, http.StatusCreated, "")
	var filed contract.ResponsePermohonanRequest
	decodeData(t, rec, &filed)
	path := basePath + "/requests/" + filed.Id
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests WHERE id = $1 AND created_by_account_id = 'acc-creator'`, filed.Id); n != 1 {
		t.Fatalf("the request is not filed by acc-creator for another account (%d rows)", n)
	}

	// The Atasan decides step 1. Step 2 waits for the HR key, which the creator holds.
	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", atasan, decisionRequest(routeKey2, 1, "APPROVE")), http.StatusOK, "")
	rec = e.do(http.MethodGet, path, creator, nil)
	wantHTTP(t, rec, http.StatusOK, "")
	var detail contract.ResponsePermohonanRequest
	decodeData(t, rec, &detail)
	if detail.CurrentStepOrder == nil || *detail.CurrentStepOrder != 2 || detail.CanDecide {
		t.Fatalf("the creator sees %+v: want step 2 and can_decide = false", detail)
	}

	wantHTTP(t, e.do(http.MethodPost, path+"/decisions", creator, decisionRequest(routeKey3, 2, "APPROVE")), http.StatusForbidden, "FORBIDDEN")
	if n := e.count(t, `SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND step_order = 2 AND status = 'WAITING'`, filed.Id); n != 1 {
		t.Fatalf("step 2 is not WAITING after the creator's decision (%d rows)", n)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests WHERE id = $1 AND status = 'PENDING'`, filed.Id); n != 1 {
		t.Fatalf("the request is not PENDING after the creator's decision")
	}

	// Control: another holder of the same key decides the same step.
	rec = e.do(http.MethodPost, path+"/decisions", otherHR, decisionRequest(routeKey4, 2, "REJECT"))
	wantHTTP(t, rec, http.StatusOK, "")
	decodeData(t, rec, &detail)
	if detail.Status != contract.PermohonanStatus("REJECTED") {
		t.Fatalf("after the other HR holder: %+v", detail)
	}
}
