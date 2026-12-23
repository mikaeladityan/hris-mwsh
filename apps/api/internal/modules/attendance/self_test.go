package attendance_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (e *env) svc() *attendance.TestService { return attendance.NewTestService(e.deps, e.services) }

// wantCode fails unless err is an AppError with the code.
func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Code != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
}

// setBreakAllowance sets the break minutes of the planned work answer of the work day. nil means the pattern has none.
func (e *env) setBreakAllowance(minutes *int) {
	e.t.Helper()
	a := e.planned.answers[workDay]
	a.BreakMinutes = minutes
	for i := range a.Occurrences {
		a.Occurrences[i].BreakMinutes = minutes
	}
	e.planned.answers[workDay] = a
}

// clockedIn is an office worker who clocked in at 09:00.
func (e *env) clockedIn() worker {
	e.t.Helper()
	w := e.office()
	e.mustIn(withNote(e.newPunch(w)))
	return w
}

func (e *env) key9() string { e.seq++; return newKey(9000 + e.seq) }

// AC18, BR14: a break needs a Clock In, one break is open at a time, and an End Break needs an open break.
func TestBreakStateRulesAC18(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	ctx := context.Background()
	_, _, err := e.svc().StartBreak(ctx, w.acc, e.key9())
	wantCode(t, err, "NOT_CLOCKED_IN")

	e.mustIn(withNote(e.newPunch(w)))
	_, _, err = e.svc().EndBreak(ctx, w.acc, e.key9())
	wantCode(t, err, "NO_OPEN_BREAK")

	e.setNow(local(t, "2027-01-05 12:00:00"))
	started, _, err := e.svc().StartBreak(ctx, w.acc, e.key9())
	if err != nil || started.Kind != contract.AttendancePunchKindBREAKSTART || started.BreakMinutes != 0 {
		t.Fatalf("start = %+v, err = %v", started, err)
	}
	_, _, err = e.svc().StartBreak(ctx, w.acc, e.key9())
	wantCode(t, err, "BREAK_ALREADY_OPEN")
	e.setNow(local(t, "2027-01-05 12:30:00"))
	ended, _, err := e.svc().EndBreak(ctx, w.acc, e.key9())
	if err != nil || ended.Kind != contract.AttendancePunchKindBREAKEND || ended.BreakMinutes != 30 || ended.OverMinutes != 0 {
		t.Fatalf("end = %+v, err = %v", ended, err)
	}
	// A break is a light punch (A12): server time only, no photo, no point, no zone check, no flag.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_punches WHERE kind IN ('BREAK_START','BREAK_END')
		AND photo_sha256 IS NULL AND accuracy_m IS NULL AND zone_result = 'NOT_CHECKED' AND cardinality(flags) = 0`); n != 2 {
		t.Fatalf("light break punches = %d, want 2", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_punch_evidence p JOIN attendance_punches q ON q.id = p.punch_id WHERE q.kind IN ('BREAK_START','BREAK_END')`); n != 0 {
		t.Fatalf("break evidence rows = %d, want 0", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Attendance break%'`); n != 2 {
		t.Fatalf("break activity lines = %d, want 2 (S02)", n)
	}
}

// Round 1 s32-F1: an employee may hold an open break in two records (a later Clock In closed the first record). An End Break
// closes exactly one of them: the latest one. The other stays open for a correction.
func TestEndBreakClosesOnlyTheLatestOpenBreak(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	ctx := context.Background()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	a := e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 10:00:00"))
	if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
		t.Fatal(err)
	}
	e.setNow(local(t, "2027-01-05 11:00:00"))
	b := e.mustIn(e.newPunch(w))
	e.setNow(local(t, "2027-01-05 11:10:00"))
	if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
		t.Fatal(err)
	}
	e.setNow(local(t, "2027-01-05 11:40:00"))
	res, _, err := e.svc().EndBreak(ctx, w.acc, e.key9())
	if err != nil || res.BreakMinutes != 30 {
		t.Fatalf("end = %+v, err = %v, want 30 break minutes", res, err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_breaks WHERE effective_end_at IS NULL`); n != 1 {
		t.Fatalf("open breaks = %d, want 1", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_breaks WHERE record_id = $1 AND effective_end_at IS NULL`, a.RecordID); n != 1 {
		t.Fatalf("the break of record A must stay open")
	}
	if n := queryInt(t, e.pool, `SELECT break_minutes FROM attendance_records WHERE id = $1`, b.RecordID); n != 30 {
		t.Fatalf("record B break minutes = %d, want 30", n)
	}
	if n := queryInt(t, e.pool, `SELECT break_minutes FROM attendance_records WHERE id = $1`, a.RecordID); n != 0 {
		t.Fatalf("record A break minutes = %d, want 0", n)
	}
}

// Round 2: End Break takes the locks in the order of a Clock In (shared employee lock, then record rows, then the break).
// Parallel End Breaks and a Clock In of the next occurrence for one employee never end in a deadlock (SQLSTATE 40P01).
func TestParallelEndBreakAndClockInDoNotDeadlock(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	ctx := context.Background()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 10:00:00"))
	if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
		t.Fatal(err)
	}
	e.setNow(local(t, "2027-01-05 11:00:00"))
	const parallel = 8
	opts := e.newPunch(w)
	opts.challenge = e.challenge(w.token)
	keys := make([]string, parallel)
	for i := range keys {
		keys[i] = e.key9()
	}
	var wg sync.WaitGroup
	errs := make(chan error, parallel)
	codes := make(chan int, 1)
	wg.Add(parallel + 1)
	go func() { defer wg.Done(); codes <- e.clockIn(opts).Code }()
	for i := 0; i < parallel; i++ {
		go func() {
			defer wg.Done()
			_, _, err := e.svc().EndBreak(ctx, w.acc, keys[i])
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	if code := <-codes; code != http.StatusCreated {
		t.Fatalf("clock in status = %d", code)
	}
	ended := 0
	for err := range errs {
		switch {
		case err == nil:
			ended++
		case strings.Contains(err.Error(), "40P01") || strings.Contains(err.Error(), "deadlock"):
			t.Fatalf("deadlock: %v", err)
		default:
			wantCode(t, err, "NO_OPEN_BREAK")
		}
	}
	if ended != 1 {
		t.Fatalf("End Breaks that succeeded = %d, want 1", ended)
	}
}

// AC17, BR14: the total of two breaks against the allowance of the pattern. Nothing is deducted.
func TestBreakOverAC17(t *testing.T) {
	e := newEnv(t)
	w := e.office()
	e.setBreakAllowance(intPtr(60)) // the record keeps the value of the first punch (BR5)
	e.mustIn(withNote(e.newPunch(w)))
	ctx := context.Background()
	take := func(start, end string) contract.ResponseAttendanceBreak {
		e.setNow(local(t, start))
		if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
			t.Fatal(err)
		}
		e.setNow(local(t, end))
		res, _, err := e.svc().EndBreak(ctx, w.acc, e.key9())
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if r := take("2027-01-05 12:00:00", "2027-01-05 12:35:00"); r.BreakMinutes != 35 || r.OverMinutes != 0 {
		t.Fatalf("first break = %+v", r)
	}
	if r := take("2027-01-05 14:00:00", "2027-01-05 14:30:00"); r.BreakMinutes != 65 || r.OverMinutes != 5 {
		t.Fatalf("second break = %+v, want total 65 and over 5", r)
	}
	if got := queryInt(t, e.pool, `SELECT break_minutes FROM attendance_records`); got != 65 {
		t.Fatalf("record break minutes = %d", got)
	}
}

// AC75, BR14: no break minutes in the pattern means the Settings fallback.
func TestBreakFallbackAC75(t *testing.T) {
	for _, c := range []struct {
		name     string
		fallback string
		over     int
	}{{"fallback 45", "", 1}, {"fallback 60", "60", 0}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			if c.fallback != "" {
				e.setSetting("attendance.break.fallback_allowance_minutes", c.fallback)
			}
			w := e.office()
			e.setBreakAllowance(nil) // the pattern has no break minutes
			e.mustIn(withNote(e.newPunch(w)))
			ctx := context.Background()
			e.setNow(local(t, "2027-01-05 12:00:00"))
			if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
				t.Fatal(err)
			}
			e.setNow(local(t, "2027-01-05 12:46:00"))
			res, _, err := e.svc().EndBreak(ctx, w.acc, e.key9())
			if err != nil || res.BreakMinutes != 46 || res.OverMinutes != c.over {
				t.Fatalf("res = %+v, err = %v, want over %d", res, err, c.over)
			}
		})
	}
}

// S11: the same key returns the first break. Another request under the same key is not a second break.
func TestBreakIdempotencyAndRaceAB2(t *testing.T) {
	e := newEnv(t)
	w := e.clockedIn()
	ctx := context.Background()
	e.setNow(local(t, "2027-01-05 12:00:00"))
	key := e.key9()
	first, replayed, err := e.svc().StartBreak(ctx, w.acc, key)
	if err != nil || replayed {
		t.Fatalf("first = %+v replayed %v err %v", first, replayed, err)
	}
	again, replayed, err := e.svc().StartBreak(ctx, w.acc, key)
	if err != nil || !replayed || again.BreakId == nil || first.BreakId == nil || *again.BreakId != *first.BreakId {
		t.Fatalf("replay = %+v replayed %v err %v", again, replayed, err)
	}
	if _, _, err := e.svc().EndBreak(ctx, w.acc, key); err == nil {
		t.Fatal("the key of a Start Break must not work as an End Break")
	} else {
		wantCode(t, err, "IDEMPOTENCY_CONFLICT")
	}
	// Ten parallel Start Break requests on a fresh record give one break.
	w2 := e.worker()
	e.setNow(local(t, "2027-01-05 09:00:00"))
	e.mustIn(withNote(e.newPunch(w2)))
	e.setNow(local(t, "2027-01-05 13:00:00"))
	var wg sync.WaitGroup
	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		k := e.key9()
		wg.Add(1)
		go func() { defer wg.Done(); _, _, err := e.svc().StartBreak(ctx, w2.acc, k); results <- err }()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
			continue
		}
		wantCode(t, err, "BREAK_ALREADY_OPEN")
	}
	if ok != 1 {
		t.Fatalf("successful starts = %d, want 1", ok)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_breaks b JOIN attendance_records r ON r.id = b.record_id WHERE r.employee_id = $1`, w2.emp); n != 1 {
		t.Fatalf("breaks = %d, want 1", n)
	}
}

// AC14, BR12: with no geofence a WFO day gives the button off with the reason. A WFA day gives the button on.
func TestTodayNextActionAC14(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.setNow(local(t, "2027-01-05 09:00:00"))
	w := e.worker()
	today, err := e.svc().Today(context.Background(), w.acc)
	if err != nil {
		t.Fatal(err)
	}
	if today.NextAction.Kind != contract.AttendanceNextActionKindNONE || today.NextAction.Reason == nil || *today.NextAction.Reason != contract.AttendanceNextActionReasonNOGEOFENCE {
		t.Fatalf("next action = %+v, want NONE with NO_GEOFENCE", today.NextAction)
	}
	if today.ZoneState == nil || *today.ZoneState != contract.AttendanceZoneStateNOTCONFIGURED {
		t.Fatalf("zone state = %v", today.ZoneState)
	}

	e.plan(workDay, "WFA", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	today, err = e.svc().Today(context.Background(), w.acc)
	if err != nil || today.NextAction.Kind != contract.AttendanceNextActionKindCLOCKIN || today.NextAction.Reason != nil {
		t.Fatalf("WFA next action = %+v, err = %v", today.NextAction, err)
	}
	if today.MaxAccuracyM == nil || *today.MaxAccuracyM != 50 || today.ClockInWindowBeforeMinutes == nil || *today.ClockInWindowBeforeMinutes != 180 {
		t.Fatalf("limits = %v and %v: the screen reads them from Settings", today.MaxAccuracyM, today.ClockInWindowBeforeMinutes)
	}
}

// BR1, BR26: no work, a day off, and a missing privacy acknowledgement each give a reason.
func TestTodayReasons(t *testing.T) {
	e := newEnv(t)
	w := e.worker()
	e.setNow(local(t, "2027-01-05 09:00:00"))
	ctx := context.Background()
	reason := func() string {
		today, err := e.svc().Today(ctx, w.acc)
		if err != nil {
			t.Fatal(err)
		}
		if today.NextAction.Reason == nil {
			return ""
		}
		return string(*today.NextAction.Reason)
	}
	if got := reason(); got != "NO_PLANNED_WORK" {
		t.Fatalf("reason = %q", got)
	}
	e.plan(workDay, "WFA", [2]string{"2027-01-05 09:00:00", "2027-01-05 17:30:00"})
	e.privacy.compliant = false
	today, _ := e.svc().Today(ctx, w.acc)
	if got := reason(); got != "PRIVACY_NOT_ACKNOWLEDGED" || today.PrivacyAcknowledged == nil || *today.PrivacyAcknowledged {
		t.Fatalf("reason = %q, privacy = %v", got, today.PrivacyAcknowledged)
	}
}

// AC84, A11: three periods. Period 1 is done, period 2 is next once its window opened, and after period 2 the button
// is off until the window of period 3 opens.
// QA Q2: /me/today shows the occurrence that Clock In would target, also the one of the next date. An early shift of 00:30
// opens at 21:30 the day before (window 180 minutes). The screen then shows that period and a Clock In action, not "no plan".
func TestTodayShowsTheNextDayOccurrenceThatClockInTargetsQ2(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.clock_in.window_before_minutes", "180")
	e.plan("2027-01-06", "WFO", [2]string{"2027-01-06 00:30:00", "2027-01-06 08:30:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	ctx := context.Background()

	e.setNow(local(t, "2027-01-05 21:00:00")) // the window is not open yet
	today, err := e.svc().Today(ctx, w.acc)
	if err != nil || today.NextAction.Kind != contract.AttendanceNextActionKindNONE {
		t.Fatalf("before the window: %+v, err = %v, want no action", today.NextAction, err)
	}

	e.setNow(local(t, "2027-01-05 22:00:00"))
	today, err = e.svc().Today(ctx, w.acc)
	if err != nil {
		t.Fatal(err)
	}
	if today.WorkDate.Format(time.DateOnly) != "2027-01-06" || len(today.Periods) != 1 ||
		today.NextAction.Kind != contract.AttendanceNextActionKindCLOCKIN || today.NextAction.OccurrenceNo == nil || *today.NextAction.OccurrenceNo != 1 {
		t.Fatalf("today = work date %v, periods %d, next %+v; want 2027-01-06 with CLOCK_IN for period 1", today.WorkDate, len(today.Periods), today.NextAction)
	}
	if res := e.mustIn(withNote(e.newPunch(w))); res.OccurrenceNo != 1 {
		t.Fatalf("clock in = %+v", res)
	}
}

func TestTodayThreePeriodsAC84(t *testing.T) {
	e := newEnv(t)
	e.setSetting("attendance.clock_in.window_before_minutes", "60")
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 10:00:00"}, [2]string{"2027-01-05 11:00:00", "2027-01-05 13:00:00"},
		[2]string{"2027-01-05 15:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	w := e.worker()
	ctx := context.Background()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	e.mustIn(withNote(e.newPunch(w)))
	e.setNow(local(t, "2027-01-05 09:30:00"))
	e.mustOut(e.newPunch(w))

	e.setNow(local(t, "2027-01-05 10:30:00"))
	today, err := e.svc().Today(ctx, w.acc)
	if err != nil {
		t.Fatal(err)
	}
	if len(today.Periods) != 3 {
		t.Fatalf("periods = %d, want 3", len(today.Periods))
	}
	states := []contract.AttendancePeriodState{today.Periods[0].State, today.Periods[1].State, today.Periods[2].State}
	want := []contract.AttendancePeriodState{contract.AttendancePeriodStateDONE, contract.AttendancePeriodStateNEXT, contract.AttendancePeriodStateNOTOPEN}
	for i := range want {
		if states[i] != want[i] {
			t.Fatalf("states = %v, want %v", states, want)
		}
	}
	if today.NextAction.Kind != contract.AttendanceNextActionKindCLOCKIN || today.NextAction.OccurrenceNo == nil || *today.NextAction.OccurrenceNo != 2 {
		t.Fatalf("next action = %+v, want CLOCK_IN for period 2", today.NextAction)
	}

	e.mustIn(e.newPunch(w))
	e.setNow(local(t, "2027-01-05 12:00:00"))
	e.mustOut(e.newPunch(w))
	today, err = e.svc().Today(ctx, w.acc)
	if err != nil {
		t.Fatal(err)
	}
	na := today.NextAction
	if na.Kind != contract.AttendanceNextActionKindNONE || na.Reason == nil || *na.Reason != contract.AttendanceNextActionReasonWINDOWNOTOPEN ||
		na.OpensAt == nil || !time.Time(*na.OpensAt).Equal(local(t, "2027-01-05 14:00:00")) || na.OccurrenceNo == nil || *na.OccurrenceNo != 3 {
		t.Fatalf("next action = %+v, want WINDOW_NOT_OPEN, period 3, opens 14:00", na)
	}
}

// BR14: an open record shows CLOCK_OUT and the open break.
func TestTodayShowsAnOpenRecordAndBreak(t *testing.T) {
	e := newEnv(t)
	w := e.clockedIn()
	ctx := context.Background()
	e.setNow(local(t, "2027-01-05 12:00:00"))
	if _, _, err := e.svc().StartBreak(ctx, w.acc, e.key9()); err != nil {
		t.Fatal(err)
	}
	e.setNow(local(t, "2027-01-05 12:10:00"))
	today, err := e.svc().Today(ctx, w.acc)
	if err != nil {
		t.Fatal(err)
	}
	if today.NextAction.Kind != contract.AttendanceNextActionKindCLOCKOUT || today.Periods[0].State != contract.AttendancePeriodStateINPROGRESS {
		t.Fatalf("today = %+v", today)
	}
	if today.Break == nil || !today.Break.Open || today.Break.StartedAt == nil {
		t.Fatalf("break = %+v, want an open break", today.Break)
	}
}

// AC84, BR28, S05: one row per date with a line for each period, own rows only, and only BREAK_OVER and
// MISSING_CLOCK_OUT as anomalies.
func TestHistoryAC84AndOwnRows(t *testing.T) {
	e := newEnv(t)
	e.plan(workDay, "WFO", [2]string{"2027-01-05 08:00:00", "2027-01-05 12:00:00"}, [2]string{"2027-01-05 13:00:00", "2027-01-05 17:00:00"})
	e.geofence(insideLat, insideLng, 100)
	reffy, ragel := e.worker(), e.worker()
	ctx := context.Background()
	e.setNow(local(t, "2027-01-05 08:00:00"))
	e.mustIn(withNote(e.newPunch(reffy)))
	e.mustIn(withNote(e.newPunch(ragel)))
	e.setNow(local(t, "2027-01-05 11:00:00"))
	e.mustIn(e.newPunch(reffy)) // period 2 closes period 1 with MISSING_CLOCK_OUT

	h, err := e.svc().History(ctx, reffy.acc, "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if h.Month != "2027-01" || len(h.Days) != 1 || len(h.Days[0].Periods) != 2 {
		t.Fatalf("history = %+v, want one day with two periods", h)
	}
	if tz := h.Days[0].TimeZone; tz == nil || *tz != "Asia/Jakarta" {
		t.Fatalf("time zone of the day = %v, want Asia/Jakarta (the zone of the work location)", tz)
	}
	first := h.Days[0].Periods[0]
	if len(first.Anomalies) != 1 || first.Anomalies[0] != contract.AttendanceAnomalyKindMISSINGCLOCKOUT || first.OriginalInAt == nil {
		t.Fatalf("first period = %+v", first)
	}
	if first.ClockInPunchId == nil || first.ClockOutPunchId != nil {
		t.Fatalf("punch ids = %v and %v", first.ClockInPunchId, first.ClockOutPunchId)
	}
	for _, p := range h.Days[0].Periods {
		if p.RecordId == "" {
			t.Fatal("empty record id")
		}
	}
	// Ragel sees one period only, never the rows of Reffy.
	other, err := e.svc().History(ctx, ragel.acc, "2027-01")
	if err != nil || len(other.Days) != 1 || len(other.Days[0].Periods) != 1 {
		t.Fatalf("ragel history = %+v, err = %v", other, err)
	}
	empty, err := e.svc().History(ctx, reffy.acc, "2026-12")
	if err != nil || len(empty.Days) != 0 {
		t.Fatalf("december = %+v, err = %v", empty, err)
	}
	if _, err := e.svc().History(ctx, reffy.acc, "2027-13"); err == nil {
		t.Fatal("a bad month must be refused")
	}
}

// AC38, BR27, AB: the owner opens the own selfie with a short URL and no activity line. A punch of another employee is a
// 404. A removed selfie gives removed true.
func TestOwnEvidenceAC38(t *testing.T) {
	e := newEnv(t)
	reffy := e.office()
	ragel := e.worker()
	ctx := context.Background()
	mine := e.mustIn(withNote(e.newPunch(reffy)))
	theirs := e.mustIn(withNote(e.newPunch(ragel)))
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`)

	ev, err := e.svc().OwnEvidence(ctx, reffy.acc, mine.PunchID)
	if err != nil || ev.Removed || len(ev.Items) != 1 {
		t.Fatalf("evidence = %+v, err = %v", ev, err)
	}
	item := ev.Items[0]
	if item.PunchId != mine.PunchID || !strings.HasPrefix(item.SelfieUrl, "https://") || item.Latitude != insideLat {
		t.Fatalf("item = %+v", item)
	}
	if !time.Time(item.SelfieUrlExpiresAt).Equal(e.clock().Add(60 * time.Second)) {
		t.Fatalf("expires at = %v, want now + 60 s", item.SelfieUrlExpiresAt)
	}
	e.storage.mu.Lock()
	ttl := e.storage.ttls[len(e.storage.ttls)-1]
	e.storage.mu.Unlock()
	if ttl != 60*time.Second {
		t.Fatalf("presigned life = %v, want 60 s (BR47, AC60)", ttl)
	}
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities`); after != before {
		t.Fatalf("an own opening wrote %d activity lines, want 0 (AC38)", after-before)
	}

	_, err = e.svc().OwnEvidence(ctx, reffy.acc, theirs.PunchID)
	wantCode(t, err, "NOT_FOUND")
	_, err = e.svc().OwnEvidence(ctx, reffy.acc, unknownID)
	wantCode(t, err, "NOT_FOUND")

	mustExec(t, e.pool, `DELETE FROM attendance_punch_evidence WHERE punch_id = $1`, mine.PunchID)
	mustExec(t, e.pool, `UPDATE attendance_punches SET evidence_removed_at = now() WHERE id = $1`, mine.PunchID)
	ev, err = e.svc().OwnEvidence(ctx, reffy.acc, mine.PunchID)
	if err != nil || !ev.Removed || len(ev.Items) != 0 {
		t.Fatalf("removed evidence = %+v, err = %v", ev, err)
	}
}

var _ = http.StatusOK
