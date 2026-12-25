package permohonan

// DB tests of the resubmit (plan T46, CI probe C5; BR9, AC8, AB10, AB16). Today is Wednesday 2027-01-13.

import (
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

// rejected files an annual request for the date and lets the Atasan reject it.
func (e *decideEnv) rejected(t *testing.T, key string, start time.Time) store.PermohonanRequest {
	t.Helper()
	r := e.submit(t, key, start)
	if _, err := e.decideAs(e.mgr, r.ID, 1, approval.DecisionReject, "rej-"+key); err != nil {
		t.Fatal(err)
	}
	return e.request(t, r.ID)
}

func (e *decideEnv) resubmitForm(parentID string, start time.Time) formInput {
	f := e.fixedForm(timeOff(typeAnnual, start, time.Time{}, store.PermohonanDayPartFULL))
	f.PreviousRequestID = parentID
	return f
}

// AC8: R2 drops the ATASAN step and waits for the HR step. A resubmit of R2 gives RESUBMIT_LIMIT.
func TestResubmit_AC8(t *testing.T) {
	e := newDecideEnv(t)
	r1 := e.rejected(t, "key-r1", jan18)

	got, err := e.svc.Create(e.ctx, e.in("key-r2", e.resubmitForm(r1.ID, jan18)))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Request.PreviousRequestID.Valid || got.Request.PreviousRequestID.String != r1.ID {
		t.Fatalf("request %+v, want the link to R1", got.Request)
	}
	// The stored steps hold no ATASAN step at all, not even a SKIPPED one (flow.md rule 4, tobp2-r1-r1-s25-F2).
	steps := e.steps(t, got.Request.ID)
	if len(steps) != 1 || steps[0].ApproverKind != store.PermohonanApproverKindKEY || steps[0].Status != store.PermohonanStepStatusWAITING ||
		steps[0].ApproverPermission.String != hrStepKey || steps[0].StepOrder != 2 || got.Request.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("steps %+v current %v, want only the HR step, current", steps, got.Request.CurrentStepOrder)
	}
	if got.Request.Status != store.PermohonanStatusPENDING {
		t.Fatalf("status %s, want PENDING", got.Request.Status)
	}

	if _, err := e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionReject, "rej-r2"); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Create(e.ctx, e.in("key-r3", e.resubmitForm(got.Request.ID, jan19)))
	appError(t, err, 422, CodeResubmitLimit)

	// A second resubmit of R1 is refused by the unique index of BR9 and maps to RESUBMIT_LIMIT.
	_, err = e.svc.Create(e.ctx, e.in("key-r2b", e.resubmitForm(r1.ID, jan19)))
	appError(t, err, 422, CodeResubmitLimit)
}

// AC8, BR9: employee two files a resubmit of a rejected request of employee one (the Atasan rejected R1 of emp1). The
// answer is the 422 RESUBMIT_INVALID of an unknown id, with the same message, and nothing is written.
func TestResubmitForeignParent_AC8(t *testing.T) {
	e := newDecideEnv(t)
	r1 := e.rejected(t, "key-r1", jan18)
	before := e.count(t, `SELECT count(*) FROM permohonan_requests`)

	foreign := e.fixedForm(timeOff(typeAnnual, jan19, time.Time{}, store.PermohonanDayPartFULL))
	foreign.EmployeeID, foreign.PreviousRequestID = e.emp2, r1.ID
	_, errForeign := e.svc.Create(e.ctx, createInput{Form: foreign, CreatorAccountID: "acc-emp2", IdempotencyKey: "key-foreign"})
	appError(t, errForeign, 422, CodeResubmitInvalid)

	unknown := foreign
	unknown.PreviousRequestID = "no-such-request"
	_, errUnknown := e.svc.Create(e.ctx, createInput{Form: unknown, CreatorAccountID: "acc-emp2", IdempotencyKey: "key-unknown"})
	appError(t, errUnknown, 422, CodeResubmitInvalid)
	if errForeign.Error() != errUnknown.Error() {
		t.Fatalf("a foreign parent answers %q, an unknown parent %q: the answers must match", errForeign, errUnknown)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != before {
		t.Fatalf("%d requests, want %d: a refused resubmit leaves no row", n, before)
	}
}

// AB16: an unknown parent, a parent that is not rejected, and a parent of another type give RESUBMIT_INVALID.
func TestResubmitInvalidParents_AB16(t *testing.T) {
	e := newDecideEnv(t)
	pending := e.submit(t, "key-p", jan18)

	_, err := e.svc.Create(e.ctx, e.in("key-a", e.resubmitForm("no-such-request", jan19)))
	appError(t, err, 422, CodeResubmitInvalid)
	_, err = e.svc.Create(e.ctx, e.in("key-b", e.resubmitForm(pending.ID, jan19)))
	appError(t, err, 422, CodeResubmitInvalid)

	r1 := e.rejected(t, "key-r1", day(2027, time.January, 20))
	other := e.fixedForm(timeOff(typeSick, day(2027, time.January, 21), time.Time{}, store.PermohonanDayPartFULL))
	other.PreviousRequestID = r1.ID
	_, err = e.svc.Create(e.ctx, e.in("key-c", other))
	appError(t, err, 422, CodeResubmitInvalid)
	if n := e.count(t, `SELECT count(*) FROM permohonan_requests`); n != 2 {
		t.Fatalf("%d requests, want 2: a refused resubmit leaves no row", n)
	}
}

// AB10, BR9: the chain R1, R2, R3 stops at R3 with RESUBMIT_LIMIT.
func TestResubmitChainLimit(t *testing.T) {
	e := newDecideEnv(t)
	r1 := e.rejected(t, "key-r1", jan18)
	r2got, err := e.svc.Create(e.ctx, e.in("key-r2", e.resubmitForm(r1.ID, jan18)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.decideAs(e.hr, r2got.Request.ID, 2, approval.DecisionReject, "rej-r2"); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Create(e.ctx, e.in("key-r3", e.resubmitForm(r2got.Request.ID, jan19)))
	appError(t, err, 422, CodeResubmitLimit)
}
