package attendance_test

import (
	"context"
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
}

func (f *fakeTimeOff) TimeOffForDates(_ context.Context, _ timeoffports.DBTX, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.pairs += len(pairs)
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
	if _, err := svc.RebuildStatus(ctx); err != nil { // makes the records
		t.Fatal(err)
	}
	e.timeOff.mu.Lock()
	e.timeOff.calls, e.timeOff.pairs = 0, 0
	e.timeOff.mu.Unlock()

	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if e.timeOff.calls != 1 || e.timeOff.pairs < 2 {
		t.Fatalf("reader calls = %d for %d pairs, want 1 call for at least 2 pairs", e.timeOff.calls, e.timeOff.pairs)
	}
	if got := e.recordStatus(e.recordOf(a.emp)); got != "EXCUSED" {
		t.Fatalf("employee a: status = %s, want EXCUSED", got)
	}
	if got := e.recordStatus(e.recordOf(b.emp)); got != "NOT_CLOCKED_IN" {
		t.Fatalf("employee b: status = %s, want NOT_CLOCKED_IN", got)
	}
}
