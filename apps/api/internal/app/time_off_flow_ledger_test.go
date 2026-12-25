package app

// QA round r1 batch A: the permohonan cases that need the real leave ledger and its transaction (QA BB7, BB17, BB28).
// The fakes of the module tests ignore the transaction, so these tests run through the real handler and the real ledger.

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// BB7, P-AC7: the final approval fails in the real ledger (the hold was released, so Use answers 409). The failure rolls
// back the whole approval: the request stays PENDING, the HR step is not APPROVED, and the ledger holds no USE entry.
func TestApprovalFailureKeepsStepAndLedgerClean_BB7(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)

	monday := w.firstFutureDate(14, time.Monday)
	created := w.create(reffy, map[string]any{
		"kind": "TIME_OFF", "leave_type_id": w.leaveTypeID("ANNUAL"), "start_date": dateText(monday), "end_date": dateText(monday.AddDate(0, 0, 1)),
	})
	flowWant(t, w.decide(ragel, created.Id, 1, "APPROVE"), http.StatusOK, "")

	// The hold goes away behind the request, through the real ledger: the next Use cannot find its units.
	if _, err := w.b.Ledger.Release(w.ctx, w.pool, created.Id); err != nil {
		t.Fatal(err)
	}
	before := w.ledgerKinds(reffy.EmployeeID)

	flowWant(t, w.decide(hr, created.Id, 2, "APPROVE"), http.StatusConflict, "LEDGER_CONFLICT")

	got := w.request(hr, created.Id)
	if got.Status != contract.PermohonanStatusPENDING {
		t.Fatalf("status = %s, want PENDING after the failed approval", got.Status)
	}
	if steps := stepStatuses(got); !equalStrings(steps, []string{"ATASAN:APPROVED", "KEY:WAITING"}) {
		t.Fatalf("steps = %v, want the Atasan step APPROVED and the HR step WAITING (no step of the failed approval is stored)", steps)
	}
	after := w.ledgerKinds(reffy.EmployeeID)
	if !slices.Equal(before, after) {
		t.Fatalf("ledger %v after the failed approval, want the unchanged %v", after, before)
	}
	for _, e := range after {
		if len(e) >= 3 && e[:3] == "USE" {
			t.Fatalf("ledger entry %s: a failed approval must write no USE", e)
		}
	}
	if n := w.count(`SELECT count(*) FROM permohonan_steps WHERE request_id = $1 AND step_order = 2 AND decided_at IS NOT NULL`, created.Id); n != 0 {
		t.Fatalf("%d decided HR steps, want 0", n)
	}
}

// cancelDays sends a cancellation of the days (all FULL) for the approved request.
func (w *flowWorld) cancelDays(as *flowPerson, requestID string, days ...time.Time) contract.ResponsePermohonanRequest {
	w.t.Helper()
	list := make([]map[string]any, 0, len(days))
	for _, d := range days {
		list = append(list, map[string]any{"work_date": dateText(d), "day_part": "FULL"})
	}
	rec := w.do(as, http.MethodPost, permohonanPath+"/me/requests/"+requestID+"/cancellations", map[string]any{
		"idempotency_key": flowKey(), "days": list,
	})
	flowWant(w.t, rec, http.StatusCreated, "")
	var out contract.ResponsePermohonanRequest
	flowData(w.t, rec, &out)
	return out
}

// approvedTwoDayLeave files and approves two full days of annual leave (4 units) and returns the request.
func (w *flowWorld) approvedTwoDayLeave(hr, ragel, reffy *flowPerson) (contract.ResponsePermohonanRequest, time.Time, time.Time) {
	w.t.Helper()
	monday := w.firstFutureDate(14, time.Monday)
	tuesday := monday.AddDate(0, 0, 1)
	created := w.create(reffy, map[string]any{
		"kind": "TIME_OFF", "leave_type_id": w.leaveTypeID("ANNUAL"), "start_date": dateText(monday), "end_date": dateText(tuesday),
	})
	w.approveAll(created, ragel, hr)
	if b := w.annualBalance(reffy); b.BalanceUnits != 20 || b.HeldUnits != 0 {
		w.t.Fatalf("balance after the approval = %+v, want 20 / 0", b)
	}
	return created, monday, tuesday
}

// BB17, BB28, P-AC17, P-AC28: the approved cancellation of both days gives 4 units back in the stored balance, in one
// transaction. The units come back only on the final approval, not at the request.
func TestCancellationOfTwoDaysReturnsFourUnits_BB17_BB28(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)
	created, monday, tuesday := w.approvedTwoDayLeave(hr, ragel, reffy)

	cancellation := w.cancelDays(reffy, created.Id, monday, tuesday)
	if cancellation.Kind != contract.PermohonanKindCANCELLATION || cancellation.Status != contract.PermohonanStatusPENDING {
		t.Fatalf("cancellation = %s %s, want a PENDING CANCELLATION", cancellation.Kind, cancellation.Status)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 20 || b.AvailableUnits != 20 {
		t.Fatalf("balance with a pending cancellation = %+v, want 20 / 20: nothing returns before the approval", b)
	}

	w.approveAll(cancellation, ragel, hr)
	if final := w.request(hr, cancellation.Id); final.Status != contract.PermohonanStatusAPPROVED {
		t.Fatalf("cancellation status = %s, want APPROVED", final.Status)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 24 || b.HeldUnits != 0 || b.AvailableUnits != 24 {
		t.Fatalf("balance after the cancellation = %+v, want 24 / 0 / 24 (4 units back)", b)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); !slices.Contains(got, "REVERSAL:2:0") || countOf(got, "REVERSAL:2:0") != 2 {
		t.Fatalf("ledger = %v, want two REVERSAL entries of 2 units", got)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, created.Id); n != 0 {
		t.Fatalf("%d live claims, want 0", n)
	}
}

// BB17: a rejected cancellation leaves the balance and the claims as they were.
func TestCancellationRejectedKeepsBalance_BB17(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)
	created, monday, tuesday := w.approvedTwoDayLeave(hr, ragel, reffy)
	before := w.ledgerKinds(reffy.EmployeeID)

	cancellation := w.cancelDays(reffy, created.Id, monday, tuesday)
	flowWant(t, w.decide(ragel, cancellation.Id, 1, "REJECT"), http.StatusOK, "")
	if got := w.request(hr, cancellation.Id); got.Status != contract.PermohonanStatusREJECTED {
		t.Fatalf("cancellation status = %s, want REJECTED", got.Status)
	}
	if b := w.annualBalance(reffy); b.BalanceUnits != 20 || b.HeldUnits != 0 || b.AvailableUnits != 20 {
		t.Fatalf("balance after the rejection = %+v, want 20 / 0 / 20", b)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); !slices.Equal(got, before) {
		t.Fatalf("ledger = %v after the rejection, want the unchanged %v", got, before)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, created.Id); n != 2 {
		t.Fatalf("%d live claims, want 2", n)
	}
}

func countOf(list []string, want string) int {
	n := 0
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}
