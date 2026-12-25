package overtime

import (
	"context"
	"errors"
	"sync"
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
	// The 08:00 order always has 240 minutes and the 13:00 order 100. The cases change the order of arrival, so a regression
	// that depends on the 08:00 order arriving last is caught (tobo-r1-s8-F2).
	cases := []struct {
		name        string
		morningLast bool // the 08:00 order arrives after the 13:00 order
		unitsFirst  int
		firstMin    int
	}{
		{"08:00 order first", false, 2, 240},
		{"13:00 order first", true, 0, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newHolidayEnv(t)
			morning := e.restOrder(holidayDate, "08:00", "12:00")
			afternoon := e.restOrder(holidayDate, "13:00", "17:00")
			arrive := []struct {
				order   store.OvertimeOrder
				minutes int32
			}{{morning, 240}, {afternoon, 100}}
			if c.morningLast {
				arrive[0], arrive[1] = arrive[1], arrive[0]
			}

			e.realize(arrive[0].order, arrive[0].minutes)
			e.run()
			row, ok := e.record(holidayDate)
			if !ok {
				t.Fatal("no record after the first realization")
			}
			if row.Units != c.unitsFirst || row.Reference != 240 || row.Worked != c.firstMin || row.Revision != 1 || row.Links != 1 {
				t.Fatalf("after the first arrival: %+v, want %d units, reference 240, worked %d, revision 1, 1 link", row, c.unitsFirst, c.firstMin)
			}

			e.realize(arrive[1].order, arrive[1].minutes)
			e.run()
			row, _ = e.record(holidayDate)
			if row.Units != 1 || row.Reference != 480 || row.Worked != 340 || row.Revision != 2 || row.Links != 2 {
				t.Fatalf("after both arrivals: %+v, want 1 unit, reference 480, worked 340, revision 2, 2 links", row)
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

// AC25: a realization that appears after the first run is picked up by a later run, whatever its date. The later run is two
// days after the first, so its roster day (the day before it) is not the date of the order: only the order source finds it.
func TestHolidayLateRealizationIsPickedUp_AC25(t *testing.T) {
	e := newHolidayEnv(t)
	order := e.restOrder(holidayDate, "08:00", "12:00")
	e.run() // Sunday 03:00: the roster day is Saturday, the date of the order
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records before the realization = %d, want 0", n)
	}

	e.realize(order, 240)
	if _, err := e.holidayJobsAt(jakartaTime("2027-03-16", "03:00")).proposeHoliday(context.Background(), time.Time{}); err != nil { // Tuesday 03:00
		t.Fatalf("propose holiday work: %v", err)
	}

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
	// The holder reports on `held` once: nil when it owns the lock, an error when the transaction or the lock fails. The
	// release is registered before the run, so a failed run never leaves the holder waiting (tobo-r1-s8-F4).
	held := make(chan error, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	stop := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(stop)
	done := make(chan error, 1)
	go func() {
		done <- db.InTx(context.Background(), e.pool, func(tx pgx.Tx) error {
			ok, err := store.New(tx).TryLockHolidayPropose(context.Background())
			if err != nil {
				held <- err
				return err
			}
			if !ok {
				err := errors.New("the holder did not get the lock")
				held <- err
				return err
			}
			held <- nil
			<-release
			return nil
		})
	}()
	select {
	case err := <-held:
		if err != nil {
			t.Fatalf("lock holder: %v", err)
		}
	case err := <-done:
		t.Fatalf("the holder transaction ended before it owned the lock: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the holder did not report the lock")
	}

	// The roster date is not left to the holder, which can be a run of another date: the run fails and River retries it, with
	// the same target date (tobo-r2-r2-s10-F2).
	got, err := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00")).proposeHoliday(context.Background(), time.Time{})
	stop()
	if holderErr := <-done; holderErr != nil {
		t.Fatalf("lock holder: %v", holderErr)
	}

	if !errors.Is(err, errHolidayLockLost) || got.Created != 0 {
		t.Fatalf("result = %+v, err = %v, want errHolidayLockLost and 0 created", got, err)
	}
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records = %d, want 0 while the lock is held", n)
	}
	if again := e.run(); again.Skipped || again.Created != 1 {
		t.Fatalf("result after release = %+v, want 1 created", again)
	}
}

// J03, tobo-r2-r2-s10-F2: the order source has no date, so the holder of the lock covers it. A run with no roster that finds
// the lock held does nothing and says Skipped, with no error.
func TestHolidayOrderSourceHeldLockSkips(t *testing.T) {
	e := newHolidayEnv(t)
	e.realize(e.restOrder(holidayDate, "08:00", "12:00"), 240)
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if ok, err := store.New(holder).TryLockHolidayPropose(ctx); err != nil || !ok {
		t.Fatalf("the holder lock = %v, %v", ok, err)
	}
	svc := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00"))
	svc.roster = nil

	got, err := svc.proposeHoliday(ctx, time.Time{})

	if err != nil || !got.Skipped || got.Created != 0 {
		t.Fatalf("result = %+v, err = %v, want skipped with no error", got, err)
	}
}

// BR16: the percents are Settings values. With no value the job fails and writes nothing (fail closed).
func TestHolidayNeedsSettingsValues(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.rosterDay())
	e.punches.put(e.emp, wib, pairJakarta(holidayDate, "09:00", "17:00"))
	e.exec(`DELETE FROM settings_parameter_versions WHERE id LIKE $1`, e.prefix+"hp%")
	e.withoutGlobalPercents() // no scope answers the key now; the seed rows come back after the test

	if _, err := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00")).proposeHoliday(context.Background(), time.Time{}); err == nil {
		t.Fatal("the job ran with no percent value")
	}
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records = %d, want 0", n)
	}
}

// BR12, tobo-r2-r2-s10-F3: the percents of both roster dates are validated before the first write. The value of the target
// date is not a percent, the value of the day before is fine, and the roster has a work day on the day before: the run
// fails, and the day before leaves no record and no notice.
func TestHolidayBadPercentOfTheTargetDateWritesNothing(t *testing.T) {
	e := newHolidayEnv(t)
	dayBefore := "2027-03-12"
	e.roster.set(HolidayWorkDay{EmployeeID: e.emp, Windows: []HolidayWindow{{Start: jakartaTime(dayBefore, "09:00"), End: jakartaTime(dayBefore, "17:00")}}})
	e.punches.put(e.emp, wib, pairJakarta(dayBefore, "09:00", "17:00"))
	// The roster check reads the global scope: this test sets the global versions itself, and the seed rows come back after it.
	e.withoutGlobalPercents()
	e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, value, effective_from, effective_to, updated_at)
		VALUES ($1, $2, 'global', '100'::jsonb, '2020-01-01', $3::date, now()), ($4, $2, 'global', '150'::jsonb, $3::date, NULL, now()),
		       ($5, $6, 'global', '50'::jsonb, '2020-01-01', NULL, now())`,
		e.prefix+"hpga", KeyHolidayFullDayMinPercent.String(), holidayDate, e.prefix+"hpbad", e.prefix+"hpgb", KeyHolidayHalfDayMinPercent.String())

	if _, err := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00")).proposeHoliday(context.Background(), time.Time{}); err == nil {
		t.Fatal("the job ran with a value that is not a percent")
	}

	if n := e.recordCount(); n != 0 {
		t.Fatalf("records = %d, want 0", n)
	}
	if n := e.notices(e.sintaAcc, titleHolidayWaiting); n != 0 {
		t.Fatalf("notices = %d, want 0", n)
	}
}

// towire-r2-s1-F1: on a database with no post-sync seed, percents() writes global versions of its own. A test that takes
// the global scope must still insert its own versions for the same keys and dates. The test removes the seed rows first,
// so it holds on a seeded database and on a database with no seed.
func TestHolidayPercentFixtureWithoutSeed(t *testing.T) {
	e := newHolidayEnv(t)
	e.withoutGlobalPercents() // the state of a database with no seed
	e.exec(`DELETE FROM settings_parameter_versions WHERE id LIKE $1`, e.prefix+"hp%")
	e.percents("100", "50") // writes the global versions of the fixture, as on a database with no seed
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM settings_parameter_versions WHERE scope_level = 'global' AND id LIKE $1`,
		e.prefix+"hp%").Scan(&n); err != nil || n != 2 {
		t.Fatalf("fixture global versions = %d, %v; want 2", n, err)
	}

	e.withoutGlobalPercents()
	e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, $2, 'global', '120'::jsonb, '2020-01-01', now()), ($3, $4, 'global', '60'::jsonb, '2020-01-01', now())`,
		e.prefix+"hpow1", KeyHolidayFullDayMinPercent.String(), e.prefix+"hpow2", KeyHolidayHalfDayMinPercent.String())
}

// A roster day with no planned window gives no reference, so it is not proposed (flow.md section 6 rule 1).
func TestHolidayRosterDayWithoutWindowIsNotProposed(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(HolidayWorkDay{EmployeeID: e.emp})

	if got := e.run(); got.Created != 0 {
		t.Fatalf("created = %d, want 0", got.Created)
	}
}

// The job asks attendance once for a run: one call holds the target date and the day before it for every employee of the
// page (D09). Two employees show a call for each employee, and a missing day before shows too (tobo-r1-s8-F3).
func TestHolidayRosterAsksAttendanceInOneBatch(t *testing.T) {
	e := newHolidayEnv(t)
	second := e.rosterDay()
	second.EmployeeID = e.lead
	e.roster.set(e.rosterDay(), second)

	e.run()

	if len(e.punches.calls) != 1 {
		t.Fatalf("reader calls = %d, want 1", len(e.punches.calls))
	}
	target, _ := time.Parse(time.DateOnly, holidayDate)
	want := map[attendanceports.EmployeeDate]bool{}
	for _, id := range []string{e.emp, e.lead} {
		want[attendanceports.NewEmployeeDate(id, target)] = true
		want[attendanceports.NewEmployeeDate(id, target.AddDate(0, 0, -1))] = true
	}
	got := map[attendanceports.EmployeeDate]bool{}
	for _, pair := range e.punches.calls[0] {
		got[pair] = true
	}
	if len(got) != len(want) {
		t.Fatalf("the call holds %d pairs, want %d: %v", len(got), len(want), e.punches.calls[0])
	}
	for pair := range want {
		if !got[pair] {
			t.Errorf("the call misses the pair %v", pair)
		}
	}
}
