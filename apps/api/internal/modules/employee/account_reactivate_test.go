package employee_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformrbac "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The tests of the re-enable action (plan T21; AC79, AC82 reactivate line, AB24; BR39).

func (h *httpEnv) reactivate(token, id string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, createPath+"/"+id+"/account/reactivate", token, nil)
}

// lockedEmployee is an ACTIVE employee whose account the deadline job disabled (the mark, SUSPENDED, no period).
func (h *httpEnv) lockedEmployee() contract.ResponseEmployee {
	h.t.Helper()
	e := h.created(h.body())
	mustExec(h.t, h.pool, `UPDATE accounts SET status = 'SUSPENDED', locked_for_default_password_at = now(), default_password_since = NULL
		WHERE id = $1`, h.accountOf(e.Id))
	return e
}

func TestE_AC_TheReactivateRouteAnswers401And403And404AndRefusesActAs(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.lockedEmployee()
	path := createPath + "/" + e.Id + "/account/reactivate"
	wantError(t, h.do(http.MethodPost, path, "", nil), http.StatusUnauthorized, "")
	wantError(t, h.reactivate(h.token(platformrbac.EmployeeRead, platformrbac.CompanyAccessAll), e.Id), http.StatusForbidden, "")
	wantError(t, h.reactivate(h.managerToken(), missingID), http.StatusNotFound, "")
	wantError(t, h.reactivate(h.actAsToken(platformrbac.EmployeeManage, platformrbac.CompanyAccessAll), e.Id), http.StatusForbidden, "ACT_AS_BLOCKED")
	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s after the refusals, want SUSPENDED", got)
	}
}

// AC79: the account is ACTIVE, the flag and the password stay, a new period starts, the mark goes, and one activity
// line exists. A second call answers 409.
func TestAC79_HREnablesTheLockedAccountAgain(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.lockedEmployee()
	account := h.accountOf(e.Id)
	hash := queryString(t, h.pool, `SELECT password FROM accounts WHERE id = $1`, account)
	activity := h.rows().activity

	token := h.managerToken()
	rec := h.reactivate(token, e.Id)
	wantStatus(t, rec, http.StatusOK)
	var ok contract.OkResult
	strictData(t, rec, &ok)
	if !bool(ok.Ok) {
		t.Fatalf("reply = %+v, want ok true", ok)
	}
	since, locked := h.periodOf(e.Id)
	if got := h.accountStatus(e.Id); got != "ACTIVE" || locked || since == nil {
		t.Fatalf("account = %s locked %v period %v, want ACTIVE, no mark, a new period", got, locked, since)
	}
	if got := queryString(t, h.pool, `SELECT must_change_password::text FROM accounts WHERE id = $1`, account); got != "true" {
		t.Fatalf("flag = %s, want true", got)
	}
	if got := queryString(t, h.pool, `SELECT password FROM accounts WHERE id = $1`, account); got != hash {
		t.Fatal("the password changed")
	}
	// AC82 (reactivate line): the number and the id, no email and no name.
	if got := h.rows().activity - activity; got != 1 {
		t.Fatalf("activity lines = %d, want 1", got)
	}
	line := h.lastActivity()
	if !strings.Contains(line, e.EmployeeNumber) || !strings.Contains(line, e.Id) ||
		strings.Contains(line, "@") || strings.Contains(line, "Budi") {
		t.Fatalf("activity line = %q, want the number and the id and no personal value", line)
	}

	wantError(t, h.reactivate(token, e.Id), http.StatusConflict, "")
}

// AC79: an account that a state change suspended has no mark, so the action answers 409. An employee that is not
// ACTIVE answers 409 too, and nothing changes.
func TestAC79_TheActionAnswers409ForAnyOtherCase(t *testing.T) {
	h := newHTTPEnv(t)
	token := h.managerToken()
	reason := h.reason("T_REASON", true)
	statusToken := h.statusToken()

	suspended := h.created(h.body())
	h.moved(statusToken, suspended.Id, "SUSPENDED", reason)
	wantError(t, h.reactivate(token, suspended.Id), http.StatusConflict, "")
	if got := h.accountStatus(suspended.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s, want SUSPENDED", got)
	}

	active := h.created(h.body())
	wantError(t, h.reactivate(token, active.Id), http.StatusConflict, "") // ACTIVE account, no mark

	// A marked account whose employee is SUSPENDED stays disabled: the employee must move to ACTIVE first.
	marked := h.lockedEmployee()
	h.moved(statusToken, marked.Id, "SUSPENDED", reason)
	wantError(t, h.reactivate(token, marked.Id), http.StatusConflict, "")
	if _, locked := h.periodOf(marked.Id); !locked || h.accountStatus(marked.Id) != "SUSPENDED" {
		t.Fatal("a refused reactivation changed the marked account")
	}
}

// AB24: an employee of another company answers 404 and changes nothing.
func TestAB24_AnEmployeeOfAnotherCompanyAnswers404(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.lockedEmployee() // company MDL
	outside := h.scopedActor("scoped-flb", h.companyFLB)
	own := h.scopedActor("scoped-mdl", h.companyMDL)

	rec := h.reactivate(outside, e.Id)
	wantError(t, rec, http.StatusNotFound, "")
	unknown := h.reactivate(outside, missingID)
	wantError(t, unknown, http.StatusNotFound, "")
	// The reply of an outside employee equals the reply of an unknown one but for the request id: no existence leak.
	if message := func(r *httptest.ResponseRecorder) string {
		return strings.SplitN(strings.SplitN(r.Body.String(), `"requestId"`, 2)[0], `"success"`, 2)[1]
	}; message(rec) != message(unknown) {
		t.Fatalf("outside reply %s differs from the unknown reply %s", rec.Body.String(), unknown.Body.String())
	}
	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s after the refusal, want SUSPENDED", got)
	}
	wantStatus(t, h.reactivate(own, e.Id), http.StatusOK)
}

// L381: the action waits for the held employee row and then finishes. Two calls at the same time make one winner
// and one 409.
func TestL381_TheReactivationWaitsForAHeldEmployeeRowAndTwoCallsLeaveOneWinner(t *testing.T) {
	h := newHTTPEnv(t)
	e := h.lockedEmployee()
	token := h.managerToken()
	release := h.holdEmployeeRow(e.Id)

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i := range recs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs[i] = h.reactivate(token, e.Id)
		}()
	}
	h.waitForBlocked(2)
	if got := h.accountStatus(e.Id); got != "SUSPENDED" {
		t.Fatalf("account = %s while the row is held, want SUSPENDED", got)
	}
	release()
	wg.Wait()

	codes := []int{recs[0].Code, recs[1].Code}
	if !(codes[0] == http.StatusOK && codes[1] == http.StatusConflict) && !(codes[0] == http.StatusConflict && codes[1] == http.StatusOK) {
		t.Fatalf("codes = %v, want one 200 and one 409", codes)
	}
	if got := h.accountStatus(e.Id); got != "ACTIVE" {
		t.Fatalf("account = %s, want ACTIVE", got)
	}
}
