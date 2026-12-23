package calendar_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar"
)

// periodOf reads the stored period of one assignment as text, for example "[2027-01-01,2027-02-01)".
func periodOf(t *testing.T, e *env, id string) string {
	t.Helper()
	return queryString(t, e.pool, `SELECT period::text FROM calendar_location_assignments WHERE id = $1`, id)
}

// C-AC19: location L is linked to K1 from 2027-01-01. HR links L to K2 from 2027-02-01: K1 closes on 2027-02-01.
func TestC_AC19_RelinkingALocationClosesTheOpenPeriodOnTheNewStartDate(t *testing.T) {
	e := newEnv(t) // today is 2026-12-23, so both start dates are in the future
	k1 := e.newCalendar(e.companyA, "K1", true)
	k2 := e.newCalendar(e.companyA, "K2", false)

	first, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: k1.ID, LocationID: e.locJakarta, StartDate: date("2027-01-01")})
	if err != nil {
		t.Fatal(err)
	}
	if first.StartDate.Format(time.DateOnly) != "2027-01-01" || first.EndDate != nil || first.LocationName != "LJKT" {
		t.Fatalf("first assignment = %+v, want an open period from 2027-01-01", first)
	}
	second, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: k2.ID, LocationID: e.locJakarta, StartDate: date("2027-02-01")})
	if err != nil {
		t.Fatal(err)
	}

	if got := periodOf(t, e, first.ID); got != "[2027-01-01,2027-02-01)" {
		t.Fatalf("K1 period = %s, want [2027-01-01,2027-02-01)", got)
	}
	if got := periodOf(t, e, second.ID); got != "[2027-02-01,)" {
		t.Fatalf("K2 period = %s, want [2027-02-01,)", got)
	}
	// The day before the new start still belongs to K1; the new start day belongs to K2 (half-open interval).
	calendarOn := func(day string) string {
		return queryString(t, e.pool, `SELECT calendar_id FROM calendar_location_assignments WHERE location_id = $1 AND period @> $2::date`, e.locJakarta, day)
	}
	if calendarOn("2027-01-31") != k1.ID || calendarOn("2027-02-01") != k2.ID {
		t.Fatal("2027-01-31 must resolve to K1 and 2027-02-01 to K2")
	}
	// The relink of one location leaves the assignments of another location alone.
	other, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: k1.ID, LocationID: e.locJayapura, StartDate: date("2027-01-01")})
	if err != nil || other.EndDate != nil {
		t.Fatalf("assignment of another location: %+v, %v", other, err)
	}
	if got := periodOf(t, e, other.ID); got != "[2027-01-01,)" {
		t.Fatalf("other location period = %s, want it open", got)
	}
}

// C-AC20: the location of company A cannot be linked to a calendar of company B.
func TestC_AC20_ACalendarOfAnotherCompanyAnswers422(t *testing.T) {
	e := newEnv(t)
	calB := e.newCalendar(e.companyB, "Kalender B", true)
	calA := e.newCalendar(e.companyA, "Kalender A", true)

	_, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: calB.ID, LocationID: e.locJakarta, StartDate: date("2027-01-01")})
	wantApp(t, err, 422, "VALIDATION_ERROR")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0 after a refused link", n)
	}
	// Control: the same location and a calendar of its own company is accepted.
	if _, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: calA.ID, LocationID: e.locJakarta, StartDate: date("2027-01-01")}); err != nil {
		t.Fatalf("calendar of the same company: %v", err)
	}
}

// C-AC21: a start date that has begun at the location answers 422. The test uses the time zone of each location:
// one instant is a different local date at two locations of one company.
func TestC_AC21_AStartDateThatHasBegunAtTheLocationAnswers422(t *testing.T) {
	// 2026-12-23 16:30 UTC is 23:30 on 2026-12-23 in Jakarta (UTC+7) and 01:30 on 2026-12-24 in Jayapura (UTC+9).
	e := newEnvAt(t, time.Date(2026, 12, 23, 16, 30, 0, 0, time.UTC))
	cal := e.newCalendar(e.companyA, "Kalender A", true)
	link := func(location, start string) error {
		_, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: cal.ID, LocationID: location, StartDate: date(start)})
		return err
	}

	// Jakarta: 2026-12-23 is today (begun), 2026-12-24 is tomorrow (allowed).
	wantApp(t, link(e.locJakarta, "2026-12-23"), 422, "VALIDATION_ERROR")
	wantApp(t, link(e.locJakarta, "2026-12-22"), 422, "VALIDATION_ERROR")
	if err := link(e.locJakarta, "2026-12-24"); err != nil {
		t.Fatalf("tomorrow at Jakarta: %v", err)
	}
	// Jayapura: it is already 2026-12-24, so that date has begun and only 2026-12-25 is allowed.
	wantApp(t, link(e.locJayapura, "2026-12-24"), 422, "VALIDATION_ERROR")
	if err := link(e.locJayapura, "2026-12-25"); err != nil {
		t.Fatalf("tomorrow at Jayapura: %v", err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments`); n != 2 {
		t.Fatalf("assignments = %d, want 2: the refused links stored nothing", n)
	}
}

// BR21: the EXCLUDE constraint maps to ASSIGNMENT_OVERLAP. A link that starts before a later assignment would swallow
// it (the new period has no end), and a link on the start date of an existing one has no free day.
func TestAnAssignmentThatOverlapsAnotherAnswersAssignmentOverlap(t *testing.T) {
	e := newEnv(t)
	k1 := e.newCalendar(e.companyA, "K1", true)
	k2 := e.newCalendar(e.companyA, "K2", false)
	later, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: k1.ID, LocationID: e.locJakarta, StartDate: date("2027-06-01")})
	if err != nil {
		t.Fatal(err)
	}

	for _, start := range []string{"2027-03-01", "2027-06-01"} {
		_, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: k2.ID, LocationID: e.locJakarta, StartDate: date(start)})
		wantApp(t, err, 409, "ASSIGNMENT_OVERLAP")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments WHERE location_id = $1`, e.locJakarta); n != 1 {
		t.Fatalf("assignments = %d, want 1: the refused links stored nothing", n)
	}
	if got := periodOf(t, e, later.ID); got != "[2027-06-01,)" {
		t.Fatalf("the later assignment changed to %s", got)
	}
	// Control: a start date after the open assignment is a relink and closes it.
	if _, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: k2.ID, LocationID: e.locJakarta, StartDate: date("2027-07-01")}); err != nil {
		t.Fatalf("relink after the later assignment: %v", err)
	}
	if got := periodOf(t, e, later.ID); got != "[2027-06-01,2027-07-01)" {
		t.Fatalf("the later assignment = %s, want it closed on 2027-07-01", got)
	}
}

func TestCreateAssignmentRefusesAnInactiveCalendarAndUnknownIds(t *testing.T) {
	e := newEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender A", false)
	if _, err := e.svc.UpdateCalendar(e.as(e.hr), cal.ID, calendar.UpdateCalendarInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: cal.ID, LocationID: e.locJakarta, StartDate: date("2027-01-01")})
	wantApp(t, err, 422, "VALIDATION_ERROR")

	live := e.newCalendar(e.companyA, "Kalender Aktif", false)
	const missing = "00000000-0000-4000-8000-000000000000"
	_, err = e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: missing, LocationID: e.locJakarta, StartDate: date("2027-01-01")})
	wantApp(t, err, 404, "")
	_, err = e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: live.ID, LocationID: missing, StartDate: date("2027-01-01")})
	wantApp(t, err, 404, "")
}

// C-AC26 (BR16): the calendar or the location of a company outside the access list answers 404.
func TestC_AC26_CreateAssignmentOutsideTheAccessListAnswers404(t *testing.T) {
	e := newEnv(t)
	calA := e.newCalendar(e.companyA, "Kalender A", true)
	calB := e.newCalendar(e.companyB, "Kalender B", true)
	ctx := e.as(e.scopedA)

	_, err := e.svc.CreateAssignment(ctx, calendar.AssignmentInput{CalendarID: calB.ID, LocationID: e.locB, StartDate: date("2027-01-01")})
	wantApp(t, err, 404, "")
	// A calendar of A with a location of B is a 404 as well: the actor must not learn that the location exists.
	_, err = e.svc.CreateAssignment(ctx, calendar.AssignmentInput{CalendarID: calA.ID, LocationID: e.locB, StartDate: date("2027-01-01")})
	wantApp(t, err, 404, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0", n)
	}
	if _, err := e.svc.CreateAssignment(ctx, calendar.AssignmentInput{CalendarID: calA.ID, LocationID: e.locJakarta, StartDate: date("2027-01-01")}); err != nil {
		t.Fatalf("control, company A: %v", err)
	}
}

// C-BR19, held lock: a deactivation holds the calendar row. The assignment insert waits, then sees an inactive calendar.
func TestAssignmentInsertWaitsForADeactivationThatHoldsTheCalendarRow(t *testing.T) {
	e := newEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Toko", false)

	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT id FROM calendars WHERE id = $1 FOR UPDATE`, cal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE calendars SET active = false, updated_at = now() WHERE id = $1`, cal.ID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: cal.ID, LocationID: e.locJakarta, StartDate: date("2027-01-01")})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the assignment insert finished (%v) while the deactivation held the calendar row", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantApp(t, err, 422, "VALIDATION_ERROR")
	case <-time.After(5 * time.Second):
		t.Fatal("the assignment insert did not finish after the deactivation committed")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0 on an inactive calendar", n)
	}
}

func TestListAssignmentsShowsTheStatusOfEachPeriodAndWritesActivity(t *testing.T) {
	e := newEnv(t) // today is 2026-12-23
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	mustExec(t, e.pool, `INSERT INTO calendar_location_assignments (location_id, calendar_id, company_id, period, created_by, updated_at) VALUES
		($1, $3, $4, '[2025-01-01,2026-06-01)', 'seed', now()),
		($1, $3, $4, '[2026-06-01,2027-02-01)', 'seed', now()),
		($2, $3, $4, '[2027-03-01,)', 'seed', now())`, e.locJakarta, e.locJayapura, cal.ID, e.companyA)

	got, err := e.svc.ListAssignments(e.as(e.hr), cal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("assignments = %+v, want 3", got)
	}
	// Newest start first.
	want := []struct{ start, end, status, location, zone string }{
		{"2027-03-01", "", "UPCOMING", "LJYP", "Asia/Jayapura"},
		{"2026-06-01", "2027-02-01", "ACTIVE", "LJKT", "Asia/Jakarta"},
		{"2025-01-01", "2026-06-01", "CLOSED", "LJKT", "Asia/Jakarta"},
	}
	for i, w := range want {
		a := got[i]
		end := ""
		if a.EndDate != nil {
			end = a.EndDate.Format(time.DateOnly)
		}
		if a.StartDate.Format(time.DateOnly) != w.start || end != w.end || a.Status != w.status || a.LocationName != w.location || a.TimeZone != w.zone {
			t.Fatalf("row %d = %+v, want %+v", i, a, w)
		}
	}

	before := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, e.hr.Email)
	if _, err := e.svc.CreateAssignment(e.as(e.hr), calendar.AssignmentInput{CalendarID: cal.ID, LocationID: e.locJakarta, StartDate: date("2027-04-01")}); err != nil {
		t.Fatal(err)
	}
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE email = $1`, e.hr.Email); after-before != 1 {
		t.Fatalf("activity lines for the link = %d, want 1", after-before)
	}
}
