package plannedwork

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// calendarInput is what the calendar step needs besides the answer.
type calendarInput struct {
	days []CalendarDay
	// fromEntry is true when a roster entry gave the answer. An entry stands on a WORK day (BR9 is about a pattern).
	fromEntry bool
	// exception is true when a day exception gave the answer. A WORK entry never turns an exception day off into a
	// substitute day: the day off was asked for.
	exception bool
	// substituteStart and substituteEnd are the substitute day hours of the pattern version (BR9), or empty.
	substituteStart, substituteEnd string
	subject                        settings.Subject
}

// applyCalendar changes the answer by the calendar entries of the date (BR8 to BR10). It only touches an answer
// that has a window state (PLANNED or DAY_OFF): NO_SCHEDULE_MATCH and SCHEDULE_AMBIGUOUS stay as they are.
//
// A date with several periods (BR62): an OFF entry gives one DAY_OFF answer; a HALF entry cuts each period and
// drops a period with an empty intersection; the substitute day (BR9) is one period.
func (r *Reader) applyCalendar(ctx context.Context, d DBTX, occ []Answer, in calendarInput) ([]Answer, error) {
	first := occ[0]
	if len(in.days) == 0 || (first.Status != StatusPlanned && first.Status != StatusDayOff) {
		return occ, nil
	}
	var off, work bool
	var half *CalendarDay
	var ids []string
	for i, day := range in.days {
		ids = append(ids, day.EntryID)
		switch day.Effect {
		case CalendarOff:
			off = true
		case CalendarHalf:
			if half == nil {
				half = &in.days[i]
			}
		case CalendarWork:
			work = true
		}
	}
	for i := range occ {
		occ[i].CalendarEntryIDs = append(occ[i].CalendarEntryIDs, ids...)
	}
	first = occ[0]
	switch {
	case off:
		// BR8: no plan, unless a roster entry works the day.
		if in.fromEntry && first.Status == StatusPlanned {
			for i := range occ {
				occ[i].HolidayWork = true
			}
			return occ, nil
		}
		first.Status = StatusDayOff
		first.clearWindow()
		return []Answer{first}, nil
	case half != nil:
		if first.Status != StatusPlanned {
			return occ, nil
		}
		var kept []Answer
		for _, a := range occ {
			cut, err := r.applyHalfDay(ctx, d, a, *half, in.subject)
			if err != nil {
				return nil, err
			}
			if cut.Status == StatusPlanned {
				kept = append(kept, cut)
			}
		}
		if len(kept) == 0 {
			first.Status = StatusDayOff
			first.Reason = ReasonHalfDayNoOverlap
			first.clearWindow()
			return []Answer{first}, nil
		}
		return kept, nil
	case work:
		// BR9: a working day on a weekly day off of the pattern uses the substitute day hours.
		a := first
		if in.fromEntry || in.exception || a.Status != StatusDayOff {
			return occ, nil
		}
		start, okStart := minutesOf(in.substituteStart)
		end, okEnd := minutesOf(in.substituteEnd)
		if !okStart || !okEnd {
			a.Status = StatusSubstituteUndefined
			return []Answer{a}, nil
		}
		a.Status = StatusPlanned
		a.OccurrenceNo = 1
		a.setWindow(start, end)
		return []Answer{a}, nil
	}
	return occ, nil
}

// applyHalfDay intersects the window with the bounds of a HALF entry (BR10). The break counts only when the
// window is longer than the Settings limit of continuous work. An empty intersection is a day off.
func (r *Reader) applyHalfDay(ctx context.Context, d DBTX, a Answer, half CalendarDay, subject settings.Subject) (Answer, error) {
	if a.Status != StatusPlanned {
		return a, nil
	}
	start, end, ok := a.window()
	if !ok {
		return a, nil
	}
	if from, ok := minutesOf(half.WorkFrom); ok && from > start {
		start = from
	}
	if until, ok := minutesOf(half.WorkUntil); ok && until < end {
		end = until
	}
	if start >= end {
		a.Status = StatusDayOff
		a.Reason = ReasonHalfDayNoOverlap
		a.clearWindow()
		return a, nil
	}
	limit, err := r.breakLimit(ctx, d, subject, &a)
	if err != nil {
		return Answer{}, err
	}
	if end-start <= limit {
		a.BreakMinutes = ptr(0)
	}
	a.setWindow(start, end)
	return a, nil
}

// breakLimit reads the continuous work after which a break counts (BR10, BR20) and records the version id.
func (r *Reader) breakLimit(ctx context.Context, d DBTX, subject settings.Subject, a *Answer) (int, error) {
	if r.settings == nil {
		return 0, errors.New("plannedwork: a half day needs the Settings reader: pass WithSettings")
	}
	got, err := r.settings.Resolve(ctx, d, KeyBreakMinContinuousMinutes, subject, a.WorkDate)
	if err != nil {
		return 0, fmt.Errorf("plannedwork: read %s: %w", KeyBreakMinContinuousMinutes, err)
	}
	var limit int
	if err := json.Unmarshal(got.Value, &limit); err != nil {
		return 0, fmt.Errorf("plannedwork: read %s: %w", KeyBreakMinContinuousMinutes, err)
	}
	a.SettingsVersionIDs = append(a.SettingsVersionIDs, got.VersionID)
	return limit, nil
}
