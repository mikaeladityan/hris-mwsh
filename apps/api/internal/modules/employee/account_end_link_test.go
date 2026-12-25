package employee_test

import (
	"testing"
)

// T17 (AA-BR12, AA-AB11, AA-AC16): a move of the employee that suspends the account (a resign through OFFBOARDING, or
// SUSPENDED) voids the live account link with ACCOUNT_ENDED. The employee module calls accountadmin.SetStatus, which
// does the void; this test proves the wiring through the status route. The "SetStatus ACTIVE voids nothing" case is
// in internal/platform/accountadmin. The uniform 404 of the redeem is tested in internal/app, because a module test
// cannot import another module (archtest).

func (h *httpEnv) linkVoid(linkID string) (voided bool, reason string) {
	h.t.Helper()
	voided = queryInt(h.t, h.pool, `SELECT count(*)::int FROM account_links WHERE id = $1 AND voided_at IS NOT NULL`, linkID) == 1
	reason = queryString(h.t, h.pool, `SELECT COALESCE((SELECT void_reason FROM account_links WHERE id = $1), '')`, linkID)
	return voided, reason
}

func TestAA_AB11_AResignAndASuspendVoidTheLiveLinkWithAccountEnded(t *testing.T) {
	for _, to := range []string{"OFFBOARDING", "SUSPENDED"} {
		t.Run(to, func(t *testing.T) {
			h := newHTTPEnv(t)
			e := h.created(h.body())
			mustExec(t, h.pool, `UPDATE accounts SET must_change_password = true, activated_at = NULL WHERE id = $1`, h.accountOf(e.Id))
			h.issued(h.managerToken(), e.Id, nil)
			linkID := h.liveLinkID(e.Id)
			if linkID == "" {
				t.Fatal("no live link before the move")
			}

			h.moved(h.statusToken(), e.Id, to, h.reason("T_REASON", true))

			if voided, reason := h.linkVoid(linkID); !voided || reason != "ACCOUNT_ENDED" {
				t.Fatalf("link voided=%v reason=%q after %s, want voided with ACCOUNT_ENDED", voided, reason, to)
			}
			if got := h.liveLinkID(e.Id); got != "" {
				t.Fatalf("live link = %q after %s, want none", got, to)
			}
		})
	}
}
