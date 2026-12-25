package overtime

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// The holiday work propose job (plan T59, flow.md section 6, BR11, BR12). DB tests: CI only.

// AC14, BR12: a roster work day on a calendar OFF date. Two complete pairs and a break, and an open pair: 420 of 480
// minutes gives 1 unit. The record is a ROSTER record with no link row, and HR gets a notice.
func TestHolidayRosterProposesFromAttendance_AC14(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib,
		pairJakarta(holidayDate, "09:00", "12:00"),
		pairJakarta(holidayDate, "13:00", "17:00"),
		attendanceports.WorkedInterval{In: inJakarta(holidayDate, "17:30"), Open: true},
	)

	got := e.run()

	if got.Created != 1 {
		t.Fatalf("created = %d, want 1", got.Created)
	}
	row, ok := e.record(holidayDate)
	if !ok {
		t.Fatal("no holiday work record")
	}
	want := holidayRow{Source: "ROSTER", Reference: 480, Worked: 420, Units: 1, Revision: 1, Status: "PROPOSED", Links: 0}
	row.ID = ""
	if row != want {
		t.Fatalf("record = %+v, want %+v", row, want)
	}
	if n := e.notices(e.sintaAcc, titleHolidayWaiting); n != 1 {
		t.Fatalf("notices of the validator = %d, want 1", n)
	}
}

// AC15, AB5, BR11: a roster candidate and an order candidate on one date give one record. The first insert wins, and the
// job runs the roster source first, so the record is a ROSTER record. A second run changes nothing.
func TestHolidayTwoCandidatesOnce_AC15(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	order := e.restOrder(holidayDate, "18:00", "20:00")
	e.realize(order, 120)

	e.run()
	e.run()

	if n := e.recordCount(); n != 1 {
		t.Fatalf("records = %d, want 1", n)
	}
	row, _ := e.record(holidayDate)
	if row.Source != "ROSTER" || row.Units != 2 || row.Revision != 1 || row.Links != 0 {
		t.Fatalf("record = %+v, want a ROSTER record of 2 units, revision 1, no link", row)
	}
}

// AC30, BR11, BR12: two ACTIVE rest-day COMP_LEAVE orders of one date. The proposal is the same in either arrival order.
// 240 minutes first gives 2 units, then both give 1 unit. 100 minutes first gives 0 units, then both give 1 unit.
func TestHolidayTwoOrdersBothArrivals_AC30(t *testing.T) {
	cases := []struct {
		name         string
		firstMinutes int32 // of the order that arrives first
		secondMinute int32
		unitsFirst   int
		wantWorked   int
	}{
		{"240 first", 240, 100, 2, 340},
		{"100 first", 100, 240, 0, 340},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newHolidayEnv(t)
			first := e.restOrder(holidayDate, "08:00", "12:00")
			second := e.restOrder(holidayDate, "13:00", "17:00")

			e.realize(first, c.firstMinutes)
			e.run()
			row, ok := e.record(holidayDate)
			if !ok {
				t.Fatal("no record after the first realization")
			}
			if row.Units != c.unitsFirst || row.Reference != 240 || row.Worked != int(c.firstMinutes) || row.Revision != 1 || row.Links != 1 {
				t.Fatalf("after the first arrival: %+v, want %d units, reference 240, worked %d, revision 1, 1 link", row, c.unitsFirst, c.firstMinutes)
			}

			e.realize(second, c.secondMinute)
			e.run()
			row, _ = e.record(holidayDate)
			if row.Units != 1 || row.Reference != 480 || row.Worked != c.wantWorked || row.Revision != 2 || row.Links != 2 {
				t.Fatalf("after both arrivals: %+v, want 1 unit, reference 480, worked %d, revision 2, 2 links", row, c.wantWorked)
			}
		})
	}
}

// The result does not depend on the order of arrival: both realizations in one run give the same record as two runs.
func TestHolidayBothInOneRunEqualsTwoRuns_AC30(t *testing.T) {
	e := newHolidayEnv(t)
	first := e.restOrder(holidayDate, "08:00", "12:00")
	second := e.restOrder(holidayDate, "13:00", "17:00")
	e.realize(first, 240)
	e.realize(second, 100)

	e.run()

	row, _ := e.record(holidayDate)
	if row.Units != 1 || row.Reference != 480 || row.Worked != 340 || row.Revision != 1 || row.Links != 2 {
		t.Fatalf("record = %+v, want 1 unit, reference 480, worked 340, revision 1, 2 links", row)
	}
}

// AC30, to5-s0-F2: ready is false until every ACTIVE rest-day COMP_LEAVE order of the date has a realization and a link.
// A realization that is stored but not linked yet leaves the record not ready.
func TestHolidayReadyOnlyWhenLinked_AC30(t *testing.T) {
	e := newHolidayEnv(t)
	first := e.restOrder(holidayDate, "08:00", "12:00")
	second := e.restOrder(holidayDate, "13:00", "17:00")
	e.realize(first, 240)
	e.run()
	row, _ := e.record(holidayDate)

	if e.ready(row.ID) {
		t.Fatal("ready with an order that has no realization")
	}
	e.realize(second, 100) // stored, the job has not linked it
	if e.ready(row.ID) {
		t.Fatal("ready with a realization that is stored but not linked")
	}
	e.run()
	if !e.ready(row.ID) {
		t.Fatal("not ready after both realizations are linked")
	}
}

func (e *holidayEnv) ready(recordID string) bool {
	e.t.Helper()
	rows, err := store.New(e.pool).HolidayWorkReady(context.Background(), []string{recordID})
	if err != nil || len(rows) != 1 {
		e.t.Fatalf("ready: %v, rows = %d", err, len(rows))
	}
	return rows[0].Ready
}

// to3-s1-F4: a ROSTER record is never recomputed. More punches on a later run change nothing.
func TestHolidayRosterNeverRecomputed(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "13:00"))
	e.run()
	before, _ := e.record(holidayDate)

	e.punches.clear()
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	e.run()

	after, _ := e.record(holidayDate)
	if after != before {
		t.Fatalf("record changed: %+v -> %+v", before, after)
	}
	if after.Worked != 240 || after.Units != 1 {
		t.Fatalf("record = %+v, want worked 240 and 1 unit", after)
	}
}

// AC25: a realization that appears after the first run is picked up by a later run, whatever its date.
func TestHolidayLateRealizationIsPickedUp_AC25(t *testing.T) {
	e := newHolidayEnv(t)
	order := e.restOrder(holidayDate, "08:00", "12:00")
	e.run()
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records before the realization = %d, want 0", n)
	}

	e.realize(order, 240)
	e.run()

	row, ok := e.record(holidayDate)
	if !ok || row.Source != "ORDER" || row.Units != 2 || row.Links != 1 {
		t.Fatalf("record = %+v (found %v), want an ORDER record of 2 units, 1 link", row, ok)
	}
}

// A run twice with nothing new bumps the revision once, at the arrival of the second realization, and no more.
func TestHolidayProposeTwiceBumpsRevisionOnce(t *testing.T) {
	e := newHolidayEnv(t)
	first := e.restOrder(holidayDate, "08:00", "12:00")
	second := e.restOrder(holidayDate, "13:00", "17:00")
	e.realize(first, 240)
	e.run()
	e.realize(second, 120)

	e.run()
	e.run()

	row, _ := e.record(holidayDate)
	if row.Revision != 2 {
		t.Fatalf("revision = %d, want 2", row.Revision)
	}
}

// A decided record is final: a realization that arrives later changes nothing.
func TestHolidayDecidedRecordIsFinal(t *testing.T) {
	e := newHolidayEnv(t)
	first := e.restOrder(holidayDate, "08:00", "12:00")
	second := e.restOrder(holidayDate, "13:00", "17:00")
	e.realize(first, 240)
	e.run()
	row, _ := e.record(holidayDate)
	e.exec(`UPDATE overtime_holiday_work SET status = 'APPROVED', decided_by_account_id = $2, decided_at = now(), updated_at = now() WHERE id = $1`, row.ID, e.sintaAcc)

	e.realize(second, 240)
	e.run()

	after, _ := e.record(holidayDate)
	if after.Units != 2 || after.Reference != 240 || after.Revision != 1 || after.Links != 1 {
		t.Fatalf("record = %+v, want the final record unchanged", after)
	}
}

// J03, flow.md section 8: the run takes the cluster lock. A run that finds it held writes nothing and says so.
func TestHolidayProposeHeldLockSkips(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
			ok, err := store.New(tx).TryLockHolidayPropose(context.Background())
			if err != nil || !ok {
				close(held)
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	<-held

	got := e.run()
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("lock holder: %v", err)
	}

	if !got.Skipped || got.Created != 0 {
		t.Fatalf("result = %+v, want skipped with 0 created", got)
	}
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records = %d, want 0 while the lock is held", n)
	}
	if again := e.run(); again.Skipped || again.Created != 1 {
		t.Fatalf("result after release = %+v, want 1 created", again)
	}
}

// BR16: the percents are Settings values. With no value the job fails and writes nothing (fail closed).
func TestHolidayNeedsSettingsValues(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	e.exec(`DELETE FROM settings_parameter_versions WHERE id LIKE $1`, e.prefix+"hp%")

	if _, err := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00")).proposeHoliday(context.Background(), time.Time{}); err == nil {
		t.Fatal("the job ran with no percent value")
	}
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records = %d, want 0", n)
	}
}

// A roster day with no planned window gives no reference, so it is not proposed (flow.md section 6 rule 1).
func TestHolidayRosterDayWithoutWindowIsNotProposed(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(HolidayWorkDay{EmployeeID: e.emp})

	if got := e.run(); got.Created != 0 {
		t.Fatalf("created = %d, want 0", got.Created)
	}
}

// The reader asks attendance once for a run, for the target date and the day before it.
func TestHolidayRosterAsksAttendanceInOneBatch(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())

	e.run()

	if len(e.punches.calls) != 1 {
		t.Fatalf("reader calls = %d, want 1", len(e.punches.calls))
	}
}
