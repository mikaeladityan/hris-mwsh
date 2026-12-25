package overtime

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"

	"github.com/jackc/pgx/v5"
)

const reasonRestNotCounted = "Istirahat tidak dihitung"

// AB3, BR8: a value above the proposal gives 422 and writes nothing.
func TestVerifyInflated_AB3(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)

	_, err := e.verify(e.sinta(), r, 100, reasonRestNotCounted, 0, newKey())

	appError(t, err, http.StatusUnprocessableEntity, CodeVerifyAboveProposal)
	if n := len(e.verifications(r.ID)); n != 0 {
		t.Fatalf("verification rows = %d, want 0", n)
	}
	if got := e.realizationStatus(r.ID); got != "PROPOSED" {
		t.Fatalf("status = %s, want PROPOSED", got)
	}
}

// D13, tobo-r1-s35-F1: a direct service call with -1 minutes and a valid reason gives 422 on verified_minutes and no revision.
func TestVerifyNegativeMinutes(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)

	_, err := e.verify(e.sinta(), r, -1, reasonRestNotCounted, 0, newKey())

	appError(t, err, http.StatusUnprocessableEntity, "")
	// The reason is valid, so the issue must name the minutes, not the reason (tobo-r2-r2-s14-F1).
	if got := validationFields(t, err); len(got) != 1 || got[0] != "verified_minutes" {
		t.Fatalf("fields = %v, want [verified_minutes]", got)
	}
	if n := len(e.verifications(r.ID)); n != 0 {
		t.Fatalf("verification rows = %d, want 0", n)
	}
	if got := e.realizationStatus(r.ID); got != "PROPOSED" {
		t.Fatalf("status = %s, want PROPOSED", got)
	}
}

// AC11: 100 of 90 gives 422. 60 with a reason is stored with the account and the activity line.
func TestVerifyLowerOnly_AC11(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	_, err := e.verify(e.sinta(), r, 100, reasonRestNotCounted, 0, newKey())
	appError(t, err, http.StatusUnprocessableEntity, CodeVerifyAboveProposal)

	out := e.mustVerify(e.sinta(), r, 60, reasonRestNotCounted, 0)

	if out.Replay || out.Verification.RevisionNo != 1 || out.Verification.VerifiedMinutes != 60 {
		t.Fatalf("result = %+v", out)
	}
	if out.Verification.Reason != reasonRestNotCounted || out.Verification.VerifiedByAccountID != e.sintaAcc {
		t.Fatalf("stored row = %+v", out.Verification)
	}
	if out.Realization.Status != "VERIFIED" || e.realizationStatus(r.ID) != "VERIFIED" {
		t.Fatalf("status = %s, want VERIFIED", out.Realization.Status)
	}
	var lines int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM logging_activities WHERE email = $1`, e.sintaAcc+"@example.test").Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("activity lines = %d, %v; want 1", lines, err)
	}
}

// AC11, BR8, tobo-r1-s36-F1: the result of a verification reads back with the day type and the compensation of the order.
// A rest-day COMP_LEAVE order shows a wrong classification, because the default is a workday with PAY.
func TestVerifyReadsBackDayTypeAndCompensation_AC11(t *testing.T) {
	e := newVerifyEnv(t)
	created := e.mustCreate(e.request(sat, "10:00", "14:00", "COMP_LEAVE"))
	e.approve(e.dimasCaller(), created.Order.ID, 1)
	e.approve(e.sintaCaller(), created.Order.ID, 2)
	approved := e.order(created.Order.ID)
	accepted, err := e.svc.AcceptOrder(e.ctx, e.reffy(), CommandInput{OrderID: approved.ID, ExpectedVersion: approved.RowVersion, Key: newKey()})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	r, err := store.New(e.pool).InsertRealization(context.Background(), store.InsertRealizationParams{
		OrderID: accepted.ID, ProposedMinutes: 240, WorkedIntervals: []byte(`[]`), Now: pgTime(orderNow),
	})
	if err != nil {
		t.Fatalf("insert realization: %v", err)
	}

	e.mustVerify(e.sinta(), r, 60, reasonRestNotCounted, 0)

	view, err := e.svc.ReadRealization(e.ctx, e.sinta(), r.ID)
	if err != nil {
		t.Fatalf("ReadRealization: %v", err)
	}
	if len(view.Verifications) != 1 || view.Verifications[0].VerifiedMinutes != 60 {
		t.Fatalf("history = %+v, want one revision of 60 minutes", view.Verifications)
	}
	if view.Row.DayType != "WEEKLY_REST" || view.Row.Compensation != "COMP_LEAVE" {
		t.Fatalf("day type %q and compensation %q, want WEEKLY_REST and COMP_LEAVE", view.Row.DayType, view.Row.Compensation)
	}
}

// The first verification at the proposal with no reason stores the automatic text.
func TestVerifyKeepsProposalWithAutomaticReason(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)

	out := e.mustVerify(e.sinta(), r, 90, "", 0)

	if out.Verification.Reason != autoVerifyReason || out.Verification.VerifiedMinutes != 90 {
		t.Fatalf("stored row = %+v", out.Verification)
	}
}

// A lower value with no reason, or a short reason, gives 422 on the field and writes nothing (AC26).
func TestVerifyReasonRequired(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)

	for _, reason := range []string{"", "pendek"} {
		_, err := e.verify(e.sinta(), r, 60, reason, 0, newKey())
		appError(t, err, http.StatusUnprocessableEntity, "")
	}
	if n := len(e.verifications(r.ID)); n != 0 {
		t.Fatalf("verification rows = %d, want 0", n)
	}
}

// AC26, BR14: two HR users load revision 0. A wins, B gets 409. A correction back to the proposal needs the reason that HR wrote.
func TestVerifyRevision_AC26(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	e.mustVerify(e.sinta(), r, 60, reasonRestNotCounted, 0)

	_, err := e.verify(e.sintaTwo(), r, 70, "Catatan absensi lain", 0, newKey())
	appError(t, err, http.StatusConflict, CodeStaleVersion)

	_, err = e.verify(e.sintaTwo(), r, 90, "", 1, newKey())
	appError(t, err, http.StatusUnprocessableEntity, "")
	if n := len(e.verifications(r.ID)); n != 1 {
		t.Fatalf("verification rows = %d, want 1", n)
	}

	out := e.mustVerify(e.sintaTwo(), r, 90, "Koreksi: absensi sudah benar", 1)

	if out.Verification.RevisionNo != 2 || out.Verification.Reason != "Koreksi: absensi sudah benar" {
		t.Fatalf("correction = %+v", out.Verification)
	}
	rows := e.verifications(r.ID)
	if len(rows) != 2 || rows[0].VerifiedMinutes != 60 || rows[1].VerifiedMinutes != 90 {
		t.Fatalf("history = %+v", rows)
	}
}

// AC26, S11, T08: the stored key answers the first result even though the revision has moved on. The check of the
// revision runs only for a new command. The same key with another body or another realization gives 409.
func TestVerifyReplayBeforeRevision_AC26(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	key := newKey()
	first, err := e.verify(e.sinta(), r, 60, reasonRestNotCounted, 0, key)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	e.mustVerify(e.sintaTwo(), r, 80, "Koreksi dari HR kedua", 1)

	again, err := e.verify(e.sinta(), r, 60, reasonRestNotCounted, 0, key)

	if err != nil {
		t.Fatalf("replay with an old revision: %v", err)
	}
	if !again.Replay || again.Verification.ID != first.Verification.ID || again.Verification.RevisionNo != 1 {
		t.Fatalf("replay = %+v, want the first row", again)
	}
	if n := len(e.verifications(r.ID)); n != 2 {
		t.Fatalf("verification rows = %d, want 2", n)
	}

	_, err = e.verify(e.sinta(), r, 50, reasonRestNotCounted, 0, key)
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)

	other := e.proposedSecond()
	_, err = e.verify(e.sinta(), other, 60, reasonRestNotCounted, 0, key)
	appError(t, err, http.StatusConflict, CodeIdempotencyConflict)
}

// proposedSecond makes a second realization of another employee order date, for a key that targets another row.
func (e *verifyEnv) proposedSecond() store.OvertimeRealization {
	return e.proposed("2027-03-10", "18:00", "19:30", 90)
}

// AB2: HR verifies no own overtime. Reffy holds the key in this test and is the employee of the order.
func TestVerifySelf403(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)

	_, err := e.verify(e.reffy(), r, 60, reasonRestNotCounted, 0, newKey())

	appError(t, err, http.StatusForbidden, CodeSelfDecision)
	if n := len(e.verifications(r.ID)); n != 0 {
		t.Fatalf("verification rows = %d, want 0", n)
	}
}

// BR15, S05: a caller outside the company access list gets the 404 of a missing row. A missing key gives 422.
func TestVerifyScopeAndInput(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)

	outside := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{IDs: []string{e.company2}}}
	_, err := e.verify(outside, r, 60, reasonRestNotCounted, 0, newKey())
	appError(t, err, http.StatusNotFound, "")

	_, err = e.verify(e.sinta(), store.OvertimeRealization{ID: "00000000-0000-4000-8000-00000000dead"}, 60, reasonRestNotCounted, 0, newKey())
	appError(t, err, http.StatusNotFound, "")

	_, err = e.verify(e.sinta(), r, 60, reasonRestNotCounted, 0, "")
	appError(t, err, http.StatusUnprocessableEntity, "")
	if n := len(e.verifications(r.ID)); n != 0 {
		t.Fatalf("verification rows = %d, want 0", n)
	}
}

// D14, T07: the verify waits for the lock of the realization row. After the holder commits, it runs on the locked row.
func TestVerifyHeldLockOnRealization(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := store.New(holder).LockRealization(ctx, r.ID); err != nil {
		t.Fatalf("hold lock: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.verify(e.sinta(), r, 60, reasonRestNotCounted, 0, newKey())
		done <- err
	}()
	// tobo-r1-s36-F2: wait until PostgreSQL shows a backend that waits on the lock with the FOR UPDATE read of the
	// realization. A service that skipped LockRealization would wait later, on a write, and fail this wait.
	waitForLockWait(t, e.pool, "%overtime_realizations WHERE id%FOR UPDATE%")
	select {
	case err := <-done:
		t.Fatalf("verify finished while the lock was held: %v", err)
	default:
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("verify after release: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("verify did not finish after the lock was released")
	}
	if n := len(e.verifications(r.ID)); n != 1 {
		t.Fatalf("verification rows = %d, want 1", n)
	}
}

// S13, T07: two HR users send revision 0 at the same time. One row wins, the other gets 409 STALE_VERSION.
func TestVerifyParallelRevisionOneWinner(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	actors := []Actor{e.sinta(), e.sintaTwo()}
	errs := make([]error, len(actors))
	var wg sync.WaitGroup
	for i := range actors {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.verify(actors[i], r, 60, reasonRestNotCounted, 0, newKey())
		}()
	}
	wg.Wait()

	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
			continue
		}
		appError(t, err, http.StatusConflict, CodeStaleVersion)
	}
	if wins != 1 || len(e.verifications(r.ID)) != 1 {
		t.Fatalf("wins = %d, rows = %d; want 1 and 1", wins, len(e.verifications(r.ID)))
	}
}

// T08: two parallel calls with one key make one row. Both answer success, one of them as a replay.
func TestVerifyParallelSameKeyOneEffect(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	key := newKey()
	results := make([]VerifyResult, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = e.verify(e.sinta(), r, 60, reasonRestNotCounted, 0, key)
		}()
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			t.Fatalf("parallel same key: %v", err)
		}
	}
	if len(e.verifications(r.ID)) != 1 || results[0].Verification.ID != results[1].Verification.ID {
		t.Fatalf("rows = %d, ids %s and %s; want one row", len(e.verifications(r.ID)), results[0].Verification.ID, results[1].Verification.ID)
	}
	// tobo-r1-s36-F3: exactly one of the two answers is the replay.
	if results[0].Replay == results[1].Replay {
		t.Fatalf("replay flags = %v and %v, want one replay and one first answer", results[0].Replay, results[1].Replay)
	}
}

// BR14: the verification row never changes. The trigger refuses an UPDATE, so a service bug cannot rewrite history.
func TestVerifyRowIsAppendOnly(t *testing.T) {
	e := newVerifyEnv(t)
	r := e.proposed("2027-03-09", "18:00", "19:30", 90)
	out := e.mustVerify(e.sinta(), r, 60, reasonRestNotCounted, 0)

	err := db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE overtime_verifications SET verified_minutes = 90 WHERE id = $1`, out.Verification.ID)
		return err
	})
	if err == nil {
		t.Fatal("UPDATE of a verification row succeeded")
	}
}
