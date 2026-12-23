package attendance_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func zone(name string, lat, lng float64, radius int) map[string]any {
	return map[string]any{"name": name, "latitude": lat, "longitude": lng, "radius_m": radius}
}

func (e *env) key() string { e.seq++; return newKey(e.seq) }

func (e *env) createVersion(token, locationID, validFrom string, zones ...map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	if len(zones) == 0 {
		zones = []map[string]any{zone("Pintu depan", -6.2, 106.816666, 100)}
	}
	return e.do(http.MethodPost, apiBase+"/geofences/"+locationID+"/versions", token,
		map[string]any{"valid_from": validFrom, "zones": zones, "idempotency_key": e.key()})
}

func (e *env) mustCreateVersion(locationID, validFrom string, zones ...map[string]any) contract.AttendanceGeofenceVersion {
	e.t.Helper()
	rec := e.createVersion(e.hrToken(), locationID, validFrom, zones...)
	wantStatus(e.t, rec, http.StatusCreated, "")
	var v contract.AttendanceGeofenceVersion
	data(e.t, rec, &v)
	return v
}

func (e *env) cancelVersion(token, locationID, versionID string, rowVersion int) *httptest.ResponseRecorder {
	return e.do(http.MethodPost, apiBase+"/geofences/"+locationID+"/versions/"+versionID+"/cancel", token,
		map[string]any{"row_version": rowVersion, "idempotency_key": e.key()})
}

func (e *env) locationDetail(token, locationID string) contract.ResponseAttendanceGeofenceLocation {
	e.t.Helper()
	rec := e.do(http.MethodGet, apiBase+"/geofences/"+locationID, token, nil)
	wantStatus(e.t, rec, http.StatusOK, "")
	var out contract.ResponseAttendanceGeofenceLocation
	data(e.t, rec, &out)
	return out
}

func date(v contract.AttendanceDate) string { return v.Format("2006-01-02") }

// S01: every geofence route answers 401 with no token and 403 with a token that lacks `attendance:geofence:manage`.
func TestGeofenceRoutesAnswer401And403(t *testing.T) {
	e := newEnv(t)
	routes := []struct {
		method, path string
		body         any
	}{
		{"GET", apiBase + "/geofences", nil},
		{"GET", apiBase + "/geofences/" + e.location, nil},
		{"POST", apiBase + "/geofences/" + e.location + "/versions", map[string]any{"valid_from": "2026-12-30", "zones": []any{zone("A", 1, 1, 10)}, "idempotency_key": newKey(1)}},
		{"POST", apiBase + "/geofences/" + e.location + "/versions/" + unknownID + "/cancel", map[string]any{"row_version": 1, "idempotency_key": newKey(2)}},
		{"GET", apiBase + "/geofence-exceptions", nil},
		{"POST", apiBase + "/geofence-exceptions", map[string]any{"employee_id": unknownID, "valid_from": "2026-12-30", "valid_until": "2026-12-31", "reason": "Dinas luar kota", "idempotency_key": newKey(3)}},
		{"POST", apiBase + "/geofence-exceptions/" + unknownID + "/cancel", map[string]any{"reason": "Sudah tidak perlu", "idempotency_key": newKey(4)}},
	}
	noKey := e.token(rbac.AttendanceRead, rbac.CompanyAccessAll) // a real account with other keys only
	for _, r := range routes {
		wantStatus(t, e.do(r.method, r.path, "", r.body), http.StatusUnauthorized, "")
		wantStatus(t, e.do(r.method, r.path, noKey, r.body), http.StatusForbidden, "")
	}
}

// AC12, BR11: a version is created with its zones. The answer holds the zones, the state, and the row version.
func TestCreateVersionStoresTheZonesAndWritesTheActivityLine(t *testing.T) {
	e := newEnv(t)
	v := e.mustCreateVersion(e.location, "2026-12-24", zone("Gerbang", -6.2, 106.816666, 150), zone("Lobi", -6.201, 106.817, 80))
	if date(v.ValidFrom) != "2026-12-24" || v.ValidUntil != nil || v.State != contract.AttendanceVersionStateUPCOMING || v.InUse || v.RowVersion != 1 {
		t.Fatalf("version = %+v", v)
	}
	if len(v.Zones) != 2 {
		t.Fatalf("zones = %+v, want 2", v.Zones)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Geofence version created%' AND description LIKE '%' || $1 || '%'`, v.Id); got != 1 {
		t.Fatalf("activity lines = %d, want 1 (S02, BR34)", got)
	}
	today := e.mustCreateVersion(e.otherSite, "2026-12-23")
	if today.State != contract.AttendanceVersionStateACTIVE {
		t.Fatalf("a version that starts today is %s, want ACTIVE", today.State)
	}
}

// AC12: a version that starts in the past answers 422, judged by the local date of the location, not the UTC date.
func TestCreateVersionRefusesAPastStartInTheZoneOfTheLocation(t *testing.T) {
	e := newEnv(t)
	wantStatus(t, e.createVersion(e.hrToken(), e.location, "2026-12-22"), http.StatusUnprocessableEntity, "")
	// 17:30 UTC on 12-23 is 00:30 on 12-24 in Jakarta: the UTC date would still allow 12-23.
	e.setNow(time.Date(2026, 12, 23, 17, 30, 0, 0, time.UTC))
	wantStatus(t, e.createVersion(e.hrToken(), e.location, "2026-12-23"), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.createVersion(e.hrToken(), e.location, "2026-12-24"), http.StatusCreated, "")
}

// BR11, BR46: bad zones answer 422: a duplicate name, an unknown field, a radius of 0, and 101 zones.
func TestCreateVersionValidatesTheBody(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	wantStatus(t, e.createVersion(tok, e.location, "2026-12-30", zone("A", 1, 1, 10), zone("A", 2, 2, 10)), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.createVersion(tok, e.location, "2026-12-30", zone("A", 1, 1, 0)), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.createVersion(tok, e.location, "2026-12-30", zone("A", 91, 1, 10)), http.StatusUnprocessableEntity, "")
	many := make([]map[string]any, 101)
	for i := range many {
		many[i] = zone(fmt.Sprintf("Zona %d", i), 1, 1, 10)
	}
	wantStatus(t, e.createVersion(tok, e.location, "2026-12-30", many...), http.StatusUnprocessableEntity, "")
	rec := e.do(http.MethodPost, apiBase+"/geofences/"+e.location+"/versions", tok, map[string]any{
		"valid_from": "2026-12-30", "zones": []any{zone("A", 1, 1, 10)}, "idempotency_key": e.key(), "valid_until": "2027-01-01",
	})
	wantStatus(t, rec, http.StatusUnprocessableEntity, "")
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_geofence_versions`); got != 0 {
		t.Fatalf("a refused request stored %d versions", got)
	}
}

// BR11: a new version ends the open version before it at its own start date. A version that starts before an open
// version, or on the same date, overlaps and answers 409.
func TestCreateVersionEndsTheOpenPredecessorAndRefusesAnOverlap(t *testing.T) {
	e := newEnv(t)
	v1 := e.mustCreateVersion(e.location, "2026-12-24")
	v2 := e.mustCreateVersion(e.location, "2027-01-10")
	if v2.ValidUntil != nil {
		t.Fatalf("the new version is open, got until %v", v2.ValidUntil)
	}
	got := e.locationDetail(e.hrToken(), e.location)
	byID := map[string]contract.AttendanceGeofenceVersion{}
	for _, v := range got.Versions {
		byID[v.Id] = v
	}
	if p := byID[v1.Id]; p.ValidUntil == nil || date(*p.ValidUntil) != "2027-01-10" || p.RowVersion != 2 {
		t.Fatalf("predecessor = %+v, want until 2027-01-10 and row version 2", p)
	}
	// Same start date as V2, a start inside V1, and a start before V1 all overlap a live version.
	for _, from := range []string{"2027-01-10", "2026-12-30", "2026-12-24"} {
		wantStatus(t, e.createVersion(e.hrToken(), e.location, from), http.StatusConflict, "")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM attendance_geofence_versions WHERE location_id = $1`, e.location); n != 2 {
		t.Fatalf("versions = %d, want 2 after the refused overlaps", n)
	}
	// An upcoming version after a start date blocks a new open version that would run into it.
	wantStatus(t, e.createVersion(e.hrToken(), e.location, "2026-12-25"), http.StatusConflict, "")
}

// IDOR (S05, AB4): an out-of-scope location and a missing location answer the same 404 body on every route.
func TestGeofenceReadsAndWritesStayInTheCompanyScope(t *testing.T) {
	e := newEnv(t)
	scoped := e.scopedToken()
	own := e.mustCreateVersion(e.location, "2026-12-30")
	foreign := e.mustCreateVersion(e.otherSite, "2026-12-30")

	missing := e.do(http.MethodGet, apiBase+"/geofences/"+unknownID, scoped, nil)
	outside := e.do(http.MethodGet, apiBase+"/geofences/"+e.otherSite, scoped, nil)
	wantStatus(t, missing, http.StatusNotFound, "")
	wantStatus(t, outside, http.StatusNotFound, "")
	if strings.ReplaceAll(missing.Body.String(), `"requestId":"`, "") == "" || stripRequestID(missing.Body.String()) != stripRequestID(outside.Body.String()) {
		t.Fatalf("404 bodies differ: %s | %s", missing.Body.String(), outside.Body.String())
	}
	wantStatus(t, e.createVersion(scoped, e.otherSite, "2027-02-01"), http.StatusNotFound, "")
	wantStatus(t, e.cancelVersion(scoped, e.otherSite, foreign.Id, 1), http.StatusNotFound, "")
	// A scoped caller cancels an own version through the wrong location: still 404.
	wantStatus(t, e.cancelVersion(scoped, e.location, foreign.Id, 1), http.StatusNotFound, "")
	wantStatus(t, e.cancelVersion(e.hrToken(), e.otherSite, own.Id, 1), http.StatusNotFound, "")

	// The list shows the own company only. The all-companies caller sees both.
	var list contract.ResponseAttendanceGeofenceList
	rec := e.do(http.MethodGet, apiBase+"/geofences", scoped, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].LocationId != e.location {
		t.Fatalf("scoped list = %+v, want only the own location", list)
	}
	rec = e.do(http.MethodGet, apiBase+"/geofences", e.hrToken(), nil)
	data(t, rec, &list)
	if list.Total != 2 {
		t.Fatalf("all-companies list total = %d, want 2", list.Total)
	}
	rec = e.do(http.MethodGet, apiBase+"/geofences?company_id="+e.other, e.hrToken(), nil)
	data(t, rec, &list)
	if list.Total != 1 || list.Items[0].CompanyId != e.other {
		t.Fatalf("company filter = %+v", list)
	}
}

func stripRequestID(body string) string {
	i := strings.Index(body, `"requestId"`)
	if i < 0 {
		return body
	}
	return body[:i]
}

// AC12: a begun version and a used version are never cancelled (409 VERSION_IN_USE), a stale row version answers 409
// STALE_VERSION, and an upcoming unused version is cancelled. There is no route that edits a version.
func TestCancelVersionRules(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	used := e.mustCreateVersion(e.location, "2026-12-23")
	empID, _ := e.employee(e.company)
	e.punchWithVersion(empID, e.location, used.Id)
	wantStatus(t, e.cancelVersion(tok, e.location, used.Id, 1), http.StatusConflict, "VERSION_IN_USE")

	// The version that begun but has no punch is locked too: the cancel is for a version that has not begun.
	begunOnly := e.mustCreateVersion(e.otherSite, "2026-12-23")
	wantStatus(t, e.cancelVersion(tok, e.otherSite, begunOnly.Id, 1), http.StatusConflict, "VERSION_IN_USE")

	upcoming := e.mustCreateVersion(e.location, "2027-01-15")
	wantStatus(t, e.cancelVersion(tok, e.location, upcoming.Id, 9), http.StatusConflict, "STALE_VERSION")
	rec := e.cancelVersion(tok, e.location, upcoming.Id, upcoming.RowVersion)
	wantStatus(t, rec, http.StatusOK, "")
	var got contract.AttendanceGeofenceVersion
	data(t, rec, &got)
	if got.State != contract.AttendanceVersionStateCANCELLED || got.RowVersion != upcoming.RowVersion+1 {
		t.Fatalf("cancelled = %+v", got)
	}
	// A second cancel with the old row version is stale: the version changed.
	wantStatus(t, e.cancelVersion(tok, e.location, upcoming.Id, upcoming.RowVersion), http.StatusConflict, "STALE_VERSION")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Geofence version cancelled%' AND description LIKE '%' || $1 || '%'`, upcoming.Id); n != 1 {
		t.Fatalf("cancel activity lines = %d, want 1", n)
	}
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := e.do(method, apiBase+"/geofences/"+e.location+"/versions/"+upcoming.Id, tok, map[string]any{"valid_from": "2027-02-01"})
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s on a version = %d, want 404 or 405 (no edit route)", method, rec.Code)
		}
	}
}

// A cancelled upcoming version gives its dates back: the version before it is open again, so the location is never
// left without a geofence between the two dates.
func TestCancelVersionRestoresThePredecessor(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	v1 := e.mustCreateVersion(e.location, "2026-12-23")
	v2 := e.mustCreateVersion(e.location, "2027-01-15")
	wantStatus(t, e.cancelVersion(tok, e.location, v2.Id, v2.RowVersion), http.StatusOK, "")
	for _, v := range e.locationDetail(tok, e.location).Versions {
		if v.Id == v1.Id && v.ValidUntil != nil {
			t.Fatalf("predecessor until = %v, want open again", v.ValidUntil)
		}
	}
	// And the dates of the cancelled version are free again.
	wantStatus(t, e.createVersion(tok, e.location, "2027-01-15"), http.StatusCreated, "")
}

// AC12, BR11: the read model of a location lists in_use and the zones.
func TestGetLocationShowsInUseAndZones(t *testing.T) {
	e := newEnv(t)
	v := e.mustCreateVersion(e.location, "2026-12-23", zone("A", -6.2, 106.8, 50), zone("B", -6.3, 106.9, 60))
	empID, _ := e.employee(e.company)
	e.punchWithVersion(empID, e.location, v.Id)
	got := e.locationDetail(e.hrToken(), e.location)
	if got.LocationName != "Kantor A" || got.TimeZone != "Asia/Jakarta" || len(got.Versions) != 1 {
		t.Fatalf("location = %+v", got)
	}
	if !got.Versions[0].InUse || len(got.Versions[0].Zones) != 2 || got.Versions[0].State != contract.AttendanceVersionStateACTIVE {
		t.Fatalf("version = %+v", got.Versions[0])
	}
	var list contract.ResponseAttendanceGeofenceList
	rec := e.do(http.MethodGet, apiBase+"/geofences?take=1&page=1", e.hrToken(), nil)
	data(t, rec, &list)
	for _, row := range list.Items {
		if row.LocationId == e.location && (row.ActiveVersionId == nil || *row.ActiveVersionId != v.Id || row.ZoneCount != 2) {
			t.Fatalf("row = %+v, want the active version and 2 zones", row)
		}
	}
	if list.Take != 1 || list.Page != 1 || list.Total != 2 || len(list.Items) != 1 {
		t.Fatalf("paging = %+v", list)
	}
}

// Plan rule 11, flow.md → Locks step 8: the create takes the row lock of the location. A held lock makes the create wait.
func TestCreateVersionWaitsForTheLocationRowLock(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM locations WHERE id = $1 FOR UPDATE`, e.location); err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.createVersion(tok, e.location, "2026-12-30") }()
	select {
	case rec := <-done:
		_ = tx.Rollback(ctx)
		t.Fatalf("the create finished while the location row was locked: %d", rec.Code)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case rec := <-done:
		wantStatus(t, rec, http.StatusCreated, "")
	case <-time.After(5 * time.Second):
		t.Fatal("the create did not finish after the lock was released")
	}
}

// D03, AB2: ten parallel creates of the same start date give one version and nine 409.
func TestParallelCreatesOfOneStartDateGiveOneVersion(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	const runs = 10
	codes := make(chan int, runs)
	var wg sync.WaitGroup
	for i := 0; i < runs; i++ {
		key := e.key()
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := e.do(http.MethodPost, apiBase+"/geofences/"+e.location+"/versions", tok,
				map[string]any{"valid_from": "2026-12-30", "zones": []any{zone("A", 1, 1, 10)}, "idempotency_key": key})
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)
	created, conflict := 0, 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("unexpected status %d", c)
		}
	}
	if created != 1 || conflict != runs-1 {
		t.Fatalf("created = %d, conflict = %d, want 1 and %d", created, conflict, runs-1)
	}
}

func (e *env) createException(token, employeeID, from, until, reason string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, apiBase+"/geofence-exceptions", token, map[string]any{
		"employee_id": employeeID, "valid_from": from, "valid_until": until, "reason": reason, "idempotency_key": e.key(),
	})
}

// BR11, AC12, AC13: an exception takes an employee, a half-open range, and a reason. The mode is optional.
func TestCreateExceptionRules(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	emp, _ := e.employee(e.company)

	rec := e.createException(tok, emp, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan")
	wantStatus(t, rec, http.StatusCreated, "")
	var row contract.AttendanceGeofenceExceptionRow
	data(t, rec, &row)
	if string(row.Mode) != "NO_ZONE_CHECK" {
		t.Fatalf("mode = %s", row.Mode)
	}
	if row.EmployeeId != emp || date(row.ValidFrom) != "2027-01-04" || date(row.ValidUntil) != "2027-01-08" || row.Status != contract.AttendanceExceptionStatusUPCOMING {
		t.Fatalf("row = %+v", row)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Geofence exception created%'`); n != 1 {
		t.Fatalf("activity lines = %d, want 1", n)
	}
	// AC12: the end date at or before the start date is 422.
	wantStatus(t, e.createException(tok, emp, "2027-02-04", "2027-02-04", "Kerja fleksibel dengan persetujuan"), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.createException(tok, emp, "2027-02-04", "2027-02-03", "Kerja fleksibel dengan persetujuan"), http.StatusUnprocessableEntity, "")
	// A reason of 9 characters, and 10 spaces plus a letter that trims to 1, are both 422.
	wantStatus(t, e.createException(tok, emp, "2027-02-04", "2027-02-05", "123456789"), http.StatusUnprocessableEntity, "")
	wantStatus(t, e.createException(tok, emp, "2027-02-04", "2027-02-05", "          x"), http.StatusUnprocessableEntity, "")
	// An overlap with the live exception is 409; a range that starts on its exclusive end is free.
	wantStatus(t, e.createException(tok, emp, "2027-01-07", "2027-01-10", "Kerja fleksibel dengan persetujuan"), http.StatusConflict, "")
	wantStatus(t, e.createException(tok, emp, "2027-01-08", "2027-01-09", "Kerja fleksibel dengan persetujuan"), http.StatusCreated, "")
	// The unknown employee gives 404.
	wantStatus(t, e.createException(tok, unknownID, "2027-03-01", "2027-03-02", "Kerja fleksibel dengan persetujuan"), http.StatusNotFound, "")
}

// S05: an employee of another company answers the same 404 as an unknown id, for create, list, and cancel.
func TestExceptionsStayInTheCompanyScope(t *testing.T) {
	e := newEnv(t)
	scoped := e.scopedToken()
	hr := e.hrToken()
	own, _ := e.employee(e.company)
	foreign, _ := e.employee(e.other)
	wantStatus(t, e.createException(scoped, foreign, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan"), http.StatusNotFound, "")
	wantStatus(t, e.createException(scoped, own, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan"), http.StatusCreated, "")
	rec := e.createException(hr, foreign, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan")
	wantStatus(t, rec, http.StatusCreated, "")
	var fx contract.AttendanceGeofenceExceptionRow
	data(t, rec, &fx)

	var list contract.ResponseAttendanceGeofenceExceptionList
	rec = e.do(http.MethodGet, apiBase+"/geofence-exceptions", scoped, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &list)
	if list.Total != 1 || list.Items[0].EmployeeId != own {
		t.Fatalf("scoped list = %+v, want the own employee only", list)
	}
	wantStatus(t, e.do(http.MethodPost, apiBase+"/geofence-exceptions/"+fx.Id+"/cancel", scoped,
		map[string]any{"reason": "Sudah tidak diperlukan", "idempotency_key": e.key()}), http.StatusNotFound, "")
	wantStatus(t, e.do(http.MethodPost, apiBase+"/geofence-exceptions/"+unknownID+"/cancel", scoped,
		map[string]any{"reason": "Sudah tidak diperlukan", "idempotency_key": e.key()}), http.StatusNotFound, "")
}

// The list filters by employee and by status and pages the rows. The status follows today's date.
func TestExceptionListFiltersAndStatus(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	a, _ := e.employee(e.company)
	b, _ := e.employee(e.company)
	e.createException(tok, a, "2026-12-01", "2026-12-10", "Kerja fleksibel lama")      // ENDED
	e.createException(tok, a, "2026-12-20", "2026-12-30", "Kerja fleksibel berjalan")  // ACTIVE
	e.createException(tok, b, "2027-02-01", "2027-02-05", "Kerja fleksibel mendatang") // UPCOMING
	cancelled := e.createException(tok, b, "2027-03-01", "2027-03-05", "Kerja fleksibel batal")
	var c contract.AttendanceGeofenceExceptionRow
	data(t, cancelled, &c)
	wantStatus(t, e.do(http.MethodPost, apiBase+"/geofence-exceptions/"+c.Id+"/cancel", tok,
		map[string]any{"reason": "Rencana berubah total", "idempotency_key": e.key()}), http.StatusOK, "")

	count := func(query string) (int, []contract.AttendanceGeofenceExceptionRow) {
		var list contract.ResponseAttendanceGeofenceExceptionList
		rec := e.do(http.MethodGet, apiBase+"/geofence-exceptions"+query, tok, nil)
		wantStatus(t, rec, http.StatusOK, "")
		data(t, rec, &list)
		return list.Total, list.Items
	}
	if n, _ := count(""); n != 4 {
		t.Fatalf("all = %d, want 4", n)
	}
	for status, want := range map[string]int{"ENDED": 1, "ACTIVE": 1, "UPCOMING": 1, "CANCELLED": 1} {
		if n, _ := count("?status=" + status); n != want {
			t.Fatalf("status %s = %d, want %d", status, n, want)
		}
	}
	if n, _ := count("?employee_id=" + a); n != 2 {
		t.Fatalf("employee filter = %d, want 2", n)
	}
	if n, items := count("?take=1&page=2"); n != 4 || len(items) != 1 {
		t.Fatalf("paging total = %d, items = %d", n, len(items))
	}
}

// Cancel: a reason of 10 to 1,000 characters, one cancel, the activity line, and a 409 for a second cancel.
func TestCancelExceptionRules(t *testing.T) {
	e := newEnv(t)
	tok := e.hrToken()
	emp, _ := e.employee(e.company)
	var row contract.AttendanceGeofenceExceptionRow
	data(t, e.createException(tok, emp, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan"), &row)

	path := apiBase + "/geofence-exceptions/" + row.Id + "/cancel"
	wantStatus(t, e.do(http.MethodPost, path, tok, map[string]any{"reason": "pendek", "idempotency_key": e.key()}), http.StatusUnprocessableEntity, "")
	rec := e.do(http.MethodPost, path, tok, map[string]any{"reason": "Sudah tidak diperlukan", "idempotency_key": e.key()})
	wantStatus(t, rec, http.StatusOK, "")
	var got contract.AttendanceGeofenceExceptionRow
	data(t, rec, &got)
	if got.Status != contract.AttendanceExceptionStatusCANCELLED || got.CancelReason == nil || *got.CancelReason != "Sudah tidak diperlukan" || got.CancelledAt == nil {
		t.Fatalf("cancelled = %+v", got)
	}
	wantStatus(t, e.do(http.MethodPost, path, tok, map[string]any{"reason": "Sudah tidak diperlukan", "idempotency_key": e.key()}), http.StatusConflict, "")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM logging_activities WHERE description LIKE 'Geofence exception cancelled%'`); n != 1 {
		t.Fatalf("cancel activity lines = %d, want 1", n)
	}
	// A cancelled exception frees its dates.
	wantStatus(t, e.createException(tok, emp, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan"), http.StatusCreated, "")
}
