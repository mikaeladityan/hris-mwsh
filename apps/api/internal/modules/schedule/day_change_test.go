package schedule_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The day change applier (schedule delta of time off §2, plan T26). The clock is 2027-03-10 12:00 UTC, so 2027-03-12 is
// a future day and 2027-03-09 is a past day at the Jakarta locations.

const (
	dcFutureDay = "2027-03-12"
	dcPastDay   = "2027-03-09"
	dcActor     = "acc"
)

func dcDay(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func dcClock(hhmm string) *time.Time {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		panic(err)
	}
	return &t
}

func dcDayOff(emp, day, request string) timeoffports.DayChangeInput {
	return timeoffports.DayChangeInput{EmployeeID: emp, WorkDate: dcDay(day), Kind: "DAY_OFF", Reason: "Urusan keluarga", RequestID: request, ActorAccountID: dcActor}
}

func dcCustom(emp, day, request string) timeoffports.DayChangeInput {
	in := dcDayOff(emp, day, request)
	in.Kind, in.CustomStart, in.CustomEnd = "CUSTOM_HOURS", dcClock("10:00"), dcClock("14:00")
	return in
}

// dcEnv is a company with one ACTIVE employee that is placed at the location.
func dcEnv(t testing.TB) (*env, string) {
	e := newEnv(t)
	return e, e.employee(e.company, e.location, "ACTIVE")
}

func (e *env) dcApply(in timeoffports.DayChangeInput) (string, error) {
	e.t.Helper()
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	id, err := e.svc.DayChangeApplier().Apply(e.ctx, tx, in)
	if err != nil {
		_ = tx.Rollback(context.Background())
		return "", err
	}
	if err := tx.Commit(context.Background()); err != nil {
		e.t.Fatal(err)
	}
	return id, nil
}

func (e *env) dcRemove(request string, actor string, days ...string) error {
	e.t.Helper()
	dates := make([]time.Time, 0, len(days))
	for _, d := range days {
		dates = append(dates, dcDay(d))
	}
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.svc.DayChangeApplier().Remove(e.ctx, tx, request, dates, actor); err != nil {
		_ = tx.Rollback(context.Background())
		return err
	}
	return tx.Commit(context.Background())
}

func (e *env) dcRows(emp string) int {
	return e.count(`SELECT count(*) FROM schedule_day_exceptions WHERE employee_id = $1`, emp)
}

func (e *env) dcNotices(emp string) int {
	return e.count(`SELECT count(*) FROM notifications WHERE account_id = (SELECT account_id FROM employees WHERE id = $1) AND title = 'Jadwal berubah'`, emp)
}

// BR of §2: Apply writes the exception, one notice, and one activity line; the reader then answers from the exception.
func TestDayChangeApplier(t *testing.T) {
	e, emp := dcEnv(t)

	off, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	if err != nil || off == "" {
		t.Fatalf("day off apply = %q, %v", off, err)
	}
	if n := e.count(`SELECT count(*) FROM schedule_day_exceptions WHERE id = $1 AND kind = 'DAY_OFF' AND source = 'REQUEST' AND request_id = 'req-1'
		AND custom_start IS NULL AND custom_end IS NULL AND created_by_account_id = $2 AND cancelled_at IS NULL`, off, dcActor); n != 1 {
		t.Fatalf("day off row count = %d, want 1", n)
	}
	if n := e.dcNotices(emp); n != 1 {
		t.Fatalf("notices = %d, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM logging_activities WHERE email = 'acc@example.test' AND description LIKE '%req-1%'`); n != 1 {
		t.Fatalf("activity lines = %d, want 1", n)
	}
	got, err := plannedwork.NewReader().ResolveWork(e.ctx, e.pool, emp, dcDay(dcFutureDay))
	if err != nil || got.Status != plannedwork.StatusDayOff || got.ExceptionID != off || got.ExceptionSource != plannedwork.ExceptionSourceRequest {
		t.Fatalf("reader = %+v, %v; want a DAY_OFF answer from exception %s", got, err, off)
	}

	custom, err := e.dcApply(dcCustom(emp, "2027-03-13", "req-2"))
	if err != nil || custom == "" || custom == off {
		t.Fatalf("custom hours apply = %q, %v", custom, err)
	}
	got, err = plannedwork.NewReader().ResolveWork(e.ctx, e.pool, emp, dcDay("2027-03-13"))
	if err != nil || got.Status != plannedwork.StatusPlanned || got.LocalStart != "10:00" || got.LocalEnd != "14:00" {
		t.Fatalf("reader = %+v, %v; want PLANNED 10:00 to 14:00", got, err)
	}
}

// §2 Past date: a date before the business date of the call gives 422 DAY_PASSED and writes nothing.
func TestDayChangePastDay(t *testing.T) {
	e, emp := dcEnv(t)
	_, err := e.dcApply(dcDayOff(emp, dcPastDay, "req-1"))
	wantErr(t, err, 422, "DAY_PASSED")
	if n := e.dcRows(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// §2: the hours follow the table CHECK; a bad input is a 422 and writes nothing.
func TestDayChangeInvalidInput(t *testing.T) {
	e, emp := dcEnv(t)
	bad := dcCustom(emp, dcFutureDay, "req-1")
	bad.CustomEnd = bad.CustomStart
	_, err := e.dcApply(bad)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	withHours := dcDayOff(emp, dcFutureDay, "req-2")
	withHours.CustomStart = dcClock("08:00")
	_, err = e.dcApply(withHours)
	wantErr(t, err, 422, "VALIDATION_ERROR")
	if n := e.dcRows(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// §1: a live roster entry on the date gives 422 ROSTER_ENTRY_EXISTS (second guard of form-options).
func TestDayChangeRosterEntryExists(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	roster := e.mustRoster(e.location, "2027-03-08")
	emp := e.employee(e.company, e.location, "ACTIVE")
	e.mustSave(roster, 1, ent(emp, "2027-03-12", ptr("I")))
	e.approveAndLock(roster)
	_, err := e.dcApply(dcDayOff(emp, "2027-03-12", "req-1"))
	wantErr(t, err, 422, "ROSTER_ENTRY_EXISTS")
}

// to-be-deltas-r1-s4-F1 (BR19, AC47): the employee has a SHIFT pattern and no roster entry on the date, for example after a
// change from FIXED to SHIFT that came after the request. Apply gives 422 PATTERN_NOT_ALLOWED and writes no exception, no
// notice, and no activity line.
func TestDayChangeShiftPatternWithoutRoster(t *testing.T) {
	e := newEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"))
	emp := e.employee(e.company, e.location, "ACTIVE")
	_, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	wantErr(t, err, 422, "PATTERN_NOT_ALLOWED")
	if n := e.dcRows(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	if n := e.dcNotices(emp); n != 0 {
		t.Fatalf("notices = %d, want 0", n)
	}
	if n := e.count(`SELECT count(*) FROM logging_activities WHERE description LIKE '%req-1%'`); n != 0 {
		t.Fatalf("activity lines = %d, want 0", n)
	}
}

// §2 Attendance check: a punch on the date gives 422 ATTENDANCE_EXISTS.
func TestDayChangeAttendanceExists(t *testing.T) {
	e, emp := dcEnv(t)
	port := &switchAttendance{}
	port.on.Store(true)
	e.svc.WithAttendance(port)
	_, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	if n := e.dcRows(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// §1: a live exception of another source on the date gives 409 DAY_EXCEPTION_EXISTS.
func TestDayChangeLiveExceptionExists(t *testing.T) {
	e, emp := dcEnv(t)
	if _, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1")); err != nil {
		t.Fatal(err)
	}
	_, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-2"))
	wantErr(t, err, 409, "DAY_EXCEPTION_EXISTS")
	if n := e.dcRows(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// keyedAttendance answers attendance for the named pairs only, as the real port does. A reader that asks for the wrong
// employee or the wrong date finds nothing (to-be-deltas-r1-s5-F2).
type keyedAttendance struct {
	mu   sync.Mutex
	have map[plannedwork.EmployeeDate]bool
}

func (k *keyedAttendance) add(emp, day string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.have == nil {
		k.have = map[plannedwork.EmployeeDate]bool{}
	}
	k.have[plannedwork.EmployeeDate{EmployeeID: emp, Date: dcDay(day)}] = true
}

func (k *keyedAttendance) WithAttendance(_ context.Context, _ plannedwork.DBTX, pairs []plannedwork.EmployeeDate) (map[plannedwork.EmployeeDate]bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := map[plannedwork.EmployeeDate]bool{}
	for _, p := range pairs {
		if k.have[p] {
			out[p] = true
		}
	}
	return out, nil
}

// to-be-deltas-r1-s5-F2: attendance of another employee, or of another date, does not stop Apply. The port is keyed, so
// ATTENDANCE_EXISTS in the tests above proves that Apply asked for its own employee and its own date.
func TestDayChangeOtherAttendanceDoesNotBlock(t *testing.T) {
	e, emp := dcEnv(t)
	other := e.employee(e.company, e.location, "ACTIVE")
	port := &keyedAttendance{}
	port.add(other, dcFutureDay)
	port.add(emp, "2027-03-13")
	e.svc.WithAttendance(port)
	if _, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1")); err != nil {
		t.Fatalf("apply: %v", err)
	}
	port.add(emp, "2027-03-15")
	_, err := e.dcApply(dcDayOff(emp, "2027-03-15", "req-2"))
	wantErr(t, err, 422, "ATTENDANCE_EXISTS")
}

// Clock-in first (top1-s0-F4): the clock-in holds the shared employee lock. Apply waits. The clock-in commits a punch.
// Apply then answers ATTENDANCE_EXISTS, the approval transaction rolls back, and no exception row exists.
func TestDayChangePunchFirstThenApply(t *testing.T) {
	e, emp := dcEnv(t)
	port := &keyedAttendance{}
	e.svc.WithAttendance(port)

	clockIn, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = clockIn.Rollback(context.Background()) }()
	if err := plannedwork.LockEmployeeShared(context.Background(), clockIn, emp); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("Apply finished while the clock-in held the lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	port.add(emp, dcFutureDay) // the clock-in wrote the punch of this employee and this date
	if err := clockIn.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantErr(t, err, 422, "ATTENDANCE_EXISTS")
	case <-time.After(5 * time.Second):
		t.Fatal("Apply did not finish after the clock-in committed")
	}
	if n := e.dcRows(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	if n := e.dcNotices(emp); n != 0 {
		t.Fatalf("notices = %d, want 0", n)
	}
}

// Apply first (top2-s1-F7): Apply holds the exclusive lock with a CUSTOM_HOURS exception that is not committed. The
// clock-in with a valid punch time waits, then commits, and reads the new hours. Both succeed in that order.
func TestDayChangeApplyFirstThenClockIn(t *testing.T) {
	e, emp := dcEnv(t)

	approval, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = approval.Rollback(context.Background()) }()
	if _, err := e.svc.DayChangeApplier().Apply(e.ctx, approval, dcCustom(emp, dcFutureDay, "req-1")); err != nil {
		t.Fatalf("apply: %v", err)
	}

	type result struct {
		answer plannedwork.Answer
		err    error
	}
	done := make(chan result, 1)
	go func() {
		ctx := context.Background()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			done <- result{err: err}
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := plannedwork.LockEmployeeShared(ctx, tx, emp); err != nil {
			done <- result{err: err}
			return
		}
		a, err := plannedwork.NewReader().ResolveWork(ctx, tx, emp, dcDay(dcFutureDay))
		if err == nil {
			err = tx.Commit(ctx)
		}
		done <- result{a, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("the clock-in did not wait for Apply: %+v, %v", r.answer, r.err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := approval.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("clock-in: %v", r.err)
		}
		if r.answer.Status != plannedwork.StatusPlanned || r.answer.LocalStart != "10:00" || r.answer.LocalEnd != "14:00" {
			t.Fatalf("the clock-in read the old hours: %+v", r.answer)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the clock-in did not finish after Apply committed")
	}
}

// §2 Idempotency: a second Apply of the same request and date returns the first id and adds no row, notice, or line.
func TestDayChangeApplyReplay(t *testing.T) {
	e, emp := dcEnv(t)
	first, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	if err != nil || second != first {
		t.Fatalf("replay = %q, %v; want %q", second, err, first)
	}
	if n := e.dcRows(emp); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	if n := e.dcNotices(emp); n != 1 {
		t.Fatalf("notices = %d, want 1", n)
	}
	// The replay answers before every other check, so it also answers after a Remove (to-s8-F3).
	if err := e.dcRemove("req-1", dcActor, dcFutureDay); err != nil {
		t.Fatal(err)
	}
	// to-be-deltas-r1-s5-F3 (S02): the replay sends no second notice and writes no second activity line.
	noticesBefore := e.dcNotices(emp)
	activityBefore := e.count(`SELECT count(*) FROM logging_activities WHERE description LIKE '%req-1%'`)
	again, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	if err != nil || again != first {
		t.Fatalf("apply after remove = %q, %v; want the first id %q", again, err, first)
	}
	if n := e.dcNotices(emp); n != noticesBefore {
		t.Fatalf("notices after the replay = %d, want %d", n, noticesBefore)
	}
	if n := e.count(`SELECT count(*) FROM logging_activities WHERE description LIKE '%req-1%'`); n != activityBefore {
		t.Fatalf("activity lines after the replay = %d, want %d", n, activityBefore)
	}
	if n := e.count(`SELECT count(*) FROM schedule_day_exceptions WHERE id = $1 AND cancelled_at IS NOT NULL`, first); n != 1 {
		t.Fatalf("the cancelled row came back to life")
	}
}

// §2 Idempotency: Remove cancels the live row once. A second Remove changes nothing, and the cancel actor stays.
func TestDayChangeRemoveReplay(t *testing.T) {
	e, emp := dcEnv(t)
	id, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.dcRemove("req-1", dcActor, dcFutureDay); err != nil {
		t.Fatalf("remove: %v", err)
	}
	var first time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT cancelled_at FROM schedule_day_exceptions WHERE id = $1`, id).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := e.dcRemove("req-1", dcActor, dcFutureDay); err != nil {
		t.Fatalf("second remove: %v", err)
	}
	var second time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT cancelled_at FROM schedule_day_exceptions WHERE id = $1`, id).Scan(&second); err != nil {
		t.Fatal(err)
	}
	if !first.Equal(second) {
		t.Fatalf("cancelled_at changed from %v to %v", first, second)
	}
	if n := e.count(`SELECT count(*) FROM logging_activities WHERE description LIKE '%req-1%'`); n != 2 {
		t.Fatalf("activity lines = %d, want 2 (apply and one remove)", n)
	}
	got, err := plannedwork.NewReader().ResolveWork(e.ctx, e.pool, emp, dcDay(dcFutureDay))
	if err != nil || got.ExceptionID != "" {
		t.Fatalf("reader after remove = %+v, %v; want no exception", got, err)
	}
}

// §2 Activity log (S02): a failed activity write rolls back the approval transaction. No exception and no notice stay.
// A context with no request user makes the activity write fail after the exception and the notice were written.
func TestDayChangeAtomicRollback(t *testing.T) {
	e, emp := dcEnv(t)
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.DayChangeApplier().Apply(context.Background(), tx, dcDayOff(emp, dcFutureDay, "req-1"))
	if err == nil {
		t.Fatal("apply with no request user in the context succeeded, want the activity write to fail")
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.dcRows(emp); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	if n := e.dcNotices(emp); n != 0 {
		t.Fatalf("notices = %d, want 0", n)
	}
}

// §2 Locks (top1-s0-F4): Apply takes the exclusive employee lock. A held shared lock makes it wait, and it finishes
// after the holder commits.
func TestDayChangeEmployeeLockHeld(t *testing.T) {
	e, emp := dcEnv(t)
	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if err := plannedwork.LockEmployeeShared(context.Background(), holder, emp); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.dcApply(dcDayOff(emp, dcFutureDay, "req-1"))
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("Apply finished while the shared lock was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := holder.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Apply did not finish after the lock was released")
	}
}

// §2 Locks: the lock of one employee blocks no other employee.
func TestDayChangeOtherEmployeeNotBlocked(t *testing.T) {
	e, emp := dcEnv(t)
	other := e.employee(e.company, e.location, "ACTIVE")
	holder, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if err := plannedwork.LockEmployeeExclusive(context.Background(), holder, emp); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.dcApply(dcDayOff(other, dcFutureDay, "req-2"))
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Apply of another employee waited for the lock")
	}
}
