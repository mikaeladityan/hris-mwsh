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

	// The Atasan approval alone returns nothing (s0-F3): the balance, the claims, and the ledger stay as before. A
	// return on the first approval, with the HR step only closing the request, fails here.
	flowWant(t, w.decide(ragel, cancellation.Id, 1, "APPROVE"), http.StatusOK, "")
	if b := w.annualBalance(reffy); b.BalanceUnits != 20 || b.HeldUnits != 0 || b.AvailableUnits != 20 {
		t.Fatalf("balance after the Atasan approval = %+v, want 20 / 0 / 20: the units return on the final approval", b)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, created.Id); n != 2 {
		t.Fatalf("%d live claims after the Atasan approval, want 2", n)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); countOf(got, "REVERSAL:2:0") != 0 {
		t.Fatalf("ledger = %v after the Atasan approval, want no REVERSAL", got)
	}

	flowWant(t, w.decide(hr, cancellation.Id, 2, "APPROVE"), http.StatusOK, "")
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

// BB28, P-AC28, D03, s0-F4: the second REVERSAL write fails in the real ledger. The first return rolls back with it:
// the balance stays 20, both claims stay live, the HR step stays WAITING, and the ledger holds no REVERSAL. A
// cancellation that commits each return on its own keeps the first REVERSAL and fails here.
func TestCancellationRollsBackTheFirstReversalWhenTheSecondFails_BB28(t *testing.T) {
	w := newFlowWorld(t, true)
	hr := w.person("Sinta HR", "", hrKeys...)
	ragel := w.person("Ragel", "", atasanKeys...)
	reffy := w.person("Reffy", ragel.EmployeeID)
	w.grantAnnual(hr, reffy.EmployeeID, 12)
	created, monday, tuesday := w.approvedTwoDayLeave(hr, ragel, reffy)
	cancellation := w.cancelDays(reffy, created.Id, monday, tuesday)
	flowWant(t, w.decide(ragel, cancellation.Id, 1, "APPROVE"), http.StatusOK, "")

	// A test-only trigger on the test clone: a REVERSAL insert fails when the employee already has one, which is the
	// case for the second write of the same transaction only. The cleanup drops it.
	// A sequence counts every REVERSAL insert attempt. A sequence is not rolled back, so the count proves that the first
	// write happened and that the second one was reached before the failure (tofinal r2 s0-F1).
	for _, stmt := range []string{
		`CREATE SEQUENCE test_reversal_attempts`,
		`CREATE FUNCTION test_refuse_second_reversal() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.kind::text = 'REVERSAL' THEN
				PERFORM nextval('test_reversal_attempts');
				IF EXISTS (SELECT 1 FROM leave_ledger_entries WHERE employee_id = NEW.employee_id AND kind::text = 'REVERSAL') THEN
					RAISE EXCEPTION 'test: second reversal refused';
				END IF;
			END IF;
			RETURN NEW;
		END $$`,
		`CREATE TRIGGER test_refuse_second_reversal BEFORE INSERT ON leave_ledger_entries FOR EACH ROW EXECUTE FUNCTION test_refuse_second_reversal()`,
	} {
		if _, err := w.pool.Exec(w.ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = w.pool.Exec(w.ctx, `DROP TRIGGER IF EXISTS test_refuse_second_reversal ON leave_ledger_entries`)
		_, _ = w.pool.Exec(w.ctx, `DROP FUNCTION IF EXISTS test_refuse_second_reversal()`)
		_, _ = w.pool.Exec(w.ctx, `DROP SEQUENCE IF EXISTS test_reversal_attempts`)
	})

	rec := w.decide(hr, cancellation.Id, 2, "APPROVE")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: the database refuses the second REVERSAL write\n%s", rec.Code, rec.Body.String())
	}
	var attempts int
	if err := w.pool.QueryRow(w.ctx, `SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM test_reversal_attempts`).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("%d REVERSAL insert attempts, want 2: the first write must happen and the second must fail", attempts)
	}

	if b := w.annualBalance(reffy); b.BalanceUnits != 20 || b.HeldUnits != 0 || b.AvailableUnits != 20 {
		t.Fatalf("balance = %+v, want 20 / 0 / 20: the first return rolled back", b)
	}
	if n := w.count(`SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, created.Id); n != 2 {
		t.Fatalf("%d live claims, want 2", n)
	}
	if got := w.ledgerKinds(reffy.EmployeeID); countOf(got, "REVERSAL:2:0") != 0 {
		t.Fatalf("ledger = %v, want no REVERSAL entry", got)
	}
	got := w.request(hr, cancellation.Id)
	if got.Status != contract.PermohonanStatusPENDING {
		t.Fatalf("cancellation status = %s, want PENDING", got.Status)
	}
	if steps := stepStatuses(got); !equalStrings(steps, []string{"ATASAN:APPROVED", "KEY:WAITING"}) {
		t.Fatalf("steps = %v, want the Atasan step APPROVED and the HR step WAITING", steps)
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
