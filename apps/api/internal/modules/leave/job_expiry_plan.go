package leave

import (
	"fmt"
	"time"
)

// ExpiryTerms are the Settings values that the expiry job reads for one employee on one date (BR4, BR5, BR21).
type ExpiryTerms struct {
	// CarryOverUnits is leave.annual.carry_over_max_days in half days. The Settings reader converts the days with
	// unitsFromDays. The job reads it on the expires_on date of the lapsing lot (data rule 5a).
	CarryOverUnits int32
	// PeriodMonths is leave.annual.period_months. The job reads it on the start date of the target period.
	PeriodMonths int32
	// ExpiryMonths is leave.annual.expiry_months.
	ExpiryMonths int
}

// validate refuses a value that would give a wrong date or a negative limit.
func (t ExpiryTerms) validate() error {
	if t.PeriodMonths <= 0 || t.PeriodMonths > maxPeriodMonths {
		return fmt.Errorf("leave: leave.annual.period_months is %d", t.PeriodMonths)
	}
	if t.ExpiryMonths < 0 {
		return fmt.Errorf("leave: leave.annual.expiry_months is %d", t.ExpiryMonths)
	}
	if t.CarryOverUnits < 0 {
		return fmt.Errorf("leave: leave.annual.carry_over_max_days gives %d units", t.CarryOverUnits)
	}
	return nil
}

// lotExpiryState is one lapsing lot as the ledger shows it under the employee lock (data rule 5a).
type lotExpiryState struct {
	ID         string
	EmployeeID string
	Bucket     string
	Source     string
	// PeriodEnd is set for a GRANT lot only.
	PeriodEnd *time.Time
	// PeriodStart is set for a GRANT lot, a CARRY lot, and an ADJUST lot made after the fix of s06-F1. For an ADJUST lot it
	// is the start of the period that the lot was dated for, as it stood when the lot was made.
	PeriodStart *time.Time
	ExpiresOn   time.Time
	// CreatedAt is the instant the lot was made. An old ADJUST lot with no period dates its target from this day.
	CreatedAt time.Time
	// UnitsLeft is the sum of the entries of the lot.
	UnitsLeft int32
	// HeldInLot is the sum of the held units of the entries of the lot.
	HeldInLot int32
	// Returned is R: the sum of REVERSAL units with occurred_on on or after expires_on (positive).
	Returned int32
	// Expired is E: the units that EXPIRE entries of the lot already took (positive magnitude).
	Expired int32
}

// expiryPlan is the split of the free units of one lot: Carry moves to a carry lot, Expire lapses.
type expiryPlan struct {
	Carry  int32
	Expire int32
}

// planExpiry applies the formula of BR5 and data rule 5a. limitLeft is the carry limit left for the target period; it is
// zero for a bucket with no carry-over. Units under a hold stay in the lot. Units that a cancellation returned after
// expires_on and that no run has expired yet lapse first and never carry (AC28, AC33).
func planExpiry(s lotExpiryState, limitLeft int32) expiryPlan {
	expirable := max(0, s.UnitsLeft-s.HeldInLot)
	returnedLeft := max(0, s.Returned-s.Expired)
	eligibleFree := max(0, expirable-returnedLeft)
	carry := max(0, min(limitLeft, eligibleFree))
	return expiryPlan{Carry: carry, Expire: expirable - carry}
}

// carryLimitLeft is the limit minus the carry already stored for the target period. It is never negative, so a limit that
// fell between two runs never gives a negative carry (AC32).
func carryLimitLeft(limitUnits, stored int32) int32 { return max(0, limitUnits-stored) }

// carryTargetStart is the start date of the period that a carry from the lot moves into. A GRANT lot knows the end of its
// period, so the target starts the day after. An ADJUST lot stores the period start that it was dated for, so a later change
// of the expiry months moves nothing (s06-F1). Only a lot with neither date (an adjustment lot made before the fix) was
// dated from the next anniversary plus the expiry months of its creation day, so the target is one of the candidates of
// legacyStartCandidates. The caller reads the months on the creation day (s2-F1) and picks among several candidates
// with the grant marks (s0-F2).
func carryTargetStart(s lotExpiryState, expiryMonths int) time.Time {
	if s.PeriodEnd != nil {
		return s.PeriodEnd.AddDate(0, 0, 1)
	}
	if s.PeriodStart != nil {
		return *s.PeriodStart
	}
	return legacyStartCandidates(s.ExpiresOn, expiryMonths)[0]
}

// legacyStartCandidates holds every start date that gives expiresOn when it gets the expiry months. Month addition does
// not invert at a month end: 31 August plus six months is 28 February, and 28 February minus six months is 28 August
// (s0-F2). Every day from the day of expiresOn to the end of the start month is tested with addMonths. When no date
// fits, the clamped subtraction is the only candidate. The result is never empty and is in date order.
func legacyStartCandidates(expiresOn time.Time, expiryMonths int) []time.Time {
	base := addMonths(expiresOn, -expiryMonths)
	var out []time.Time
	for d := expiresOn.Day(); d <= daysInMonth(base); d++ {
		c := time.Date(base.Year(), base.Month(), d, 0, 0, 0, 0, base.Location())
		if addMonths(c, expiryMonths).Equal(expiresOn) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return []time.Time{base}
	}
	return out
}

// daysInMonth is the number of days in the month of t.
func daysInMonth(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
}

// pickLegacyStart takes the candidate that is a period start of the employee. With no match, the start is unknown and it
// returns false. The caller defers the lot: a guess would count the carry limit for the wrong period (s0-F1).
func pickLegacyStart(candidates, known []time.Time) (time.Time, bool) {
	for _, c := range candidates {
		for _, k := range known {
			if c.Equal(k) {
				return c, true
			}
		}
	}
	return time.Time{}, false
}

// carryLotExpiresOn is the expires_on that the grant lot of the target period has or would have: the next anniversary plus
// the expiry months. The job does not read the grant lot (data rule 5a).
func carryLotExpiresOn(targetStart time.Time, terms ExpiryTerms) time.Time {
	return addMonths(addMonths(targetStart, int(terms.PeriodMonths)), terms.ExpiryMonths)
}
