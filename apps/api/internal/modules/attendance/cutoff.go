package attendance

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// cutoffParams are the two Settings values of the cut-off: the Clock In window of the next work and the hours after the
// planned end (BR15). The caller reads them through the Settings reader.
type cutoffParams struct {
	WindowBefore time.Duration // attendance.clock_in.window_before_minutes
	AfterEnd     time.Duration // attendance.clock_out.cutoff_hours_after_end
}

// clockOutCutoff is the later of the planned end and the earlier of (the next window opening) and (the planned end plus
// the hours) (BR15, flow.md → The cut-off of a Clock Out). With no next planned work, only the planned end plus the
// hours counts. The cut-off is never before the planned end, so a next period that opens earlier (a split day) does not
// shorten this one (AC79).
func clockOutCutoff(plannedEnd time.Time, nextStart *time.Time, p cutoffParams) time.Time {
	limit := plannedEnd.Add(p.AfterEnd)
	if nextStart != nil {
		if opens := nextStart.Add(-p.WindowBefore); opens.Before(limit) {
			limit = opens
		}
	}
	if limit.Before(plannedEnd) {
		return plannedEnd
	}
	return limit
}

// clockOutOpen reports whether a Clock Out is accepted: the server time is before the cut-off (AC19, AC65: the cut-off
// instant itself is refused).
func clockOutOpen(now, cutoff time.Time) bool { return now.Before(cutoff) }

// clockOutCutoffFor reads the next planned start of the employee after the start of this period and computes the
// cut-off. The reader looks 14 days ahead (change request S4). The status job and the Clock Out service both call this
// one function, so a test with a fake reader and a fake clock proves AC19, AC65, AC66, AC79, and AC80 once.
func clockOutCutoffFor(ctx context.Context, reader PlannedReader, d plannedwork.DBTX, employeeID string, w plannedWindow, p cutoffParams) (time.Time, error) {
	next, found, err := reader.NextPlannedStart(ctx, d, employeeID, w.Start)
	if err != nil {
		return time.Time{}, fmt.Errorf("attendance: next planned start of %s: %w", employeeID, err)
	}
	if !found {
		return clockOutCutoff(w.End, nil, p), nil
	}
	return clockOutCutoff(w.End, &next, p), nil
}
