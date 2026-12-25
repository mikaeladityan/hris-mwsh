package overtime

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The holiday work decision (plan T88, flow.md section 6 rule 5, BR11, BR13). DB tests: CI only.

// AC16, BR13: HR approves 2 units. One credit of 2 units for the record, written inside the transaction of the decision:
// the port sees APPROVED while the committed row still says PROPOSED.
func TestHolidayCreditOnce_AC16(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()

	out, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "Sesuai absensi", int32(row.Revision), newKey())
	if err != nil {
		t.Fatalf("approve: %v", err)
	}

	if out.Replay || out.Record.Status != holidayApproved || out.Record.DecidedByAccountID.String != e.sintaAcc || !out.Record.DecidedAt.Valid {
		t.Fatalf("result = %+v, want an APPROVED record decided by HR", out)
	}
	if out.Record.DecisionNote.String != "Sesuai absensi" {
		t.Fatalf("note = %q", out.Record.DecisionNote.String)
	}
	want := timeoffports.CreditInput{EmployeeID: e.emp, Units: 2, Source: "OVERTIME", RecordID: row.ID, ActorAccountID: e.sintaAcc}
	if e.credit.count() != 1 || e.credit.calls[0] != want {
		t.Fatalf("credit calls = %+v, want one %+v", e.credit.calls, want)
	}
	if e.credit.txStatus != holidayApproved {
		t.Fatalf("status inside the port transaction = %q, want APPROVED", e.credit.txStatus)
	}
	if n := e.commands(row.ID); n != 1 {
		t.Fatalf("command rows = %d, want 1", n)
	}
	var lines int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE email = $1`, e.sintaAcc+"@example.test").Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("activity lines = %d, %v; want 1", lines, err)
	}
}

// AC16: a failing CompCreditor rolls the decision back. The record stays PROPOSED, no command row stays, and the same key
// works again when the port is back.
func TestHolidayCreditFailureKeepsProposed_AC16(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	key := newKey()
	e.credit.fail(errNoLeave)

	_, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), key)

	appError(t, err, http.StatusConflict, CodeCreditFailed)
	after, _ := e.record(holidayDate)
	if after.Status != holidayProposed {
		t.Fatalf("status = %q, want PROPOSED", after.Status)
	}
	if n := e.commands(row.ID); n != 0 {
		t.Fatalf("command rows = %d, want 0", n)
	}
	var decided int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_holiday_work WHERE id = $1 AND decided_at IS NOT NULL`, row.ID).Scan(&decided); err != nil || decided != 0 {
		t.Fatalf("decided rows = %d, %v; want 0", decided, err)
	}

	e.credit.fail(nil)
	if _, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), key); err != nil {
		t.Fatalf("approve after the port is back: %v", err)
	}
}

// AC17, AB2: HR who is the employee of the record gets 403. No credit.
func TestHolidayValidateOwnHR403_AC17(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()

	_, err := e.decide(e.hrOwn(), row.ID, HolidayApprove, "", int32(row.Revision), newKey())

	appError(t, err, http.StatusForbidden, CodeSelfDecision)
	if e.credit.count() != 0 {
		t.Fatalf("credit calls = %d, want 0", e.credit.count())
	}
	if after, _ := e.record(holidayDate); after.Status != holidayProposed {
		t.Fatalf("status = %q, want PROPOSED", after.Status)
	}
}

// AC17: Admin may decide the own record.
func TestHolidayValidateOwnAdminOK_AC17(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	admin := e.hrOwn()
	admin.IsAdmin = true

	out, err := e.decide(admin, row.ID, HolidayApprove, "", int32(row.Revision), newKey())

	if err != nil || out.Record.Status != holidayApproved || e.credit.count() != 1 {
		t.Fatalf("admin own record: %+v, %v, credits %d; want APPROVED and one credit", out.Record.Status, err, e.credit.count())
	}
}

// AC30, BR11: with one of two qualifying orders realized and linked, both decisions give 409 REALIZATION_PENDING, even with
// the matching revision. No credit and no change.
func TestHolidayDecisionNotReady_AC30(t *testing.T) {
	e := newDecideEnv(t)
	first := e.restOrder(holidayDate, "08:00", "12:00")
	e.restOrder(holidayDate, "13:00", "17:00") // no realization yet
	e.realize(first, 240)
	e.run()
	row, _ := e.record(holidayDate)
	if row.Units != 2 || row.Revision != 1 {
		t.Fatalf("record = %+v, want 2 units at revision 1", row)
	}

	_, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", 1, newKey())
	appError(t, err, http.StatusConflict, CodeRealizationPending)
	_, err = e.decide(e.hrActor(), row.ID, HolidayRefuse, "Menunggu realisasi lain", 1, newKey())
	appError(t, err, http.StatusConflict, CodeRealizationPending)

	if e.credit.count() != 0 {
		t.Fatalf("credit calls = %d, want 0", e.credit.count())
	}
	if after, _ := e.record(holidayDate); after.Status != holidayProposed {
		t.Fatalf("status = %q, want PROPOSED", after.Status)
	}
}

// BR11, to3-s0-F5: after the job lowered 2 units to 1 (revision 2), an APPROVE that names revision 1 gives 409
// STALE_PROPOSAL with the current units. Revision 2 credits 1 unit.
func TestHolidayStaleProposal(t *testing.T) {
	e := newDecideEnv(t)
	first := e.restOrder(holidayDate, "08:00", "12:00")
	second := e.restOrder(holidayDate, "13:00", "17:00")
	e.realize(first, 240)
	e.run()
	e.realize(second, 100)
	e.run()
	row, _ := e.record(holidayDate)
	if row.Units != 1 || row.Revision != 2 {
		t.Fatalf("record = %+v, want 1 unit at revision 2", row)
	}

	// tobo-r1-s23-F1: both decisions, with a valid note, get the stale answer with the current proposal.
	for _, d := range []struct{ decision, note string }{{HolidayApprove, ""}, {HolidayRefuse, "Usulan tidak sesuai absensi"}} {
		_, err := e.decide(e.hrActor(), row.ID, d.decision, d.note, 1, newKey())

		appError(t, err, http.StatusConflict, CodeStaleProposal)
		var app *httpx.AppError
		if !errors.As(err, &app) {
			t.Fatalf("%s: error = %v, want an AppError", d.decision, err)
		}
		if got, ok := app.Details.(StaleProposal); !ok || got.ProposedUnits != 1 || got.ProposalRevision != 2 {
			t.Fatalf("%s: details = %#v, want StaleProposal{ProposalRevision: 2, ProposedUnits: 1}", d.decision, app.Details)
		}
		if after, _ := e.record(holidayDate); after.Status != holidayProposed {
			t.Fatalf("%s: status = %q, want PROPOSED", d.decision, after.Status)
		}
	}
	if e.credit.count() != 0 {
		t.Fatalf("credit calls = %d, want 0", e.credit.count())
	}
	if _, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", 2, newKey()); err != nil {
		t.Fatalf("approve at revision 2: %v", err)
	}
	if e.credit.count() != 1 || e.credit.calls[0].Units != 1 {
		t.Fatalf("credit calls = %+v, want one of 1 unit", e.credit.calls)
	}
}

// AB5, S11: a replay of the key answers the stored result and writes no second credit. A roster plus an order candidate of
// one date are one record, so they give one credit. Another key on the decided record gives 409 ALREADY_DECIDED.
func TestHolidayDoubleCredit_AB5(t *testing.T) {
	e := newDecideEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	e.realize(e.restOrder(holidayDate, "18:00", "20:00"), 120)
	e.run()
	if n := e.recordCount(); n != 1 {
		t.Fatalf("records = %d, want 1", n)
	}
	row, _ := e.record(holidayDate)
	key := newKey()

	if _, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), key); err != nil {
		t.Fatalf("approve: %v", err)
	}
	again, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), key)
	if err != nil || !again.Replay || again.Record.Status != holidayApproved {
		t.Fatalf("replay = %+v, %v; want a replay of the APPROVED record", again, err)
	}
	_, err = e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), newKey())
	appError(t, err, http.StatusConflict, CodeAlreadyDecided)
	_, err = e.decide(e.hrActor(), row.ID, HolidayRefuse, "Penolakan yang terlambat", int32(row.Revision), newKey())
	appError(t, err, http.StatusConflict, CodeAlreadyDecided)
	_, err = e.decide(e.hrActor(), row.ID, HolidayRefuse, "Penolakan yang terlambat", int32(row.Revision), key)
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)

	if e.credit.count() != 1 {
		t.Fatalf("credit calls = %d, want 1", e.credit.count())
	}
}

// BR13: REFUSE writes no credit. It stores the note and the decider.
func TestHolidayRefuseWritesNoCredit(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()

	out, err := e.decide(e.hrActor(), row.ID, HolidayRefuse, "Hari itu bukan hari kerja sah", int32(row.Revision), newKey())

	if err != nil || out.Record.Status != holidayRefused || out.Record.DecisionNote.String != "Hari itu bukan hari kerja sah" {
		t.Fatalf("refuse = %+v, %v", out.Record, err)
	}
	if e.credit.count() != 0 {
		t.Fatalf("credit calls = %d, want 0", e.credit.count())
	}
}

// A record with 0 units approves without a credit call (flow.md section 6 rule 5).
func TestHolidayZeroUnitsApproveCallsNoPort(t *testing.T) {
	e := newDecideEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "10:00"))
	e.run()
	row, _ := e.record(holidayDate)
	if row.Units != 0 {
		t.Fatalf("units = %d, want 0", row.Units)
	}

	out, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), newKey())

	if err != nil || out.Record.Status != holidayApproved || e.credit.count() != 0 {
		t.Fatalf("approve 0 units: %v, %v, credits %d", out.Record.Status, err, e.credit.count())
	}
}

// S05, BR15: a record of a company outside the access list and a missing record give the same 404. The own-company list passes.
func TestHolidayDecisionScopeAndMissing(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	outside := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{IDs: []string{e.company2}}}

	_, err := e.decide(outside, row.ID, HolidayApprove, "", int32(row.Revision), newKey())
	appError(t, err, http.StatusNotFound, "")
	_, err = e.decide(e.hrActor(), "00000000-0000-4000-8000-00000000dead", HolidayApprove, "", 1, newKey())
	appError(t, err, http.StatusNotFound, "")

	inside := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{IDs: []string{e.company}}}
	if _, err := e.decide(inside, row.ID, HolidayApprove, "", int32(row.Revision), newKey()); err != nil {
		t.Fatalf("own company: %v", err)
	}
}

// 422: the note and the key are checked before the database is touched.
func TestHolidayDecisionInputErrors(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()

	_, err := e.decide(e.hrActor(), row.ID, HolidayRefuse, "", int32(row.Revision), newKey())
	appError(t, err, http.StatusUnprocessableEntity, "")
	_, err = e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), "")
	appError(t, err, http.StatusUnprocessableEntity, "")
}

// holidayLockPattern matches the statement of the decision that waits for the record lock (LockHolidayWorkInScope).
const holidayLockPattern = "%FROM overtime_holiday_work h JOIN employees%FOR UPDATE OF h%"

// D14, T07: the decision waits for the row lock of the record and reads the revision under it. The holder raises the
// revision before it commits, so a decision that read the revision before the lock would credit a stale proposal.
func TestHolidayDecisionHeldLock(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := store.New(holder).LockHolidayWork(ctx, row.ID); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	if _, err := holder.Exec(ctx, `UPDATE overtime_holiday_work SET proposal_revision = proposal_revision + 1 WHERE id = $1`, row.ID); err != nil {
		t.Fatalf("raise the revision: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.decide(e.hrActor(), row.ID, HolidayApprove, "", int32(row.Revision), newKey())
		done <- err
	}()
	waitForLockWait(t, e.pool, holidayLockPattern)
	select {
	case err := <-done:
		t.Fatalf("decision finished while the lock was held: %v", err)
	default:
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		appError(t, err, http.StatusConflict, CodeStaleProposal)
	case <-time.After(10 * time.Second):
		t.Fatal("decision did not finish after the lock was released")
	}
	if e.credit.count() != 0 {
		t.Fatalf("credit calls = %d, want 0 for a stale revision", e.credit.count())
	}
	if after, _ := e.record(holidayDate); after.Status != holidayProposed {
		t.Fatalf("status = %q, want PROPOSED", after.Status)
	}
}

// S05, BR15 (tobo-r2-r2-s8-F1): a record outside the company access list is not locked, so the call answers 404 at once while
// another transaction holds the record lock. A caller out of scope cannot hold a connection by waiting on a record of another company.
func TestHolidayDecisionOutOfScopeDoesNotWaitForTheLock(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// tobo-r3-r3-s2-F1: the cleanup releases the lock and then waits for the decision goroutine. It runs before the fixture
	// cleanup (LIFO), so a timeout never lets the fixture delete rows under a running decision.
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = holder.Rollback(ctx)
		wg.Wait()
	})
	if _, err := store.New(holder).LockHolidayWork(ctx, row.ID); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	outside := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{IDs: []string{e.company2}}}

	done := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := e.decide(outside, row.ID, HolidayApprove, "", int32(row.Revision), newKey())
		done <- err
	}()

	select {
	case err := <-done:
		appError(t, err, http.StatusNotFound, "")
	case <-time.After(5 * time.Second):
		t.Fatal("the decision of an actor out of scope waited for the record lock")
	}
}

// S05, D03, BR15 (tobo-r1-s21-F1): the employee moves from company A to company B while the decision waits for the row
// lock. The decision then reads company B, so HR of company A gets 404 and no decision, credit, command, or activity
// line is written.
func TestHolidayDecisionCompanyMovedWhileWaiting(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := store.New(holder).LockHolidayWork(ctx, row.ID); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	if _, err := holder.Exec(ctx, `UPDATE employees SET company_id = $2 WHERE id = $1`, e.emp, e.company2); err != nil {
		t.Fatalf("move the employee: %v", err)
	}
	actorOfA := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{IDs: []string{e.company}}}

	done := make(chan error, 1)
	go func() {
		_, err := e.decide(actorOfA, row.ID, HolidayApprove, "", int32(row.Revision), newKey())
		done <- err
	}()
	waitForLockWait(t, e.pool, holidayLockPattern)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		appError(t, err, http.StatusNotFound, "")
	case <-time.After(10 * time.Second):
		t.Fatal("decision did not finish after the lock was released")
	}
	if e.credit.count() != 0 || e.commands(row.ID) != 0 {
		t.Fatalf("credits = %d, commands = %d; want none", e.credit.count(), e.commands(row.ID))
	}
	if after, _ := e.record(holidayDate); after.Status != holidayProposed {
		t.Fatalf("status = %q, want PROPOSED", after.Status)
	}
	var lines int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM logging_activities WHERE email = $1`, e.sintaAcc+"@example.test").Scan(&lines); err != nil || lines != 0 {
		t.Fatalf("activity lines = %d, %v; want 0", lines, err)
	}
}

// D03, T07: an APPROVE and a REFUSE with two keys at the same time. One wins. The other gets 409 ALREADY_DECIDED. A credit
// exists only when the APPROVE won.
func TestHolidayParallelApproveRefuseOneWinner(t *testing.T) {
	e := newDecideEnv(t)
	row := e.rosterRecord()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	decisions := []struct{ decision, note string }{{HolidayApprove, ""}, {HolidayRefuse, "Hari itu bukan hari kerja sah"}}
	for i, d := range decisions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.decide(e.hrActor(), row.ID, d.decision, d.note, int32(row.Revision), newKey())
		}()
	}
	wg.Wait()

	winner := -1
	for i, err := range errs {
		if err == nil {
			if winner >= 0 {
				t.Fatalf("two winners (%v)", errs)
			}
			winner = i
			continue
		}
		appError(t, err, http.StatusConflict, CodeAlreadyDecided)
	}
	if winner < 0 {
		t.Fatalf("no winner (%v), want 1", errs)
	}
	// tobo-r1-s23-F3: the stored status and the credits follow the decision of the winner.
	wantStatus, wantCredits := holidayRefused, 0
	if decisions[winner].decision == HolidayApprove {
		wantStatus, wantCredits = holidayApproved, 1
	}
	after, _ := e.record(holidayDate)
	if after.Status != wantStatus || e.credit.count() != wantCredits {
		t.Fatalf("winner %s: status %s with %d credits, want %s with %d", decisions[winner].decision, after.Status, e.credit.count(), wantStatus, wantCredits)
	}
}
