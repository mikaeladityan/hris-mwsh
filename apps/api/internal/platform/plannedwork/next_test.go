package plannedwork_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// AC146 (S1, S4, BR19): a FLEXIBLE day answers its pattern type, the start range, the minimum, and the core hours;
// a FIXED day has none of the three FLEXIBLE fields.
func TestAC146_FlexibleFieldsOfTheAnswer(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	flex := f.pattern(f.companyA, "FLEX", "FLEXIBLE")
	v := f.version(flex, "FLEXIBLE", 1, "2027-01-01", "")
	f.flexibleWeek(v)
	f.assign(f.companyA, flex, "EMPLOYEE", emp, "2027-01-01", "")

	got := resolve(t, f, emp, monday)
	if got.Kind != plannedwork.KindFlexible || got.EarliestStart != "07:00" || got.LatestStart != "09:00" ||
		got.RequiredMinutes == nil || *got.RequiredMinutes != 480 || got.LocalStart != "10:00" || got.LocalEnd != "15:00" {
		t.Fatalf("flexible answer = %+v", got)
	}

	other := f.standardEmployee()
	pattern := f.pattern(f.companyA, "FIX", "FIXED")
	fv := f.version(pattern, "FIXED", 1, "2027-01-01", "")
	f.fixedWeek(fv, "08:00", "16:00", 0, false)
	f.assign(f.companyA, pattern, "EMPLOYEE", other, "2027-01-01", "")
	fixed := resolve(t, f, other, monday)
	if fixed.Kind != plannedwork.KindFixed || fixed.EarliestStart != "" || fixed.LatestStart != "" || fixed.RequiredMinutes != nil {
		t.Fatalf("fixed answer = %+v, want no flexible fields", fixed)
	}
}

// AC146: NextPlannedStart finds the shift on the third day, and nothing when no work is planned in 14 days. It reads the
// days in a fixed number of queries.
func TestAC146_NextPlannedStart(t *testing.T) {
	f := newFixture(t)
	emp := f.standardEmployee()
	_, version := storeShiftPattern(f)
	shift := f.shift(version, "I", "07:00", "15:00", false, 0)
	roster := f.roster(f.locA, monday, "2027-03-14", version, "APPROVED", 1, false, "")
	f.entry(roster, emp, "2027-03-10", version, shift) // Wednesday: the third day after Monday 03-08

	r := plannedwork.NewReader()
	monday8 := time.Date(2027, 3, 8, 9, 0, 0, 0, time.UTC) // 16:00 in Jakarta, with no work today
	got, ok, err := r.NextPlannedStart(context.Background(), f.db, emp, monday8)
	if err != nil || !ok {
		t.Fatalf("NextPlannedStart = %v %v %v, want the Wednesday shift", got, ok, err)
	}
	if want := time.Date(2027, 3, 10, 7, 0, 0, 0, time.FixedZone("WIB", 7*3600)); !got.Equal(want) {
		t.Fatalf("next start = %s, want %s", got, want)
	}

	// A start after the shift: nothing is planned in the next 14 days.
	late := time.Date(2027, 3, 11, 9, 0, 0, 0, time.UTC)
	if got, ok, err := r.NextPlannedStart(context.Background(), f.db, emp, late); err != nil || ok {
		t.Fatalf("NextPlannedStart = %v %v %v, want none", got, ok, err)
	}
}
