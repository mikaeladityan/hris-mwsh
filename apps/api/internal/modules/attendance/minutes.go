package attendance

import (
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// plannedWindow is the planned work of one occurrence, as the record stores it (data.md → attendance_records). Start and
// End are UTC instants. LatestStart and RequiredMinutes are set for a FLEXIBLE answer only (BR13, A5).
type plannedWindow struct {
	Start, End      time.Time
	LatestStart     *time.Time
	RequiredMinutes *int
}

// referenceStart is the instant that late minutes count from: the latest start of a FLEXIBLE day, else the planned start
// (BR13).
func (w plannedWindow) referenceStart() time.Time {
	if w.LatestStart != nil {
		return *w.LatestStart
	}
	return w.Start
}

// referenceEnd is the instant that early-leave minutes count to: the Clock In plus the required minutes for a FLEXIBLE
// day, else the planned end (BR13).
func (w plannedWindow) referenceEnd(clockIn time.Time) time.Time {
	if w.RequiredMinutes != nil {
		return clockIn.Add(time.Duration(*w.RequiredMinutes) * time.Minute)
	}
	return w.End
}

// windowOf reads the planned window out of one occurrence of the reader answer. The window of a HALF calendar day is
// the one that the reader gives (BR17), so no calendar logic lives here.
func windowOf(a plannedwork.Answer) (plannedWindow, error) {
	w := plannedWindow{Start: a.StartsAt, End: a.EndsAt}
	if a.Kind != plannedwork.KindFlexible {
		return w, nil
	}
	zone, err := time.LoadLocation(a.TimeZone)
	if err != nil {
		return plannedWindow{}, fmt.Errorf("attendance: time zone %q of the planned work: %w", a.TimeZone, err)
	}
	if a.LatestStart != "" {
		clock, err := time.Parse("15:04", a.LatestStart)
		if err != nil {
			return plannedWindow{}, fmt.Errorf("attendance: latest start %q of the planned work: %w", a.LatestStart, err)
		}
		y, m, d := a.WorkDate.Date()
		latest := time.Date(y, m, d, clock.Hour(), clock.Minute(), 0, 0, zone)
		w.LatestStart = &latest
	}
	w.RequiredMinutes = a.RequiredMinutes
	return w, nil
}

// minutesCeil is the whole minutes of d, rounded up. A negative duration is 0.
func minutesCeil(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int((d + time.Minute - 1) / time.Minute)
}

// lateMinutes is the minutes from the reference start to the Clock In, rounded up, minus the tolerance. It is never
// negative (BR13).
func lateMinutes(referenceStart, clockIn time.Time, toleranceMinutes int) int {
	return max(0, minutesCeil(clockIn.Sub(referenceStart))-toleranceMinutes)
}

// earlyLeaveMinutes is the minutes from the Clock Out to the reference end, rounded up, minus the tolerance. It is never
// negative (BR13).
func earlyLeaveMinutes(clockOut, referenceEnd time.Time, toleranceMinutes int) int {
	return max(0, minutesCeil(referenceEnd.Sub(clockOut))-toleranceMinutes)
}

// clockInOpen reports whether a Clock In is inside the window: it opens `before` the planned start, and closes at the
// planned end (BR3). The opening instant is inside the window, the closing instant is not.
func clockInOpen(now, plannedStart, plannedEnd time.Time, before time.Duration) bool {
	return !now.Before(plannedStart.Add(-before)) && now.Before(plannedEnd)
}
