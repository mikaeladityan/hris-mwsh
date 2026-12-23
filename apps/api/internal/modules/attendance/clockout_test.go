package attendance_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// BR4, BR15: a Clock Out needs a Clock In. Late and early-leave minutes follow the planned times.
func TestClockOutBasicsAndMinutes(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	wantStatus(t, e.clockOut(e.newPunch(w)), http.StatusUnprocessableEntity, "NOT_CLOCKED_IN")

	e.setNow(local(t, "2027-01-05 09:12:00"))
	in := e.mustIn(withNote(e.newPunch(w)))
	if in.LateMinutes != 12 || in.DailyStatus != "IN_PROGRESS" {
		t.Fatalf("in = %+v", in)
	}
	e.setNow(local(t, "2027-01-05 17:00:00"))
	out := e.mustOut(e.newPunch(w))
	if out.Kind != "CLOCK_OUT" || out.EarlyLeaveMinutes != 30 || out.DailyStatus != "COMPLETE" || out.RecordID != in.RecordID {
		t.Fatalf("out = %+v", out)
	}
	if mins := queryInt(t, e.pool, `SELECT worked_minutes FROM attendance_records WHERE id = $1`, in.RecordID); mins != 468 {
		t.Fatalf("worked minutes = %d, want 468 (09:12 to 17:00)", mins)
	}
	// One Clock Out per record (BR4): a second one has no open record.
	wantStatus(t, e.clockOut(e.newPunch(w)), http.StatusUnprocessableEntity, "NOT_CLOCKED_IN")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Attendance clock out%'`); n != 1 {
		t.Fatalf("clock out activity lines = %d, want 1", n)
	}
}

// AC19, BR15: a Clock Out is accepted until the cut-off and refused from it.
func TestClockOutCutoffAC19(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-06 05:30:00"))
	wantStatus(t, e.clockOut(e.newPunch(w)), http.StatusUnprocessableEntity, "OUTSIDE_WINDOW")
	e.setNow(local(t, "2027-01-06 05:29:59"))
	e.mustOut(e.newPunch(w))
}

// AC20, BR16: a night shift is one record on its start date. Worked minutes count 22:03 to 06:10.
func TestNightShiftAC20(t *testing.T) {
	e := newEnv(t)
	e.plan("2027-01-04", "WFO", [2]string{"2027-01-04 22:00:00", "2027-01-05 06:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-04 22:03:00"))
	in := e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 06:10:00"))
	out := e.mustOut(e.newPunch(w))
	if in.RecordID != out.RecordID {
		t.Fatal("both punches must belong to one record")
	}
	if d := queryString(t, e.pool, `SELECT work_date::text FROM attendance_records WHERE id = $1`, in.RecordID); d != "2027-01-04" {
		t.Fatalf("work date = %s, want 2027-01-04", d)
	}
	if mins := queryInt(t, e.pool, `SELECT worked_minutes FROM attendance_records WHERE id = $1`, in.RecordID); mins != 487 {
		t.Fatalf("worked minutes = %d, want 487", mins)
	}
}

// AC81, BR15, A9: a Clock In for the next occurrence closes the open one with MISSING_CLOCK_OUT and no out time. A Clock Out
// then answers 422 RECORD_CLOSED until the cut-off of the closed one passes, and after that it goes to the open one.
func TestClockInOfTheNextOccurrenceClosesTheEarlierOneAC81(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	a := e.mustIn(withNote(e.newPunch(w)))
	if a.OccurrenceNo != 1 {
		t.Fatalf("a = %+v", a)
	}
	e.setNow(local(t, "2027-01-05 11:00:00"))
	b := e.mustIn(e.newPunch(w))
	if b.OccurrenceNo != 2 || b.RecordID == a.RecordID {
		t.Fatalf("b = %+v, want occurrence 2", b)
	}
	closed, out := queryString(t, e.pool, `SELECT coalesce(close_reason, '')||'|'||daily_status::text FROM attendance_records WHERE id = $1`, a.RecordID), queryInt(t, e.pool,
		`SELECT count(*)::int FROM attendance_records WHERE id = $1 AND effective_out_at IS NOT NULL`, a.RecordID)
	if closed != "MISSING_CLOCK_OUT|MISSING_CLOCK_OUT" || out != 0 {
		t.Fatalf("A = %q, has out time %d: want closed with no out time", closed, out)
	}
	e.setNow(local(t, "2027-01-05 11:30:00"))
	wantStatus(t, e.clockOut(e.newPunch(w)), http.StatusUnprocessableEntity, "RECORD_CLOSED")
	e.setNow(local(t, "2027-01-05 12:30:00")) // the cut-off of A (12:00) has passed
	if res := e.mustOut(e.newPunch(w)); res.RecordID != b.RecordID {
		t.Fatalf("the Clock Out went to %s, want the open record %s", res.RecordID, b.RecordID)
	}
}

// AC81: when A is clocked out first, the Clock In of B leaves A unchanged.
func TestClockInOfTheNextOccurrenceLeavesACompleteRecordAC81(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	a := e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 10:50:00"))
	e.mustOut(e.newPunch(w))
	e.setNow(local(t, "2027-01-05 11:00:00"))
	e.mustIn(e.newPunch(w))
	if got := queryString(t, e.pool, `SELECT coalesce(close_reason, '-')||'|'||daily_status::text FROM attendance_records WHERE id = $1`, a.RecordID); got != "-|COMPLETE" {
		t.Fatalf("A = %q, want unchanged and COMPLETE", got)
	}
}

// AC84: three periods. Clock In goes to the first period with no Clock In whose window is open.
func TestClockInPicksThePeriodAC84(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.clock_in.window_before_minutes", "60")
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 10:00:00"}, [2]string{"2027-01-05 11:00:00", "2027-01-05 13:00:00"},
		[2]string{"2027-01-05 15:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 09:30:00"))
	e.mustOut(e.newPunch(w))
	e.setNow(local(t, "2027-01-05 10:30:00")) // the window of period 2 opened at 10:00
	if p := e.mustIn(e.newPunch(w)); p.OccurrenceNo != 2 {
		t.Fatalf("occurrence = %d, want 2", p.OccurrenceNo)
	}
	e.setNow(local(t, "2027-01-05 12:00:00"))
	e.mustOut(e.newPunch(w))
	e.setNow(local(t, "2027-01-05 13:30:00")) // period 3 opens at 14:00
	wantStatus(t, e.clockIn(e.newPunch(w)), http.StatusUnprocessableEntity, "OUTSIDE_WINDOW")
	e.setNow(local(t, "2027-01-05 14:00:00"))
	if p := e.mustIn(e.newPunch(w)); p.OccurrenceNo != 3 {
		t.Fatalf("occurrence = %d, want 3", p.OccurrenceNo)
	}
}

// openRecordInvariants checks the end state of AC83 and AC86 for one employee.
func openRecordInvariants(t *testing.T, e *env, emp string) {
	t.Helper()
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1 AND effective_in_at IS NOT NULL AND effective_out_at IS NULL AND close_reason IS NULL`, emp); n > 1 {
		t.Fatalf("open records = %d, want at most 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1 AND effective_out_at IS NOT NULL AND close_reason IS NOT NULL`, emp); n != 0 {
		t.Fatalf("%d records have an out time and MISSING_CLOCK_OUT together", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM (SELECT record_id, kind FROM attendance_punches WHERE employee_id = $1 AND kind IN ('CLOCK_IN','CLOCK_OUT')
		GROUP BY 1, 2 HAVING count(*) > 1) d`, emp); n != 0 {
		t.Fatalf("%d records have two punches of one kind", n)
	}
}

// parallel runs the functions at once and waits.
func parallel(fns ...func()) {
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	wg.Wait()
}

// AC83, AB2: a Clock Out of A and a Clock In of B in parallel end in exactly one of two ways, 30 times.
func TestClockOutAndNextClockInInParallelAC83(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	outFirst, inFirst := 0, 0
	for i := 0; i < 30; i++ {
		w := e.worker()
		e.setNow(local(t, "2027-01-05 08:00:00"))
		a := e.mustIn(withNote(e.newPunch(w)))
		e.setNow(local(t, "2027-01-05 11:00:00"))
		oOut, oIn := e.newPunch(w), e.newPunch(w)
		oOut.challenge, oIn.challenge = e.challenge(w.token), e.challenge(w.token)
		var outCode, inCode int
		parallel(func() { outCode = e.clockOut(oOut).Code }, func() { inCode = e.clockIn(oIn).Code })
		if inCode != http.StatusCreated {
			t.Fatalf("run %d: Clock In of B = %d, want 201", i, inCode)
		}
		hasOut := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE id = $1 AND effective_out_at IS NOT NULL`, a.RecordID) == 1
		switch {
		case hasOut && outCode == http.StatusCreated:
			outFirst++
			if status := queryString(t, e.pool, `SELECT daily_status::text FROM attendance_records WHERE id = $1`, a.RecordID); status != "COMPLETE" {
				t.Fatalf("run %d: A = %s, want COMPLETE", i, status)
			}
		case !hasOut && outCode == http.StatusUnprocessableEntity:
			inFirst++
			if status := queryString(t, e.pool, `SELECT daily_status::text FROM attendance_records WHERE id = $1`, a.RecordID); status != "MISSING_CLOCK_OUT" {
				t.Fatalf("run %d: A = %s, want MISSING_CLOCK_OUT", i, status)
			}
		default:
			t.Fatalf("run %d: Clock Out = %d, A has out time = %v: neither of the two allowed ends", i, outCode, hasOut)
		}
		openRecordInvariants(t, e, w.emp)
	}
	t.Logf("Clock Out first: %d, Clock In first: %d", outFirst, inFirst)
}

// AC86: B and C both open, A open. Clock In B, Clock In C, and Clock Out A in parallel, 30 times. The state stays consistent.
func TestThreePunchesInParallelAC86(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 10:00:00"}, [2]string{"2027-01-05 09:00:00", "2027-01-05 11:00:00"},
		[2]string{"2027-01-05 10:30:00", "2027-01-05 12:00:00"})
	e.geofence(insideLat, insideLng, 100)
	for i := 0; i < 30; i++ {
		w := e.worker()
		e.setNow(local(t, "2027-01-05 08:00:00"))
		e.mustIn(withNote(e.newPunch(w)))
		e.setNow(local(t, "2027-01-05 09:30:00"))
		opts := []*punchOpts{e.newPunch(w), e.newPunch(w), e.newPunch(w)}
		for _, o := range opts {
			o.challenge = e.challenge(w.token)
		}
		parallel(func() { e.clockIn(opts[0]) }, func() { e.clockIn(opts[1]) }, func() { e.clockOut(opts[2]) })
		openRecordInvariants(t, e, w.emp)
		if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1`, w.emp); n < 2 || n > 3 {
			t.Fatalf("run %d: records = %d, want 2 or 3", i, n)
		}
	}
}

// Plan rule 11, flow.md → Locks step 1: the first Clock In takes the shared employee lock. An exclusive holder (a roster
// save) makes it wait.
func TestClockInWaitsForTheExclusiveEmployeeLock(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := plannedwork.LockEmployeeExclusive(ctx, tx, w.emp); err != nil {
		t.Fatal(err)
	}
	o := withNote(e.newPunch(w))
	o.challenge = e.challenge(w.token)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.clockIn(o) }()
	select {
	case rec := <-done:
		_ = tx.Rollback(ctx)
		t.Fatalf("the Clock In finished while the exclusive lock was held: %d", rec.Code)
	case <-time.After(400 * time.Millisecond):
	}
	_ = tx.Commit(ctx)
	select {
	case rec := <-done:
		wantStatus(t, rec, http.StatusCreated, "")
	case <-time.After(5 * time.Second):
		t.Fatal("the Clock In did not finish after the lock was released")
	}
}

// Flow.md → Locks step 3: the Clock In of the next occurrence locks the open records of the employee. A held row lock of
// the open record makes it wait.
func TestNextClockInWaitsForTheOpenRecordLock(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	a := e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 11:00:00"))

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM attendance_records WHERE id = $1 FOR UPDATE`, a.RecordID); err != nil {
		t.Fatal(err)
	}
	o := e.newPunch(w)
	o.challenge = e.challenge(w.token)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.clockIn(o) }()
	select {
	case rec := <-done:
		_ = tx.Rollback(ctx)
		t.Fatalf("the Clock In finished while the open record was locked: %d", rec.Code)
	case <-time.After(400 * time.Millisecond):
	}
	_ = tx.Commit(ctx)
	select {
	case rec := <-done:
		wantStatus(t, rec, http.StatusCreated, "")
	case <-time.After(5 * time.Second):
		t.Fatal("the Clock In did not finish after the lock was released")
	}
}

// D03, file-upload: the selfie object goes to storage before the commit. When the commit fails, the object is deleted and
// nothing else is stored. Here the challenge vanishes after the put, so the compare-and-delete at commit fails.
func TestFailedCommitDeletesTheSelfieObject(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	e.storage.afterPut = func(string) { e.redis.Del(context.Background(), e.challengeKeys()...) }
	rec := e.clockIn(withNote(e.newPunch(w)))
	wantStatus(t, rec, http.StatusUnprocessableEntity, "CHALLENGE_INVALID")
	e.storage.mu.Lock()
	puts, deletes := len(e.storage.puts), len(e.storage.deletes)
	e.storage.mu.Unlock()
	if puts != 1 || deletes != 1 || e.storage.count() != 0 {
		t.Fatalf("puts = %d, deletes = %d, objects = %d, want 1, 1, 0", puts, deletes, e.storage.count())
	}
	if e.punchCount() != 0 || queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records`) != 0 {
		t.Fatal("a rolled back punch left rows")
	}
	if e.attemptCount("CHALLENGE_INVALID") != 1 {
		t.Fatalf("attempts = %d, want 1", e.attemptCount("CHALLENGE_INVALID"))
	}
}
