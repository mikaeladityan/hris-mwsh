package attendance

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Time off in the daily judgment (docs/modules/attendance/delta-time-off.md §3). The judgment reads the approved claims of
// a day through timeoffports.TimeOffReader. It never locks or writes anything of leave or permohonan (A03, A08).

// dayEffect is what the approved claims of one date do to the judgment.
type dayEffect struct {
	// Excused is a whole excused day: one FULL claim that excuses attendance, or an excusing MORNING and AFTERNOON pair.
	Excused bool
	// CutMorning and CutAfternoon cut one excused half from the planned window. They are false when Excused is true.
	CutMorning, CutAfternoon bool
}

// cuts reports whether the planned window changes.
func (e dayEffect) cuts() bool { return e.CutMorning || e.CutAfternoon }

// combineClaims gives the effect of the claims of one date. A claim with ExcusesAttendance false changes nothing, so a half
// that does not excuse keeps its work window (top1-s0-F13).
func combineClaims(claims []timeoffports.TimeOffClaim) dayEffect {
	var full, morning, afternoon bool
	for _, c := range claims {
		if !c.ExcusesAttendance {
			continue
		}
		switch c.Slot {
		case timeoffports.SlotFull:
			full = true
		case timeoffports.SlotMorning:
			morning = true
		case timeoffports.SlotAfternoon:
			afternoon = true
		}
	}
	if full || (morning && afternoon) {
		return dayEffect{Excused: true}
	}
	return dayEffect{CutMorning: morning, CutAfternoon: afternoon}
}

// cut removes the excused half from the planned window. The half is by planned duration, not by the clock noon. A window
// with no planned hours is ignored. For a FLEXIBLE day the latest start moves with a cut start and the required minutes
// halve. It returns a copy; the input stays as it is.
func (w plannedWindow) cut(e dayEffect) plannedWindow {
	half := w.End.Sub(w.Start) / 2
	if !e.cuts() || half <= 0 {
		return w
	}
	out := w
	if e.CutMorning {
		out.Start = w.Start.Add(half)
		if w.LatestStart != nil {
			latest := w.LatestStart.Add(half)
			out.LatestStart = &latest
		}
	}
	if e.CutAfternoon {
		out.End = w.End.Add(-half)
	}
	if w.RequiredMinutes != nil {
		n := *w.RequiredMinutes / 2
		out.RequiredMinutes = &n
	}
	return out
}

// noTimeOff is the reader of a service that has no TimeOffReader yet. internal/app binds the real reader (plan T66). It
// answers no claim, which is the behavior before time off existed (assumption A4 of attendance).
type noTimeOff struct{}

func (noTimeOff) TimeOffForDates(context.Context, timeoffports.DBTX, []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	return map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}, nil
}

// timeOffFor reads the approved claims of a batch of pairs in one call. The map is never nil.
func (s *service) timeOffFor(ctx context.Context, d timeoffports.DBTX, pairs []timeoffports.EmployeeDate) (map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim, error) {
	var reader timeoffports.TimeOffReader = noTimeOff{}
	if s.TimeOff != nil {
		reader = s.TimeOff
	}
	claims, err := reader.TimeOffForDates(ctx, d, pairs)
	if err != nil {
		return nil, fmt.Errorf("attendance: read the time off: %w", err)
	}
	if claims == nil {
		claims = map[timeoffports.EmployeeDate][]timeoffports.TimeOffClaim{}
	}
	return claims, nil
}

// pairOf is the employee and date key of a record. The date is a civil date at midnight UTC, as civil() gives.
func pairOf(employeeID string, workDate time.Time) timeoffports.EmployeeDate {
	y, m, d := workDate.Date()
	return timeoffports.EmployeeDate{EmployeeID: employeeID, Date: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}
