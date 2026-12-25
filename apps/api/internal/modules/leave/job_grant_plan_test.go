package leave

import (
	"errors"
	"testing"
	"time"
)

// termsByDate answers the grant terms from a list of changes: the last change on or before the date holds.
func termsByDate(changes map[string]GrantTerms) func(time.Time) (GrantTerms, error) {
	return func(on time.Time) (GrantTerms, error) {
		var best GrantTerms
		var bestDate time.Time
		for d, t := range changes {
			at := day(d)
			if !at.After(on) && (bestDate.IsZero() || at.After(bestDate)) {
				best, bestDate = t, at
			}
		}
		if bestDate.IsZero() {
			return GrantTerms{}, errors.New("no terms")
		}
		return best, nil
	}
}

// s11-F1: a calendar month addition never skips a month. A date past the end of the target month gives its last day.
func TestAddMonthsClampsToTheLastDay(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-01-31", 2, "2026-03-31"},
		{"2026-03-31", -1, "2026-02-28"},
		{"2026-01-01", 6, "2026-07-01"},
		{"2026-08-31", 6, "2027-02-28"},
		{"2026-01-10", 0, "2026-01-10"},
		{"2026-11-30", 3, "2027-02-28"},
	}
	for _, c := range cases {
		if got := addMonths(day(c.from), c.months); got != day(c.want) {
			t.Fatalf("addMonths(%s, %d) = %s, want %s", c.from, c.months, got.Format(time.DateOnly), c.want)
		}
	}
}

// s11-F1: an employee who joined on 31 January with a period of one month starts the first period on 28 February, so
// February is not skipped. The lot lapse date uses the same addition (BR3, BR4).
func TestPlanPeriodsFromTheEndOfTheMonth(t *testing.T) {
	terms := GrantTerms{Units: 2, PeriodMonths: 1, ExpiryMonths: 1, Eligible: true}
	opening, err := openingHead(day("2026-01-31"), terms)
	if err != nil {
		t.Fatal(err)
	}
	if opening.NextDue != day("2026-02-28") {
		t.Fatalf("opening next due = %s, want 2026-02-28", opening.NextDue.Format(time.DateOnly))
	}
	got, err := planPeriods(opening, day("2026-01-01"), day("2026-03-28"), termsByDate(map[string]GrantTerms{"2026-01-01": terms}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Start != day("2026-02-28") || got[1].Start != day("2026-03-28") {
		t.Fatalf("periods = %+v, want two periods that start on 2026-02-28 and 2026-03-28", got)
	}
	if got[0].ExpiresOn() != day("2026-04-28") {
		t.Fatalf("expires_on = %s, want 2026-04-28", got[0].ExpiresOn().Format(time.DateOnly))
	}
	// A period that ends on 31 January and expires one month later lapses on the last day of February.
	late := plannedPeriod{Start: day("2026-01-31"), NextDue: day("2026-01-31"), Terms: GrantTerms{ExpiryMonths: 1}}
	if late.ExpiresOn() != day("2026-02-28") {
		t.Fatalf("expires_on = %s, want 2026-02-28", late.ExpiresOn().Format(time.DateOnly))
	}
}

var standardTerms = GrantTerms{Units: 24, PeriodMonths: 12, ExpiryMonths: 6, Eligible: true}

// AC31 (chain): join 2026-01-01, length 6 months, a change to 12 months that takes effect on 2026-09-01. The periods
// start on 2026-07-01, 2027-01-01, and 2028-01-01. A period keeps the length that was read on its start date.
func TestPlanGrantPeriodsPeriodChange_AC31(t *testing.T) {
	terms := termsByDate(map[string]GrantTerms{
		"2026-01-01": {Units: 24, PeriodMonths: 6, ExpiryMonths: 6, Eligible: true},
		"2026-09-01": {Units: 24, PeriodMonths: 12, ExpiryMonths: 6, Eligible: true},
	})
	opening, err := openingHead(day("2026-01-01"), GrantTerms{PeriodMonths: 6})
	if err != nil {
		t.Fatal(err)
	}
	if opening.NextDue != day("2026-07-01") || opening.PeriodNo != 0 {
		t.Fatalf("opening head = %+v", opening)
	}
	got, err := planPeriods(opening, day("2026-01-01"), day("2028-01-01"), terms)
	if err != nil {
		t.Fatal(err)
	}
	var starts, nextDues []string
	for _, p := range got {
		starts = append(starts, p.Start.Format(time.DateOnly))
		nextDues = append(nextDues, p.NextDue.Format(time.DateOnly))
	}
	wantStarts := []string{"2026-07-01", "2027-01-01", "2028-01-01"}
	wantNext := []string{"2027-01-01", "2028-01-01", "2029-01-01"}
	if len(starts) != 3 {
		t.Fatalf("starts = %v, want %v", starts, wantStarts)
	}
	for i := range wantStarts {
		if starts[i] != wantStarts[i] || nextDues[i] != wantNext[i] || got[i].PeriodNo != int32(i+1) {
			t.Fatalf("period %d = %+v, want start %s next %s", i, got[i], wantStarts[i], wantNext[i])
		}
	}
	// A second pass from the last head on the same date finds nothing: none doubled.
	again, err := planPeriods(chainHead{PeriodNo: 3, NextDue: day("2029-01-01")}, day("2026-01-01"), day("2028-01-01"), terms)
	if err != nil || len(again) != 0 {
		t.Fatalf("second pass = %v, %v", again, err)
	}
}

// AC2: the period of 11 months and 29 days is not due yet.
func TestPlanGrantPeriodsTooEarly_AC2(t *testing.T) {
	head, err := openingHead(day("2025-03-10"), standardTerms)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planPeriods(head, day("2026-01-01"), day("2026-03-09"), termsByDate(map[string]GrantTerms{"2025-01-01": standardTerms}))
	if err != nil || len(got) != 0 {
		t.Fatalf("periods = %v, %v", got, err)
	}
	got, err = planPeriods(head, day("2026-01-01"), day("2026-03-10"), termsByDate(map[string]GrantTerms{"2025-01-01": standardTerms}))
	if err != nil || len(got) != 1 || got[0].Start != day("2026-03-10") || got[0].NextDue != day("2027-03-10") {
		t.Fatalf("periods = %+v, %v", got, err)
	}
}

// The go-live date: a period that starts before it is settled with a mark and never granted. The chain still moves on.
func TestPlanGrantPeriodsBeforeGoLive(t *testing.T) {
	head, err := openingHead(day("2023-03-10"), standardTerms)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planPeriods(head, day("2026-01-01"), day("2026-03-10"), termsByDate(map[string]GrantTerms{"2020-01-01": standardTerms}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("periods = %+v, want 2024, 2025, 2026", got)
	}
	for i, p := range got {
		wantBefore := i < 2
		if p.BeforeGoLive != wantBefore || p.GrantUnits(true) != map[bool]int32{true: 0, false: 24}[wantBefore] {
			t.Fatalf("period %d = %+v", i, p)
		}
	}
}

// A bad Settings value stops the plan before any write: a zero length would loop forever.
func TestPlanGrantPeriodsBadTerms(t *testing.T) {
	for name, terms := range map[string]GrantTerms{
		"zero length":     {Units: 24, PeriodMonths: 0, ExpiryMonths: 6, Eligible: true},
		"negative expiry": {Units: 24, PeriodMonths: 12, ExpiryMonths: -1, Eligible: true},
		"negative units":  {Units: -2, PeriodMonths: 12, ExpiryMonths: 6, Eligible: true},
	} {
		if _, err := openingHead(day("2025-03-10"), terms); name == "zero length" && err == nil {
			t.Fatalf("%s: openingHead gave no error", name)
		}
		head := chainHead{NextDue: day("2026-03-10")}
		_, err := planPeriods(head, day("2026-01-01"), day("2026-03-10"), func(time.Time) (GrantTerms, error) { return terms, nil })
		if err == nil {
			t.Fatalf("%s: planPeriods gave no error", name)
		}
	}
}

// AC3, AC29, AC35: the units of a period. Eligibility, a zero day count, and an inactive due date all give zero.
func TestGrantUnits(t *testing.T) {
	cases := []struct {
		name        string
		period      plannedPeriod
		active      bool
		want        int32
		needsStatus bool
	}{
		{"granted", plannedPeriod{Terms: standardTerms}, true, 24, true},
		{"not eligible", plannedPeriod{Terms: GrantTerms{Units: 24, PeriodMonths: 12, Eligible: false}}, true, 0, false},
		{"zero days", plannedPeriod{Terms: GrantTerms{Units: 0, PeriodMonths: 12, Eligible: true}}, true, 0, false},
		{"inactive on the due date", plannedPeriod{Terms: standardTerms}, false, 0, true},
		{"before go-live", plannedPeriod{Terms: standardTerms, BeforeGoLive: true}, true, 0, false},
	}
	for _, c := range cases {
		if got := c.period.GrantUnits(c.active); got != c.want {
			t.Errorf("%s: units = %d, want %d", c.name, got, c.want)
		}
		if got := c.period.NeedsStatus(); got != c.needsStatus {
			t.Errorf("%s: NeedsStatus = %v, want %v", c.name, got, c.needsStatus)
		}
	}
}

// The job runs at 01:00 in the business time zone every day.
func TestGrantSchedule(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := GrantSchedule(jakarta)
	if err != nil {
		t.Fatal(err)
	}
	// 22:00 WIB on 9 March is 15:00 UTC. The next run is 01:00 WIB on 10 March, which is 18:00 UTC on 9 March.
	got := schedule.Next(time.Date(2026, 3, 9, 15, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 3, 9, 18, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("next = %v, want %v", got, want)
	}
	if got := schedule.Next(got); !got.Equal(time.Date(2026, 3, 10, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("second next = %v", got)
	}
}

func TestGrantArgsUniqueByDay(t *testing.T) {
	opts := GrantArgs{RunDate: "2026-03-10"}.InsertOpts()
	if opts.MaxAttempts != 3 || !opts.UniqueOpts.ByArgs || len(opts.UniqueOpts.ByState) == 0 {
		t.Fatalf("opts = %+v", opts)
	}
	for _, s := range opts.UniqueOpts.ByState {
		if s == "completed" {
			t.Fatal("a completed run must not block the next day (J03)")
		}
	}
	if kind := (GrantArgs{}).Kind(); kind != "leave_annual_grant" {
		t.Fatalf("kind = %s", kind)
	}
}
