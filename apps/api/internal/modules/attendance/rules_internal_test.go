package attendance

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

var wib = time.FixedZone("WIB", 7*60*60)

// at builds an instant in Jakarta time from "2027-01-05 17:30:00".
func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, wib)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// scheduleFake is the fake reader of the plan: it answers the first planned start strictly after the instant from a list,
// as plannedwork.Reader.NextPlannedStart does (change request S4).
type scheduleFake struct{ starts []time.Time }

func (f scheduleFake) ResolveWork(context.Context, plannedwork.DBTX, string, time.Time) (plannedwork.Answer, error) {
	return plannedwork.Answer{}, nil
}

func (f scheduleFake) NextPlannedStart(_ context.Context, _ plannedwork.DBTX, _ string, after time.Time) (time.Time, bool, error) {
	var best time.Time
	for _, s := range f.starts {
		if s.After(after) && (best.IsZero() || s.Before(best)) {
			best = s
		}
	}
	return best, !best.IsZero(), nil
}

// ── AC8: the zone check ──────────────────────────────────────────────────────

// pointNorth returns the point that lies d meters north of the center, on the sphere of earthRadiusMeters.
func pointNorth(lat, lng, d float64) (float64, float64) {
	return lat + (d/earthRadiusMeters)*180/math.Pi, lng
}

func TestJudgeZonesAC8(t *testing.T) {
	const lat, lng = -6.2, 106.816666
	zones := []Zone{{ID: "z1", Name: "Gerbang", Latitude: lat, Longitude: lng, RadiusM: 100}}
	cases := []struct {
		name   string
		meters float64
		want   contract.AttendanceZoneResult
	}{
		{"on the center", 0, contract.AttendanceZoneResultINZONE},
		{"100.0 m is in the zone", 100.0, contract.AttendanceZoneResultINZONE},
		{"100.5 m is out of the zone", 100.5, contract.AttendanceZoneResultOUTOFZONE},
		{"99.9 m is in the zone", 99.9, contract.AttendanceZoneResultINZONE},
		{"5 km is out of the zone", 5000, contract.AttendanceZoneResultOUTOFZONE},
	}
	for _, c := range cases {
		plat, plng := pointNorth(lat, lng, c.meters)
		got := judgeZones(zones, plat, plng)
		if got.Result != c.want {
			t.Errorf("%s: result = %s, want %s (distance %d)", c.name, got.Result, c.want, got.DistanceM)
		}
	}
	if d := haversineMeters(lat, lng, lat, lng); d != 0 {
		t.Errorf("distance of a point to itself = %v, want 0", d)
	}
	plat, plng := pointNorth(lat, lng, 1234)
	if d := haversineMeters(lat, lng, plat, plng); math.Abs(d-1234) > 0.001 {
		t.Errorf("distance = %v, want 1234 within a millimeter", d)
	}
}

// BR11: with several zones, a point in any zone is IN_ZONE, and the answer names that zone. Out of every zone, the answer
// names the nearest zone and the distance to its center.
func TestJudgeZonesPicksTheContainingAndTheNearestZone(t *testing.T) {
	zones := []Zone{
		{ID: "a", Name: "A", Latitude: -6.2, Longitude: 106.8, RadiusM: 50},
		{ID: "b", Name: "B", Latitude: -6.3, Longitude: 106.9, RadiusM: 200},
	}
	lat, lng := pointNorth(-6.3, 106.9, 150)
	got := judgeZones(zones, lat, lng)
	if got.Result != contract.AttendanceZoneResultINZONE || got.ZoneID != "b" || got.DistanceM != 150 {
		t.Fatalf("in zone b: %+v", got)
	}
	lat, lng = pointNorth(-6.2, 106.8, 300)
	got = judgeZones(zones, lat, lng)
	if got.Result != contract.AttendanceZoneResultOUTOFZONE || got.ZoneID != "a" || got.DistanceM != 300 {
		t.Fatalf("out of both zones: %+v, want the nearest zone a at 300 m", got)
	}
	// No zone at all is never IN_ZONE: a WFO punch with no version has no judgement (BR12 answers before this point).
	if got := judgeZones(nil, 0, 0); got.Result != contract.AttendanceZoneResultOUTOFZONE {
		t.Fatalf("no zones: %+v, want OUT_OF_ZONE", got)
	}
}

// ── AC15, AC16, AC21, AC67: late and early-leave minutes ─────────────────────

func TestLateMinutesAC15(t *testing.T) {
	start := at(t, "2027-01-05 09:00:00")
	cases := []struct {
		clockIn   string
		tolerance int
		want      int
	}{
		{"2027-01-05 09:00:00", 0, 0},  // on time
		{"2027-01-05 09:00:30", 0, 1},  // rounded up
		{"2027-01-05 09:12:00", 0, 12}, // exact minutes
		{"2027-01-05 09:12:00", 5, 7},
		{"2027-01-05 09:04:00", 5, 0},
		{"2027-01-05 08:50:00", 0, 0}, // early is never negative
		{"2027-01-05 09:05:01", 5, 1}, // 6 minutes rounded up, minus 5
	}
	for _, c := range cases {
		if got := lateMinutes(start, at(t, c.clockIn), c.tolerance); got != c.want {
			t.Errorf("clock in %s tolerance %d: late = %d, want %d", c.clockIn, c.tolerance, got, c.want)
		}
	}
}

func TestEarlyLeaveMinutesAC16AndAC21(t *testing.T) {
	end := at(t, "2027-01-05 17:30:00")
	cases := []struct {
		clockOut  string
		tolerance int
		want      int
	}{
		{"2027-01-05 17:00:00", 0, 30},
		{"2027-01-05 17:30:00", 0, 0},
		{"2027-01-05 17:00:00", 10, 20},
		{"2027-01-05 17:25:00", 10, 0},
		{"2027-01-05 18:00:00", 0, 0}, // a later out is never negative
		{"2027-01-05 17:29:30", 0, 1},
	}
	for _, c := range cases {
		if got := earlyLeaveMinutes(at(t, c.clockOut), end, c.tolerance); got != c.want {
			t.Errorf("clock out %s tolerance %d: early = %d, want %d", c.clockOut, c.tolerance, got, c.want)
		}
	}
	// AC21: the reader gives a HALF day window that ends at 13:00. The same rule judges against it.
	if got := earlyLeaveMinutes(at(t, "2027-01-05 12:30:00"), at(t, "2027-01-05 13:00:00"), 0); got != 30 {
		t.Errorf("half day: early = %d, want 30", got)
	}
}

// AC67, BR13, A5: a FLEXIBLE answer judges late against the latest start and early-leave against the Clock In plus the
// required minutes.
func TestFlexibleWindowAC67(t *testing.T) {
	answer := plannedwork.Answer{
		WorkDate: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC), Kind: plannedwork.KindFlexible, TimeZone: "Asia/Jakarta",
		StartsAt: at(t, "2027-01-05 10:00:00").UTC(), EndsAt: at(t, "2027-01-05 15:00:00").UTC(),
		EarliestStart: "08:00", LatestStart: "10:00", RequiredMinutes: intPtr(480),
	}
	w, err := windowOf(answer)
	if err != nil {
		t.Fatal(err)
	}
	if got := lateMinutes(w.referenceStart(), at(t, "2027-01-05 10:10:00"), 0); got != 10 {
		t.Errorf("late at 10:10 = %d, want 10", got)
	}
	if got := lateMinutes(w.referenceStart(), at(t, "2027-01-05 08:30:00"), 0); got != 0 {
		t.Errorf("late at 08:30 = %d, want 0", got)
	}
	in := at(t, "2027-01-05 08:30:00")
	if end := w.referenceEnd(in); !end.Equal(at(t, "2027-01-05 16:30:00")) {
		t.Errorf("reference end = %v, want 16:30", end)
	}
	if got := earlyLeaveMinutes(at(t, "2027-01-05 16:00:00"), w.referenceEnd(in), 0); got != 30 {
		t.Errorf("early at 16:00 = %d, want 30", got)
	}

	// A FIXED answer has no latest start and no required minutes: the planned times are the reference.
	fixed := plannedwork.Answer{
		WorkDate: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC), Kind: plannedwork.KindFixed, TimeZone: "Asia/Jakarta",
		StartsAt: at(t, "2027-01-05 09:00:00").UTC(), EndsAt: at(t, "2027-01-05 17:30:00").UTC(),
	}
	fw, err := windowOf(fixed)
	if err != nil {
		t.Fatal(err)
	}
	if !fw.referenceStart().Equal(at(t, "2027-01-05 09:00:00")) || !fw.referenceEnd(in).Equal(at(t, "2027-01-05 17:30:00")) {
		t.Errorf("fixed reference = %v to %v", fw.referenceStart(), fw.referenceEnd(in))
	}
}

func intPtr(n int) *int { return &n }

// ── the Clock In window (BR3) ────────────────────────────────────────────────

func TestClockInWindowOpensAtTheStartMinusTheMinutesAndClosesAtTheEnd(t *testing.T) {
	start, end := at(t, "2027-01-06 09:00:00"), at(t, "2027-01-06 17:30:00")
	before := 180 * time.Minute
	cases := map[string]bool{
		"2027-01-06 05:59:59": false,
		"2027-01-06 06:00:00": true, // AC65: the window opens at 06:00:00
		"2027-01-06 09:00:00": true,
		"2027-01-06 17:29:59": true,
		"2027-01-06 17:30:00": false, // closes at the planned end
	}
	for now, want := range cases {
		if got := clockInOpen(at(t, now), start, end, before); got != want {
			t.Errorf("%s: open = %v, want %v", now, got, want)
		}
	}
}

// ── BR15, AC19, AC65, AC66, AC79, AC80: the cut-off of a Clock Out ───────────

func TestClockOutCutoff(t *testing.T) {
	params := cutoffParams{WindowBefore: 180 * time.Minute, AfterEnd: 12 * time.Hour}
	cases := []struct {
		name         string
		start, end   string
		starts       []string // planned starts of the employee
		wantCutoff   string
		openAt       string // a Clock Out here is accepted
		closedAt     string // a Clock Out here is refused
		wantNoSchedl bool
	}{
		{"AC19 no next work in 14 days", "2027-01-05 09:00:00", "2027-01-05 17:30:00", nil,
			"2027-01-06 05:30:00", "2027-01-06 05:29:59", "2027-01-06 05:30:00", true},
		{"AC65 next start tomorrow 09:00", "2027-01-05 09:00:00", "2027-01-05 17:30:00", []string{"2027-01-06 09:00:00"},
			"2027-01-06 05:30:00", "2027-01-06 05:29:59", "2027-01-06 05:30:00", false},
		{"AC66 night shift", "2027-01-04 22:00:00", "2027-01-05 06:00:00", []string{"2027-01-05 22:00:00"},
			"2027-01-05 18:00:00", "2027-01-05 06:10:00", "2027-01-05 18:00:00", false},
		{"AC79 split day, occurrence A", "2027-01-05 08:00:00", "2027-01-05 12:00:00", []string{"2027-01-05 13:00:00"},
			"2027-01-05 12:00:00", "2027-01-05 11:59:59", "2027-01-05 12:00:00", false},
		{"AC80 Friday to Monday", "2027-01-08 09:00:00", "2027-01-08 17:30:00", []string{"2027-01-11 09:00:00"},
			"2027-01-09 05:30:00", "2027-01-09 05:29:59", "2027-01-09 10:00:00", false},
	}
	for _, c := range cases {
		if c.wantNoSchedl != (len(c.starts) == 0) {
			t.Fatalf("%s: the case flag says no schedule = %v but lists %d starts", c.name, c.wantNoSchedl, len(c.starts))
		}
		var starts []time.Time
		for _, s := range c.starts {
			starts = append(starts, at(t, s))
		}
		w := plannedWindow{Start: at(t, c.start), End: at(t, c.end)}
		got, err := clockOutCutoffFor(context.Background(), scheduleFake{starts: starts}, nil, "emp-1", w, params)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !got.Equal(at(t, c.wantCutoff)) {
			t.Errorf("%s: cutoff = %v, want %v", c.name, got.In(wib), c.wantCutoff)
		}
		if !clockOutOpen(at(t, c.openAt), got) {
			t.Errorf("%s: a Clock Out at %s must be accepted", c.name, c.openAt)
		}
		if clockOutOpen(at(t, c.closedAt), got) {
			t.Errorf("%s: a Clock Out at %s must be refused", c.name, c.closedAt)
		}
	}
	// The cut-off is never before the planned end, even when the next window opens earlier (AC79 reason).
	early := clockOutCutoff(at(t, "2027-01-05 12:00:00"), ptrTime(at(t, "2027-01-05 10:30:00")), params)
	if !early.Equal(at(t, "2027-01-05 12:00:00")) {
		t.Errorf("cutoff with an earlier next window = %v, want the planned end", early)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

// ── AC48, AB13: a stale or future position ───────────────────────────────────

func TestStaleLocationAC48(t *testing.T) {
	challenge := at(t, "2027-01-05 09:00:10")
	cases := []struct {
		name         string
		position, at string
		want         bool
	}{
		{"older than the challenge", "2027-01-05 09:00:00", "2027-01-05 09:00:20", true},
		{"after the challenge", "2027-01-05 09:00:15", "2027-01-05 09:00:20", false},
		{"at the challenge time", "2027-01-05 09:00:10", "2027-01-05 09:00:20", false},
		{"two minutes in the future", "2027-01-05 09:02:00", "2027-01-05 09:00:20", true},
		{"exactly the skew in the future", "2027-01-05 09:01:20", "2027-01-05 09:00:20", false},
		{"one second over the skew", "2027-01-05 09:01:21", "2027-01-05 09:00:20", true},
	}
	for _, c := range cases {
		if got := staleLocation(challenge, at(t, c.position), at(t, c.at)); got != c.want {
			t.Errorf("%s: stale = %v, want %v", c.name, got, c.want)
		}
	}
}

// ── AC43, AB9: an implausible speed between two punches ─────────────────────

func TestImplausibleTravelAC43(t *testing.T) {
	lat, lng := -6.2, 106.8
	first := travelPoint{Lat: lat, Lng: lng, At: at(t, "2027-01-05 09:00:00")}
	farLat, farLng := pointNorth(lat, lng, 30000)   // 30 km
	nearLat, nearLng := pointNorth(lat, lng, 29990) // just under the limit in 15 minutes
	cases := []struct {
		name   string
		second travelPoint
		want   bool
	}{
		{"30 km in 10 min is 180 km/h", travelPoint{farLat, farLng, at(t, "2027-01-05 09:10:00")}, true},
		{"29.99 km in 15 min is 119.96 km/h, below the limit", travelPoint{nearLat, nearLng, at(t, "2027-01-05 09:15:00")}, false},
		{"30 km in 14 min 59 s is above the limit", travelPoint{farLat, farLng, at(t, "2027-01-05 09:14:59")}, true},
		{"30 km in 2 hours", travelPoint{farLat, farLng, at(t, "2027-01-05 11:00:00")}, false},
		{"same point later", travelPoint{lat, lng, at(t, "2027-01-05 09:01:00")}, false},
		{"another place at the same instant", travelPoint{farLat, farLng, at(t, "2027-01-05 09:00:00")}, true},
	}
	for _, c := range cases {
		if got := implausibleTravel(first, c.second); got != c.want {
			t.Errorf("%s: implausible = %v, want %v", c.name, got, c.want)
		}
	}
}

// OUT_OF_ZONE is the one flag that the zone result gives (BR40, AC70).
func TestFlagsFromTheZoneResult(t *testing.T) {
	if got := zoneFlags(contract.AttendanceZoneResultOUTOFZONE); !slices.Equal(got, []contract.AttendanceFlag{contract.AttendanceFlagOUTOFZONE}) {
		t.Errorf("OUT_OF_ZONE flags = %v", got)
	}
	for _, r := range []contract.AttendanceZoneResult{contract.AttendanceZoneResultINZONE, contract.AttendanceZoneResultNOTCHECKED} {
		if got := zoneFlags(r); len(got) != 0 {
			t.Errorf("%s flags = %v, want none", r, got)
		}
	}
}
