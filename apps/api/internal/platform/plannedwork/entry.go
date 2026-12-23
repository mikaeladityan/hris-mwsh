package plannedwork

import (
	"fmt"
	"time"
)

// minutesOf parses a local time "HH:MM" into minutes after midnight.
func minutesOf(hhmm string) (int, bool) {
	var h, m int
	if len(hhmm) != 5 {
		return 0, false
	}
	if _, err := fmt.Sscanf(hhmm, "%02d:%02d", &h, &m); err != nil {
		return 0, false
	}
	return h*60 + m, true
}

// clock formats minutes after midnight as "HH:MM". A value of 1440 or more wraps to the next day.
func clock(minutes int) string {
	minutes %= 1440
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// window returns the planned window as minutes after midnight of WorkDate. The end is past 1440 for a window
// that ends the next day. ok is false when the answer has no window.
func (a Answer) window() (start, end int, ok bool) {
	start, okStart := minutesOf(a.LocalStart)
	end, okEnd := minutesOf(a.LocalEnd)
	if !okStart || !okEnd {
		return 0, 0, false
	}
	if a.EndsNextDay {
		end += 1440
	}
	return start, end, true
}

// setWindow writes a window in minutes after midnight into the answer and keeps the planned minutes equal to its
// length. The break fields are left to the caller.
func (a *Answer) setWindow(start, end int) {
	a.LocalStart = clock(start)
	a.LocalEnd = clock(end)
	a.EndsNextDay = end >= 1440
	a.PlannedMinutes = ptr(end - start)
}

// clearWindow removes the window and everything that describes it.
func (a *Answer) clearWindow() {
	a.LocalStart, a.LocalEnd, a.EarliestStart, a.LatestStart, a.ShiftCode = "", "", "", "", ""
	a.EndsNextDay = false
	a.PlannedMinutes, a.BreakMinutes, a.BreakPaid, a.RequiredMinutes = nil, nil, nil, nil
	// A day off carries no work place (BR47) and no period.
	a.OccurrenceNo, a.Occurrences = 0, nil
	a.WorkMode, a.WorkModeSource, a.WfaAreaID, a.WfaAreaName, a.ArrangementItemID = WorkModeNone, SourceNone, "", "", ""
}

// setInstants fills the zone and the UTC instants of the window (BR7). The work date is the local date of the
// start, so the end of a cross-midnight shift is on the next local date.
func (a *Answer) setInstants(zone *time.Location, zoneName string) {
	a.TimeZone = zoneName
	start, end, ok := a.window()
	if !ok || zone == nil {
		return
	}
	y, m, d := a.WorkDate.Date()
	a.StartsAt = time.Date(y, m, d, 0, start, 0, 0, zone).UTC()
	a.EndsAt = time.Date(y, m, d, 0, end, 0, 0, zone).UTC()
}
