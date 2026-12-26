package settings_test

import (
	"net/http"
	"testing"
)

// CODE r1 I: a stored hash that VerifyPassword cannot parse is an internal error on the approval, not PASSWORD_INCORRECT.
func TestCodeR1I_ABrokenStoredHashRefusesTheApprovalWith500(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	checker := e.approver()
	mustExec(t, e.pool, `UPDATE accounts SET password = 'not-a-phc-hash' WHERE id = $1`, checker.ID)

	body := wantError(t, e.approve(checker, c.Id, checkerPassword), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR")
	if body["message"] != "Internal Server Error" {
		t.Fatalf("message = %v, want Internal Server Error", body["message"])
	}
	if st := e.changeRowByID(c.Id).Status; st != "pending" {
		t.Fatalf("status = %s, want pending", st)
	}
}
