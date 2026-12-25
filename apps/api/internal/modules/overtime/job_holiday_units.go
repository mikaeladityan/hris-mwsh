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

// windowsEnd is the latest end of the planned windows. It is the zero time when no window has a length.
func windowsEnd(windows []HolidayWindow) time.Time {
	var last time.Time
	for _, w := range windows {
		if w.End.After(w.Start) && w.End.After(last) {
			last = w.End
		}
	}
	return last
}

// rosterPairDates lists the local dates that the job asks attendance for: the day before the roster day, the roster day,
// and every date up to the local date of the last minute of the last window. A pair is stored under the date of its Clock
// In, so a shift 22:00 to 02:00 has pairs under the roster day and under the day after it (BR12, tobo-r1-s24-F2).
func rosterPairDates(windows []HolidayWindow, date time.Time, zone *time.Location) []time.Time {
	from, to := date.AddDate(0, 0, -1), date
	for _, w := range windows {
		if !w.End.After(w.Start) {
			continue
		}
		f, t := touchedRange(w.Start, w.End, zone)
		if f.Before(from) {
			from = f
		}
		if t.After(to) {
			to = t
		}
	}
	var dates []time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d)
	}
	return dates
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
