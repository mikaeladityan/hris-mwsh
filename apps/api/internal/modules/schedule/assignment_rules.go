package schedule

import "time"

// The rules of one assignment row (BR3, BR40). The manual create and the CSV import call these functions, so the two
// paths never differ. They are pure: the caller reads the database and passes the facts. The exclusion constraint of
// `schedule_assignments` stays the backstop of the overlap rule for both paths (D03).

// untilAfterFrom reports whether the period is valid: an open end, or an end after the start.
func untilAfterFrom(from time.Time, until *time.Time) bool {
	return until == nil || until.After(from)
}

// hasBegun reports whether a start date has begun at the latest local date of the company (BR2, BR3).
func hasBegun(from, today time.Time) bool {
	return !from.After(today)
}

// livePeriod is one live (not cancelled) assignment of one target: [From, Until). Until is nil for an open end.
type livePeriod struct {
	From  time.Time
	Until *time.Time
}

// overlaps reports whether the live period shares a day with [from, until).
func (p livePeriod) overlaps(from time.Time, until *time.Time) bool {
	startsBeforeEnd := until == nil || p.From.Before(*until)
	endsAfterStart := p.Until == nil || p.Until.After(from)
	return startsBeforeEnd && endsAfterStart
}

// liveVerdict is the answer of clashWithLive.
type liveVerdict int

const (
	// liveFree: no live period touches the new period.
	liveFree liveVerdict = iota
	// liveCloses: the new period closes the open-ended live period at the new start (BR3, AC4).
	liveCloses
	// liveOverlaps: another overlap; the manual create answers 409 and the import lists the row (AC5, AC90).
	liveOverlaps
)

// clashWithLive compares the new period with the live periods of one target. A live open-ended period that starts
// before the new start closes at the new start; that is the only overlap that BR3 allows. It answers the index of
// that period for liveCloses, and -1 otherwise.
func clashWithLive(live []livePeriod, from time.Time, until *time.Time) (liveVerdict, int) {
	closes := -1
	for i, p := range live {
		if p.Until == nil && p.From.Before(from) {
			closes = i
			continue
		}
		if p.overlaps(from, until) {
			return liveOverlaps, -1
		}
	}
	if closes >= 0 {
		return liveCloses, closes
	}
	return liveFree, -1
}
