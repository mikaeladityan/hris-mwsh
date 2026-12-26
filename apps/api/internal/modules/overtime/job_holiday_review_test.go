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
	// The company version of the first percent ends where the new one starts: two live versions of one scope never overlap (BR8).
	e.exec(`UPDATE settings_parameter_versions SET effective_to = '2027-03-14' WHERE id = $1`, e.prefix+"hpa0")
	e.exec(`INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, company_id, value, effective_from, updated_at)
		VALUES ($1, $2, 'company', $3, '75'::jsonb, '2027-03-14', now())`, e.prefix+"hpz", KeyHolidayFullDayMinPercent.String(), e.company)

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

// BR12, tobo-r2-r2-s3-F1: the pair dates follow the zone of the work location, not the business zone. The shift is Saturday
// 23:00 to Sunday 00:45 in Makassar (UTC+8). In Jakarta the whole window is still Saturday, so a job that used the business
// zone would read only Saturday and miss the pair that attendance stores under Sunday.
func TestHolidayRosterPairDatesUseTheZoneOfTheLocation(t *testing.T) {
	e := newHolidayEnv(t)
	wita, err := time.LoadLocation("Asia/Makassar")
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour, minute int) time.Time { return time.Date(2027, 3, day, hour, minute, 0, 0, wita) }
	e.roster.set(HolidayWorkDay{
		EmployeeID: e.emp, Zone: wita,
		Windows: []HolidayWindow{{Start: at(13, 23, 0), End: at(14, 0, 45)}},
	})
	in, out := at(14, 0, 10), at(14, 0, 40)
	e.punches.put(e.emp, wita, attendanceports.WorkedInterval{In: &in, Out: &out})

	e.run() // Sunday 03:00 Jakarta, 04:00 Makassar: the shift has ended

	row, ok := e.record(holidayDate)
	if !ok || row.Reference != 105 || row.Worked != 30 {
		t.Fatalf("record = %+v (found %v), want reference 105 and worked 30", row, ok)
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

// AC25, tobo-r2-r2-s10-F1: a page of the order source that the roster owns writes nothing, and the scan still reads the next
// page. The page size is 1: the first group is the roster-owned Saturday, the second is a later Saturday that only the order
// source can propose.
func TestHolidayOrderSourceScansPastAPageThatTheRosterOwns(t *testing.T) {
	e := newHolidayEnv(t)
	e.roster.set(e.nightDay("06:00")) // the shift has not ended at the run, so no ROSTER record exists for holidayDate
	e.realize(e.restOrder(holidayDate, "08:00", "12:00"), 240)
	const later = "2027-03-20"
	e.realize(e.restOrder(later, "08:00", "12:00"), 240)
	svc := e.holidayJobsAt(jakartaTime("2027-03-14", "03:00"))
	svc.orderPage = 1

	if _, err := svc.proposeHoliday(context.Background(), time.Time{}); err != nil {
		t.Fatalf("propose holiday work: %v", err)
	}

	if _, ok := e.record(holidayDate); ok {
		t.Fatal("a record exists for the date that the roster owns")
	}
	if row, ok := e.record(later); !ok || row.Source != "ORDER" {
		t.Fatalf("record of %s = %+v (found %v), want an ORDER record", later, row, ok)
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
