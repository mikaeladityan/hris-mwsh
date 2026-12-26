package permohonan

// DB tests of the applier (plan T46, CI probe C5). The decision runs through the real service, so each test starts from
// a request that Create wrote and ends with the approval transaction. The ports are fakes that count their calls.
// The cancellation half of the sick and annual cycles is in plan T47.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// useRecordLedger records Use on top of the hold and release ledger.
type useRecordLedger struct {
	*releaseLedger
	mu   sync.Mutex
	uses []timeoffports.UseInput
	err  error
}

func (l *useRecordLedger) Use(_ context.Context, _ timeoffports.DBTX, in timeoffports.UseInput) ([]timeoffports.LedgerEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.uses = append(l.uses, in)
	if l.err != nil {
		return nil, l.err
	}
	return []timeoffports.LedgerEntry{{Kind: "USE", Bucket: "ANNUAL", Units: 2 * len(in.Days)}}, nil
}

func (l *useRecordLedger) useCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.uses)
}

type fakeDayChangeApplier struct {
	timeoffports.UnwiredDayChangeApplier
	calls []timeoffports.DayChangeInput
}

func (f *fakeDayChangeApplier) Apply(_ context.Context, _ timeoffports.DBTX, in timeoffports.DayChangeInput) (string, error) {
	f.calls = append(f.calls, in)
	return "exception-1", nil
}

type fakeAttendanceApplier struct {
	calls []attendanceports.ApplyInput
}

func (f *fakeAttendanceApplier) ApplyRequest(_ context.Context, _ attendanceports.DBTX, in attendanceports.ApplyInput) (string, error) {
	f.calls = append(f.calls, in)
	return "correction-1", nil
}

// fakeRejudge records the pairs that a time off approval or cancellation schedules. A set err makes Schedule fail.
type fakeRejudge struct {
	calls [][]attendanceports.EmployeeDate
	err   error
}

func (f *fakeRejudge) Schedule(_ context.Context, _ attendanceports.DBTX, pairs []attendanceports.EmployeeDate) error {
	f.calls = append(f.calls, pairs)
	return f.err
}

type applierEnv struct {
	*decideEnv
	ledger3    *useRecordLedger
	dayChange  *fakeDayChangeApplier
	attendance *fakeAttendanceApplier
	rejudge    *fakeRejudge
}

func newApplierEnv(t *testing.T) *applierEnv {
	t.Helper()
	e := &applierEnv{decideEnv: newDecideEnv(t), dayChange: &fakeDayChangeApplier{}, attendance: &fakeAttendanceApplier{}, rejudge: &fakeRejudge{}}
	e.ledger3 = &useRecordLedger{releaseLedger: e.ledger2}
	e.svc.Ledger = e.ledger3
	e.svc.withKindApplier(e.dayChange, e.attendance)
	e.svc.withRejudge(e.rejudge)
	return e
}

// approveAtasan lets the Atasan approve step 1 (the last step of the day change and attendance processes).
func (e *applierEnv) approveAtasan(t *testing.T, id, key string) {
	t.Helper()
	if _, err := e.decideAs(e.mgr, id, 1, approval.DecisionApprove, key); err != nil {
		t.Fatal(err)
	}
}

// AB12: each kind reaches its own port, once, with the approver account.
func TestApplierPerKindDB(t *testing.T) {
	e := newApplierEnv(t)

	change := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, time.January, 19), ChangeKind: dayChangeOff, Reason: "Acara keluarga"}
	got, err := e.svc.Create(e.ctx, e.in("key-dc", change))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, "dec-dc")

	proposed := time.Date(2027, 1, 12, 8, 0, 0, 0, time.UTC)
	att := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindATTENDANCE, WorkDate: day(2027, time.January, 12), AttendanceKind: attendanceports.RequestForgotClockIn, ProposedIn: &proposed}
	gotAtt, err := e.svc.Create(e.ctx, e.in("key-att", att))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, gotAtt.Request.ID, "dec-att")

	if len(e.dayChange.calls) != 1 || e.dayChange.calls[0].RequestID != got.Request.ID || e.dayChange.calls[0].ActorAccountID != "acc-mgr" {
		t.Fatalf("day change calls %+v, want one for the request by acc-mgr", e.dayChange.calls)
	}
	if len(e.attendance.calls) != 1 || e.attendance.calls[0].RequestID != gotAtt.Request.ID || e.attendance.calls[0].ActorAccountID != "acc-mgr" {
		t.Fatalf("attendance calls %+v, want one for the request by acc-mgr", e.attendance.calls)
	}
	row, err := e.q.GetAttendance(context.Background(), gotAtt.Request.ID)
	if err != nil || row.CorrectionID.String != "correction-1" {
		t.Fatalf("attendance %+v, %v, want the correction id on the detail row", row, err)
	}
	if e.ledger3.useCount() != 0 {
		t.Fatalf("%d ledger uses, want 0 for a day change and an attendance request", e.ledger3.useCount())
	}
}

// AC19: the approval of a day change calls the schedule port once with the work date and the kind.
func TestApplierDayChange_AC19(t *testing.T) {
	e := newApplierEnv(t)
	custom := formInput{EmployeeID: e.emp1, Kind: store.PermohonanKindDAYCHANGE, WorkDate: day(2027, time.January, 19), ChangeKind: dayChangeCustom, CustomStart: "09:30", CustomEnd: "17:00", Reason: "Antar anak"}
	got, err := e.svc.Create(e.ctx, e.in("key-dc", custom))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, "dec-dc")
	if len(e.dayChange.calls) != 1 {
		t.Fatalf("%d calls, want 1", len(e.dayChange.calls))
	}
	in := e.dayChange.calls[0]
	if !in.WorkDate.Equal(day(2027, time.January, 19)) || in.Kind != dayChangeCustom || in.EmployeeID != e.emp1 || in.Reason != "Antar anak" ||
		in.CustomStart == nil || in.CustomStart.Hour() != 9 || in.CustomStart.Minute() != 30 || in.CustomEnd == nil || in.CustomEnd.Hour() != 17 {
		t.Fatalf("input %+v", in)
	}
	if e.request(t, got.Request.ID).Status != store.PermohonanStatusAPPROVED {
		t.Fatal("the request must be APPROVED")
	}
}

// noLedger counts every call of every method, so a read of the balance that ignores its result is seen as well.
type noLedger struct {
	timeoffports.UnwiredLedger
	calls atomic.Int64
}

func (l *noLedger) Hold(context.Context, timeoffports.DBTX, timeoffports.HoldInput) ([]timeoffports.LedgerEntry, error) {
	l.calls.Add(1)
	return nil, nil
}

func (l *noLedger) Use(context.Context, timeoffports.DBTX, timeoffports.UseInput) ([]timeoffports.LedgerEntry, error) {
	l.calls.Add(1)
	return nil, nil
}

func (l *noLedger) Release(context.Context, timeoffports.DBTX, string) ([]timeoffports.LedgerEntry, error) {
	l.calls.Add(1)
	return nil, nil
}

func (l *noLedger) Reverse(context.Context, timeoffports.DBTX, timeoffports.ReverseInput) ([]timeoffports.LedgerEntry, error) {
	l.calls.Add(1)
	return nil, nil
}

func (l *noLedger) Balances(context.Context, timeoffports.DBTX, string, time.Time) ([]timeoffports.Balance, error) {
	l.calls.Add(1)
	return nil, nil
}

// AC27: type sick, balance 0. The submit and the approval make zero ledger calls and succeed.
func TestSickZeroBalanceSubmitApproveNoLedgerCalls_AC27(t *testing.T) {
	e := newApplierEnv(t)
	e.ledger.available.Store(0)
	// BR16: a type that deducts nothing makes no ledger call of any kind, a balance read included
	// (tobp2-r1-r1-s18-F2).
	none := &noLedger{}
	e.svc.Ledger = none
	e.svc.withKindApplier(e.dayChange, e.attendance) // the applier keeps its own copy of the ledger
	e.svc.withRejudge(e.rejudge)
	got, err := e.svc.Create(e.ctx, e.in("key-sick", e.fixedForm(timeOff(typeSick, jan18, time.Time{}, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, "dec-1")
	if _, err := e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionApprove, "dec-2"); err != nil {
		t.Fatal(err)
	}
	if e.request(t, got.Request.ID).Status != store.PermohonanStatusAPPROVED {
		t.Fatal("the request must be APPROVED")
	}
	if n := none.calls.Load(); n != 0 {
		t.Fatalf("%d ledger calls, want none for a type that deducts nothing", n)
	}
	// The day is still judged again: sick leave excuses the attendance of the day (attendance delta §3, rule 2).
	if len(e.rejudge.calls) != 1 || len(e.rejudge.calls[0]) != 1 || e.rejudge.calls[0][0].EmployeeID != e.emp1 {
		t.Fatalf("rejudge calls %+v, want one call with the pair of the employee", e.rejudge.calls)
	}
}

// Found by the T69 scenario TestTimeOffEndToEnd_Rejudge: the final approval of a time off schedules the new judgment of
// each of its days, once, and a failed scheduler rolls the whole approval back.
func TestApprovalSchedulesTheRejudge(t *testing.T) {
	e := newApplierEnv(t)
	got, err := e.svc.Create(e.ctx, e.in("key-rejudge", e.fixedForm(timeOff(typeAnnual, jan18, jan19, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, "dec-1")
	if len(e.rejudge.calls) != 0 {
		t.Fatalf("%d rejudge calls after the Atasan approval, want 0: the request is not final", len(e.rejudge.calls))
	}

	errSchedulerDown := errors.New("river is down")
	e.rejudge.err = errSchedulerDown
	if _, err := e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionApprove, "dec-2"); !errors.Is(err, errSchedulerDown) {
		t.Fatalf("error %v, want the scheduler failure", err)
	}
	if row := e.request(t, got.Request.ID); row.Status != store.PermohonanStatusPENDING {
		t.Fatalf("status %s after a failed scheduler, want PENDING", row.Status)
	}

	e.rejudge.err = nil
	e.rejudge.calls = nil
	if _, err := e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionApprove, "dec-3"); err != nil {
		t.Fatal(err)
	}
	if len(e.rejudge.calls) != 1 || len(e.rejudge.calls[0]) != 2 {
		t.Fatalf("rejudge calls %+v, want one call with two pairs", e.rejudge.calls)
	}
	for i, want := range []time.Time{jan18, jan19} {
		if p := e.rejudge.calls[0][i]; p.EmployeeID != e.emp1 || !p.Date.Time().Equal(want) {
			t.Fatalf("pair %d = %+v, want the employee on %s", i, p, want.Format(time.DateOnly))
		}
	}
}

// AC27, top1-s1-F10: annual leave makes exactly one Hold at the submit and one Use at the approval.
func TestAnnualOneHoldOneUse(t *testing.T) {
	e := newApplierEnv(t)
	got, err := e.svc.Create(e.ctx, e.in("key-annual", e.fixedForm(timeOff(typeAnnual, jan18, jan19, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	// BR16: no Use at submit and none at the approval of the Atasan. The one Use comes with the final HR approval
	// (tobp2-r1-r1-s18-F3).
	if e.ledger.holdCount() != 1 || e.ledger3.useCount() != 0 {
		t.Fatalf("after the submit: %d holds and %d uses, want 1 and 0", e.ledger.holdCount(), e.ledger3.useCount())
	}
	e.approveAtasan(t, got.Request.ID, "dec-1")
	if e.ledger3.useCount() != 0 {
		t.Fatalf("%d uses after the Atasan approval, want 0: the request is not final", e.ledger3.useCount())
	}
	if _, err := e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionApprove, "dec-2"); err != nil {
		t.Fatal(err)
	}
	if e.ledger.holdCount() != 1 || e.ledger3.useCount() != 1 {
		t.Fatalf("%d holds and %d uses, want 1 and 1", e.ledger.holdCount(), e.ledger3.useCount())
	}
	use := e.ledger3.uses[0]
	if use.RequestID != got.Request.ID || len(use.Days) != 2 || !use.Days[0].Equal(jan18) || !use.Days[1].Equal(jan19) {
		t.Fatalf("use %+v, want the request and its two days", use)
	}
}

// BR8: a failed Use rolls the whole approval back. The request stays PENDING and no command is stored.
func TestApplierFailureRollsBack_BR8(t *testing.T) {
	e := newApplierEnv(t)
	errLedgerDown := errors.New("ledger is down")
	e.ledger3.err = errLedgerDown
	got, err := e.svc.Create(e.ctx, e.in("key-annual", e.fixedForm(timeOff(typeAnnual, jan18, time.Time{}, store.PermohonanDayPartFULL))))
	if err != nil {
		t.Fatal(err)
	}
	e.approveAtasan(t, got.Request.ID, "dec-1")
	before := e.commands(t)
	_, err = e.decideAs(e.hr, got.Request.ID, 2, approval.DecisionApprove, "dec-2")
	// The error is the one of the ledger and Use ran once: the approval did not fail on an earlier step (tobp2-r1-r1-s18-F1).
	if !errors.Is(err, errLedgerDown) {
		t.Fatalf("error %v, want the injected ledger failure", err)
	}
	if e.ledger3.useCount() != 1 {
		t.Fatalf("%d uses, want 1: the failure comes from Use", e.ledger3.useCount())
	}
	row := e.request(t, got.Request.ID)
	if row.Status != store.PermohonanStatusPENDING || e.commands(t) != before {
		t.Fatalf("status %s commands %d, want PENDING and %d", row.Status, e.commands(t), before)
	}
	// The step write rolled back with the rest: the HR step is still WAITING and current. The earlier decision of the
	// Atasan is kept.
	steps := e.steps(t, got.Request.ID)
	if len(steps) != 2 || steps[0].Status != store.PermohonanStepStatusAPPROVED || steps[1].Status != store.PermohonanStepStatusWAITING ||
		steps[1].DecidedAt.Valid || !row.CurrentStepOrder.Valid || row.CurrentStepOrder.Int32 != 2 {
		t.Fatalf("steps %+v current %v, want the Atasan step APPROVED and the HR step WAITING and current", steps, row.CurrentStepOrder)
	}
	if n := e.count(t, `SELECT count(*) FROM permohonan_day_claims WHERE request_id = $1 AND released_at IS NULL`, got.Request.ID); n != 1 {
		t.Fatalf("%d live claims, want 1", n)
	}
}
