package plannedwork

import (
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
)

// levelRank ranks the levels: the lower number is the more specific level (BR4).
var levelRank = map[string]int{
	"EMPLOYEE": 0, "EMPLOYEE_TYPE": 1, "POSITION": 2, "DIVISION": 3, "LOCATION": 4, "COMPANY": 5,
}

// pickAssignment returns the assignment of the most specific level; at the division level, of the nearest
// division. ambiguous is true when more than one assignment holds that place (BR6).
func pickAssignment(rows []store.ListCoveringAssignmentsRow) (winner *store.ListCoveringAssignmentsRow, ambiguous bool) {
	best, bestDepth, count := -1, 0, 0
	for i := range rows {
		rank, ok := levelRank[rows[i].TargetLevel]
		if !ok {
			continue
		}
		depth := int(rows[i].Depth)
		switch {
		case best == -1 || rank < best || (rank == best && depth < bestDepth):
			best, bestDepth, count, winner = rank, depth, 1, &rows[i]
		case rank == best && depth == bestDepth:
			count++
		}
	}
	return winner, count > 1
}

func noMatch(a Answer, reason Reason) Answer {
	a.Status = StatusNoScheduleMatch
	a.Reason = reason
	return a
}

// withEntryIDs copies the ids of a roster entry into the answer (BR19, AC28).
func withEntryIDs(a Answer, e store.ListEffectiveRosterEntriesRow) Answer {
	a.RosterEntryID = e.EntryID
	a.RosterID = e.RosterID
	a.RevisionNo = ptr(int(e.RevisionNo))
	return a
}

// entryAnswer answers from a roster entry that holds a shift or a day off.
func entryAnswer(a Answer, e store.ListEffectiveRosterEntriesRow) Answer {
	a.Kind = KindShift
	a = withEntryIDs(a, e)
	a.PatternVersionID = e.PatternVersionID.String
	if e.IsDayOff {
		a.Status = StatusDayOff
		return a
	}
	a.Status = StatusPlanned
	a.OccurrenceNo = int(e.PeriodNo)
	a.ShiftCode = e.ShiftCode
	a.LocalStart, a.LocalEnd, a.EndsNextDay = e.LocalStart, e.LocalEnd, e.EndsNextDay
	a.PlannedMinutes = ptr(int(e.PlannedMinutes))
	a.BreakMinutes = ptr(int(e.BreakMinutes))
	a.BreakPaid = ptr(e.BreakPaid)
	return a
}

// patternAnswer answers from one period row of the pattern day (BR1, BR62).
func patternAnswer(a Answer, d store.ListPatternDayRow) Answer {
	if d.IsDayOff {
		a.Status = StatusDayOff
		return a
	}
	a.Status = StatusPlanned
	a.OccurrenceNo = int(d.PeriodNo)
	a.BreakMinutes = ptr(int(d.BreakMinutes))
	a.BreakPaid = ptr(d.BreakPaid)
	if a.Kind == KindFlexible {
		// The core hours are the only fixed part of a flexible day; the start range travels next to them.
		a.LocalStart, a.LocalEnd = d.CoreStartLocal, d.CoreEndLocal
		a.EarliestStart, a.LatestStart = d.EarliestStartLocal, d.LatestStartLocal
		a.PlannedMinutes = ptr(int(d.MinWorkMinutes))
		a.RequiredMinutes = ptr(int(d.MinWorkMinutes))
		return a
	}
	a.LocalStart, a.LocalEnd = d.StartLocal, d.EndLocal
	a.PlannedMinutes = ptr(int(d.FixedMinutes))
	return a
}

// cycleWeekOf is the week of a pattern cycle that a date falls in (BR61): ((date - anchor) div 7) mod cycleWeeks
// + 1, with a floor division and a floor modulo, so a date before the anchor also gets a week. With one week the
// anchor is not read.
func cycleWeekOf(day, anchor time.Time, cycleWeeks int) int {
	if cycleWeeks <= 1 {
		return 1
	}
	days := int(dateOf(day).Sub(dateOf(anchor)).Hours() / 24)
	weeks := days / 7
	if days%7 != 0 && days < 0 {
		weeks--
	}
	return ((weeks%cycleWeeks)+cycleWeeks)%cycleWeeks + 1
}

// dateOf drops the clock and the zone: the date is a calendar date.
func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// isoWeekday returns 1 for Monday to 7 for Sunday (BR1).
func isoWeekday(day time.Time) int16 {
	w := int16(day.Weekday()) //nolint:gosec // Weekday is 0 to 6
	if w == 0 {
		return 7
	}
	return w
}
