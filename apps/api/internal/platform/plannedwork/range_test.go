package plannedwork_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// dayException inserts a live day exception. kind is DAY_OFF or CUSTOM_HOURS; the hours are empty for a day off.
// A source REQUEST needs a request id; an HR exception has none.
func (f *fixture) dayException(employeeID, workDate, kind, start, end, source, requestID string) string {
	f.t.Helper()
	account := f.str(`SELECT account_id FROM employees WHERE id = $1`, employeeID)
	return f.str(`INSERT INTO schedule_day_exceptions (employee_id, work_date, kind, custom_start, custom_end, reason, source, request_id, created_by_account_id)
		VALUES ($1, $2::date, $3, NULLIF($4, '')::time, NULLIF($5, '')::time, 'test reason', $6, NULLIF($7, ''), $8) RETURNING id`,
		employeeID, workDate, kind, start, end, source, requestID, account)
}

// fiveDayPattern makes a FIXED pattern of company A: Monday to Friday 09:00 to 17:00, Saturday and Sunday off.
func fiveDayPattern(f *fixture) (pattern, version string) {
	pattern = f.pattern(f.companyA, "OFFICE5", "FIXED")
	version = f.version(pattern, "FIXED", 1, "2027-01-01", "")
	for weekday := 1; weekday <= 7; weekday++ {
		if weekday >= 6 {
			f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off) VALUES ($1, 'FIXED', $2, true)`, version, weekday)
			continue
		}
		f.exec(`INSERT INTO schedule_pattern_days (version_id, pattern_type, weekday, is_day_off, start_time, end_time, break_minutes, break_paid)
			VALUES ($1, 'FIXED', $2, false, '09:00', '17:00', 60, false)`, version, weekday)
	}
	f.assign(f.companyA, pattern, "COMPANY", "", "2027-01-01", "")
	return pattern, version
}

// countingDB counts the queries that reach the database.
type countingDB struct {
	plannedwork.DBTX
	n *int
}

func (c countingDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	*c.n++
	return c.DBTX.Query(ctx, sql, args...)
}

func (c countingDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	*c.n++
	return c.DBTX.QueryRow(ctx, sql, args...)
}

func (c countingDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	*c.n++
	return c.DBTX.Exec(ctx, sql, args...)
}

// Schedule delta of time off §1: a live day exception beats the pattern and loses to a roster entry. The answer
// carries the exception id and the source. A cancelled exception is never read.
func TestPlannedWorkException(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	pFixed, _ := fixedPattern(f, "OFFICE", "09:00", "17:30")
	f.assign(f.companyA, pFixed, "LOCATION", f.locA, "2027-01-01", "")
	off := f.dayException(emp, monday, "DAY_OFF", "", "", "REQUEST", "req-1")
	hours := f.dayException(emp, "2027-03-09", "CUSTOM_HOURS", "13:00", "17:00", "HR", "")
	f.dayException(emp, "2027-03-10", "DAY_OFF", "", "", "HR", "")
	cancelled := f.dayException(emp, "2027-03-11", "DAY_OFF", "", "", "HR", "")
	f.exec(`UPDATE schedule_day_exceptions SET cancelled_at = now(), cancelled_by_account_id = created_by_account_id WHERE id = $1`, cancelled)

	shiftPattern := f.pattern(f.companyA, "STORE", "SHIFT")
	version := f.version(shiftPattern, "SHIFT", 1, "2027-01-01", "")
	shift := f.shift(version, "I", "07:00", "15:00", false, 60)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	entry := f.entry(roster, emp, "2027-03-10", version, shift)

	got := resolve(t, f, emp, monday)
	if got.Status != plannedwork.StatusDayOff || got.ExceptionID != off || got.ExceptionSource != plannedwork.ExceptionSourceRequest {
		t.Fatalf("day off exception: %+v", got)
	}
	got = resolve(t, f, emp, "2027-03-09")
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "13:00" || got.LocalEnd != "17:00" ||
		got.ExceptionID != hours || got.ExceptionSource != plannedwork.ExceptionSourceHR {
		t.Fatalf("custom hours exception: %+v", got)
	}
	if got.PlannedMinutes == nil || *got.PlannedMinutes != 240 || got.StartsAt.IsZero() {
		t.Fatalf("custom hours minutes or instants: %+v", got)
	}
	got = resolve(t, f, emp, "2027-03-10")
	if got.Status != plannedwork.StatusPlanned || got.RosterEntryID != entry || got.LocalStart != "07:00" || got.ExceptionID != "" {
		t.Fatalf("a roster entry beats an exception: %+v", got)
	}
	got = resolve(t, f, emp, "2027-03-11")
	if got.Status != plannedwork.StatusPlanned || got.LocalStart != "09:00" || got.ExceptionID != "" {
		t.Fatalf("a cancelled exception is ignored: %+v", got)
	}
}

// AC29 of overtime: Sunday is a weekly rest day and Monday is planned from 09:00. The range Sunday to Monday gives
// the windows that the order is tested against: none on Sunday, 09:00 on Monday, in UTC instants of the zone.
func TestPlannedWindowsRange(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	fiveDayPattern(f)

	days, err := plannedwork.NewReader().PlannedWindows(context.Background(), f.db, emp, date("2027-03-14"), date("2027-03-15"))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 {
		t.Fatalf("got %d days, want 2", len(days))
	}
	if days[0].Status != plannedwork.StatusDayOff || len(days[0].Windows) != 0 {
		t.Fatalf("Sunday: %+v", days[0])
	}
	want := time.Date(2027, 3, 15, 2, 0, 0, 0, time.UTC) // 09:00 in Asia/Jakarta
	if days[1].Status != plannedwork.StatusPlanned || len(days[1].Windows) != 1 ||
		!days[1].Windows[0].StartsAt.Equal(want) || !days[1].Windows[0].EndsAt.Equal(want.Add(8*time.Hour)) {
		t.Fatalf("Monday: %+v", days[1])
	}
}

// A night shift of the day before the range start ends inside the range: the caller asks for that day too.
func TestPlannedWindowsRangeNightShift(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	fiveDayPattern(f)
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "N", "22:00", "06:00", true, 0)
	roster := f.roster(f.locA, "2027-03-08", "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, "2027-03-14", version, shift)

	days, err := plannedwork.NewReader().PlannedWindows(context.Background(), f.db, emp, date("2027-03-14"), date("2027-03-14"))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || len(days[0].Windows) != 1 {
		t.Fatalf("got %+v", days)
	}
	w := days[0].Windows[0]
	if !w.EndsNextDay || !w.EndsAt.Equal(time.Date(2027, 3, 14, 23, 0, 0, 0, time.UTC)) { // Monday 06:00 in Asia/Jakarta
		t.Fatalf("night shift window: %+v", w)
	}
}

// The range reads load the whole range in memory: the number of queries does not grow with the number of dates.
func TestCountWorkDaysBatch(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	fiveDayPattern(f)
	f.dayException(emp, "2027-02-03", "DAY_OFF", "", "", "REQUEST", "req-1")

	var short, long int
	r := plannedwork.NewReader()
	if _, _, err := r.CountWorkDays(context.Background(), countingDB{f.db, &short}, emp, date("2027-02-01"), date("2027-02-02")); err != nil {
		t.Fatal(err)
	}
	count, days, err := r.CountWorkDays(context.Background(), countingDB{f.db, &long}, emp, date("2027-02-01"), date("2027-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if short != long {
		t.Fatalf("2 dates used %d queries and 28 dates used %d: the reads must not depend on the range", short, long)
	}
	// February 2027 holds 20 dates from Monday to Friday; one is a day off by exception.
	if count != 19 || len(days) != 28 || days[2].ExceptionSource != plannedwork.ExceptionSourceRequest {
		t.Fatalf("count = %d over %d days, day 3 = %+v", count, len(days), days[2])
	}
}

// countingCalendar is a range calendar that counts its calls (s5-F1, s7-F1, s9-F1).
type countingCalendar struct {
	fakeCalendar
	rangeCalls, dayCalls *int
}

func (c countingCalendar) DayEntries(ctx context.Context, d plannedwork.DBTX, company, location string, day time.Time) ([]plannedwork.CalendarDay, error) {
	*c.dayCalls++
	return c.fakeCalendar.DayEntries(ctx, d, company, location, day)
}

func (c countingCalendar) RangeEntries(_ context.Context, _ plannedwork.DBTX, _, _ string, from, to time.Time) (map[time.Time][]plannedwork.CalendarDay, error) {
	*c.rangeCalls++
	out := map[time.Time][]plannedwork.CalendarDay{}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		if entries := c.fakeCalendar[day.Format(time.DateOnly)]; len(entries) > 0 {
			out[day] = entries
		}
	}
	return out, nil
}

// Leave AC11: Monday to Friday work, the calendar has OFF on Wednesday 2027-01-13. Monday to Friday counts 4 days,
// Saturday to Sunday counts 0. The calendar is read once for a range of 2 or 28 dates, and never for a single date
// (D09, s9-F1).
func TestCountWorkDaysCalendarOff_AC11(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	fiveDayPattern(f)
	var rangeCalls, dayCalls int
	cal := countingCalendar{
		fakeCalendar: fakeCalendar{"2027-01-13": {{EntryID: "cal-off", Effect: plannedwork.CalendarOff}}},
		rangeCalls:   &rangeCalls, dayCalls: &dayCalls,
	}
	r := plannedwork.NewReader(plannedwork.WithCalendar(cal))

	count, days, err := r.CountWorkDays(context.Background(), f.db, emp, date("2027-01-11"), date("2027-01-15"))
	if err != nil {
		t.Fatal(err)
	}
	if count != 4 || days[2].Status != plannedwork.StatusDayOff || len(days[2].CalendarEntryIDs) != 1 {
		t.Fatalf("count = %d, Wednesday = %+v; want 4 and a day off", count, days[2])
	}
	if rangeCalls != 1 || dayCalls != 0 {
		t.Fatalf("5 dates: %d range calls and %d day calls, want 1 and 0", rangeCalls, dayCalls)
	}
	rangeCalls = 0
	if count, _, err = r.CountWorkDays(context.Background(), f.db, emp, date("2027-01-11"), date("2027-02-07")); err != nil || count != 19 {
		t.Fatalf("28 dates: count = %d, err = %v; want 19 (20 work dates, one OFF)", count, err)
	}
	if rangeCalls != 1 || dayCalls != 0 {
		t.Fatalf("28 dates: %d range calls and %d day calls, want 1 and 0", rangeCalls, dayCalls)
	}
	if count, _, err = r.CountWorkDays(context.Background(), f.db, emp, date("2027-01-16"), date("2027-01-17")); err != nil || count != 0 {
		t.Fatalf("Saturday to Sunday: count = %d, err = %v; want 0", count, err)
	}
}

// s5-F1: a calendar with no range method is refused on the range path. It never falls back to one read per date.
func TestCountWorkDaysRefusesACalendarWithoutRange(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	fiveDayPattern(f)
	r := plannedwork.NewReader(plannedwork.WithCalendar(fakeCalendar{}))

	if _, _, err := r.CountWorkDays(context.Background(), f.db, emp, date("2027-01-11"), date("2027-01-15")); !errors.Is(err, plannedwork.ErrCalendarNotRange) {
		t.Fatalf("err = %v, want ErrCalendarNotRange", err)
	}
}

func TestPlannedWindowsRangeErrors(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	r := plannedwork.NewReader()
	if _, err := r.PlannedWindows(context.Background(), f.db, "no-such-employee", date("2027-03-01"), date("2027-03-02")); !errors.Is(err, plannedwork.ErrEmployeeNotFound) {
		t.Fatalf("unknown employee: %v, want ErrEmployeeNotFound", err)
	}
	if _, err := r.PlannedWindows(context.Background(), f.db, emp, date("2027-03-02"), date("2027-03-01")); !errors.Is(err, plannedwork.ErrInvalidRange) {
		t.Fatalf("reversed range: %v, want ErrInvalidRange", err)
	}
}
