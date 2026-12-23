package attendance_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

// AC13, BR11, BR12: an active exception wins and needs no version. The range is half open: on the end date the zone
// check applies again. A WFO day with neither version nor exception is NoGeofence.
func TestResolveZoneRuleExceptionWinsAndTheEndDateIsExclusive(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	emp, _ := e.employee(e.company)
	rule := func(date string) attendance.ZoneRule {
		r, err := attendance.ResolveZoneRule(ctx, e.pool, e.location, emp, day(date))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	if r := rule("2027-01-05"); r.Kind != attendance.ZoneRuleNoGeofence {
		t.Fatalf("no version and no exception: kind = %s, want NO_GEOFENCE (BR12)", r.Kind)
	}

	wantStatus(t, e.createException(e.hrToken(), emp, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan"), http.StatusCreated, "")
	for date, want := range map[string]attendance.ZoneRuleKind{
		"2027-01-03": attendance.ZoneRuleNoGeofence,
		"2027-01-04": attendance.ZoneRuleException,
		"2027-01-07": attendance.ZoneRuleException,
		"2027-01-08": attendance.ZoneRuleNoGeofence, // the end date is exclusive (AC13)
	} {
		if r := rule(date); r.Kind != want {
			t.Fatalf("%s: kind = %s, want %s", date, r.Kind, want)
		}
	}

	v := e.mustCreateVersion(e.location, "2026-12-24", zone("Gerbang", -6.2, 106.816666, 150), zone("Lobi", -6.201, 106.817, 80))
	for date, want := range map[string]attendance.ZoneRuleKind{
		"2027-01-07": attendance.ZoneRuleException, // the exception still wins over the version
		"2027-01-08": attendance.ZoneRuleCheck,     // AC13: the check applies again
		"2026-12-23": attendance.ZoneRuleNoGeofence,
	} {
		if r := rule(date); r.Kind != want {
			t.Fatalf("with a version, %s: kind = %s, want %s", date, r.Kind, want)
		}
	}
	r := rule("2027-01-08")
	if r.VersionID != v.Id || len(r.Zones) != 2 || r.Zones[0].RadiusM == 0 {
		t.Fatalf("rule = %+v, want version %s with 2 zones", r, v.Id)
	}
	if r.Zones[0].Name != "Gerbang" || r.Zones[0].Latitude != -6.2 || r.Zones[0].Longitude != 106.816666 {
		t.Fatalf("zone = %+v, want the stored point at 6 decimals", r.Zones[0])
	}
}

// A cancelled exception and a cancelled version never apply. An ended version does not apply after its end date.
func TestResolveZoneRuleIgnoresCancelledAndEnded(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	emp, _ := e.employee(e.company)
	tok := e.hrToken()

	var ex contract.AttendanceGeofenceExceptionRow
	data(t, e.createException(tok, emp, "2027-01-04", "2027-01-08", "Kerja fleksibel dengan persetujuan"), &ex)
	wantStatus(t, e.do(http.MethodPost, apiBase+"/geofence-exceptions/"+ex.Id+"/cancel", tok,
		map[string]any{"reason": "Rencana berubah total", "idempotency_key": e.key()}), http.StatusOK, "")
	up := e.mustCreateVersion(e.location, "2027-01-04")
	wantStatus(t, e.cancelVersion(tok, e.location, up.Id, up.RowVersion), http.StatusOK, "")
	r, err := attendance.ResolveZoneRule(ctx, e.pool, e.location, emp, day("2027-01-05"))
	if err != nil || r.Kind != attendance.ZoneRuleNoGeofence {
		t.Fatalf("cancelled only: rule = %+v, err = %v, want NO_GEOFENCE", r, err)
	}

	e.mustCreateVersion(e.location, "2026-12-24")
	e.mustCreateVersion(e.location, "2027-02-01")
	for date, want := range map[string]attendance.ZoneRuleKind{"2027-01-31": attendance.ZoneRuleCheck, "2027-02-01": attendance.ZoneRuleCheck} {
		r, err := attendance.ResolveZoneRule(ctx, e.pool, e.location, emp, day(date))
		if err != nil || r.Kind != want {
			t.Fatalf("%s: rule = %+v, err = %v, want %s", date, r, err, want)
		}
	}
	first, _ := attendance.ResolveZoneRule(ctx, e.pool, e.location, emp, day("2027-01-31"))
	second, _ := attendance.ResolveZoneRule(ctx, e.pool, e.location, emp, day("2027-02-01"))
	if first.VersionID == second.VersionID {
		t.Fatalf("the two dates resolved to one version %s: the first version ends on 2027-02-01 (exclusive)", first.VersionID)
	}
}
