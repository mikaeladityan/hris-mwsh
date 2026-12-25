package permohonan

// Pure rules of the validation (plan T44). They read no database and call no port, so a table test covers them.

import (
	"fmt"
	"sort"
	"time"
)

const (
	// halfDaySlotEnd is the end of the slot range of a full day: [0,2) is a full day, [0,1) the morning, [1,2) the
	// afternoon (daySlot, the CHECK permohonan_day_claims_slot_check).
	halfDaySlotEnd = 2

	// chainReadDays is the size of one read range of the approved days around a request for the chain of BR13. It is a
	// bound of the read, not a business value. The chain reads more ranges, one side at a time, until it reaches the
	// Settings number or a work day without an approved claim (tobp2-r1 s47-F2).
	chainReadDays = 62

	// maxChainReadDays stops the walk on each side when no work day breaks the chain (for example a long run of days
	// off). It equals the longest range that plannedwork reads.
	maxChainReadDays = 732

	// maxRequestDates is the longest range of one TIME_OFF request. plannedwork refuses a longer range (its bound is
	// 732 dates); a request is capped by the Settings key of the type well before that.
	maxRequestDates = 366

	minOnBehalfReasonRunes = 10
	maxOnBehalfReasonRunes = 1000
)

// dateOnly returns the date of t at 00:00 UTC, the form of every date in this module.
func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// localDate is the business date of the instant in the zone of the work location (BR3).
func localDate(now time.Time, zone *time.Location) time.Time {
	if zone == nil {
		zone = time.UTC
	}
	return dateOnly(now.In(zone))
}

// slotsOverlap is true when two half-open slot ranges share a half day.
func slotsOverlap(aFrom, aTo, bFrom, bTo int32) bool {
	return aFrom < bTo && bFrom < aTo
}

// partSlot is the slot range of a day part.
func partSlot(part string) (from, to int32) {
	switch part {
	case "MORNING":
		return 0, 1
	case "AFTERNOON":
		return 1, halfDaySlotEnd
	default:
		return 0, halfDaySlotEnd
	}
}

// chainLength is the number of consecutive days of one type around a request (BR13). requested are the days of the
// request. approved holds the approved days of the same employee and type. A date that is not a work day does not
// break the chain, so Friday and Monday are consecutive. The walk on each side stops at the first work day without an
// approved claim, or after boundBefore and boundAfter calendar days. openBefore and openAfter are true when a walk
// ended at its bound with no break: the chain may go on past the days that the caller read.
func chainLength(requested []time.Time, approved map[time.Time]bool, isWork func(time.Time) bool, boundBefore, boundAfter int) (n int, openBefore, openAfter bool) {
	if len(requested) == 0 {
		return 0, false, false
	}
	sorted := append([]time.Time(nil), requested...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	before, openBefore := walkChain(sorted[0], -1, approved, isWork, boundBefore)
	after, openAfter := walkChain(sorted[len(sorted)-1], 1, approved, isWork, boundAfter)
	return len(sorted) + before + after, openBefore, openAfter
}

// walkChain counts the approved work days that follow from in the direction of step (-1 or 1). It stops at the first
// work day without an approved claim (open is false) or after bound calendar days (open is true).
func walkChain(from time.Time, step int, approved map[time.Time]bool, isWork func(time.Time) bool, bound int) (count int, open bool) {
	for d, i := from.AddDate(0, 0, step), 0; i < bound; d, i = d.AddDate(0, 0, step), i+1 {
		if !isWork(d) {
			continue
		}
		if !approved[d] {
			return count, false
		}
		count++
	}
	return count, true
}

// parseClock parses "HH:MM" (24 hours) into minutes after midnight.
func parseClock(s string) (int, error) {
	if len(s) != 5 || s[2] != ':' {
		return 0, fmt.Errorf("permohonan: %q is not HH:MM", s)
	}
	// Four ASCII digits: Sscanf accepts a sign, a space, and a short or trailing field.
	for _, i := range []int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("permohonan: %q is not HH:MM", s)
		}
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if h > 23 || m > 59 {
		return 0, fmt.Errorf("permohonan: %q is not HH:MM", s)
	}
	return h*60 + m, nil
}
