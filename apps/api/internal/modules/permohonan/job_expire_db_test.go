package permohonan

// DB tests of the expire job (plan T49, CI probe C5; README BR18, BR24, AC18). The tables, the locks, the steps, the
// notifications, and the activity log are real. The ledger is a fake that records Release. Every request comes from
// the real Create. The clock is "today" (Wednesday 2027-01-13, 10:00 UTC) until a test moves it.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// at moves the clock to 10:00 UTC of the date. The work location zone of the fakes is UTC.
func (e *decideEnv) at(d time.Time) { e.atTime(d.Add(10 * time.Hour)) }

func (e *decideEnv) atTime(moment time.Time) { e.svc.Now = func() time.Time { return moment } }

func (e *decideEnv) status(t *testing.T, id string) store.PermohonanStatus {
	t.Helper()
	return e.request(t, id).Status
}

func (e *decideEnv) runExpire(t *testing.T) runResult {
	t.Helper()
	res, err := e.svc.expireRun(context.Background())
	if err != nil {
		t.Fatalf("expire run: %v", err)
	}
	return res
}

// sick files an own sick request for emp1 that starts on a past date (a back-dated request inside the limit, AC12).
func (e *decideEnv) sick(t *testing.T, key string, start time.Time) store.PermohonanRequest {
	t.Helper()
	got, err := e.svc.Create(e.ctx, e.in(key, e.fixedForm(timeOff(typeSick, start, time.Time{}, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	return got.Request
}

// hrBackdated files an annual request on behalf of emp1 by an HR account, beyond the backdate limit (BR11).
func (e *decideEnv) hrBackdated(t *testing.T, key string, start time.Time) store.PermohonanRequest {
	t.Helper()
	form := onBehalf(e.fixedForm(timeOff(typeAnnual, start, time.Time{}, store.PermohonanDayPartFULL)))
	ctx := auth.WithUser(context.Background(), auth.User{ID: "acc-hr", Email: "acc-hr@example.test"})
	got, err := e.svc.Create(ctx, createInput{Form: form, CreatorAccountID: "acc-hr", IdempotencyKey: key})
	if err != nil {
		t.Fatal(err)
	}
	return got.Request
}

func wantRequestStatus(t *testing.T, e *decideEnv, id string, want store.PermohonanStatus, when string) {
	t.Helper()
	if got := e.status(t, id); got != want {
		t.Fatalf("%s: status %s, want %s", when, got, want)
	}
}

// AC18: the first date passes (ahead), the review window of an own back-dated request, and the window of HR on behalf.
func TestExpireJob_AC18(t *testing.T) {
	e := newDecideEnv(t)
	ahead := e.submit(t, "k-ahead", jan18)
	ownSick := e.sick(t, "k-sick", day(2027, time.January, 11))
	hr := e.hrBackdated(t, "k-hr", day(2027, time.January, 6))

	e.at(day(2027, time.January, 14))
	e.runExpire(t)
	wantRequestStatus(t, e, ahead.ID, store.PermohonanStatusPENDING, "ahead, 01-14")
	wantRequestStatus(t, e, ownSick.ID, store.PermohonanStatusPENDING, "own sick, the day after the submit")
	wantRequestStatus(t, e, hr.ID, store.PermohonanStatusPENDING, "HR on behalf, the day after the submit")

	e.at(jan18)
	e.runExpire(t)
	wantRequestStatus(t, e, ahead.ID, store.PermohonanStatusPENDING, "ahead, on the first date")

	e.at(jan19)
	res := e.runExpire(t)
	if res.Done != 1 {
		t.Fatalf("run result %+v, want one request expired", res)
	}
	wantRequestStatus(t, e, ahead.ID, store.PermohonanStatusEXPIRED, "ahead, the day after the first date")
	wantRequestStatus(t, e, ownSick.ID, store.PermohonanStatusPENDING, "own sick, inside the window")

	e.at(day(2027, time.January, 20))
	e.runExpire(t)
	wantRequestStatus(t, e, ownSick.ID, store.PermohonanStatusPENDING, "own sick, the last day of the window")
	wantRequestStatus(t, e, hr.ID, store.PermohonanStatusPENDING, "HR on behalf, the last day of the window")

	e.at(day(2027, time.January, 21))
	e.runExpire(t)
	wantRequestStatus(t, e, ownSick.ID, store.PermohonanStatusEXPIRED, "own sick, the day after the window")
	wantRequestStatus(t, e, hr.ID, store.PermohonanStatusEXPIRED, "HR on behalf, the day after the window")

	got := e.request(t, ahead.ID)
	if !got.ExpiredAt.Valid || got.DecidedAt.Valid || got.CancelledAt.Valid || got.CurrentStepOrder.Valid {
		t.Fatalf("header %+v, want only expired_at set and no current step", got)
	}
	for _, step := range e.steps(t, ahead.ID) {
		if step.Status != store.PermohonanStepStatusEXPIRED || !step.DecidedAt.Valid {
			t.Fatalf("step %d is %s, want EXPIRED with decided_at", step.StepOrder, step.Status)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, ahead.ID); n != 0 {
		t.Fatalf("%d live claims after expiry, want 0", n)
	}
}

// AC18, top2-s4-F8, top2-s5-F6: the requester account gets exactly one notice after the commit, no other account gets
// one, and a second run and a retry leave the count at one.
func TestExpireNotifiesRequesterOnce_AC18(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-notice", jan18)
	accounts := []string{"acc-emp1", "acc-mgr", "acc-hr", "acc-hr2"}
	before := map[string]int{}
	for _, a := range accounts {
		before[a] = e.notices(t, a)
	}
	total := e.count(t, `SELECT count(*) FROM notifications`)

	e.at(jan19)
	e.runExpire(t)
	e.runExpire(t)
	e.at(day(2027, time.January, 25))
	e.runExpire(t)

	if got := e.notices(t, "acc-emp1") - before["acc-emp1"]; got != 1 {
		t.Fatalf("the requester got %d new notices, want exactly 1", got)
	}
	for _, a := range accounts[1:] {
		if got := e.notices(t, a) - before[a]; got != 0 {
			t.Fatalf("%s got %d new notices, want 0", a, got)
		}
	}
	if got := e.count(t, `SELECT count(*) FROM notifications`) - total; got != 1 {
		t.Fatalf("%d new notices in all, want 1", got)
	}
	var link string
	if err := e.pool.QueryRow(context.Background(), `SELECT link FROM notifications WHERE account_id = 'acc-emp1' ORDER BY created_at DESC LIMIT 1`).Scan(&link); err != nil || link != "/me/permohonan/"+req.ID {
		t.Fatalf("notice link %q, %v, want the own request screen", link, err)
	}
}

// failingRelease refuses Release, so the expire transaction rolls back.
type failingRelease struct {
	timeoffports.Ledger
	err error
}

func (f failingRelease) Release(context.Context, timeoffports.DBTX, string) ([]timeoffports.LedgerEntry, error) {
	return nil, f.err
}

// A failed item rolls back with its notice and its status. The run reports the failure, so River retries. The retry
// expires the request and sends the one notice.
func TestExpireRetryAfterFailure_AC18(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-retry", jan18)
	good := e.svc.Ledger
	e.svc.Ledger = failingRelease{Ledger: good, err: errors.New("ledger down")}
	before := e.notices(t, "acc-emp1")

	e.at(jan19)
	res, err := e.svc.expireRun(context.Background())
	if err == nil || res.Failed != 1 {
		t.Fatalf("run %+v, %v, want one failed item and an error for the retry", res, err)
	}
	wantRequestStatus(t, e, req.ID, store.PermohonanStatusPENDING, "after the failed run")
	if got := e.notices(t, "acc-emp1") - before; got != 0 {
		t.Fatalf("%d notices after a rolled back run, want 0", got)
	}

	e.svc.Ledger = good
	e.runExpire(t)
	e.runExpire(t)
	wantRequestStatus(t, e, req.ID, store.PermohonanStatusEXPIRED, "after the retry")
	if got := e.notices(t, "acc-emp1") - before; got != 1 {
		t.Fatalf("%d notices after the retry, want 1", got)
	}
}

// BR18: the job never expires ATTENDANCE or CANCELLATION, even when their date is long past.
func TestExpireNeverAttendance(t *testing.T) {
	e := newCancelEnv(t)
	proposed := time.Date(2027, 1, 12, 8, 0, 0, 0, time.UTC)
	att := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2027, time.January, 12), AttendanceKind: attendanceports.RequestForgotClockIn, ProposedIn: &proposed}
	got, err := e.svc.Create(e.ctx, e.in("k-att", att))
	if err != nil {
		t.Fatal(err)
	}
	approved := e.approvedTimeOff(t, "k-approved", annualOn(jan19, time.Time{}))
	cancellation, err := e.submitCancellation("k-cancellation", approved.ID, cancellationDay{Date: jan19, Part: store.PermohonanDayPartFULL})
	if err != nil {
		t.Fatal(err)
	}

	e.setToday(day(2027, time.March, 1))
	res, err := e.svc.expireRun(context.Background())
	if err != nil || res.Done != 0 {
		t.Fatalf("run %+v, %v, want nothing expired", res, err)
	}
	if e.request(t, got.Request.ID).Status != store.PermohonanStatusPENDING || e.request(t, cancellation.Request.ID).Status != store.PermohonanStatusPENDING {
		t.Fatal("an ATTENDANCE or CANCELLATION request expired")
	}
	if row, err := e.q.GetAttendance(context.Background(), got.Request.ID); err != nil || !row.Open {
		t.Fatalf("attendance %+v, %v, want it still open", row, err)
	}
}

// BR24, flow.md: the expire releases the hold of a deducting type once. A type that deducts nothing makes no call.
func TestExpireReleasesHold(t *testing.T) {
	e := newDecideEnv(t)
	annual := e.submit(t, "k-annual", jan18)
	sick := e.sick(t, "k-sick", day(2027, time.January, 11))
	activitiesBefore := e.activities(t)

	e.at(day(2027, time.January, 21))
	e.runExpire(t)
	e.runExpire(t)

	e.ledger2.mu.Lock()
	released := append([]string(nil), e.ledger2.released...)
	e.ledger2.mu.Unlock()
	if len(released) != 1 || released[0] != annual.ID {
		t.Fatalf("Release calls %v, want exactly one for %s (the sick request deducts nothing)", released, annual.ID)
	}
	wantRequestStatus(t, e, sick.ID, store.PermohonanStatusEXPIRED, "sick request")
	if got := e.activities(t) - activitiesBefore; got != 2 {
		t.Fatalf("%d new activity lines, want one for each expired request (S02)", got)
	}
}

// BR18 (tobp2-r1-r1-s6-F2): a DAY_CHANGE request expires like a TIME_OFF request, the day after its work date.
func TestExpireDayChange_BR18(t *testing.T) {
	e := newDecideEnv(t)
	change := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindDAYCHANGE, WorkDate: jan19, ChangeKind: dayChangeOff, Reason: "Acara keluarga"}
	got, err := e.svc.Create(e.ctx, e.in("k-day-change", change))
	if err != nil {
		t.Fatal(err)
	}

	e.at(jan19)
	e.runExpire(t)
	wantRequestStatus(t, e, got.Request.ID, store.PermohonanStatusPENDING, "day change, on the work date")

	e.at(day(2027, time.January, 20))
	if res := e.runExpire(t); res.Done != 1 {
		t.Fatalf("run %+v, want the day change expired", res)
	}
	wantRequestStatus(t, e, got.Request.ID, store.PermohonanStatusEXPIRED, "day change, the day after the work date")
}

// BR18, AC18 (tobp2-r1-r1-s6-F3): a request that HR filed for the employee notifies the employee, the requester, and
// not the HR account that created it. A job that sent the notice to the creator would fail here.
func TestExpireNotifiesRequesterNotCreator_AC18(t *testing.T) {
	e := newDecideEnv(t)
	req := e.hrBackdated(t, "k-hr-notice", day(2027, time.January, 6))
	empBefore, hrBefore := e.notices(t, "acc-emp1"), e.notices(t, "acc-hr")

	e.at(day(2027, time.January, 21))
	e.runExpire(t)
	e.runExpire(t)

	wantRequestStatus(t, e, req.ID, store.PermohonanStatusEXPIRED, "HR on behalf, after the window")
	if got := e.notices(t, "acc-emp1") - empBefore; got != 1 {
		t.Fatalf("the employee got %d new notices, want exactly 1", got)
	}
	if got := e.notices(t, "acc-hr") - hrBefore; got != 0 {
		t.Fatalf("the HR creator got %d new notices, want 0", got)
	}
}

// BR24, D03 (tobp2-r1-r1-s6-F1): a decision that holds the header lock when the job reaches the request is not
// overridden. The job skips the held header. After the decision commits, the next run leaves the request REJECTED,
// releases nothing, and sends no notice.
func TestExpireSkipsHeaderHeldByDecision(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-held", jan18)
	before := e.notices(t, "acc-emp1")
	e.at(jan19)

	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	q := store.New(tx)
	if _, err := q.LockPendingRequest(context.Background(), req.ID); err != nil {
		t.Fatal(err)
	}
	// The request is a candidate (PENDING and past its date) while the lock is held.
	if res := e.runExpire(t); res.Done != 0 {
		t.Fatalf("run %+v while a decision holds the header, want nothing expired", res)
	}
	if _, err := q.FinishRequest(context.Background(), store.FinishRequestParams{Status: store.PermohonanStatusREJECTED, ID: req.ID}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}

	e.runExpire(t)
	wantRequestStatus(t, e, req.ID, store.PermohonanStatusREJECTED, "after the decision committed")
	e.ledger2.mu.Lock()
	released := len(e.ledger2.released)
	e.ledger2.mu.Unlock()
	if released != 0 {
		t.Fatalf("%d Release calls, want 0", released)
	}
	if got := e.notices(t, "acc-emp1") - before; got != 0 {
		t.Fatalf("%d notices after the job skipped a decided request, want 0", got)
	}
}

// BR24: the header lock decides. A request that a decision already ended is not expired.
func TestExpireSkipsDecidedRequest(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-decided", jan18)
	if _, err := e.decideAs(e.mgr, req.ID, 1, approval.DecisionReject, "k-reject"); err != nil {
		t.Fatal(err)
	}
	before := e.notices(t, "acc-emp1")

	e.at(jan19)
	if res := e.runExpire(t); res.Done != 0 {
		t.Fatalf("run %+v, want nothing expired", res)
	}
	wantRequestStatus(t, e, req.ID, store.PermohonanStatusREJECTED, "after the run")
	if got := e.notices(t, "acc-emp1") - before; got != 0 {
		t.Fatalf("%d notices for a decided request, want 0", got)
	}
}
