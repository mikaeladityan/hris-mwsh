package calendar_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/calendar"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The reader touches only Postgres, so this package takes no Redis slot.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "platcalendar"))
}

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

// env is one clean database with company A (location lA), company B (location lB), and an approved change that
// every seeded entry points to. Nothing else exists until a test adds it.
type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	companyA string
	locA     string
	locB     string
	changeID string
	dayType  string
	typeFT   string // employee type "Tetap"
	typePT   string // employee type "Kontrak"
	// workflowVersion is the version that the changes of a test point to (BR9).
	workflowVersion string
}

func exec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
}

func text(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
	return out
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	clean := func() {
		exec(t, pool, `TRUNCATE calendars CASCADE`)
		exec(t, pool, `TRUNCATE calendar_source_runs CASCADE`)
		exec(t, pool, `DELETE FROM workflow_versions WHERE process_key = 'calendar.change_approval'`)
		exec(t, pool, `DELETE FROM locations`)
		exec(t, pool, `DELETE FROM companies`)
	}
	clean()
	t.Cleanup(clean)

	e := &env{t: t, pool: pool}
	for _, kind := range []string{"location_type", "day_type", "employee_type"} {
		exec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ($1) ON CONFLICT DO NOTHING`, kind)
	}
	item := func(kind, code, name string) string {
		exec(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $3, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true, name = EXCLUDED.name`, kind, code, name)
		return text(t, pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
	}
	locationType := item("location_type", "PLAT_CAL_LT", "PLAT_CAL_LT")
	e.dayType = item("day_type", "PLAT_CAL_DT", "Libur Uji")
	e.typeFT = item("employee_type", "PLAT_CAL_FT", "Tetap")
	e.typePT = item("employee_type", "PLAT_CAL_PT", "Kontrak")

	e.companyA = text(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('PCA', 'PCA', now()) RETURNING id`)
	companyB := text(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('PCB', 'PCB', now()) RETURNING id`)
	e.locA = text(t, pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'PLA', 'PLA', $2, 'Asia/Jakarta', now()) RETURNING id`, e.companyA, locationType)
	e.locB = text(t, pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'PLB', 'PLB', $2, 'Asia/Jakarta', now()) RETURNING id`, companyB, locationType)

	exec(t, pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at)
		VALUES ('calendar.change_approval', 'Persetujuan perubahan kalender', '{calendar:approve}', now()) ON CONFLICT (key) DO NOTHING`)
	version := text(t, pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('calendar.change_approval', '2026-01-01', now()) RETURNING id`)
	exec(t, pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, time_limit_hours)
		VALUES ($1, 1, 'calendar:approve', 'company:access:all', 72)`, version)
	e.workflowVersion = version
	return e
}

func (e *env) newCalendar(companyID, name string, isDefault bool) string {
	e.t.Helper()
	return text(e.t, e.pool, `INSERT INTO calendars (company_id, name, is_default, updated_at) VALUES ($1, $2, $3, now()) RETURNING id`, companyID, name, isDefault)
}

// assign links the location to the calendar for [start, end). An empty end is open.
func (e *env) assign(calendarID, locationID, companyID, start, end string) {
	e.t.Helper()
	var endArg any
	if end != "" {
		endArg = end
	}
	exec(e.t, e.pool, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at)
		VALUES ($1, $2, $3, daterange($4::date, $5::date), 'seed', now())`, locationID, calendarID, companyID, start, endArg)
}

// approvedChange is the change that created the entries of a calendar.
func (e *env) approvedChange(calendarID string) string {
	e.t.Helper()
	return text(e.t, e.pool, `INSERT INTO calendar_changes (calendar_id, status, origin, maker_account_id, reason, workflow_version_id, decided_at, updated_at)
		VALUES ($1, 'APPROVED', 'MANUAL', 'seed', 'seed', $2, now(), now()) RETURNING id`, calendarID, e.workflowVersion)
}

// entry seeds one entry with its scopes. A CANCELLED entry has live scopes off, as the service writes it.
func (e *env) entry(calendarID, date, effect, status, name, from, until string, scopes ...string) string {
	e.t.Helper()
	change := e.approvedChange(calendarID)
	var fromArg, untilArg any
	if from != "" {
		fromArg = from
	}
	if until != "" {
		untilArg = until
	}
	id := text(e.t, e.pool, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, work_from, work_until, day_type_id, name, status, origin,
			source_date, created_by_change_id, cancelled_by_change_id, cancelled_at, updated_at)
		VALUES ($1, $2::date, $3::text::calendar_effect, $4::time, $5::time, $6, $7, $8::text::calendar_entry_status, 'SOURCE', $2::date, $9,
			CASE WHEN $8::text = 'CANCELLED' THEN $9::text END, CASE WHEN $8::text = 'CANCELLED' THEN now() END, now()) RETURNING id`,
		calendarID, date, effect, fromArg, untilArg, e.dayType, name, status, change)
	for _, scope := range scopes {
		exec(e.t, e.pool, `INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live) VALUES ($1, $2, $3::date, $4, $5)`,
			id, calendarID, date, scope, status == "LIVE")
	}
	return id
}

func (e *env) resolve(locationID, employeeType, date string) (calendar.Day, error) {
	e.t.Helper()
	return calendar.Resolve(context.Background(), e.pool, locationID, employeeType, day(date))
}

func (e *env) mustResolve(locationID, employeeType, date string) calendar.Day {
	e.t.Helper()
	d, err := e.resolve(locationID, employeeType, date)
	if err != nil {
		e.t.Fatalf("resolve %s: %v", date, err)
	}
	return d
}

// C-AC22 and BR13: a location with no assignment uses the default calendar of its company. A date with no entry
// is a normal work day.
func TestC_AC22_ALocationWithoutAssignmentUsesTheCompanyDefaultCalendar(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Kalender Kantor", true)
	e.newCalendar(e.companyA, "Kalender Lain", false)
	entryID := e.entry(def, "2027-03-11", "OFF", "LIVE", "Libur Nyepi", "", "", "*")

	got := e.mustResolve(e.locA, e.typeFT, "2027-03-11")
	if got.CalendarID != def || got.EntryID != entryID || got.Effect != calendar.EffectOff || got.EntryName != "Libur Nyepi" ||
		got.DayTypeID != e.dayType || got.DayTypeCode != "PLAT_CAL_DT" || got.DayTypeName != "Libur Uji" || !got.HasEntry() {
		t.Fatalf("day = %+v, want the default calendar's OFF entry", got)
	}
	if got.WorkFrom != nil || got.WorkUntil != nil {
		t.Fatalf("an OFF day has times %v-%v, want none", got.WorkFrom, got.WorkUntil)
	}
	if !got.Date.Equal(day("2027-03-11")) {
		t.Fatalf("date = %v", got.Date)
	}

	plain := e.mustResolve(e.locA, e.typeFT, "2027-03-12")
	if plain.CalendarID != def || plain.HasEntry() || plain.EntryID != "" || plain.Effect != calendar.EffectWork || plain.DayTypeID != "" {
		t.Fatalf("day without an entry = %+v, want a normal work day of the default calendar", plain)
	}
}

// C-AC23 and BR12: no assignment and no default calendar returns the error and no value. An unknown location does
// the same. A range with one date that has no calendar fails as a whole.
func TestC_AC23_NoAssignmentAndNoDefaultReturnsNoCalendar(t *testing.T) {
	e := newEnv(t)
	e.newCalendar(e.companyA, "Bukan default", false)

	got, err := e.resolve(e.locA, e.typeFT, "2027-03-11")
	if !errors.Is(err, calendar.ErrNoCalendar) || got.CalendarID != "" || got.EntryID != "" || got.Effect != "" {
		t.Fatalf("Resolve = %+v, %v, want the zero Day and ErrNoCalendar", got, err)
	}
	if _, err := e.resolve("00000000-0000-4000-8000-000000000000", e.typeFT, "2027-03-11"); !errors.Is(err, calendar.ErrNoCalendar) {
		t.Fatalf("unknown location error = %v, want ErrNoCalendar", err)
	}

	// An assignment from 2027-03-12 covers part of the range only: the dates before it have no calendar.
	k := e.newCalendar(e.companyA, "Kalender Cabang", false)
	e.assign(k, e.locA, e.companyA, "2027-03-12", "")
	days, err := calendar.ResolveRange(context.Background(), e.pool, e.locA, e.typeFT, day("2027-03-10"), day("2027-03-14"))
	if !errors.Is(err, calendar.ErrNoCalendar) || days != nil {
		t.Fatalf("ResolveRange = %+v, %v, want nil and ErrNoCalendar", days, err)
	}
	if _, err := e.resolve(e.locA, e.typeFT, "2027-03-12"); err != nil {
		t.Fatalf("a date inside the period: %v", err)
	}
}

// BR11 and BR12: the assignment that covers the date wins over the default. The period is half-open, so the end
// date already belongs to the next calendar, and a range follows the change on the end date.
func TestTheAssignmentOfTheDateWinsAndTheCalendarChangesInsideARange(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	k1 := e.newCalendar(e.companyA, "K1", false)
	k2 := e.newCalendar(e.companyA, "K2", false)
	e.assign(k1, e.locA, e.companyA, "2027-01-01", "2027-03-12")
	e.assign(k2, e.locA, e.companyA, "2027-03-12", "")
	e1 := e.entry(k1, "2027-03-11", "OFF", "LIVE", "Hari K1", "", "", "*")
	e2 := e.entry(k2, "2027-03-12", "OFF", "LIVE", "Hari K2", "", "", "*")
	e.entry(def, "2027-03-11", "OFF", "LIVE", "Hari Default", "", "", "*")

	days, err := calendar.ResolveRange(context.Background(), e.pool, e.locA, e.typeFT, day("2027-03-10"), day("2027-03-13"))
	if err != nil || len(days) != 4 {
		t.Fatalf("range = %+v, %v, want 4 days", days, err)
	}
	want := []struct{ calendar, entry string }{{k1, ""}, {k1, e1}, {k2, e2}, {k2, ""}}
	for i, w := range want {
		if days[i].CalendarID != w.calendar || days[i].EntryID != w.entry {
			t.Fatalf("day %d = %+v, want calendar %s and entry %q", i, days[i], w.calendar, w.entry)
		}
		if !days[i].Date.Equal(day("2027-03-10").AddDate(0, 0, i)) {
			t.Fatalf("day %d date = %v, want dates in order", i, days[i].Date)
		}
	}
	// Before the first assignment, the default calendar answers; the default entry is not used inside a period.
	if before := e.mustResolve(e.locA, e.typeFT, "2026-12-31"); before.CalendarID != def {
		t.Fatalf("day before the first assignment = %+v, want the default calendar", before)
	}
}

// C-AC5: a pending MOVE changes nothing. The old date still has its entry and the new date has none.
func TestC_AC5_APendingMoveKeepsTheOldDate(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	old := e.entry(def, "2027-03-11", "OFF", "LIVE", "Libur", "", "", "*")
	pending := text(t, e.pool, `INSERT INTO calendar_changes (calendar_id, status, origin, maker_account_id, reason, workflow_version_id, updated_at)
		VALUES ($1, 'PENDING', 'MANUAL', 'seed', 'geser', $2, now()) RETURNING id`, def, e.workflowVersion)
	exec(t, e.pool, `INSERT INTO calendar_change_items (change_id, seq, action, entry_id, entry_date) VALUES ($1, 1, 'MOVE', $2, '2027-03-12')`, pending, old)

	if got := e.mustResolve(e.locA, e.typeFT, "2027-03-11"); got.EntryID != old || got.Effect != calendar.EffectOff {
		t.Fatalf("old date = %+v, want the old entry to apply", got)
	}
	if got := e.mustResolve(e.locA, e.typeFT, "2027-03-12"); got.HasEntry() || got.Effect != calendar.EffectWork {
		t.Fatalf("new date = %+v, want no entry", got)
	}
}

// C-AC7: a holiday on a Saturday stays on Saturday. The reader moves nothing: the days around it stay work days.
func TestC_AC7_AHolidayOnASaturdayStaysOnSaturday(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	saturday := e.entry(def, "2027-03-13", "OFF", "LIVE", "Libur Sabtu", "", "", "*")

	days, err := calendar.ResolveRange(context.Background(), e.pool, e.locA, e.typeFT, day("2027-03-12"), day("2027-03-15"))
	if err != nil || len(days) != 4 {
		t.Fatalf("range = %+v, %v", days, err)
	}
	for i, wantEntry := range []string{"", saturday, "", ""} {
		if days[i].EntryID != wantEntry {
			t.Fatalf("day %s entry = %q, want %q", days[i].Date.Format(time.DateOnly), days[i].EntryID, wantEntry)
		}
	}
	if days[1].Date.Weekday() != time.Saturday || days[1].Effect != calendar.EffectOff {
		t.Fatalf("holiday day = %+v, want an OFF Saturday", days[1])
	}
}

// C-AC24: a substitute workday (effect WORK) on a Saturday returns the entry with effect WORK and its id.
func TestC_AC24_ASubstituteWorkdayReturnsEffectWorkAndTheEntryID(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	id := e.entry(def, "2027-04-03", "WORK", "LIVE", "Masuk pengganti", "", "", "*")

	got := e.mustResolve(e.locA, e.typeFT, "2027-04-03")
	if got.Date.Weekday() != time.Saturday || got.Effect != calendar.EffectWork || got.EntryID != id || got.EntryName != "Masuk pengganti" || !got.HasEntry() {
		t.Fatalf("day = %+v, want the WORK entry %s on a Saturday", got, id)
	}
}

// C-AC44: a HALF entry returns effect HALF and its times. The Day has no shift field.
func TestC_AC44_AHalfDayReturnsTheEffectAndTheTimes(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	until := e.entry(def, "2027-05-05", "HALF", "LIVE", "Setengah hari", "", "12:00", "*")
	both := e.entry(def, "2027-05-06", "HALF", "LIVE", "Masuk siang", "13:00", "17:30", "*")

	got := e.mustResolve(e.locA, e.typeFT, "2027-05-05")
	if got.EntryID != until || got.Effect != calendar.EffectHalf || got.WorkFrom != nil || got.WorkUntil == nil || *got.WorkUntil != "12:00" {
		t.Fatalf("day = %+v, want HALF until 12:00 with no start", got)
	}
	got = e.mustResolve(e.locA, e.typeFT, "2027-05-06")
	if got.EntryID != both || got.WorkFrom == nil || *got.WorkFrom != "13:00" || got.WorkUntil == nil || *got.WorkUntil != "17:30" {
		t.Fatalf("day = %+v, want HALF 13:00 to 17:30", got)
	}
}

// BR2 and BR4: a cancelled entry never applies, in a point read and in a range read.
func TestACancelledEntryNeverApplies(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	e.entry(def, "2027-06-01", "OFF", "CANCELLED", "Dibatalkan", "", "", "*")
	live := e.entry(def, "2027-06-02", "OFF", "LIVE", "Berlaku", "", "", "*")

	if got := e.mustResolve(e.locA, e.typeFT, "2027-06-01"); got.HasEntry() || got.Effect != calendar.EffectWork {
		t.Fatalf("cancelled date = %+v, want a normal work day", got)
	}
	days, err := calendar.ResolveRange(context.Background(), e.pool, e.locA, e.typeFT, day("2027-06-01"), day("2027-06-02"))
	if err != nil || len(days) != 2 || days[0].HasEntry() || days[1].EntryID != live {
		t.Fatalf("range = %+v, %v, want only the live entry", days, err)
	}
}

// BR13: the scope of an entry. An entry for one type applies to that type only, an entry for every type applies
// to all, an empty employee type matches every-type entries only, and a specific entry wins over every-type.
func TestTheEmployeeTypeSelectsTheEntry(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	onlyFT := e.entry(def, "2027-07-01", "OFF", "LIVE", "Khusus Tetap", "", "", e.typeFT)
	both := e.entry(def, "2027-07-02", "OFF", "LIVE", "Semua", "", "", "*")
	ftOrPT := e.entry(def, "2027-07-03", "OFF", "LIVE", "Tetap dan Kontrak", "", "", e.typeFT, e.typePT)
	general := e.entry(def, "2027-07-04", "OFF", "LIVE", "Umum", "", "", "*")
	special := e.entry(def, "2027-07-04", "HALF", "LIVE", "Khusus Kontrak", "", "12:00", e.typePT)

	if got := e.mustResolve(e.locA, e.typeFT, "2027-07-01"); got.EntryID != onlyFT {
		t.Fatalf("Tetap on its own date = %+v", got)
	}
	if got := e.mustResolve(e.locA, e.typePT, "2027-07-01"); got.HasEntry() {
		t.Fatalf("Kontrak on a Tetap-only date = %+v, want a work day", got)
	}
	if got := e.mustResolve(e.locA, "", "2027-07-01"); got.HasEntry() {
		t.Fatalf("unknown type on a Tetap-only date = %+v, want a work day", got)
	}
	for _, typeID := range []string{e.typeFT, e.typePT, ""} {
		if got := e.mustResolve(e.locA, typeID, "2027-07-02"); got.EntryID != both {
			t.Fatalf("type %q on an every-type date = %+v", typeID, got)
		}
	}
	if got := e.mustResolve(e.locA, e.typePT, "2027-07-03"); got.EntryID != ftOrPT {
		t.Fatalf("Kontrak on a two-type date = %+v", got)
	}
	if got := e.mustResolve(e.locA, e.typePT, "2027-07-04"); got.EntryID != special || got.Effect != calendar.EffectHalf {
		t.Fatalf("Kontrak where a specific and an every-type entry exist = %+v, want the specific entry", got)
	}
	if got := e.mustResolve(e.locA, e.typeFT, "2027-07-04"); got.EntryID != general {
		t.Fatalf("Tetap on the same date = %+v, want the every-type entry", got)
	}
}

// The reader answers for the calendar of the company of the location only: an entry of company B never shows up
// at a location of company A, and company B without a default has no calendar.
func TestAnEntryOfAnotherCompanyIsNeverRead(t *testing.T) {
	e := newEnv(t)
	e.newCalendar(e.companyA, "Default A", true)
	companyB := text(t, e.pool, `SELECT company_id FROM locations WHERE id = $1`, e.locB)
	calB := e.newCalendar(companyB, "Default B", true)
	e.entry(calB, "2027-08-17", "OFF", "LIVE", "Hari B", "", "", "*")

	if got := e.mustResolve(e.locA, e.typeFT, "2027-08-17"); got.HasEntry() {
		t.Fatalf("location of company A = %+v, want no entry of company B", got)
	}
	if got := e.mustResolve(e.locB, e.typeFT, "2027-08-17"); !got.HasEntry() || got.CalendarID != calB {
		t.Fatalf("location of company B = %+v, want its own entry", got)
	}
}

// The range rules: it is read in date order in one call, a range of one year is allowed, and a bad range fails.
func TestResolveRangeChecksTheRange(t *testing.T) {
	e := newEnv(t)
	e.newCalendar(e.companyA, "Default", true)
	ctx := context.Background()

	if days, err := calendar.ResolveRange(ctx, e.pool, e.locA, e.typeFT, day("2027-01-01"), day("2028-01-01")); err != nil || len(days) != 366 {
		t.Fatalf("366 days = %d, %v, want 366 days", len(days), err)
	}
	if _, err := calendar.ResolveRange(ctx, e.pool, e.locA, e.typeFT, day("2027-01-01"), day("2028-01-02")); !errors.Is(err, calendar.ErrInvalidRange) {
		t.Fatalf("367 days error = %v, want ErrInvalidRange", err)
	}
	if _, err := calendar.ResolveRange(ctx, e.pool, e.locA, e.typeFT, day("2027-01-02"), day("2027-01-01")); !errors.Is(err, calendar.ErrInvalidRange) {
		t.Fatalf("reversed range error = %v, want ErrInvalidRange", err)
	}
	// The time of day and the zone of the argument are ignored: the question is a local date.
	odd := time.Date(2027, 1, 5, 23, 30, 0, 0, time.FixedZone("WIT", 9*3600))
	if got, err := calendar.Resolve(ctx, e.pool, e.locA, e.typeFT, odd); err != nil || !got.Date.Equal(day("2027-01-05")) {
		t.Fatalf("Resolve at 23:30 WIT = %+v, %v, want the date 2027-01-05", got, err)
	}
}

type failingTransport struct{ calls atomic.Int32 }

func (f *failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return nil, errors.New("outbound call refused in a test")
}

// C-AC35 and C-AC36: the answer comes from the database when the source fails every call, and the reader makes no
// outbound call. A snapshot of the source exists, and the transport of the process fails on any use. This package
// runs no parallel test, so the swap cannot leak into another test (it is restored when the test ends).
func TestC_AC36_TheReaderReadsOnlyTheDatabase(t *testing.T) {
	e := newEnv(t)
	def := e.newCalendar(e.companyA, "Default", true)
	id := e.entry(def, "2027-03-11", "OFF", "LIVE", "Libur", "", "", "*")
	run := text(t, e.pool, `INSERT INTO calendar_source_runs (trigger, kind, status, finished_at, updated_at)
		VALUES ('SCHEDULE', 'API', 'SUCCEEDED', now(), now()) RETURNING id`)
	exec(t, e.pool, `INSERT INTO calendar_source_run_years (run_id, year) VALUES ($1, 2027)`, run)
	exec(t, e.pool, `INSERT INTO calendar_source_days (run_id, source_date, day_kind, name, fetched_at)
		VALUES ($1, '2027-03-11', 'NATIONAL_HOLIDAY', 'Nyepi', now())`, run)

	failing := &failingTransport{}
	oldTransport, oldClient := http.DefaultTransport, http.DefaultClient.Transport
	http.DefaultTransport = failing
	http.DefaultClient.Transport = failing
	t.Cleanup(func() {
		http.DefaultTransport = oldTransport
		http.DefaultClient.Transport = oldClient
	})

	if got := e.mustResolve(e.locA, e.typeFT, "2027-03-11"); got.EntryID != id || got.Effect != calendar.EffectOff {
		t.Fatalf("day = %+v, want the approved entry", got)
	}
	if _, err := calendar.ResolveRange(context.Background(), e.pool, e.locA, e.typeFT, day("2027-03-01"), day("2027-03-31")); err != nil {
		t.Fatal(err)
	}
	if n := failing.calls.Load(); n != 0 {
		t.Fatalf("outbound calls = %d, want 0", n)
	}
}
