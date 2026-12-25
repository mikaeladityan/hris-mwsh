package overtime

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// Review tobo-r1 fixes of the holiday work proposal (slice s24). DB tests: CI only.

// nightDay is a roster work day Saturday 22:00 to Sunday end (WIB). The window crosses midnight.
func (e *holidayEnv) nightDay(end string) HolidayWorkDay {
	return HolidayWorkDay{EmployeeID: e.emp, Windows: []HolidayWindow{{Start: jakartaTime(holidayDate, "22:00"), End: jakartaTime("2027-03-14", end)}}}
}

// BR12, AC25, tobo-r1-s24-F1: the percents of a realization are those of its own work date. The full-day percent falls to
// 75 from Sunday 2027-03-14. A realization of Saturday that the run of Tuesday picks up still needs 100 percent for 2 units.
func TestHolidayOrderSourceUsesThePercentOfTheWorkDate(t *testing.T) {
	e := newHolidayEnv(t)
	order := e.restOrder(holidayDate, "08:00", "16:00") // 480 minutes
	e.realize(order, 360)                               // 75 percent
	e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, $2, 'global', '75'::jsonb, '2027-03-14', now())`, e.prefix+"hpz", KeyHolidayFullDayMinPercent.String())

	if _, err := e.holidayJobsAt(jakartaTime("2027-03-16", "03:00")).proposeHoliday(context.Background(), time.Time{}); err != nil { // Tuesday 03:00
		t.Fatalf("propose holiday work: %v", err)
	}

	row, ok := e.record(holidayDate)
	if !ok || row.Units != 1 {
		t.Fatalf("record = %+v (found %v), want 1 unit: Saturday is judged at 100 percent, not at the 75 percent of Tuesday", row, ok)
	}
}

// BR12, tobo-r1-s24-F2: a shift Saturday 22:00 to Sunday 02:00 has pairs under two dates. The job asks for both and counts
// 210 minutes (120 before midnight, 90 after).
func TestHolidayRosterNightShiftCountsPairsOfBothDates(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.nightDay("02:00"))
	e.punches.put(e.emp, wib,
		attendanceports.WorkedInterval{In: inJakarta(holidayDate, "22:00"), Out: inJakarta("2027-03-14", "00:00")},
		pairJakarta("2027-03-14", "00:30", "02:00"),
	)

	e.run() // Sunday 03:00

	row, ok := e.record(holidayDate)
	if !ok || row.Reference != 240 || row.Worked != 210 {
		t.Fatalf("record = %+v (found %v), want reference 240 and worked 210", row, ok)
	}
}

// BR11, BR12, tobo-r1-s24-F3: the run of Sunday 03:00 meets a shift that ends at 06:00. It leaves the day. The run of Monday
// reads Saturday again and proposes it with the full pair.
func TestHolidayRosterLeavesAShiftThatHasNotEnded(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.nightDay("06:00"))
	e.run() // Sunday 03:00: the shift is still open
	if n := e.recordCount(); n != 0 {
		t.Fatalf("records after the run of Sunday = %d, want 0", n)
	}

	e.punches.put(e.emp, wib, attendanceports.WorkedInterval{In: inJakarta(holidayDate, "22:00"), Out: inJakarta("2027-03-14", "06:00")})
	if _, err := e.holidayJobsAt(jakartaTime("2027-03-15", "03:00")).proposeHoliday(context.Background(), time.Time{}); err != nil {
		t.Fatalf("propose holiday work: %v", err)
	}

	row, ok := e.record(holidayDate)
	if !ok || row.Source != "ROSTER" || row.Worked != 480 || row.Units != 2 {
		t.Fatalf("record = %+v (found %v), want a ROSTER record of 480 minutes and 2 units", row, ok)
	}
}

// BR11, AC15, tobo-r1-s24-F5: a roster work day that the roster source has not proposed yet still owns the pair. The order
// source makes no ORDER record for it first.
func TestHolidayOrderSourceLeavesAPairThatTheRosterOwns(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.nightDay("06:00"))
	e.realize(e.restOrder(holidayDate, "08:00", "12:00"), 240)

	e.run() // Sunday 03:00: the roster shift has not ended

	if n := e.recordCount(); n != 0 {
		t.Fatalf("records = %d, want 0: the roster source owns Saturday", n)
	}
	e.punches.put(e.emp, wib, attendanceports.WorkedInterval{In: inJakarta(holidayDate, "22:00"), Out: inJakarta("2027-03-14", "06:00")})
	if _, err := e.holidayJobsAt(jakartaTime("2027-03-15", "03:00")).proposeHoliday(context.Background(), time.Time{}); err != nil {
		t.Fatalf("propose holiday work: %v", err)
	}
	if row, ok := e.record(holidayDate); !ok || row.Source != "ROSTER" {
		t.Fatalf("record = %+v (found %v), want a ROSTER record", row, ok)
	}
}
