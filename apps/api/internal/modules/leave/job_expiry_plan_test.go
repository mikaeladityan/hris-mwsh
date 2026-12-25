package leave

import (
	"slices"
	"testing"
	"time"

	"github.com/riverqueue/river/rivertype"
)

// Pure tests of the expiry and carry formula (BR4, BR5, data rule 5a). They need no database.

func TestCarryPlanFormula(t *testing.T) {
	cases := []struct {
		name         string
		state        lotExpiryState
		limitLeft    int32
		carry, lapse int32
	}{
		// AC4: no carry-over, all 10 units expire.
		{"no carry limit", lotExpiryState{UnitsLeft: 10}, 0, 0, 10},
		// AC5: carry 4 of 10 gives CARRY 4 and EXPIRE 6.
		{"carry four of ten", lotExpiryState{UnitsLeft: 10}, 4, 4, 6},
		{"carry limit above the lot", lotExpiryState{UnitsLeft: 3}, 4, 3, 0},
		// AC30: a fully held lot expires nothing.
		{"fully held", lotExpiryState{UnitsLeft: 4, HeldInLot: 4}, 4, 0, 0},
		// A part held lot expires and carries only the free units.
		{"part held", lotExpiryState{UnitsLeft: 6, HeldInLot: 4}, 4, 2, 0},
		// AC33: 4 held, 2 returned after the lapse: expire 2, carry 0.
		{"held and returned", lotExpiryState{UnitsLeft: 6, HeldInLot: 4, Returned: 2}, 4, 0, 2},
		// AC33 second run: after the release, R = 2, E = 2, so the 4 free units may carry.
		{"after the release", lotExpiryState{UnitsLeft: 4, Returned: 2, Expired: 2}, 4, 4, 0},
		// AC28: a cancellation after the lapse returns 2 units: they lapse and none carry.
		{"returned only", lotExpiryState{UnitsLeft: 2, Returned: 2}, 4, 0, 2},
		{"empty lot", lotExpiryState{}, 4, 0, 0},
		{"held more than left never goes negative", lotExpiryState{UnitsLeft: 2, HeldInLot: 3}, 4, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := planExpiry(c.state, c.limitLeft)
			if got.Carry != c.carry || got.Expire != c.lapse {
				t.Fatalf("planExpiry = carry %d, expire %d; want carry %d, expire %d", got.Carry, got.Expire, c.carry, c.lapse)
			}
		})
	}
}

// AC32: the limit left is the limit minus the carry already stored, never negative.
func TestCarryLimitLeft(t *testing.T) {
	cases := []struct{ limit, stored, want int32 }{
		{16, 0, 16}, {16, 8, 8}, {4, 8, 0}, {0, 0, 0}, {4, 4, 0},
	}
	for _, c := range cases {
		if got := carryLimitLeft(c.limit, c.stored); got != c.want {
			t.Fatalf("carryLimitLeft(%d, %d) = %d, want %d", c.limit, c.stored, got, c.want)
		}
	}
}

func TestCarryTargetStart(t *testing.T) {
	periodEnd := day("2027-03-09")
	grant := lotExpiryState{Source: "GRANT", PeriodEnd: &periodEnd, ExpiresOn: day("2027-09-10")}
	if got := carryTargetStart(grant, 6); !got.Equal(day("2027-03-10")) {
		t.Fatalf("grant lot target = %s, want 2027-03-10", got.Format(time.DateOnly))
	}
	// s07-F2: a GRANT lot whose expires_on minus the expiry months differs from PeriodEnd + 1 day. The target comes from
	// PeriodEnd, so an implementation that ignores PeriodEnd fails.
	oddGrant := lotExpiryState{Source: "GRANT", PeriodEnd: &periodEnd, ExpiresOn: day("2027-09-10")}
	if got := carryTargetStart(oddGrant, 3); !got.Equal(day("2027-03-10")) {
		t.Fatalf("grant lot target with other expiry months = %s, want 2027-03-10", got.Format(time.DateOnly))
	}
	// s06-F1: an adjustment lot knows the period start that was in force when it was made. A later change of the expiry
	// months (6 to 3) must not move the target (BR5, AC32).
	periodStart := day("2027-03-10")
	adjust := lotExpiryState{Source: "ADJUST", PeriodStart: &periodStart, ExpiresOn: day("2027-09-10")}
	for _, months := range []int{6, 3, 0} {
		if got := carryTargetStart(adjust, months); !got.Equal(day("2027-03-10")) {
			t.Fatalf("adjust lot target with expiry months %d = %s, want 2027-03-10", months, got.Format(time.DateOnly))
		}
	}
	// An old adjustment lot has no period start. It goes back by the expiry months.
	legacy := lotExpiryState{Source: "ADJUST", ExpiresOn: day("2027-09-10")}
	if got := carryTargetStart(legacy, 6); !got.Equal(day("2027-03-10")) {
		t.Fatalf("legacy adjust lot target = %s, want 2027-03-10", got.Format(time.DateOnly))
	}
}

// s0-F2 (BR5): month addition does not invert at a month end. An anniversary on 31 August plus six months is 28 February,
// and 28 February minus six months is 28 August. The candidates hold every start date that gives the lapse date.
func TestLegacyStartCandidates_MonthEnd(t *testing.T) {
	got := legacyStartCandidates(day("2028-02-29"), 6)
	want := []time.Time{day("2027-08-29"), day("2027-08-30"), day("2027-08-31")}
	if len(got) != len(want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Fatalf("candidate %d = %s, want %s", i, got[i].Format(time.DateOnly), want[i].Format(time.DateOnly))
		}
		if back := addMonths(got[i], 6); !back.Equal(day("2028-02-29")) {
			t.Fatalf("candidate %s plus 6 months = %s, want 2028-02-29", got[i].Format(time.DateOnly), back.Format(time.DateOnly))
		}
	}
	// A lapse date that is not a month end has one start date.
	if one := legacyStartCandidates(day("2027-09-10"), 6); len(one) != 1 || !one[0].Equal(day("2027-03-10")) {
		t.Fatalf("mid-month candidates = %v, want 2027-03-10 only", one)
	}
	// A lapse date with no exact inverse gives the clamped date of the subtraction as the only candidate.
	if none := legacyStartCandidates(day("2027-03-31"), 1); len(none) != 1 || !none[0].Equal(day("2027-02-28")) {
		t.Fatalf("candidates = %v, want 2027-02-28", none)
	}
}

// s0-F2: a legacy lot takes the candidate that is a real period start of the employee, so a 31 August anniversary does
// not become 28 August.
func TestPickLegacyStart(t *testing.T) {
	c := []time.Time{day("2027-08-28"), day("2027-08-29"), day("2027-08-30"), day("2027-08-31")}
	if got, ok := pickLegacyStart(c, []time.Time{day("2027-08-31")}); !ok || !got.Equal(day("2027-08-31")) {
		t.Fatalf("known start = %s (ok %v), want 2027-08-31", got.Format(time.DateOnly), ok)
	}
	// s0-F1: with no match, the date stays unknown. The caller defers the lot and never guesses the first candidate.
	if _, ok := pickLegacyStart(c, nil); ok {
		t.Fatal("no known start picked a candidate, want none")
	}
	if _, ok := pickLegacyStart(c, []time.Time{day("2027-08-10")}); ok {
		t.Fatal("a date outside the candidates picked a candidate, want none")
	}
}

// s06-F2 (J02): one notification per employee and run date, written when the expired total reaches one day (two units).
func TestLapseNotificationDue(t *testing.T) {
	cases := []struct {
		name          string
		before, added int32
		want          bool
	}{
		{"one day at once", 0, 2, true},
		{"two half days in two lots", 1, 1, true},
		{"first half day alone", 0, 1, false},
		{"already notified", 2, 1, false},
		{"already notified with more", 3, 4, false},
		{"crosses with a large lot", 1, 6, true},
		{"nothing added", 0, 0, false},
	}
	for _, c := range cases {
		if got := lapseNotificationDue(c.before, c.added); got != c.want {
			t.Fatalf("%s: lapseNotificationDue(%d, %d) = %v, want %v", c.name, c.before, c.added, got, c.want)
		}
	}
	if got := lapseDaysText(3); got != "1,5" {
		t.Fatalf("lapseDaysText(3) = %q, want 1,5", got)
	}
	if got := lapseDaysText(4); got != "2" {
		t.Fatalf("lapseDaysText(4) = %q, want 2", got)
	}
}

func TestCarryLotExpiresOn(t *testing.T) {
	terms := ExpiryTerms{PeriodMonths: 12, ExpiryMonths: 6}
	if got := carryLotExpiresOn(day("2027-03-10"), terms); !got.Equal(day("2028-09-10")) {
		t.Fatalf("carry lot expires_on = %s, want 2028-09-10", got.Format(time.DateOnly))
	}
}

// The job runs at 01:30 in the business time zone every day, after the grant job.
func TestExpirySchedule(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := ExpirySchedule(jakarta)
	if err != nil {
		t.Fatal(err)
	}
	// 22:00 WIB on 9 March is 15:00 UTC. The next run is 01:30 WIB on 10 March, which is 18:30 UTC on 9 March.
	got := schedule.Next(time.Date(2026, 3, 9, 15, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 3, 9, 18, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("next = %v, want %v", got, want)
	}
}

func TestExpiryArgsUniqueByDay(t *testing.T) {
	opts := ExpiryArgs{RunDate: "2026-03-10"}.InsertOpts()
	if opts.MaxAttempts != 3 || !opts.UniqueOpts.ByArgs || len(opts.UniqueOpts.ByState) == 0 {
		t.Fatalf("opts = %+v", opts)
	}
	// s07-F1: every active state blocks a duplicate of the same run date, and a completed run does not.
	for _, want := range []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable, rivertype.JobStateRunning,
		rivertype.JobStateScheduled,
	} {
		if !slices.Contains(opts.UniqueOpts.ByState, want) {
			t.Fatalf("ByState %v lacks %q: a duplicate of the same run date could start (J03)", opts.UniqueOpts.ByState, want)
		}
	}
	for _, s := range opts.UniqueOpts.ByState {
		if s == "completed" {
			t.Fatal("a completed run must not block the next day (J03)")
		}
	}
	if kind := (ExpiryArgs{}).Kind(); kind != "leave_lot_expiry" {
		t.Fatalf("kind = %s", kind)
	}
}

func TestExpiryTermsValidate(t *testing.T) {
	bad := []ExpiryTerms{
		{PeriodMonths: 0, ExpiryMonths: 6},
		{PeriodMonths: maxPeriodMonths + 1, ExpiryMonths: 6},
		{PeriodMonths: 12, ExpiryMonths: -1},
		{PeriodMonths: 12, ExpiryMonths: 6, CarryOverUnits: -2},
	}
	for _, b := range bad {
		if err := b.validate(); err == nil {
			t.Fatalf("validate(%+v) = nil, want an error", b)
		}
	}
	if err := (ExpiryTerms{PeriodMonths: 12, ExpiryMonths: 6, CarryOverUnits: 4}).validate(); err != nil {
		t.Fatalf("validate of good terms: %v", err)
	}
}
