package attendance_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// fakeWindows answers the ACTIVE overtime windows by local date, as the overtime reader will (T60).
type fakeWindows struct {
	byDate map[string][]attendanceports.OvertimeOrder
}

func (f *fakeWindows) ActiveOrderWindows(_ context.Context, _ attendanceports.DBTX, _ string, day time.Time) ([]attendanceports.OvertimeOrder, error) {
	return f.byDate[day.Format(time.DateOnly)], nil
}

func pairOn(emp, date string) attendanceports.EmployeeDate {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		panic(err)
	}
	return attendanceports.NewEmployeeDate(emp, d)
}

// sqlEffectiveRecord inserts a record with the effective times given as local wall times of the location.
func (e *env) sqlEffectiveRecord(emp, date string, occurrence int, in, out string) string {
	e.t.Helper()
	return queryString(e.t, e.pool, `INSERT INTO attendance_records
		(employee_id, work_date, occurrence_no, location_id, work_mode, time_zone, planned_start_at, planned_end_at, daily_status, effective_in_at, effective_out_at, updated_at)
		SELECT $1, $3::date, $4, $2, 'WFO', l.time_zone, ($3::date + time '22:00') AT TIME ZONE l.time_zone, ($3::date + time '23:59') AT TIME ZONE l.time_zone,
		       'IN_PROGRESS', NULLIF($5, '')::timestamp AT TIME ZONE l.time_zone, NULLIF($6, '')::timestamp AT TIME ZONE l.time_zone, now()
		FROM locations l WHERE l.id = $2 RETURNING id`, emp, e.location, date, occurrence, in, out)
}

// AC10 of overtime: a pair 22:00 on D to 02:00 on D+1 is one interval under D, and D+1 has none.
func TestEffectivePunchesCrossMidnight_AC10(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	e.sqlEffectiveRecord(emp, "2027-01-05", 1, "2027-01-05 22:00:00", "2027-01-06 02:00:00")
	reader := attendance.NewEffectivePunchReader()

	got, err := reader.EffectivePunches(context.Background(), e.pool, []attendanceports.EmployeeDate{pairOn(emp, "2027-01-05"), pairOn(emp, "2027-01-06")})
	if err != nil {
		t.Fatal(err)
	}
	first := got[pairOn(emp, "2027-01-05")]
	if len(first) != 1 || first[0].Open || first[0].In == nil || first[0].Out == nil {
		t.Fatalf("D = %+v, want one closed interval", first)
	}
	if want := local(t, "2027-01-05 22:00:00"); !first[0].In.Equal(want) {
		t.Fatalf("In = %s, want %s", first[0].In, want)
	}
	if want := local(t, "2027-01-06 02:00:00"); !first[0].Out.Equal(want) {
		t.Fatalf("Out = %s, want %s", first[0].Out, want)
	}
	if next, ok := got[pairOn(emp, "2027-01-06")]; ok {
		t.Fatalf("D+1 = %+v, want absent", next)
	}
}

// to-be-deltas-r1-s2-F1: the work date is 5 January, but the Clock In is at 00:15 on 6 January (a night shift of the 5th). The
// interval belongs to the date of the Clock In: it shows under 6 January only. A reader that groups by work date fails here.
func TestEffectivePunchesGroupByClockInDate(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	e.sqlEffectiveRecord(emp, "2027-01-05", 1, "2027-01-06 00:15:00", "2027-01-06 06:00:00")
	reader := attendance.NewEffectivePunchReader()

	got, err := reader.EffectivePunches(context.Background(), e.pool, []attendanceports.EmployeeDate{pairOn(emp, "2027-01-05"), pairOn(emp, "2027-01-06")})
	if err != nil {
		t.Fatal(err)
	}
	if list, ok := got[pairOn(emp, "2027-01-05")]; ok {
		t.Fatalf("5 January = %+v, want absent: the Clock In is on 6 January", list)
	}
	list := got[pairOn(emp, "2027-01-06")]
	if len(list) != 1 || list[0].In == nil || !list[0].In.Equal(local(t, "2027-01-06 00:15:00")) {
		t.Fatalf("6 January = %+v, want one interval that starts at 00:15", list)
	}
}

// A Clock In with no Clock Out is an open interval. Several pairs of one date come back in time order, and a corrected
// time is the effective time (the record holds it).
func TestEffectivePunchesOpenPair(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	e.sqlEffectiveRecord(emp, "2027-01-05", 2, "2027-01-05 14:00:00", "")
	e.sqlEffectiveRecord(emp, "2027-01-05", 1, "2027-01-05 09:00:00", "2027-01-05 12:00:00")
	idle, _ := e.employee(e.company)
	reader := attendance.NewEffectivePunchReader()

	got, err := reader.EffectivePunches(context.Background(), e.pool, []attendanceports.EmployeeDate{pairOn(emp, "2027-01-05"), pairOn(idle, "2027-01-05")})
	if err != nil {
		t.Fatal(err)
	}
	list := got[pairOn(emp, "2027-01-05")]
	if len(list) != 2 || list[0].Open || !list[1].Open || list[1].Out != nil || list[1].In == nil {
		t.Fatalf("intervals = %+v, want a closed one then an open one", list)
	}
	if _, ok := got[pairOn(idle, "2027-01-05")]; ok {
		t.Fatal("an employee with no punch must be absent from the map")
	}
	if empty, err := reader.EffectivePunches(context.Background(), e.pool, nil); err != nil || len(empty) != 0 {
		t.Fatalf("an empty batch: %v, %v", empty, err)
	}
}

func (e *env) riverJobs(kind string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM river_job WHERE kind = $1`, kind)
}

// The job exists exactly when the caller's transaction commits (J02, delta §3 rule 2). A rolled-back transaction leaves no job.
func TestRejudgeInsertTxRollsBack(t *testing.T) {
	e := newEnv(t)
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	scheduler := attendance.NewRejudgeScheduler(client)
	pairs := []attendanceports.EmployeeDate{pairOn("emp-1", "2026-12-06")}
	ctx := context.Background()
	before := e.riverJobs(jobs.KindAttendanceRejudge)

	boom := errors.New("approval failed after the schedule")
	err = db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		if err := scheduler.Schedule(ctx, tx, pairs); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the rollback cause", err)
	}
	if n := e.riverJobs(jobs.KindAttendanceRejudge); n != before {
		t.Fatalf("jobs after rollback = %d, want %d", n, before)
	}

	if err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error { return scheduler.Schedule(ctx, tx, pairs) }); err != nil {
		t.Fatal(err)
	}
	if n := e.riverJobs(jobs.KindAttendanceRejudge); n != before+1 {
		t.Fatalf("jobs after commit = %d, want %d", n, before+1)
	}
	if err := scheduler.Schedule(ctx, e.pool, pairs); err == nil {
		t.Fatal("a pool is not a transaction: Schedule must refuse it")
	}
	if err := scheduler.Schedule(ctx, e.pool, nil); err != nil {
		t.Fatalf("an empty batch is a no-op, got %v", err)
	}
}

// to-be-deltas-r1-s2-F2 (J02): the stored job carries the pairs that the caller scheduled, with the right dates.
func TestRejudgeScheduleStoresThePairs(t *testing.T) {
	e := newEnv(t)
	client, err := jobs.NewInsertOnlyClient(e.pool)
	if err != nil {
		t.Fatal(err)
	}
	scheduler := attendance.NewRejudgeScheduler(client)
	ctx := context.Background()
	mustExec(t, e.pool, `DELETE FROM river_job WHERE kind = $1`, jobs.KindAttendanceRejudge)
	pairs := []attendanceports.EmployeeDate{pairOn("emp-1", "2026-12-06"), pairOn("emp-2", "2026-12-07")}

	if err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error { return scheduler.Schedule(ctx, tx, pairs) }); err != nil {
		t.Fatal(err)
	}
	if n := e.riverJobs(jobs.KindAttendanceRejudge); n != 1 {
		t.Fatalf("jobs = %d, want 1 for two pairs", n)
	}
	raw := queryString(t, e.pool, `SELECT args::text FROM river_job WHERE kind = $1`, jobs.KindAttendanceRejudge)
	var got attendance.RejudgeArgs
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	want := []attendance.RejudgePair{{EmployeeID: "emp-1", Date: "2026-12-06"}, {EmployeeID: "emp-2", Date: "2026-12-07"}}
	if !slices.Equal(got.Pairs, want) {
		t.Fatalf("stored pairs = %+v, want %+v", got.Pairs, want)
	}
}

// to-be-deltas-r1-s1-F1 (T29): a record that a punch or a correction holds is not judged. The job fails, so River runs it
// again, and the retry judges the record without the help of the status job. A retro leave can name a day outside the
// re-read window of that job.
func TestRejudgeHeldRecordFailsThenJudges(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	old := e.sqlRecord(emp, e.location, "2026-12-06", 1)
	e.setNow(local(t, "2027-01-05 12:00:00"))
	svc := e.svc()
	ctx := context.Background()
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	e.giveTimeOff(emp, "2026-12-06", timeoffports.SlotFull, true)
	args := attendance.RejudgeArgs{Pairs: []attendance.RejudgePair{{EmployeeID: emp, Date: "2026-12-06"}}}

	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, `SELECT 1 FROM attendance_records WHERE id = $1 FOR UPDATE`, old); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Rejudge(ctx, args)
	if rbErr := holder.Rollback(ctx); rbErr != nil {
		t.Fatal(rbErr)
	}
	if !errors.Is(err, attendance.ErrRejudgeLocked) || res.Skipped != 1 {
		t.Fatalf("held record: err = %v, skipped = %d, want ErrRejudgeLocked and 1", err, res.Skipped)
	}
	if got := e.recordStatus(old); got == "EXCUSED" {
		t.Fatal("a held record must not be judged")
	}

	if _, err := svc.Rejudge(ctx, args); err != nil { // the retry, with no status job in between
		t.Fatal(err)
	}
	if got := e.recordStatus(old); got != "EXCUSED" {
		t.Fatalf("after the retry: status = %s, want EXCUSED", got)
	}
}

// to-be-deltas-r1-s1-F2, to-be-deltas-r1-s0-F1 (D03, T28): the job holds the record lock when it reads the time off, so a
// concurrent job cannot write a result from claims that it read earlier. The reader looks at the lock from another connection.
func TestRejudgeLocksTheRecordBeforeReadingTimeOff(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	rec := e.sqlRecord(emp, e.location, "2026-12-06", 1)
	e.setNow(local(t, "2027-01-05 12:00:00"))
	e.giveTimeOff(emp, "2026-12-06", timeoffports.SlotFull, true)
	svc := e.svc()
	ctx := context.Background()

	var lockErr error
	probed := false
	probeID := rec
	e.timeOff.onRead = func(timeoffports.DBTX) {
		probed = true
		probe, err := e.pool.Begin(ctx)
		if err != nil {
			lockErr = err
			return
		}
		defer func() { _ = probe.Rollback(ctx) }()
		_, lockErr = probe.Exec(ctx, `SELECT 1 FROM attendance_records WHERE id = $1 FOR UPDATE NOWAIT`, probeID)
	}
	if _, err := svc.Rejudge(ctx, attendance.RejudgeArgs{Pairs: []attendance.RejudgePair{{EmployeeID: emp, Date: "2026-12-06"}}}); err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if !probed || !errors.As(lockErr, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("probed = %v, probe error = %v, want a lock_not_available error while the job reads the time off", probed, lockErr)
	}

	// The status job reads inside the same lock rule.
	probed, lockErr = false, nil
	probeID = e.sqlRecord(emp, e.location, workDay, 1) // inside the re-read window of the status job
	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if !probed || !errors.As(lockErr, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("status job: probed = %v, probe error = %v, want a lock_not_available error", probed, lockErr)
	}
}

// AC: a leave approved for a date 30 days old is judged EXCUSED after the job runs, with no re-read window. Only the
// pairs of the job change.
func TestRejudgeRetroLeave_attendance(t *testing.T) {
	e := newEnv(t)
	emp, _ := e.employee(e.company)
	other, _ := e.employee(e.company)
	old := e.sqlRecord(emp, e.location, "2026-12-06", 1) // 30 days before 2027-01-05, in at 09:05
	untouched := e.sqlRecord(other, e.location, "2026-12-06", 1)
	e.setNow(local(t, "2027-01-05 12:00:00"))
	svc := e.svc()
	ctx := context.Background()

	if _, err := svc.RebuildStatus(ctx); err != nil {
		t.Fatal(err)
	}
	e.giveTimeOff(emp, "2026-12-06", timeoffports.SlotFull, true)
	e.giveTimeOff(other, "2026-12-06", timeoffports.SlotFull, true)

	res, err := svc.Rejudge(ctx, attendance.RejudgeArgs{Pairs: []attendance.RejudgePair{{EmployeeID: emp, Date: "2026-12-06"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rebuilt != 1 {
		t.Fatalf("rebuilt = %d, want 1", res.Rebuilt)
	}
	if got := e.recordStatus(old); got != "EXCUSED" {
		t.Fatalf("status = %s, want EXCUSED", got)
	}
	if got := e.recordStatus(untouched); got == "EXCUSED" {
		t.Fatal("a pair outside the job must not change")
	}
	if e.timeOff.calls == 0 {
		t.Fatal("the job must read the time off")
	}

	// Cancellation: the claim goes away and a second job judges the day as a normal work day again.
	e.timeOff.mu.Lock()
	delete(e.timeOff.claims, timeoffports.EmployeeDate{EmployeeID: emp, Date: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)})
	e.timeOff.mu.Unlock()
	if _, err := svc.Rejudge(ctx, attendance.RejudgeArgs{Pairs: []attendance.RejudgePair{{EmployeeID: emp, Date: "2026-12-06"}}}); err != nil {
		t.Fatal(err)
	}
	if got := e.recordStatus(old); got == "EXCUSED" {
		t.Fatalf("after the cancellation the status is still %s", got)
	}
}

// A payload that a retry cannot fix is a permanent failure (J06).
func TestRejudgeArgsValidation(t *testing.T) {
	e := newEnv(t)
	svc := e.svc()
	for name, args := range map[string]attendance.RejudgeArgs{
		"no pairs":  {},
		"bad date":  {Pairs: []attendance.RejudgePair{{EmployeeID: "e", Date: "05-01-2027"}}},
		"no person": {Pairs: []attendance.RejudgePair{{EmployeeID: "", Date: "2027-01-05"}}},
	} {
		if _, err := svc.Rejudge(context.Background(), args); !errors.Is(err, attendance.ErrRejudgeArgs) {
			t.Errorf("%s: err = %v, want ErrRejudgeArgs", name, err)
		}
	}
}

// AC24, BR10 of overtime: two ACTIVE windows on one day off (10:00 to 12:00 and 15:00 to 17:00). A Clock In at 11:00 and
// at 15:00 is accepted. A Clock In at 13:30, inside no window, gives 422.
func TestPunchTwoOrderWindows_AC24(t *testing.T) {
	e := newEnv(t)
	const saturday = "2027-01-09"
	day := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)
	e.planned.answers[saturday] = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusDayOff, TimeZone: "Asia/Jakarta"}
	e.windows.byDate[saturday] = []attendanceports.OvertimeOrder{
		overtimeOrder(local(t, "2027-01-09 10:00:00"), local(t, "2027-01-09 12:00:00")),
		overtimeOrder(local(t, "2027-01-09 15:00:00"), local(t, "2027-01-09 17:00:00")),
	}
	e.setSetting("attendance.clock_in.window_before_minutes", "30")
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()

	e.setNow(local(t, "2027-01-09 13:30:00"))
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "DAY_OFF")

	e.setNow(local(t, "2027-01-09 11:00:00"))
	e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-09 15:00:00"))
	e.mustIn(withNote(e.newPunch(w)))
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date`, w.emp, saturday); n != 2 {
		t.Fatalf("records = %d, want one per window", n)
	}
}

// Amendment A7 (tobd-r2-s1-F1): an early punch under order 1, the cancel of order 1, and an identical order 2. The next
// punch opens a new occurrence linked to order 2. It never reuses the record of order 1.
func TestPunchReplacementOrderNewOccurrence_A7(t *testing.T) {
	e := newEnv(t)
	const saturday = "2027-01-09"
	day := time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC)
	e.planned.answers[saturday] = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusDayOff, TimeZone: "Asia/Jakarta"}
	start, end := local(t, "2027-01-09 10:00:00"), local(t, "2027-01-09 12:00:00")
	order := func(id string) attendanceports.OvertimeOrder {
		o := overtimeOrder(start, end)
		o.OrderID = id
		return o
	}
	e.windows.byDate[saturday] = []attendanceports.OvertimeOrder{order("order-1")}
	e.setSetting("attendance.clock_in.window_before_minutes", "30")
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()

	e.setNow(local(t, "2027-01-09 09:45:00"))
	e.mustIn(withNote(e.newPunch(w)))
	first := queryString(t, e.pool, `SELECT id FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date AND overtime_order_id = 'order-1'`, w.emp, saturday)

	// Order 1 is cancelled. The employee clocked in early, so the record stays. Order 2 has the same window.
	e.windows.byDate[saturday] = []attendanceports.OvertimeOrder{order("order-2")}
	e.setNow(local(t, "2027-01-09 10:30:00"))
	e.mustIn(withNote(e.newPunch(w)))

	second := queryString(t, e.pool, `SELECT id FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date AND overtime_order_id = 'order-2'`, w.emp, saturday)
	if second == first {
		t.Fatal("the punch under order 2 reused the record of order 1")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_records WHERE employee_id = $1 AND work_date = $2::date`, w.emp, saturday); n != 2 {
		t.Fatalf("records = %d, want 2 (one per order)", n)
	}
}

// A nil window reader keeps a day off closed (fail closed), also when a window exists in the fake that is not bound.
func TestPunchNilWindowReaderFailsClosed(t *testing.T) {
	e := buildEnv(t, false)
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	e.planned.answers[workDay] = plannedwork.Answer{WorkDate: day, Status: plannedwork.StatusDayOff, TimeZone: "Asia/Jakarta"}
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 18:30:00"))
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "DAY_OFF")

	e.windows.byDate[workDay] = []attendanceports.OvertimeOrder{overtimeOrder(local(t, "2027-01-05 18:00:00"), local(t, "2027-01-05 20:00:00"))}
	wantStatus(t, e.clockIn(withNote(e.newPunch(w))), http.StatusUnprocessableEntity, "DAY_OFF")
}
