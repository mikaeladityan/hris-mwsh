package overtime

import (
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// The pure math of holiday work (plan T59, BR11, BR12, flow.md section 6 rules 1 and 3).

// maxWorkedMinutes is the upper bound of overtime_holiday_work.worked_minutes (CHECK overtime_holiday_work_minutes_check).
// It is a column bound of the schema, not a business value.
const maxWorkedMinutes = 1440

// HolidayWindow is one planned work window of a roster day, in UTC instants.
type HolidayWindow struct {
	Start, End time.Time
}

// holidayUnits returns the compensatory units of a holiday work day (BR12). The test is integer math with no division:
// 100 x worked >= reference x full percent gives 2 units, 100 x worked >= reference x half percent gives 1, else 0. The
// percents are Settings values: the caller reads them.
func holidayUnits(worked, reference, fullPercent, halfPercent int) int32 {
	scaled := 100 * int64(worked)
	switch {
	case scaled >= int64(reference)*int64(fullPercent):
		return 2
	case scaled >= int64(reference)*int64(halfPercent):
		return 1
	default:
		return 0
	}
}

// windowsMinutes is the reference length of the planned windows of a roster day. The break is not subtracted.
func windowsMinutes(windows []HolidayWindow) int {
	var total time.Duration
	for _, w := range windows {
		if w.End.After(w.Start) {
			total += w.End.Sub(w.Start)
		}
	}
	return int(total / time.Minute)
}

// workedInWindows is the worked minutes of a roster day: the pairs that attendance returned, clipped to each planned
// window (BR12). A gap between two pairs and an open pair add nothing (clipMinutes).
func workedInWindows(windows []HolidayWindow, pairs []attendanceports.WorkedInterval) int {
	total := 0
	for _, w := range windows {
		minutes, _ := clipMinutes(w.Start, w.End, pairs)
		total += minutes
	}
	return total
}

// clampWorked keeps worked minutes inside the column bound, so one odd batch cannot fail the whole job run.
func clampWorked(minutes int) int {
	if minutes > maxWorkedMinutes {
		return maxWorkedMinutes
	}
	return minutes
}
