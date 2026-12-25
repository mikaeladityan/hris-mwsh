package leave

import (
	"testing"
	"time"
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
	// A lot with no period (an adjustment lot) goes back by the expiry months.
	adjust := lotExpiryState{Source: "ADJUST", ExpiresOn: day("2027-09-10")}
	if got := carryTargetStart(adjust, 6); !got.Equal(day("2027-03-10")) {
		t.Fatalf("adjust lot target = %s, want 2027-03-10", got.Format(time.DateOnly))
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
