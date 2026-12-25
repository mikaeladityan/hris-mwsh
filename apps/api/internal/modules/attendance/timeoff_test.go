package attendance_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// fakeTimeOff answers the approved claims of a pair, as the permohonan reader will. It counts the calls, so a test can
// prove the one-batch rule (delta-time-off.md §3, rule 1).
type fakeTimeOff struct {
	mu     sync.Mutex
	claims map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim
	calls  int
	pairs  int
	// callPairs holds the pairs of each call, so a test can prove which pairs one call carried.
	callPairs [][]timeoffports.EmployeeDate
	// onRead runs at each call with the transaction of the reader, before the answer. A test uses it to look at the locks.
	onRead func(timeoffports.DBTX)
}

func (f *fakeTimeOff) TimeOffForDates(_ context.Context, d timeoffports.DBTX, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.pairs += len(pairs)
	f.callPairs = append(f.callPairs, append([]timeoffports.EmployeeDate(nil), pairs...))
	if f.onRead != nil {
		f.onRead(d)
	}
	out := map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}
	for _, p := range pairs {
		if c, ok := f.claims[p]; ok {
			out[p] = c
		}
	}
	return out, nil
}

// give adds an approved claim of the employee on the local date.
func (e *env) giveTimeOff(emp, date string, slot timeoffports.Slot, excuses bool) {
	e.t.Helper()
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		e.t.Fatal(err)
	}
	p := timeoffports.EmployeeDate{EmployeeID: emp, Date: day}
	e.timeOff.mu.Lock()
	defer e.timeOff.mu.Unlock()
	e.timeOff.claims[p] = append(e.timeOff.claims[p], timeoffports.TimeOffClaim{TypeCode: "T", TypeName: "Cuti Tahunan", Slot: slot, ExcusesAttendance: excuses})
}

// pairOnDay is the pair of the employee and the work day, as the job sends it to the reader.
func pairOnDay(emp string) timeoffports.EmployeeDate {
	day, err := time.Parse(time.DateOnly, workDay)
	if err != nil {
		panic(err)
	}
	return timeoffports.EmployeeDate{EmployeeID: emp, Date: day}
}

// removeTimeOff cancels the claims of the employee on the local date.
func (e *env) removeTimeOff(emp, date string) {
	e.t.Helper()
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		e.t.Fatal(err)
	}
	e.timeOff.mu.Lock()
	defer e.timeOff.mu.Unlock()
	delete(e.timeOff.claims, timeoffports.EmployeeDate{EmployeeID: emp, Date: day})
}

// recordOfOccurrence is the record of the employee on the work day for one occurrence number.
func (e *env) recordOfOccurrence(emp string, no int) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT id FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date AND occurrence_no = $3`, emp, workDay, no)
}

// recordOf is the only record of the employee on the work day.
func (e *env) recordOf(emp string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `SELECT id FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date`, emp, workDay)
}

// BR14 of permohonan: an approved full-day claim that excuses attendance gives EXCUSED. No NOT_CLOCKED_IN is raised, even
// after the grace.
func TestJudgmentExcusedFullDay(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotFull, true)
	e.setNow(local(t, "2027-01-05 10:01:00"))

	if _, err := e.svc().RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := e.recordOf(w.emp)
	if got := e.recordStatus(rec); got != "EXCUSED" {
		t.Fatalf("status = %s, want EXCUSED", got)
	}
	if n := e.openAnomalies(rec); n != 0 {
		t.Fatalf("open anomalies = %d, want 0", n)
	}
}

// Delta §3 → Effect: half day. The planned window is cut by planned duration: a morning leave on 09:00 to 17:00 moves the
// start to 13:00. The due time of NOT_CLOCKED_IN follows the cut start.
func TestJudgmentHalfDayCut(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotMorning, true)
	svc := e.svc()
	ctx := context.Background()

	e.setNow(local(t, "2027-01-05 10:01:00")) // past the uncut due time (10:00)
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	rec := e.recordOf(w.emp)
	if got := e.recordStatus(rec); got != "PLANNED" || e.openAnomalies(rec) != 0 {
		t.Fatalf("at 10:01: status %s, anomalies %d, want PLANNED and 0", got, e.openAnomalies(rec))
	}
	e.setNow(local(t, "2027-01-05 14:01:00")) // past the cut due time (13:00 plus the grace)
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.recordStatus(rec); got != "NOT_CLOCKED_IN" || e.openKind(rec, "NOT_CLOCKED_IN") != 1 {
		t.Fatalf("at 14:01: status %s, NOT_CLOCKED_IN rows %d, want NOT_CLOCKED_IN and 1", got, e.openKind(rec, "NOT_CLOCKED_IN"))
	}
}

// A Clock In at 09:05 on a day with an excused morning is not late: the late minutes count from the cut start.
func TestJudgmentHalfDayCutLateMinutes(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1) // 09:00 to 17:00, in at 09:05, late 5
	svc := e.svc()
	e.setNow(local(t, "2027-01-05 12:00:00"))

	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.openKind(rec, "LATE") != 1 {
		t.Fatalf("without time off, LATE rows = %d, want 1", e.openKind(rec, "LATE"))
	}
	e.giveTimeOff(emp, workDay, timeoffports.SlotMorning, true)
	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.openKind(rec, "LATE") != 0 {
		t.Fatalf("with an excused morning, LATE rows = %d, want 0", e.openKind(rec, "LATE"))
	}
	if n := queryInt(t, e.pool, `SELECT late_minutes FROM attendance_records WHERE id = $1`, rec); n != 0 {
		t.Fatalf("late_minutes = %d, want 0", n)
	}
}

// Delta §3 → Effect: excuses_attendance false. A business trip is judged as a normal work day.
func TestJudgmentNonExcusingType(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotFull, false)
	e.setNow(local(t, "2027-01-05 10:01:00"))

	if _, err := e.svc().RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := e.recordOf(w.emp)
	if got := e.recordStatus(rec); got != "NOT_CLOCKED_IN" || e.openKind(rec, "NOT_CLOCKED_IN") != 1 {
		t.Fatalf("status %s, NOT_CLOCKED_IN rows %d, want NOT_CLOCKED_IN and 1", got, e.openKind(rec, "NOT_CLOCKED_IN"))
	}
}

// top1-s0-F13: two half-day claims on one date that both excuse give EXCUSED for the whole day.
func TestJudgmentTwoHalfDaysBothExcuse(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotMorning, true)
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotAfternoon, true)
	e.setNow(local(t, "2027-01-05 18:00:00"))

	if _, err := e.svc().RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := e.recordOf(w.emp)
	if got := e.recordStatus(rec); got != "EXCUSED" || e.openAnomalies(rec) != 0 {
		t.Fatalf("status %s, anomalies %d, want EXCUSED and 0", got, e.openAnomalies(rec))
	}
}

// top1-s0-F13: an excusing morning and a non-excusing afternoon leave the work window of the afternoon. The day is not
// EXCUSED. The employee must work from 13:00.
func TestJudgmentMixedHalfDays(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotMorning, true)
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotAfternoon, false)
	svc := e.svc()
	ctx := context.Background()

	e.setNow(local(t, "2027-01-05 10:01:00"))
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	rec := e.recordOf(w.emp)
	if got := e.recordStatus(rec); got != "PLANNED" {
		t.Fatalf("at 10:01: status = %s, want PLANNED (the morning is excused)", got)
	}
	e.setNow(local(t, "2027-01-05 14:01:00"))
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.recordStatus(rec); got != "NOT_CLOCKED_IN" {
		t.Fatalf("at 14:01: status = %s, want NOT_CLOCKED_IN (the afternoon still counts)", got)
	}
}

// Delta §3 → Effect: full day. A punch on an excused day is kept as a fact and raises PUNCH_ON_EXCUSED_DAY. The status
// stays EXCUSED and no LATE is raised, at the punch and after a later job run.
func TestPunchOnExcusedDay(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotFull, true)
	e.setNow(local(t, "2027-01-05 09:30:00")) // 30 minutes late: LATE on a normal day
	e.geofence(insideLat, insideLng, 100)

	in := e.mustIn(withNote(e.newPunch(w)))
	if got := e.recordStatus(in.RecordID); got != "EXCUSED" {
		t.Fatalf("status after the punch = %s, want EXCUSED", got)
	}
	// Before any job run: the live write alone raises the soft anomaly and no LATE (to-be-deltas-r1-s3-F1).
	if e.openKind(in.RecordID, "PUNCH_ON_EXCUSED_DAY") != 1 || e.openKind(in.RecordID, "LATE") != 0 {
		t.Fatalf("after the punch: PUNCH_ON_EXCUSED_DAY rows %d, LATE rows %d, want 1 and 0", e.openKind(in.RecordID, "PUNCH_ON_EXCUSED_DAY"), e.openKind(in.RecordID, "LATE"))
	}
	if e.punchCount() != 1 {
		t.Fatalf("punches = %d, want the punch kept as a fact", e.punchCount())
	}
	for run := 1; run <= 2; run++ {
		if _, err := e.svc().RebuildStatus(context.Background()); err != nil {
			t.Fatal(err)
		}
		if e.openKind(in.RecordID, "PUNCH_ON_EXCUSED_DAY") != 1 || e.openKind(in.RecordID, "LATE") != 0 {
			t.Fatalf("run %d: PUNCH_ON_EXCUSED_DAY rows %d, LATE rows %d, want 1 and 0", run, e.openKind(in.RecordID, "PUNCH_ON_EXCUSED_DAY"), e.openKind(in.RecordID, "LATE"))
		}
		if got := e.recordStatus(in.RecordID); got != "EXCUSED" {
			t.Fatalf("run %d: status = %s, want EXCUSED", run, got)
		}
	}
}

// Delta §3 → rule 1: the job reads the time off of all records of a run in one call.
func TestJudgmentReadsTimeOffInOneBatch(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	a, b := e.worker(), e.worker()
	e.giveTimeOff(a.emp, workDay, timeoffports.SlotFull, true)
	e.setNow(local(t, "2027-01-05 10:01:00"))
	svc := e.svc()
	ctx := context.Background()
	wantPairs := []timeoffports.EmployeeDate{pairOnDay(a.emp), pairOnDay(b.emp)}
	// oneCallWithBoth fails unless the run made exactly one reader call and that call carried the pair of each employee.
	oneCallWithBoth := func(run string) {
		t.Helper()
		e.timeOff.mu.Lock()
		defer e.timeOff.mu.Unlock()
		if len(e.timeOff.callPairs) != 1 {
			t.Fatalf("%s: reader calls = %d, want 1", run, len(e.timeOff.callPairs))
		}
		for _, want := range wantPairs {
			if !slices.Contains(e.timeOff.callPairs[0], want) {
				t.Fatalf("%s: the call carried %v, want it to carry %v", run, e.timeOff.callPairs[0], want)
			}
		}
	}
	if _, err := svc.RebuildStatus(ctx); err != nil { // makes the records and judges them
		t.Fatal(err)
	}
	oneCallWithBoth("first run")
	e.timeOff.mu.Lock()
	e.timeOff.calls, e.timeOff.pairs, e.timeOff.callPairs = 0, 0, nil
	e.timeOff.mu.Unlock()

	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	oneCallWithBoth("second run")
	if got := e.recordStatus(e.recordOf(a.emp)); got != "EXCUSED" {
		t.Fatalf("employee a: status = %s, want EXCUSED", got)
	}
	if got := e.recordStatus(e.recordOf(b.emp)); got != "NOT_CLOCKED_IN" {
		t.Fatalf("employee b: status = %s, want NOT_CLOCKED_IN", got)
	}
}

// to-be-deltas-r1-s0-F2 (delta §3 → Effect: half day): a split shift 08:00 to 12:00 and 13:00 to 17:00 with an excused
// morning. The whole first period is excused. The second period stays whole and raises NOT_CLOCKED_IN at its own due time.
func TestJudgmentHalfDaySplitShift(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotMorning, true)
	e.setNow(local(t, "2027-01-05 14:01:00")) // past the due time of the second period (13:00 plus the grace)

	if _, err := e.svc().RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	first, second := e.recordOfOccurrence(w.emp, 1), e.recordOfOccurrence(w.emp, 2)
	if got := e.recordStatus(first); got != "EXCUSED" || e.openAnomalies(first) != 0 {
		t.Fatalf("first period: status %s, anomalies %d, want EXCUSED and 0", got, e.openAnomalies(first))
	}
	if got := e.recordStatus(second); got != "NOT_CLOCKED_IN" || e.openKind(second, "NOT_CLOCKED_IN") != 1 {
		t.Fatalf("second period: status %s, NOT_CLOCKED_IN rows %d, want NOT_CLOCKED_IN and 1", got, e.openKind(second, "NOT_CLOCKED_IN"))
	}
	since := queryString(t, e.pool, `SELECT to_char(since AT TIME ZONE 'Asia/Jakarta', 'HH24:MI') FROM attendance_anomalies WHERE record_id = $1 AND kind = 'NOT_CLOCKED_IN'`, second)
	if since != "14:00" {
		t.Fatalf("NOT_CLOCKED_IN since = %s, want 14:00 (13:00 plus the 60 minute grace)", since)
	}
}

// to-be-deltas-r2-s0-F1: the half follows the stored windows of the records (the snapshot of the first punch). The roster of the
// second period changes after both records exist. The first period stays excused and the second stays whole.
func TestJudgmentHalfDayUsesTheSnapshot(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	w := e.worker()
	e.setNow(local(t, "2027-01-05 14:01:00"))
	svc := e.svc()
	if _, err := svc.RebuildStatus(context.Background()); err != nil { // makes both records with the full windows
		t.Fatal(err)
	}
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 15:00:00"})
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotMorning, true)

	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	first, second := e.recordOfOccurrence(w.emp, 1), e.recordOfOccurrence(w.emp, 2)
	if got := e.recordStatus(first); got != "EXCUSED" {
		t.Fatalf("first period: status %s, want EXCUSED (4 of 8 stored hours)", got)
	}
	if got := e.recordStatus(second); got != "NOT_CLOCKED_IN" {
		t.Fatalf("second period: status %s, want NOT_CLOCKED_IN (whole)", got)
	}
}

// to-be-deltas-r2-s0-F3, tobd-r3-r3-s1-F2: a record that fails keeps the good records of its chunk. The failure is a SQL error
// inside the database, so it aborts the transaction (SQLSTATE 25P02 for the next statement) unless the savepoint of the record
// rolls it back. The failing record has the lower id, so the job meets it first and the good record comes after it. The good
// record is judged and stored after the failure; the test fails when the rollback to the savepoint is removed.
func TestJudgmentOneFailureKeepsTheOtherRecords(t *testing.T) {
	e := newEnv(t)
	first, _ := e.employee(e.company)
	second, _ := e.employee(e.company)
	recA := e.sqlRecord(first, e.location, workDay, 1)
	recB := e.sqlRecord(second, e.location, workDay, 1)
	// The job locks in id order. The employee of the lower id fails; the other one is the good record that comes after it.
	bad, doneID := first, recB
	if recB < recA {
		bad, doneID = second, recA
	}
	mustExec(t, e.pool, `UPDATE attendance_records SET effective_out_at = (work_date + time '17:00') AT TIME ZONE time_zone WHERE id = $1`, doneID)
	e.planned.nextSQLFailFor = bad // its Clock In and no Clock Out: it reads the next planned start, and the SQL fails
	e.setNow(local(t, "2027-01-05 18:00:00"))

	res, err := e.svc().RebuildStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || res.Rebuilt != 1 {
		t.Fatalf("failed %d, rebuilt %d, want 1 and 1", res.Failed, res.Rebuilt)
	}
	if got := e.recordStatus(doneID); got != "COMPLETE" {
		t.Fatalf("good record: status %s, want COMPLETE (kept although a record before it failed in SQL)", got)
	}
}

// tobd-r3-r3-s0-F1: the planned work reader fails in SQL for one employee while the job reads the shapes of the half-day pairs.
// The failure is held by a savepoint. Only the record of that employee counts as failed; the other employee keeps the cut
// window (a morning leave gives 0 late minutes) and the chunk is not lost.
func TestJudgmentPlannedReadFailureFailsOnlyItsRecords(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:00:00"})
	bad, _ := e.employee(e.company)
	good, _ := e.employee(e.company)
	e.sqlRecord(bad, e.location, workDay, 1)             // 09:00 to 17:00, in at 09:05
	goodRec := e.sqlRecord(good, e.location, workDay, 1) // the same
	e.giveTimeOff(bad, workDay, timeoffports.SlotMorning, true)
	e.giveTimeOff(good, workDay, timeoffports.SlotMorning, true)
	e.planned.resolveSQLFailFor = bad
	e.setNow(local(t, "2027-01-05 12:00:00"))

	res, err := e.svc().RebuildStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 1 || res.Rebuilt != 1 {
		t.Fatalf("failed %d, rebuilt %d, want 1 and 1", res.Failed, res.Rebuilt)
	}
	if n := queryInt(t, e.pool, `SELECT late_minutes FROM attendance_records WHERE id = $1`, goodRec); n != 0 {
		t.Fatalf("good record: late_minutes = %d, want 0 (the morning is excused and the record was judged)", n)
	}
}

// tobd-r3-r3-s0-F3 (BR5, data.md): the shape of a date reads the stored window of a period that has a record, and the planned
// work reader for a period that has none. The roster changes after the first period has its record: its current length (3 h)
// differs from the snapshot (4 h), and the second period (2 h) has no record. The test goes through dayShapes, so it fails when
// the snapshot stops winning over the reader or when the reader stops filling a period without a record.
func TestDayShapesSnapshotAndReader(t *testing.T) {
	e := newEnv(t)
	w := e.worker()
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.setNow(local(t, "2027-01-05 10:00:00")) // only the first period is due (08:00 plus the 60 minute grace)
	svc := e.svc()
	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	first := e.recordOfOccurrence(w.emp, 1)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1`, w.emp); n != 1 {
		t.Fatalf("records = %d, want only the first period", n)
	}
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 11:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 15:00:00"})
	e.giveTimeOff(w.emp, workDay, timeoffports.SlotMorning, true)

	shape, err := svc.DayShape(context.Background(), []string{first}, w.emp, workDay)
	if err != nil {
		t.Fatal(err)
	}
	if len(shape) != 2 || shape[1] != 4*time.Hour || shape[2] != 2*time.Hour {
		t.Fatalf("shape = %v, want {1: 4h from the snapshot, 2: 2h from the reader}", shape)
	}
}

// to-be-deltas-r1-s0-F3: the late minutes follow the window that holds now. An excused morning gives 0, and after the leave
// is cancelled the full window gives the late minutes and LATE back.
func TestJudgmentLateMinutesFollowCancellation(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1) // 09:00 to 17:00, in at 09:05
	e.giveTimeOff(emp, workDay, timeoffports.SlotMorning, true)
	svc := e.svc()
	e.setNow(local(t, "2027-01-05 12:00:00"))

	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT late_minutes FROM attendance_records WHERE id = $1`, rec); n != 0 || e.openKind(rec, "LATE") != 0 {
		t.Fatalf("with the excused morning: late_minutes %d, LATE rows %d, want 0 and 0", n, e.openKind(rec, "LATE"))
	}
	e.removeTimeOff(emp, workDay)
	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, e.pool, `SELECT late_minutes FROM attendance_records WHERE id = $1`, rec); n != 5 {
		t.Fatalf("after the cancellation: late_minutes = %d, want 5", n)
	}
	if e.openKind(rec, "LATE") != 1 {
		t.Fatalf("after the cancellation: LATE rows = %d, want 1", e.openKind(rec, "LATE"))
	}
}

// to-be-deltas-r1-s0-F4: an excused day raises only PUNCH_ON_EXCUSED_DAY (and the zone flag of a punch). A break over the limit
// raises no BREAK_OVER there, and raises it again when the leave is cancelled.
func TestJudgmentExcusedDayRaisesNoBreakAnomaly(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, workDay, 1)
	mustExec(t, e.pool, `UPDATE attendance_records SET break_minutes = 600 WHERE id = $1`, rec)
	e.giveTimeOff(emp, workDay, timeoffports.SlotFull, true)
	svc := e.svc()
	e.setNow(local(t, "2027-01-05 12:00:00"))

	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := e.recordStatus(rec); got != "EXCUSED" || e.openKind(rec, "BREAK_OVER") != 0 || e.openKind(rec, "PUNCH_ON_EXCUSED_DAY") != 1 {
		t.Fatalf("status %s, BREAK_OVER rows %d, PUNCH_ON_EXCUSED_DAY rows %d, want EXCUSED, 0, 1", got, e.openKind(rec, "BREAK_OVER"), e.openKind(rec, "PUNCH_ON_EXCUSED_DAY"))
	}
	e.removeTimeOff(emp, workDay)
	if _, err := svc.RebuildStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.openKind(rec, "BREAK_OVER") != 1 {
		t.Fatalf("after the cancellation: BREAK_OVER rows = %d, want 1", e.openKind(rec, "BREAK_OVER"))
	}
}
