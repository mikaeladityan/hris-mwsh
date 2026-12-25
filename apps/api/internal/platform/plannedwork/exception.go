package plannedwork

import "fmt"

// The kinds of a day exception. They equal the CHECK of schedule_day_exceptions.
const (
	exceptionKindDayOff      = "DAY_OFF"
	exceptionKindCustomHours = "CUSTOM_HOURS"
)

// dayException is one live row of schedule_day_exceptions (schedule delta of time off §1). The local times are
// "HH:MM" with no zone, and empty for a day off.
type dayException struct {
	id, kind, source, localStart, localEnd string
}

// exceptionAnswer answers from a day exception. A day off is a DAY_OFF answer. Custom hours are one PLANNED period
// with a fixed window; an end before the start runs into the next day. Both carry the exception id and
// source. A row that breaks the table CHECK is a broken record and fails the read, and so does a row with the same
// start and end (schedule delta-time-off.md: the two hours differ).
func exceptionAnswer(out Answer, e dayException) (Answer, error) {
	out.ExceptionID, out.ExceptionSource = e.id, ExceptionSource(e.source)
	switch e.kind {
	case exceptionKindDayOff:
		out.Status = StatusDayOff
		return out, nil
	case exceptionKindCustomHours:
		start, okStart := minutesOf(e.localStart)
		end, okEnd := minutesOf(e.localEnd)
		if !okStart || !okEnd {
			return Answer{}, fmt.Errorf("plannedwork: day exception %s has no valid custom hours", e.id)
		}
		if end == start {
			return Answer{}, fmt.Errorf("plannedwork: day exception %s has the same start and end", e.id)
		}
		if end < start {
			end += 1440
		}
		out.Status = StatusPlanned
		out.Kind = KindFixed
		out.OccurrenceNo = 1
		out.setWindow(start, end)
		out.BreakMinutes, out.BreakPaid = ptr(0), ptr(false)
		return out, nil
	}
	return Answer{}, fmt.Errorf("plannedwork: day exception %s has the unknown kind %q", e.id, e.kind)
}
