package overtime

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// The realization job (plan T57, flow.md section 5). DB tests: CI only.

// AC12, BR9, AB1: a late Clock Out with no order makes no realization. An order that is not ACTIVE makes none either.
func TestRealizationNoOrder_AC12(t *testing.T) {
	e := newJobEnv(t)
	e.punches.put(e.emp, wib, pairJakarta("2027-03-09", "09:00", "18:45"))
	approved := e.approvedOrder("2027-03-10", "18:00", "20:00") // approved, never accepted

	got, err := e.jobsAt(jakartaTime("2027-03-12", "12:00")).buildRealizations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Created != 0 || e.realizationCount(approved.ID) != 0 {
		t.Fatalf("created = %d, realizations of the approved order = %d, want none", got.Created, e.realizationCount(approved.ID))
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_realizations r JOIN overtime_orders o ON o.id = r.order_id WHERE o.employee_id = $1`, e.emp).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("realizations of the employee = %d, want 0", n)
	}
}

// AC10 through the job: the proposal is the overlap of the window with the punches, in whole minutes, and the snapshot
// holds the pair that the proposal used. The job asks attendance once, for every date of every order of the batch and the
// day before each window start.
func TestRealizationJobProposesTheOverlap_AC10(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "18:00", "20:00")
	e.punches.put(e.emp, wib, pairJakarta("2027-03-09", "08:30", "19:30"))

	got, err := e.jobsAt(jakartaTime("2027-03-09", "22:00")).buildRealizations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Created != 1 {
		t.Fatalf("created = %d, want 1", got.Created)
	}
	minutes, intervals := e.realizationMinutes(order.ID)
	if minutes != 90 {
		t.Fatalf("proposed minutes = %d, want 90", minutes)
	}
	if !strings.Contains(intervals, "2027-03-09T01:30:00Z") || !strings.Contains(intervals, "2027-03-09T12:30:00Z") {
		t.Fatalf("worked_intervals = %s, want the pair 08:30 to 19:30 Jakarta in UTC", intervals)
	}
	if len(e.punches.calls) != 1 {
		t.Fatalf("reader calls = %d, want 1 batch call", len(e.punches.calls))
	}
	asked := map[time.Time]bool{}
	for _, p := range e.punches.calls[0] {
		asked[p.Date.Time()] = true
	}
	if !asked[time.Date(2027, 3, 8, 0, 0, 0, 0, time.UTC)] || !asked[time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)] {
		t.Fatalf("pairs asked = %v, want the day before (Mon) and the work date (Tue)", e.punches.calls[0])
	}
}

// D09, tobo-r1-s11-F2: two orders due in one run, one of them across midnight, give one attendance call that holds every
// (employee, date) pair of both orders. A read once for each order gives two calls and fails here.
func TestRealizationJobAsksAttendanceOnceForTwoOrders(t *testing.T) {
	e := newJobEnv(t)
	first := e.activeOrder("2027-03-09", "18:00", "20:00")
	second := e.activeOrder("2027-03-10", "23:00", "01:00") // ends on Thursday 01:00
	e.punches.clear()

	got, err := e.jobsAt(jakartaTime("2027-03-11", "12:00")).buildRealizations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Created != 2 {
		t.Fatalf("created = %d, want 2", got.Created)
	}
	if len(e.punches.calls) != 1 {
		t.Fatalf("reader calls = %d, want 1 call for both orders", len(e.punches.calls))
	}
	want := map[attendanceports.EmployeeDate]bool{}
	for _, o := range []store.OvertimeOrder{e.order(first.ID), e.order(second.ID)} {
		for _, d := range realizationDates(o.WindowStart.Time, o.WindowEnd.Time, wib) {
			want[attendanceports.NewEmployeeDate(o.EmployeeID, d)] = true
		}
	}
	asked := map[attendanceports.EmployeeDate]bool{}
	for _, p := range e.punches.calls[0] {
		asked[p] = true
	}
	for pair := range want {
		if !asked[pair] {
			t.Errorf("the call misses the pair %v; asked %v", pair, e.punches.calls[0])
		}
	}
	if len(want) < 4 {
		t.Fatalf("the expected pairs = %d: the test needs the day before and the midnight date of each order", len(want))
	}
}

// AC10: an order Tuesday 00:30 to 02:00 and a pair Monday 22:00 to Tuesday 02:00 give 90. The pair sits under Monday.
func TestRealizationJobUsesThePairOfTheDayBefore_AC10(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "00:30", "02:00")
	e.punches.put(e.emp, wib, attendanceports.WorkedInterval{In: inJakarta("2027-03-08", "22:00"), Out: inJakarta("2027-03-09", "02:00")})

	if _, err := e.jobsAt(jakartaTime("2027-03-09", "12:00")).buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	if minutes, _ := e.realizationMinutes(order.ID); minutes != 90 {
		t.Fatalf("proposed minutes = %d, want 90", minutes)
	}
}

// AC10 (QA BB82, BB109): an order Tuesday 00:00 to 02:00 and the pair Monday 22:00 to Tuesday 02:00 give 120. The pair sits
// under Monday only, so the job must ask for Monday to find it.
func TestRealizationJobUsesThePairOfTheDayBeforeFromMidnight_AC10(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "00:00", "02:00")
	e.punches.put(e.emp, wib, attendanceports.WorkedInterval{In: inJakarta("2027-03-08", "22:00"), Out: inJakarta("2027-03-09", "02:00")})

	if _, err := e.jobsAt(jakartaTime("2027-03-09", "12:00")).buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	if minutes, _ := e.realizationMinutes(order.ID); minutes != 120 {
		t.Fatalf("proposed minutes = %d, want 120", minutes)
	}
}

// AC10 (QA BB109): an order Monday 22:00 to Tuesday 02:00 and the pair Monday 22:00 to Tuesday 02:00 give 240 under Monday.
// The pair is stored under Monday only. A pair 22:00 to 01:00 gives 180 in the same way.
func TestRealizationJobOvernightOrderOnePairGives240_AC10(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want int
	}{
		{"clock out 02:00", "02:00", 240},
		{"clock out 01:00", "01:00", 180},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newJobEnv(t)
			order := e.activeOrder("2027-03-08", "22:00", "02:00")
			e.punches.put(e.emp, wib, attendanceports.WorkedInterval{In: inJakarta("2027-03-08", "22:00"), Out: inJakarta("2027-03-09", c.out)})

			if _, err := e.jobsAt(jakartaTime("2027-03-09", "12:00")).buildRealizations(context.Background()); err != nil {
				t.Fatal(err)
			}
			if minutes, _ := e.realizationMinutes(order.ID); minutes != c.want {
				t.Fatalf("proposed minutes = %d, want %d", minutes, c.want)
			}
		})
	}
}

// AC10: with no punch the proposal is 0, and a row exists so HR sees it.
func TestRealizationJobNoPunchGivesZero_AC10(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "18:00", "20:00")

	if _, err := e.jobsAt(jakartaTime("2027-03-10", "12:00")).buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	minutes, intervals := e.realizationMinutes(order.ID)
	if minutes != 0 || intervals != "[]" {
		t.Fatalf("proposed minutes = %d, intervals = %s, want 0 and []", minutes, intervals)
	}
}

// flow.md section 5 rule 2: the job waits the delay after the window end. 119 minutes: none. 120 minutes: one.
func TestRealizationDelay(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "18:00", "20:00")
	end := jakartaTime("2027-03-09", "20:00")

	if _, err := e.jobsAt(end.Add(119 * time.Minute)).buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.realizationCount(order.ID); n != 0 {
		t.Fatalf("realizations after 119 minutes = %d, want 0", n)
	}
	got, err := e.jobsAt(end.Add(120 * time.Minute)).buildRealizations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Created != 1 || e.realizationCount(order.ID) != 1 {
		t.Fatalf("created = %d, realizations = %d, want 1 and 1 after 120 minutes", got.Created, e.realizationCount(order.ID))
	}
}

// BR16: the delay is a Settings value. With no value the job fails and writes nothing (fail closed).
func TestRealizationDelayNeedsASettingsValue(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "18:00", "20:00")
	e.exec(`DELETE FROM settings_parameter_versions WHERE id = $1`, e.prefix+"delay")

	if _, err := e.jobsAt(jakartaTime("2027-03-10", "12:00")).buildRealizations(context.Background()); err == nil {
		t.Fatal("the job ran with no delay value")
	}
	if n := e.realizationCount(order.ID); n != 0 {
		t.Fatalf("realizations = %d, want 0", n)
	}
}

// data rule 4: a realization is a snapshot. A later attendance change and a second run rewrite nothing.
func TestRealizationSnapshotNotRewritten(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "18:00", "20:00")
	e.punches.put(e.emp, wib, pairJakarta("2027-03-09", "17:00", "19:30"))
	svc := e.jobsAt(jakartaTime("2027-03-10", "12:00"))

	if _, err := svc.buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	firstMinutes, firstIntervals := e.realizationMinutes(order.ID)
	if firstMinutes != 90 {
		t.Fatalf("first proposal = %d, want 90", firstMinutes)
	}

	e.punches.clear()
	e.punches.put(e.emp, wib, pairJakarta("2027-03-09", "17:00", "21:00"))
	got, err := svc.buildRealizations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	minutes, intervals := e.realizationMinutes(order.ID)
	if got.Created != 0 || minutes != firstMinutes || intervals != firstIntervals || e.realizationCount(order.ID) != 1 {
		t.Fatalf("second run created %d, minutes %d (was %d), rows %d", got.Created, minutes, firstMinutes, e.realizationCount(order.ID))
	}
}

// J03: a failed reader leaves no partial realization, and the next run succeeds.
func TestRealizationReaderFailureWritesNothing(t *testing.T) {
	e := newJobEnv(t)
	order := e.activeOrder("2027-03-09", "18:00", "20:00")
	e.punches.err = errors.New("attendance is down")
	svc := e.jobsAt(jakartaTime("2027-03-10", "12:00"))

	if _, err := svc.buildRealizations(context.Background()); err == nil {
		t.Fatal("the job ignored the reader error")
	}
	if n := e.realizationCount(order.ID); n != 0 {
		t.Fatalf("realizations = %d, want 0", n)
	}
	e.punches.err = nil
	if got, err := svc.buildRealizations(context.Background()); err != nil || got.Created != 1 {
		t.Fatalf("retry: created = %d, err = %v", got.Created, err)
	}
}

// AC20, BR17: the holders of overtime:verify get one notice for the realization. Other accounts get none.
func TestRealizationNotifiesHR_AC20(t *testing.T) {
	e := newJobEnv(t)
	e.activeOrder("2027-03-09", "18:00", "20:00")
	e.punches.put(e.emp, wib, pairJakarta("2027-03-09", "17:30", "19:00"))
	svc := e.jobsAt(jakartaTime("2027-03-10", "12:00"))

	if _, err := svc.buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, account := range e.hr {
		if n := e.notices(account, titleRealizationWaiting); n != 1 {
			t.Errorf("notices of %s = %d, want 1", account, n)
		}
	}
	for _, account := range []string{e.leadAcc, e.empAcc, e.bossAcc} {
		if n := e.notices(account, titleRealizationWaiting); n != 0 {
			t.Errorf("notices of %s = %d, want 0", account, n)
		}
	}
	// A second run adds no notice.
	if _, err := svc.buildRealizations(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := e.notices(e.sintaAcc, titleRealizationWaiting); n != 1 {
		t.Fatalf("notices after the second run = %d, want 1", n)
	}
}
