package calendar_test

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
)

const unknownID = "00000000-0000-4000-8000-000000000000"

// S01, T02: every route answers 401 without a token, and the 401 comes before any other check.
func TestEveryCalendarRouteAnswers401WithoutAToken(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, calendarsPath, nil},
		{http.MethodPost, calendarsPath, map[string]any{"company_id": e.companyA, "name": "X"}},
		{http.MethodGet, calendarPath(cal.ID), nil},
		{http.MethodPatch, calendarPath(cal.ID), map[string]any{"name": "Y"}},
		{http.MethodGet, calendarPath(cal.ID) + "/entries?from=2027-01-01&to=2027-01-31", nil},
		{http.MethodGet, calendarPath(cal.ID) + "/assignments", nil},
		{http.MethodPost, assignmentsCreatePath, map[string]any{"calendar_id": cal.ID, "location_id": e.locJakarta, "start_date": "2027-01-01"}},
	} {
		wantError(t, e.do(tc.method, tc.path, "", tc.body), http.StatusUnauthorized, "")
	}
}

// C-AC27: a token with calendar:read only answers 403 on every write route, and nothing changes. A token with no
// calendar key answers 403 on every read route.
func TestC_AC27_ReadOnlyTokenGets403OnAWriteAndNoKeyGets403OnARead(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	linesBefore := e.activityLines()
	readOnly := e.readOnlyToken()

	wantError(t, e.do(http.MethodPost, calendarsPath, readOnly, map[string]any{"company_id": e.companyA, "name": "Baru"}), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPatch, calendarPath(cal.ID), readOnly, map[string]any{"follows_source": true}), http.StatusForbidden, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, readOnly,
		map[string]any{"calendar_id": cal.ID, "location_id": e.locJakarta, "start_date": "2027-01-01"}), http.StatusForbidden, "")

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendars`); n != 1 {
		t.Fatalf("calendars = %d, want 1 (a refused create writes nothing)", n)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_location_assignments`); n != 0 {
		t.Fatalf("assignments = %d, want 0", n)
	}
	if follows := queryString(t, e.pool, `SELECT follows_source::text FROM calendars WHERE id = $1`, cal.ID); follows != "false" {
		t.Fatalf("follows_source = %s, want false", follows)
	}
	if got := e.activityLines(); got != linesBefore {
		t.Fatalf("activity lines = %d, want %d", got, linesBefore)
	}

	noKey := e.token("hr", "company:access:all")
	for _, path := range []string{
		calendarsPath, calendarPath(cal.ID), calendarPath(cal.ID) + "/entries?from=2027-01-01&to=2027-01-31", calendarPath(cal.ID) + "/assignments",
	} {
		wantError(t, e.do(http.MethodGet, path, noKey, nil), http.StatusForbidden, "")
	}
}

// Endpoint 2 and 3: a create answers 201 with the full detail, and the detail has the shape of the contract.
// C-AC31: the create writes one activity line.
func TestCreateCalendarAnswers201WithTheDetailAndOneActivityLine(t *testing.T) {
	e := newHTTPEnv(t)
	before := e.activityLines()

	rec := e.do(http.MethodPost, calendarsPath, e.hrToken(), map[string]any{"company_id": e.companyA, "name": "  Kalender Kantor ", "is_default": true})
	created := dataCalendar(t, rec, http.StatusCreated)

	if created.Name != "Kalender Kantor" || !created.IsDefault || !created.Active || created.FollowsSource || created.Company.Id != e.companyA || created.LocationCount != 0 {
		t.Fatalf("created = %+v", created)
	}
	if created.ApprovalFlow.Steps == nil || created.ApprovalFlow.Warnings == nil || created.ApprovalFlow.WorkflowVersionId != nil {
		t.Fatalf("approval flow = %+v, want empty lists and no version when no workflow applies", created.ApprovalFlow)
	}
	if got := e.activityLines() - before; got != 1 {
		t.Fatalf("C-AC31: activity lines = %d, want 1", got)
	}
	read := dataCalendar(t, e.do(http.MethodGet, calendarPath(created.Id), e.hrToken(), nil), http.StatusOK)
	if read.Id != created.Id || read.Name != created.Name {
		t.Fatalf("detail = %+v, want the created calendar", read)
	}
}

// The main error paths of a create: 409 NAME_TAKEN, 409 DEFAULT_EXISTS (C-AC1), 422 for a bad body, 404 for an
// unknown company. A refused create writes no line.
func TestCreateCalendarMapsItsErrorPaths(t *testing.T) {
	e := newHTTPEnv(t)
	e.newCalendar(e.companyA, "Kalender Kantor", true)
	before := e.activityLines()
	hr := e.hrToken()

	wantError(t, e.do(http.MethodPost, calendarsPath, hr, map[string]any{"company_id": e.companyA, "name": "Kalender Kantor"}), http.StatusConflict, "NAME_TAKEN")
	wantError(t, e.do(http.MethodPost, calendarsPath, hr, map[string]any{"company_id": e.companyA, "name": "Kedua", "is_default": true}), http.StatusConflict, "DEFAULT_EXISTS")
	wantError(t, e.do(http.MethodPost, calendarsPath, hr, map[string]any{"company_id": e.companyA, "name": ""}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, calendarsPath, hr, map[string]any{"name": "Tanpa perusahaan"}), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodPost, calendarsPath, hr, map[string]any{"company_id": unknownID, "name": "Hantu"}), http.StatusNotFound, "")
	if got := e.activityLines(); got != before {
		t.Fatalf("activity lines after refused creates = %d, want %d", got, before)
	}
}

// C-AC50 (API part): PATCH follows_source is stored and the next GET shows it. C-AC31: one line per patch.
func TestC_AC50_PatchFollowsSourceIsStoredAndReadBack(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	before := e.activityLines()

	patched := dataCalendar(t, e.do(http.MethodPatch, calendarPath(cal.ID), e.hrToken(), map[string]any{"follows_source": true}), http.StatusOK)
	if !patched.FollowsSource {
		t.Fatalf("patch response follows_source = false, want true")
	}
	read := dataCalendar(t, e.do(http.MethodGet, calendarPath(cal.ID), e.hrToken(), nil), http.StatusOK)
	if !read.FollowsSource || read.Name != "Kalender Kantor" {
		t.Fatalf("detail after patch = %+v", read)
	}
	if got := e.activityLines() - before; got != 1 {
		t.Fatalf("C-AC31: activity lines = %d, want 1", got)
	}
	if v := queryString(t, e.pool, `SELECT follows_source::text FROM calendars WHERE id = $1`, cal.ID); v != "true" {
		t.Fatalf("stored follows_source = %s, want true", v)
	}

	// The default calendar cannot be deactivated (C-AC2), and an unknown id answers 404.
	wantError(t, e.do(http.MethodPatch, calendarPath(cal.ID), e.hrToken(), map[string]any{"active": false}), http.StatusConflict, "")
	wantError(t, e.do(http.MethodPatch, calendarPath(unknownID), e.hrToken(), map[string]any{"name": "X"}), http.StatusNotFound, "")
}

// C-AC26: an actor whose access list lacks the company gets 404 on every route of that calendar, and cannot create
// in it. The list shows only the companies of the access list.
func TestC_AC26_OutOfScopeCompanyAnswers404OnEveryRoute(t *testing.T) {
	e := newHTTPEnv(t)
	calB := e.newCalendar(e.companyB, "Kalender B", true)
	calA := e.newCalendar(e.companyA, "Kalender A", true)
	scoped := e.scopedToken()
	before := e.activityLines()

	wantError(t, e.do(http.MethodGet, calendarPath(calB.ID), scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPatch, calendarPath(calB.ID), scoped, map[string]any{"name": "Curi"}), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodGet, calendarPath(calB.ID)+"/entries?from=2027-01-01&to=2027-01-31", scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodGet, calendarPath(calB.ID)+"/assignments", scoped, nil), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, calendarsPath, scoped, map[string]any{"company_id": e.companyB, "name": "Baru"}), http.StatusNotFound, "")
	wantError(t, e.do(http.MethodPost, assignmentsCreatePath, scoped,
		map[string]any{"calendar_id": calB.ID, "location_id": e.locB, "start_date": "2027-01-01"}), http.StatusNotFound, "")

	if got := e.activityLines(); got != before {
		t.Fatalf("activity lines after refused writes = %d, want %d", got, before)
	}
	if name := queryString(t, e.pool, `SELECT name FROM calendars WHERE id = $1`, calB.ID); name != "Kalender B" {
		t.Fatalf("calendar B name = %q, want it unchanged", name)
	}
	list := dataCalendarList(t, e.do(http.MethodGet, calendarsPath, scoped, nil), http.StatusOK)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != calA.ID {
		t.Fatalf("scoped list = %+v, want only calendar A", list)
	}
	dataCalendar(t, e.do(http.MethodGet, calendarPath(calA.ID), scoped, nil), http.StatusOK)
}

// Endpoint 1: the list pages, filters, and echoes the query. The window rule refuses a deep page.
func TestListCalendarsEchoesTheQueryAndFilters(t *testing.T) {
	e := newHTTPEnv(t)
	e.newCalendar(e.companyA, "Alpha", true)
	e.newCalendar(e.companyA, "Beta", false)
	e.newCalendar(e.companyB, "Gamma", true)
	hr := e.hrToken()

	all := dataCalendarList(t, e.do(http.MethodGet, calendarsPath, hr, nil), http.StatusOK)
	if all.Total != 3 || len(all.Items) != 3 || all.Page != 1 || all.Take != 25 {
		t.Fatalf("list = %+v, want 3 items on page 1 with take 25", all)
	}

	filtered := dataCalendarList(t, e.do(http.MethodGet, calendarsPath+"?company_id="+e.companyA+"&search=alp&active=true&page=1&take=10", hr, nil), http.StatusOK)
	if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Name != "Alpha" {
		t.Fatalf("filtered list = %+v, want Alpha only", filtered)
	}
	if filtered.Query["search"] != "alp" || filtered.Query["company_id"] != e.companyA || filtered.Query["active"] != true ||
		filtered.Query["take"] != float64(10) || filtered.Query["page"] != float64(1) {
		t.Fatalf("query echo = %v", filtered.Query)
	}

	wantError(t, e.do(http.MethodGet, calendarsPath+"?page=1000&take=500", hr, nil), http.StatusUnprocessableEntity, "")
}

// Endpoint 3: an unknown id answers 404.
func TestGetCalendarOfAnUnknownIDAnswers404(t *testing.T) {
	e := newHTTPEnv(t)
	wantError(t, e.do(http.MethodGet, calendarPath(unknownID), e.hrToken(), nil), http.StatusNotFound, "")
}

// Endpoint 5: a range read returns the entries with the day type and the employee types by id and name, hides
// cancelled rows unless include_cancelled is set, and refuses a bad range.
func TestListEntriesAnswersTheRangeWithTheContractShape(t *testing.T) {
	e := newHTTPEnv(t)
	versionID := seedWorkflow(t, e.env)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	changeID := queryString(t, e.pool, `INSERT INTO calendar_changes (calendar_id, origin, maker_account_id, reason, workflow_version_id, updated_at)
		VALUES ($1, 'MANUAL', 'hr', 'seed', $2, now()) RETURNING id`, cal.ID, versionID)
	mustExec(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('day_type') ON CONFLICT DO NOTHING`)
	mustExec(t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('day_type', 'CAL_TEST_DT', 'Libur Uji', true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`)
	dayType := queryString(t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'day_type' AND code = 'CAL_TEST_DT'`)
	mustExec(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('employee_type') ON CONFLICT DO NOTHING`)
	mustExec(t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('employee_type', 'CAL_TEST_ET', 'Tetap', true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true`)
	tetap := queryString(t, e.pool, `SELECT id FROM reference_list_items WHERE kind = 'employee_type' AND code = 'CAL_TEST_ET'`)

	addEntry := func(day, name, status, scope string) {
		id := queryString(t, e.pool, `INSERT INTO calendar_entries (calendar_id, entry_date, effect, day_type_id, name, status, origin, source_date,
				created_by_change_id, cancelled_by_change_id, cancelled_at, updated_at)
			VALUES ($1, $2::date, 'OFF', $3, $4, $5::text::calendar_entry_status, 'SOURCE', $2::date, $6,
				CASE WHEN $5::text = 'CANCELLED' THEN $6::text END, CASE WHEN $5::text = 'CANCELLED' THEN now() END, now()) RETURNING id`,
			cal.ID, day, dayType, name, status, changeID)
		mustExec(t, e.pool, `INSERT INTO calendar_entry_scopes (entry_id, calendar_id, entry_date, scope_key, live) VALUES ($1, $2, $3::date, $4, $5)`,
			id, cal.ID, day, scope, status == "LIVE")
	}
	addEntry("2027-01-01", "Tahun Baru", "LIVE", "*")
	addEntry("2027-01-15", "Hari Khusus", "LIVE", tetap)
	addEntry("2027-01-20", "Dibatalkan", "CANCELLED", "*")
	addEntry("2027-02-10", "Di luar rentang", "LIVE", "*")
	base := calendarPath(cal.ID) + "/entries?from=2027-01-01&to=2027-01-31"

	live := dataEntries(t, e.do(http.MethodGet, base, e.readOnlyToken(), nil), http.StatusOK)
	if len(live.Items) != 2 || live.Items[0].Name != "Tahun Baru" || live.Items[1].Name != "Hari Khusus" {
		t.Fatalf("live entries = %+v", live.Items)
	}
	first, second := live.Items[0], live.Items[1]
	if first.EntryDate.Format("2006-01-02") != "2027-01-01" || first.DayType.Code != "CAL_TEST_DT" || first.DayType.Name != "Libur Uji" ||
		first.Effect != "OFF" || first.Origin != "SOURCE" || first.Status != "LIVE" || first.CreatedByChangeId != changeID {
		t.Fatalf("entry = %+v", first)
	}
	if first.EmployeeTypes == nil || len(first.EmployeeTypes) != 0 {
		t.Fatalf("an entry for every type has employee_types %v, want an empty list", first.EmployeeTypes)
	}
	if len(second.EmployeeTypes) != 1 || second.EmployeeTypes[0].Id != tetap || second.EmployeeTypes[0].Name != "Tetap" {
		t.Fatalf("employee types = %+v, want Tetap by id and name", second.EmployeeTypes)
	}

	withCancelled := dataEntries(t, e.do(http.MethodGet, base+"&include_cancelled=true", e.readOnlyToken(), nil), http.StatusOK)
	if len(withCancelled.Items) != 3 || withCancelled.Items[2].Name != "Dibatalkan" || withCancelled.Items[2].Status != "CANCELLED" ||
		withCancelled.Items[2].CancelledByChangeId == nil || *withCancelled.Items[2].CancelledByChangeId != changeID {
		t.Fatalf("entries with cancelled = %+v", withCancelled.Items)
	}

	wantError(t, e.do(http.MethodGet, calendarPath(cal.ID)+"/entries?from=2027-02-01&to=2027-01-01", e.hrToken(), nil), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodGet, calendarPath(cal.ID)+"/entries?from=2027-01-01", e.hrToken(), nil), http.StatusUnprocessableEntity, "")
	wantError(t, e.do(http.MethodGet, calendarPath(cal.ID)+"/entries?from=2027-01-01&to=2028-12-31", e.hrToken(), nil), http.StatusUnprocessableEntity, "")
}

// C-AC3: no route writes an entry. A POST, PUT, PATCH, or DELETE on the entries path, on one entry, or on the
// calendar sub-paths is answered by the router with 404 or 405, for an actor that holds every key. The entry
// rows stay as they are. The positive control proves that the GET of the same path exists.
func TestC_AC3_NoRouteWritesAnEntryDirectly(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)
	hr := e.hrToken()
	before := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_entries`)
	linesBefore := e.activityLines()
	entries := calendarPath(cal.ID) + "/entries"
	dataEntries(t, e.do(http.MethodGet, entries+"?from=2027-01-01&to=2027-01-31", hr, nil), http.StatusOK)

	body := map[string]any{"entry_date": "2027-01-01", "name": "Libur", "effect": "OFF"}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{
			entries, entries + "/" + unknownID, "/api/app/calendar/entries", "/api/app/calendar/entries/" + unknownID,
			calendarPath(cal.ID) + "/assignments/" + unknownID,
		} {
			rec := e.do(method, path, hr, body)
			if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 404 or 405", method, path, rec.Code)
			}
		}
	}
	if after := queryInt(t, e.pool, `SELECT count(*)::int FROM calendar_entries`); after != before {
		t.Fatalf("entries = %d, want %d", after, before)
	}
	if got := e.activityLines(); got != linesBefore {
		t.Fatalf("activity lines = %d, want %d (no write happened)", got, linesBefore)
	}
}

// failingTransport fails every outbound call and counts it.
type failingTransport struct{ calls atomic.Int32 }

func (f *failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return nil, errors.New("outbound call refused in a test")
}

// C-AC36: the request path of every route makes no outbound call. The default transport and the default client
// of the process fail on use, and each of the seven routes still answers. This package runs no parallel test, so
// the swap cannot leak into another test (it is restored when the test ends).
func TestC_AC36_TheRequestPathMakesNoOutboundCall(t *testing.T) {
	e := newHTTPEnv(t)
	cal := e.newCalendar(e.companyA, "Kalender Kantor", true)

	failing := &failingTransport{}
	oldTransport, oldClient := http.DefaultTransport, http.DefaultClient.Transport
	http.DefaultTransport = failing
	http.DefaultClient.Transport = failing
	t.Cleanup(func() {
		http.DefaultTransport = oldTransport
		http.DefaultClient.Transport = oldClient
	})

	hr := e.hrToken()
	dataCalendarList(t, e.do(http.MethodGet, calendarsPath, hr, nil), http.StatusOK)
	dataCalendar(t, e.do(http.MethodPost, calendarsPath, hr, map[string]any{"company_id": e.companyA, "name": "Kedua"}), http.StatusCreated)
	dataCalendar(t, e.do(http.MethodGet, calendarPath(cal.ID), hr, nil), http.StatusOK)
	dataCalendar(t, e.do(http.MethodPatch, calendarPath(cal.ID), hr, map[string]any{"follows_source": true}), http.StatusOK)
	dataEntries(t, e.do(http.MethodGet, calendarPath(cal.ID)+"/entries?from=2027-01-01&to=2027-01-31", hr, nil), http.StatusOK)
	dataAssignmentList(t, e.do(http.MethodGet, calendarPath(cal.ID)+"/assignments", hr, nil), http.StatusOK)
	dataAssignment(t, e.do(http.MethodPost, assignmentsCreatePath, hr,
		map[string]any{"calendar_id": cal.ID, "location_id": e.locJakarta, "start_date": "2027-01-01"}), http.StatusCreated)

	if n := failing.calls.Load(); n != 0 {
		t.Fatalf("outbound calls = %d, want 0", n)
	}
}
