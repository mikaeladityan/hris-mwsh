package leave

import (
	"fmt"
	"time"
)

// maxPeriodMonths bounds the length of a period: 100 years. It keeps the date arithmetic far from an overflow.
const maxPeriodMonths = 1200

// GrantTerms are the Settings values that decide one grant period of one employee, read on the start date of the
// period (BR3, flow.md §2). A later Settings change never rewrites a grant that exists.
type GrantTerms struct {
	// Units is leave.annual.days in half days. The Settings reader converts the days with unitsFromDays.
	Units int32
	// PeriodMonths is leave.annual.period_months: the length of the period that starts on the date.
	PeriodMonths int32
	// ExpiryMonths is leave.annual.expiry_months: the lot lapses this many months after the next anniversary.
	ExpiryMonths int
	// Eligible is leave.annual.eligible at the scope employee type of the employee.
	Eligible bool
}

// validate refuses a value that would break the chain: a period of zero months never moves on.
func (t GrantTerms) validate() error {
	if t.PeriodMonths <= 0 || t.PeriodMonths > maxPeriodMonths {
		return fmt.Errorf("leave: leave.annual.period_months is %d", t.PeriodMonths)
	}
	if t.ExpiryMonths < 0 {
		return fmt.Errorf("leave: leave.annual.expiry_months is %d", t.ExpiryMonths)
	}
	if t.Units < 0 {
		return fmt.Errorf("leave: leave.annual.days gives %d units", t.Units)
	}
	return nil
}

// addMonths adds calendar months. A date that is past the end of the target month gives the last day of that month, so
// 31 January plus one month is 28 February and never a day in March (s11-F1). Every month rule of the grant, expiry, and
// adjustment dates uses this one function. Go's AddDate would carry the extra days into the next month.
func addMonths(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d, last), 0, 0, 0, 0, t.Location())
}

// chainHead is the end of the settled chain of one employee: the number of its last period and the start date of the
// next one. It comes from the latest grant mark, or from the opening mark of an employee that has none.
type chainHead struct {
	PeriodNo int32
	NextDue  time.Time
}

// openingHead is the chain start of an employee with no mark. The opening mark has period number 0 and no grant. The
// first period starts one period after the join date, with the length read on the join date (flow.md §2 decision 4).
func openingHead(joinDate time.Time, terms GrantTerms) (chainHead, error) {
	if terms.PeriodMonths <= 0 || terms.PeriodMonths > maxPeriodMonths {
		return chainHead{}, fmt.Errorf("leave: leave.annual.period_months is %d", terms.PeriodMonths)
	}
	return chainHead{PeriodNo: 0, NextDue: addMonths(joinDate, int(terms.PeriodMonths))}, nil
}

// plannedPeriod is one period that the job settles in this run.
type plannedPeriod struct {
	Start    time.Time
	NextDue  time.Time
	PeriodNo int32
	Terms    GrantTerms
	// BeforeGoLive is true when the period starts before the fixed go-live date grant_from. The job writes a mark and
	// never a grant: the opening balance comes from the adjustment upload (flow.md §2 decision 1).
	BeforeGoLive bool
}

// PeriodEnd is the day before the next period starts.
func (p plannedPeriod) PeriodEnd() time.Time { return p.NextDue.AddDate(0, 0, -1) }

// ExpiresOn is the lapse date of the grant lot: the next anniversary plus the expiry months (BR4).
func (p plannedPeriod) ExpiresOn() time.Time { return addMonths(p.NextDue, p.Terms.ExpiryMonths) }

// NeedsStatus reports whether the grant depends on the status of the employee on the start date. A period that cannot
// grant anyway (go-live, not eligible, zero days) needs no status read.
func (p plannedPeriod) NeedsStatus() bool {
	return !p.BeforeGoLive && p.Terms.Eligible && p.Terms.Units > 0
}

// GrantUnits is the number of units that the period grants. It is zero for a period before go-live, an employee that is
// not eligible, a day count of zero, and an employee that was not active on the start date (AC3, AC29, AC35).
func (p plannedPeriod) GrantUnits(activeOnStart bool) int32 {
	if !p.NeedsStatus() || !activeOnStart {
		return 0
	}
	return p.Terms.Units
}

// planPeriods lists the periods from the head up to today, in order. It selects every period that is due, not only
// today's, so a day with the job down is caught up the next day (BR3, flow.md §2 decision 2). Each period reads its
// terms on its own start date through termsAt, so a change of the period length applies to the periods that start after
// it (AC31). It writes nothing.
func planPeriods(head chainHead, grantFrom, today time.Time, termsAt func(time.Time) (GrantTerms, error)) ([]plannedPeriod, error) {
	var out []plannedPeriod
	for !head.NextDue.After(today) {
		start := head.NextDue
		terms, err := termsAt(start)
		if err != nil {
			return nil, err
		}
		if err := terms.validate(); err != nil {
			return nil, err
		}
		p := plannedPeriod{
			Start: start, NextDue: addMonths(start, int(terms.PeriodMonths)), PeriodNo: head.PeriodNo + 1,
			Terms: terms, BeforeGoLive: start.Before(grantFrom),
		}
		out = append(out, p)
		head = chainHead{PeriodNo: p.PeriodNo, NextDue: p.NextDue}
	}
	return out, nil
}
