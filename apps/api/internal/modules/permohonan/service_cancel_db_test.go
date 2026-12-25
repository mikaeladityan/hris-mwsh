package permohonan

// DB tests of the cancel and the cancellation (plan T47, CI probe C5). The tables, the locks, the workflow, the activity
// log, and the commands are real. The ledger and the schedule port are fakes that count their calls. Every test starts
// from requests that the real Create and Decide wrote. Today is Wednesday 2027-01-13 until a test moves the clock.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// cancelLedger records Reverse and can refuse Release, on top of the use ledger of the applier tests.
type cancelLedger struct {
	*useRecordLedger
	mu         sync.Mutex
	reverses   []timeoffports.ReverseInput
	releaseErr error
}

func (l *cancelLedger) Reverse(_ context.Context, _ timeoffports.DBTX, in timeoffports.ReverseInput) ([]timeoffports.LedgerEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reverses = append(l.reverses, in)
	return []timeoffports.LedgerEntry{{Kind: "REVERSAL", Bucket: "ANNUAL", Units: 2 * len(in.Days)}}, nil
}

func (l *cancelLedger) Release(ctx context.Context, tx timeoffports.DBTX, requestID string) ([]timeoffports.LedgerEntry, error) {
	if l.releaseErr != nil {
		return nil, l.releaseErr
	}
	return l.useRecordLedger.Release(ctx, tx, requestID)
}

func (l *cancelLedger) reverseCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.reverses)
}

// removingDayChange records the removal of a day exception with the request id and the actor account of the call.
type removingDayChange struct {
	fakeDayChangeApplier
	removed    [][]time.Time
	requestIDs []string
	actors     []string
}

func (f *removingDayChange) Remove(_ context.Context, _ timeoffports.DBTX, requestID string, dates []time.Time, actorAccountID string) error {
	f.removed = append(f.removed, dates)
	f.requestIDs = append(f.requestIDs, requestID)
	f.actors = append(f.actors, actorAccountID)
	return nil
}

type cancelEnv struct {
	*applierEnv
	ledger4    *cancelLedger
	dayChange2 *removingDayChange
	owner      auth.User
}

func newCancelEnv(t *testing.T) *cancelEnv {
	t.Helper()
	a := newApplierEnv(t)
	e := &cancelEnv{applierEnv: a, owner: auth.User{ID: "acc-emp1", Email: "acc-emp1@example.test"}, dayChange2: &removingDayChange{}}
	e.ledger4 = &cancelLedger{useRecordLedger: a.ledger3}
	e.svc.Ledger = e.ledger4
	e.svc.withKindApplier(e.dayChange2, a.attendance)
	e.svc.withRejudge(a.rejudge)
	return e
}

// setToday moves the clock to 10:00 UTC of the date. The work location zone of the fakes is UTC.
func (e *cancelEnv) setToday(d time.Time) {
	e.svc.Now = func() time.Time { return d.Add(10 * time.Hour) }
}

// approvedTimeOff files a request for the owner and lets the Atasan and HR approve it (two steps).
func (e *cancelEnv) approvedTimeOff(t *testing.T, key string, f formInput) store.PermohonanRequest {
	t.Helper()
	got, err := e.svc.Create(e.ctx, e.in(key, e.fixedForm(f)))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, key+"-d1")
	if _, err := e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionApprove, key+"-d2"); err != nil {
		t.Fatal(err)
	}
	if e.request(t, got.Request.ID).Status != store.PermohonanStatusAPPROVED {
		t.Fatal("the request must be APPROVED")
	}
	return got.Request
}

func (e *cancelEnv) submitCancellation(key, targetID string, days ...cancellationDay) (decidedRequest, error) {
	return e.svc.SubmitCancellation(e.ctx, cancellationInput{User: e.owner, TargetID: targetID, Days: days, IdempotencyKey: key})
}

func (e *cancelEnv) cancel(key, id string) (decidedRequest, error) {
	return e.svc.Cancel(e.ctx, cancelInput{User: e.owner, RequestID: id, IdempotencyKey: key})
}

// approveCancellation approves step 1 (must pass) and returns the error of the HR step 2.
func (e *cancelEnv) approveCancellation(t *testing.T, id, key string) error {
	t.Helper()
	e.approveAtasan(t, id, key+"-d1")
	_, err := e.decideAs(e.hr, id, 2, approval.DecisionApprove, key+"-d2")
	return err
}

func (e *cancelEnv) liveClaims(t *testing.T, id string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, id)
}

func (e *cancelEnv) requestCount(t *testing.T) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM permohonan_requests`)
}

func annualOn(start, end time.Time) formInput {
	return timeOff(typeAnnual, start, end, store.PermohonanDayPartFULL)
}

// BR17, BR24: the owner cancels a PENDING request at once. The steps close, the claims and the hold are released.
func TestCancelPending(t *testing.T) {
	e := newCancelEnv(t)
	req := e.submit(t, "k-create", jan18)

	got, err := e.cancel("k-cancel", req.ID)
	if err != nil || got.Replayed || got.Request.Status != store.PermohonanStatusCANCELLED || !got.Request.CancelledAt.Valid || got.Request.CurrentStepOrder.Valid {
		t.Fatalf("result %+v, %v, want a new CANCELLED request with no current step", got.Request, err)
	}
	for _, step := range e.steps(t, req.ID) {
		if step.Status != store.PermohonanStepStatusCANCELLED {
			t.Fatalf("step %d is %s, want CANCELLED", step.StepOrder, step.Status)
		}
	}
	if e.liveClaims(t, req.ID) != 0 {
		t.Fatal("the claims must be released")
	}
	if rel := e.ledger2.released; len(rel) != 1 || rel[0] != req.ID {
		t.Fatalf("released %v, want one release of the request", rel)
	}
	if e.commands(t) != 1 {
		t.Fatalf("%d commands, want 1", e.commands(t))
	}

	// S05: a request of another owner is 404, and nothing changes.
	other := e.submit(t, "k-create-2", jan19)
	_, err = e.svc.Cancel(e.ctx, cancelInput{User: auth.User{ID: "acc-hr"}, RequestID: other.ID, IdempotencyKey: "k-foreign"})
	appError(t, err, 404, CodeNotFound)
	if e.request(t, other.ID).Status != store.PermohonanStatusPENDING {
		t.Fatal("a foreign cancel must change nothing")
	}
}

// AC17: a cancellation names future days of an approved request and runs the same workflow. Past days give 422.
func TestCancellation_AC17(t *testing.T) {
	e := newCancelEnv(t)
	target := e.approvedTimeOff(t, "k-ann", annualOn(day(2027, time.January, 13), day(2027, time.January, 15)))
	e.setToday(day(2027, time.January, 14))

	_, err := e.submitCancellation("k-past", target.ID, full(2027, 1, 13))
	appError(t, err, 422, CodeDayPassed)
	_, err = e.submitCancellation("k-today", target.ID, full(2027, 1, 14))
	appError(t, err, 422, CodeDayPassed)
	if n := e.requestCount(t); n != 1 {
		t.Fatalf("%d requests, want 1: a refused cancellation leaves no row", n)
	}

	got, err := e.submitCancellation("k-ok", target.ID, full(2027, 1, 15))
	if err != nil || got.Replayed || got.Request.Kind != store.PermohonanKindCANCELLATION || got.Request.Status != store.PermohonanStatusPENDING || len(got.Steps) != 2 {
		t.Fatalf("result %+v, %v, want a new PENDING CANCELLATION with the two steps of the process", got.Request, err)
	}
	if got.Request.CancelsRequestID.String != target.ID || got.Request.EmployeeID != target.EmployeeID {
		t.Fatalf("header %+v, want it to cancel the target for the same employee", got.Request)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_cancellation_days WHERE request_id = $1 AND target_request_id = $2`, got.Request.ID, target.ID); n != 1 {
		t.Fatalf("%d stored claims, want 1", n)
	}

	// The approval of the target scheduled its two days; clear them to see the call of the cancellation alone.
	e.rejudge.calls = nil
	if err := e.approveCancellation(t, got.Request.ID, "k-appr"); err != nil {
		t.Fatal(err)
	}
	// The released day loses its excuse, so attendance judges it again (attendance delta §3, rule 2).
	if len(e.rejudge.calls) != 1 || len(e.rejudge.calls[0]) != 1 || !e.rejudge.calls[0][0].Date.Time().Equal(day(2027, time.January, 15)) {
		t.Fatalf("rejudge calls %+v, want one call with the released day", e.rejudge.calls)
	}
	if e.request(t, got.Request.ID).Status != store.PermohonanStatusAPPROVED || e.request(t, target.ID).Status != store.PermohonanStatusAPPROVED {
		t.Fatal("the cancellation and its target must both be APPROVED: the target keeps the days that passed")
	}
	if e.liveClaims(t, target.ID) != 2 {
		t.Fatalf("%d live claims of the target, want 2: only the named day is released", e.liveClaims(t, target.ID))
	}
	// The claim of the named day is the one that is released, not another one (tobp2-r1-r1-s21-F2).
	for _, c := range []struct {
		date     time.Time
		released bool
	}{{day(2027, time.January, 13), false}, {day(2027, time.January, 14), false}, {day(2027, time.January, 15), true}} {
		if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND work_date = $2::date AND (released_at IS NOT NULL) = $3`, target.ID, c.date, c.released); n != 1 {
			t.Fatalf("claim of %s: want released=%v, found %d matching rows", c.date.Format(time.DateOnly), c.released, n)
		}
	}
	if e.ledger4.reverseCount() != 1 {
		t.Fatalf("%d reverses, want 1", e.ledger4.reverseCount())
	}
	rev := e.ledger4.reverses[0]
	if rev.SourceRequestID != target.ID || rev.CancellationID != got.Request.ID || rev.CancellationID == rev.SourceRequestID || rev.ActorAccountID != "acc-hr" ||
		len(rev.Days) != 1 || !rev.Days[0].Equal(day(2027, time.January, 15)) {
		t.Fatalf("reverse %+v, want the target as source, the cancellation as id, one day, the approver as actor", rev)
	}
}

// AC17: a cancellation of a day change removes the future exception through the schedule port.
func TestCancellationDayChange_AC17(t *testing.T) {
	e := newCancelEnv(t)
	change := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, time.January, 19), ChangeKind: dayChangeOff, Reason: "Acara keluarga"}
	got, err := e.svc.Create(e.ctx, e.in("k-dc", change))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, "k-dc-d1")

	c, err := e.submitCancellation("k-cancel", got.Request.ID, full(2027, 1, 19))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, c.Request.ID, "k-cancel-d1")
	if len(e.dayChange2.removed) != 1 || len(e.dayChange2.removed[0]) != 1 || !e.dayChange2.removed[0][0].Equal(day(2027, time.January, 19)) {
		t.Fatalf("removed %v, want the exception of 2027-01-19", e.dayChange2.removed)
	}
	// The exception is stored under the id of the DAY_CHANGE, not under the id of the cancellation, and the actor is
	// the approver who closed the cancellation (tobp2-r1-r1-s21-F3).
	if e.dayChange2.requestIDs[0] != got.Request.ID || e.dayChange2.requestIDs[0] == c.Request.ID || e.dayChange2.actors[0] != "acc-mgr" {
		t.Fatalf("Remove got request %q and actor %q, want the DAY_CHANGE %q and acc-mgr", e.dayChange2.requestIDs[0], e.dayChange2.actors[0], got.Request.ID)
	}
	if e.ledger4.reverseCount() != 0 {
		t.Fatal("a day change makes no ledger call")
	}
}

// AC24: a cancel of an APPROVED request on the request itself is 409 and changes nothing.
func TestCancelApprovedOnTargetRefused_AC24(t *testing.T) {
	e := newCancelEnv(t)
	target := e.approvedTimeOff(t, "k-ann", annualOn(jan18, jan19))
	commands, acts, released := e.commands(t), e.activities(t), len(e.ledger2.released)

	_, err := e.cancel("k-cancel", target.ID)
	appError(t, err, 409, CodeConflict)
	if e.request(t, target.ID).Status != store.PermohonanStatusAPPROVED || e.liveClaims(t, target.ID) != 2 {
		t.Fatal("the request and its claims must stay as they were")
	}
	if e.commands(t) != commands || e.activities(t) != acts || len(e.ledger2.released) != released {
		t.Fatal("a refused cancel stores no command, no activity line, and makes no ledger call")
	}

	// A cancellation of a request that is not APPROVED is 409 too.
	pending := e.submit(t, "k-pending", day(2027, time.January, 20))
	_, err = e.submitCancellation("k-bad", pending.ID, full(2027, 1, 20))
	appError(t, err, 409, CodeConflict)
}

// AC28: one claim that was released after the submit makes the whole approval 409. Nothing changes.
func TestCancellationAllOrNothing_AC28(t *testing.T) {
	e := newCancelEnv(t)
	target := e.approvedTimeOff(t, "k-ann", annualOn(jan18, day(2027, time.January, 20)))

	// A claim released by another path.
	c1, err := e.submitCancellation("k-c1", target.ID, full(2027, 1, 19), full(2027, 1, 20))
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, e.pool, `UPDATE permohonan_day_claims SET released_at = now() WHERE request_id = $1 AND work_date = '2027-01-19'`, target.ID)
	commands := e.commands(t)
	appError(t, e.approveCancellation(t, c1.Request.ID, "k-a1"), 409, CodeConflict)
	cancelState := func(id string) {
		t.Helper()
		if e.request(t, id).Status != store.PermohonanStatusPENDING {
			t.Fatal("the cancellation must stay PENDING")
		}
		if e.steps(t, id)[1].Status != store.PermohonanStepStatusWAITING {
			t.Fatal("the HR step must stay WAITING")
		}
	}
	cancelState(c1.Request.ID)
	if e.liveClaims(t, target.ID) != 2 || e.ledger4.reverseCount() != 0 || e.commands(t) != commands+1 {
		// The +1 is the decision of the Atasan step 1, which committed before the HR step failed. The HR step rolled back.
		t.Fatalf("%d live claims, %d reverses, %d commands: the failed approval must change nothing", e.liveClaims(t, target.ID), e.ledger4.reverseCount(), e.commands(t))
	}

	// One chosen day already passed and one still future: the whole approval is 409.
	e.setToday(day(2027, time.January, 13))
	execSQL(t, e.pool, `UPDATE permohonan_day_claims SET released_at = NULL WHERE request_id = $1`, target.ID)
	c2, err := e.submitCancellation("k-c2", target.ID, full(2027, 1, 19), full(2027, 1, 20))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, c2.Request.ID, "k-a2-d1")
	e.setToday(jan19)
	_, err = e.decideAs(e.hr, c2.Request.ID, 2, approval.DecisionApprove, "k-a2-d2")
	appError(t, err, 409, CodeConflict)
	if e.liveClaims(t, target.ID) != 3 || e.ledger4.reverseCount() != 0 {
		t.Fatalf("%d live claims, %d reverses, want 3 and 0", e.liveClaims(t, target.ID), e.ledger4.reverseCount())
	}

	// Both days active: both release and the ledger is called once for both days.
	e.setToday(day(2027, time.January, 13))
	c3, err := e.submitCancellation("k-c3", target.ID, full(2027, 1, 19), full(2027, 1, 20))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.approveCancellation(t, c3.Request.ID, "k-a3"); err != nil {
		t.Fatal(err)
	}
	if e.liveClaims(t, target.ID) != 1 || e.ledger4.reverseCount() != 1 || len(e.ledger4.reverses[0].Days) != 2 {
		t.Fatalf("%d live claims, %d reverses: want 1 live claim and one Reverse of two days", e.liveClaims(t, target.ID), e.ledger4.reverseCount())
	}
}

// BR24, AC28: the approval locks the cancellation header, then the target header, then the claims. The test holds the
// target header and sees the cancellation header locked while the claims are still free.
func TestCancellationLockOrder(t *testing.T) {
	e := newCancelEnv(t)
	target := e.approvedTimeOff(t, "k-ann", annualOn(jan18, jan19))
	c, err := e.submitCancellation("k-c", target.ID, full(2027, 1, 19))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, c.Request.ID, "k-a-d1")

	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, `SELECT id FROM permohonan_requests WHERE id = $1 FOR UPDATE`, target.ID); err != nil {
		t.Fatal(err)
	}
	var holderPID int
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.decideAs(e.hr, c.Request.ID, 2, approval.DecisionApprove, "k-a-d2")
		done <- err
	}()

	locked := func(sql, id string) bool {
		t.Helper()
		probe, err := e.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = probe.Rollback(ctx) }()
		_, err = probe.Exec(ctx, sql, id)
		if err == nil {
			return false
		}
		if code, _, ok := pgConstraint(err); ok && code == "55P03" {
			return true
		}
		t.Fatalf("probe: %v", err)
		return false
	}
	// Wait until the approval is blocked by the holder of the target header. It has passed the cancellation header
	// lock by then, and a claim lock taken before the target would show as held (tobp2-r1-r1-s21-F1).
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid))`, holderPID).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the approval never waited for the target header")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !locked(`SELECT id FROM permohonan_requests WHERE id = $1 FOR UPDATE NOWAIT`, c.Request.ID) {
		t.Fatal("the approval waits for the target header but does not hold the cancellation header")
	}
	if locked(`SELECT id FROM permohonan_day_claims WHERE request_id = $1 FOR UPDATE NOWAIT`, target.ID) {
		t.Fatal("the claims were locked before the target header: the lock order is cancellation, target, claims")
	}

	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the approval did not finish after the target header was released")
	}
	if e.request(t, c.Request.ID).Status != store.PermohonanStatusAPPROVED || e.liveClaims(t, target.ID) != 1 {
		t.Fatal("the cancellation must be APPROVED and its claim released")
	}
}

// AC22: a cancel writes one activity line in its transaction. A rollback leaves none.
func TestCancelActivityRow_AC22(t *testing.T) {
	e := newCancelEnv(t)
	req := e.submit(t, "k-create", jan18)
	other := e.submit(t, "k-create-2", jan19)
	before := e.activities(t)

	e.ledger4.releaseErr = errors.New("ledger is down")
	if _, err := e.cancel("k-fail", other.ID); err == nil {
		t.Fatal("the cancel must fail when the release fails")
	}
	if e.activities(t) != before || e.request(t, other.ID).Status != store.PermohonanStatusPENDING {
		t.Fatalf("%d activity rows, want %d: a rolled back cancel writes none", e.activities(t), before)
	}

	e.ledger4.releaseErr = nil
	if _, err := e.cancel("k-ok", req.ID); err != nil {
		t.Fatal(err)
	}
	if e.activities(t) != before+1 {
		t.Fatalf("%d activity rows, want %d: one row after the commit", e.activities(t), before+1)
	}

	// The cancellation writes one row at submit, and the decision writes its own.
	target := e.approvedTimeOff(t, "k-ann", annualOn(day(2027, time.January, 20), day(2027, time.January, 20)))
	beforeSubmit := e.activities(t)
	if _, err := e.submitCancellation("k-c", target.ID, full(2027, 1, 20)); err != nil {
		t.Fatal(err)
	}
	if e.activities(t) != beforeSubmit+1 {
		t.Fatalf("%d activity rows, want %d after the cancellation submit", e.activities(t), beforeSubmit+1)
	}
}

// AC27: type sick (deducts nothing): submit, approval, and an approved cancellation make zero ledger calls in total.
func TestSickCancelNoLedgerCalls_AC27(t *testing.T) {
	e := newCancelEnv(t)
	e.ledger.available.Store(0)
	target := e.approvedTimeOff(t, "k-sick", timeOff(typeSick, jan18, time.Time{}, store.PermohonanDayPartFULL))
	c, err := e.submitCancellation("k-c", target.ID, full(2027, 1, 18))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.approveCancellation(t, c.Request.ID, "k-a"); err != nil {
		t.Fatal(err)
	}
	if e.liveClaims(t, target.ID) != 0 {
		t.Fatal("the claim must be released")
	}

	// A PENDING sick request that is cancelled makes no Release call either.
	pending, err := e.svc.Create(e.ctx, e.in("k-sick-2", e.fixedForm(timeOff(typeSick, jan19, time.Time{}, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.cancel("k-cancel", pending.Request.ID); err != nil {
		t.Fatal(err)
	}
	if e.ledger.holdCount() != 0 || e.ledger3.useCount() != 0 || e.ledger4.reverseCount() != 0 || len(e.ledger2.released) != 0 {
		t.Fatalf("%d holds, %d uses, %d reverses, %d releases, want none", e.ledger.holdCount(), e.ledger3.useCount(), e.ledger4.reverseCount(), len(e.ledger2.released))
	}
}

// AC27: annual leave. The approved cancellation makes exactly one Reverse. A second run of the same command makes none.
func TestAnnualOneReverseOnCancel_AC27(t *testing.T) {
	e := newCancelEnv(t)
	target := e.approvedTimeOff(t, "k-ann", annualOn(jan18, time.Time{}))
	c, err := e.submitCancellation("k-c", target.ID, full(2027, 1, 18))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.approveCancellation(t, c.Request.ID, "k-a"); err != nil {
		t.Fatal(err)
	}
	if e.ledger.holdCount() != 1 || e.ledger3.useCount() != 1 || e.ledger4.reverseCount() != 1 {
		t.Fatalf("%d holds, %d uses, %d reverses, want 1, 1, 1", e.ledger.holdCount(), e.ledger3.useCount(), e.ledger4.reverseCount())
	}

	// The same decision again (a lost answer): the stored result returns and the ledger is not called.
	again, err := e.decideAs(e.hr, c.Request.ID, 2, approval.DecisionApprove, "k-a-d2")
	if err != nil || !again.Replayed {
		t.Fatalf("replay %v, %v, want the stored result", again.Replayed, err)
	}
	if e.ledger4.reverseCount() != 1 {
		t.Fatalf("%d reverses after the replay, want 1", e.ledger4.reverseCount())
	}
}

// AC29: the same key, target, and body return the stored result with Replayed set, for both routes.
func TestCancelReplay_AC29(t *testing.T) {
	e := newCancelEnv(t)
	req := e.submit(t, "k-create", jan18)
	first, err := e.cancel("k-cancel", req.ID)
	if err != nil || first.Replayed {
		t.Fatalf("first %v, %v, want a new result", first.Replayed, err)
	}
	acts, commands := e.activities(t), e.commands(t)
	again, err := e.cancel("k-cancel", req.ID)
	if err != nil || !again.Replayed || again.Request.ID != req.ID || again.Request.Status != store.PermohonanStatusCANCELLED {
		t.Fatalf("replay %+v, %v, want the stored CANCELLED result", again.Request.Status, err)
	}
	if e.activities(t) != acts || e.commands(t) != commands || len(e.ledger2.released) != 1 {
		t.Fatal("a replay must write no line, store no command, and make no ledger call")
	}

	target := e.approvedTimeOff(t, "k-ann", annualOn(jan18, jan19))
	one, err := e.submitCancellation("k-c", target.ID, full(2027, 1, 19), full(2027, 1, 18))
	if err != nil || one.Replayed {
		t.Fatalf("first %v, %v, want a new cancellation", one.Replayed, err)
	}
	n := e.requestCount(t)
	two, err := e.submitCancellation("k-c", target.ID, full(2027, 1, 18), full(2027, 1, 19))
	if err != nil || !two.Replayed || two.Request.ID != one.Request.ID {
		t.Fatalf("replay %+v, %v, want the first cancellation back", two.Request.ID, err)
	}
	if e.requestCount(t) != n {
		t.Fatal("a replay must create no request")
	}
}

// AC29: the same key on another target, and for a cancellation on another choice of dates, is 409 and changes no row.
func TestCancelIdempotencyConflict_AC29(t *testing.T) {
	e := newCancelEnv(t)
	a := e.submit(t, "k-create-a", jan18)
	b := e.submit(t, "k-create-b", jan19)
	if _, err := e.cancel("k-same", a.ID); err != nil {
		t.Fatal(err)
	}
	acts, commands := e.activities(t), e.commands(t)
	_, err := e.cancel("k-same", b.ID)
	appError(t, err, 409, CodeIdempotencyConflict)
	if e.request(t, b.ID).Status != store.PermohonanStatusPENDING || e.liveClaims(t, b.ID) != 1 || e.activities(t) != acts || e.commands(t) != commands {
		t.Fatal("the conflict must change no row")
	}

	ta := e.approvedTimeOff(t, "k-ann-a", annualOn(day(2027, time.January, 20), day(2027, time.January, 21)))
	tb := e.approvedTimeOff(t, "k-ann-b", annualOn(day(2027, time.January, 25), day(2027, time.January, 26)))
	if _, err := e.submitCancellation("k-cc", ta.ID, full(2027, 1, 20)); err != nil {
		t.Fatal(err)
	}
	n := e.requestCount(t)
	_, err = e.submitCancellation("k-cc", tb.ID, full(2027, 1, 20))
	appError(t, err, 409, CodeIdempotencyConflict)
	_, err = e.submitCancellation("k-cc", ta.ID, full(2027, 1, 21))
	appError(t, err, 409, CodeIdempotencyConflict)
	if e.requestCount(t) != n || e.liveClaims(t, ta.ID) != 2 || e.liveClaims(t, tb.ID) != 2 {
		t.Fatal("the conflicts must change no row")
	}
}
