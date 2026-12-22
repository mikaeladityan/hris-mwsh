package calendar_test

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

func assignmentBody(calendarID, locationID, start string) map[string]any {
	return map[string]any{"calendar_id": calendarID, "location_id": locationID, "start_date": start}
}

// Endpoint 7 and C-AC19: a link answers 201 with the period, the location, and its time zone. The status is
// UPCOMING while the start date is after today. The new link closes the open period of the location on its start
// date. One activity line per link (C-AC31).
func TestCreateAssignmentAnswers201AndClosesTheOpenPeriod(t *testing.T) {
	e := newHTTPEnv(t)
	k1 := e.newCalendar(e.companyA, "K1", true)
	k2 := e.newCalendar(e.companyA, "K2", false)
	hr := e.hrToken()
	before := e.activityLines()

	first := dataAssignment(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(k1.ID, e.locJakarta, "2027-01-01")), http.StatusCreated)
	if first.CalendarId != k1.ID || first.Location.Id != e.locJakarta || first.Location.TimeZone != "Asia/Jakarta" || first.Location.Name != "LJKT" ||
		first.StartDate.Format("2006-01-02") != "2027-01-01" || first.EndDate != nil || first.Status != contract.CalendarAssignmentStatusUPCOMING {
		t.Fatalf("first link = %+v", first)
	}
	second := dataAssignment(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(k2.ID, e.locJakarta, "2027-02-01")), http.StatusCreated)
	if second.CalendarId != k2.ID || second.EndDate != nil {
		t.Fatalf("second link = %+v", second)
	}
	if got := e.activityLines() - before; got != 2 {
		t.Fatalf("C-AC31: activity lines = %d, want 2 (one per link)", got)
	}

	k1Links := dataAssignmentList(t, e.do(http.MethodGet, calendarPath(k1.ID)+"/assignments", e.readOnlyToken(), nil), http.StatusOK)
	if len(k1Links.Items) != 1 || k1Links.Items[0].Id != first.Id || k1Links.Items[0].EndDate == nil ||
		k1Links.Items[0].EndDate.Format("2006-01-02") != "2027-02-01" {
		t.Fatalf("K1 links = %+v, want the first link closed on 2027-02-01", k1Links.Items)
	}
	k2Links := dataAssignmentList(t, e.do(http.MethodGet, calendarPath(k2.ID)+"/assignments", e.readOnlyToken(), nil), http.StatusOK)
	if len(k2Links.Items) != 1 || k2Links.Items[0].Id != second.Id || k2Links.Items[0].EndDate != nil {
		t.Fatalf("K2 links = %+v", k2Links.Items)
	}
}

// The main error paths of a link: 422 for a start date that has begun in the zone of the location (C-AC21), 422
// for a location of another company, 404 for an unknown calendar or location. A refused link writes no line.
func TestCreateAssignmentMapsItsErrorPaths(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	hr := e.hrToken()
	before := e.activityLines()

	// The clock is 2026-12-23 10:00 UTC: 17:00 in Jakarta and 19:00 in Jayapura, so today is 2026-12-23 in both zones.
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(cal.ID, e.locJakarta, "2026-12-23")), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(cal.ID, e.locJayapura, "2026-12-22")), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(cal.ID, e.locB, "2027-01-01")), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(unknownID, e.locJakarta, "2027-01-01")), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, hr, assignmentBody(cal.ID, unknownID, "2027-01-01")), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, hr, map[string]any{"calendar_id": cal.ID, "location_id": e.locJakarta}), http.StatusUnprocessableEntity, "")

	if got := e.activityLines(); got != before {
		t.Fatalf("activity lines after refused links = %d, want %d", got, before)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0", n)
	}
}

// Endpoint 6: the list is empty for a calendar with no link, and it is not shown to an actor outside the scope.
func TestListAssignmentsOfACalendarWithoutLinksIsEmpty(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	list := dataAssignmentList(t, e.do(http.MethodGet, calendarPath(cal.ID)+"/assignments", e.hrToken(), nil), http.StatusOK)
	if list.Items == nil || len(list.Items) != 0 {
		t.Fatalf("items = %+v, want an empty list", list.Items)
	}
	wantError(t, e.do(http.MethodGet, calendarPath(unknownID)+"/assignments", e.hrToken(), nil), http.StatusNotFound, "")
}
