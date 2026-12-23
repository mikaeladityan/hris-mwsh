package plannedwork

import (
	"context"
	"time"
)

// CalendarEffect is the effect of a calendar day entry on the planned work (BR8 to BR10).
type CalendarEffect string

// The effects. The calendar module owns the names (calendar BR2).
const (
	CalendarOff  CalendarEffect = "OFF"
	CalendarWork CalendarEffect = "WORK"
	CalendarHalf CalendarEffect = "HALF"
)

// CalendarDay is one calendar entry that covers a date for a company and a location. WorkFrom and WorkUntil
// are the local bounds "HH:MM" of a HALF entry; either may be empty.
type CalendarDay struct {
	EntryID   string
	Effect    CalendarEffect
	WorkFrom  string
	WorkUntil string
}

// Calendar is the calendar port (plan N6). The calendar reader of `feature/calendar-privacy` is not on this base,
// so the default answers "none". Its real reader replaces the default in that pipeline, and internal/app wires it.
// The shape here is the schedule side of design assumption A4: a list of the entries that cover the date.
// Several entries with different effects: OFF beats HALF, and HALF beats WORK.
type Calendar interface {
	DayEntries(ctx context.Context, d DBTX, companyID, locationID string, day time.Time) ([]CalendarDay, error)
}

// NoCalendar is the default calendar port: no entry covers any date.
type NoCalendar struct{}

// DayEntries answers none.
func (NoCalendar) DayEntries(context.Context, DBTX, string, string, time.Time) ([]CalendarDay, error) {
	return nil, nil
}

// EmployeeDate is one employee on one calendar date.
type EmployeeDate struct {
	EmployeeID string
	Date       time.Time
}

// AttendancePort is the attendance port (BR34, plan N6). A service calls it once for a batch of pairs, inside its
// transaction after the roster locks. The result holds the pairs that have attendance. The `attendance` module
// implements it later and internal/app wires it; until then the default answers "none".
type AttendancePort interface {
	WithAttendance(ctx context.Context, d DBTX, pairs []EmployeeDate) (map[EmployeeDate]bool, error)
}

// NoAttendance is the default attendance port: no pair has attendance, so nothing is blocked.
type NoAttendance struct{}

// WithAttendance answers none.
func (NoAttendance) WithAttendance(context.Context, DBTX, []EmployeeDate) (map[EmployeeDate]bool, error) {
	return map[EmployeeDate]bool{}, nil
}

var (
	_ Calendar       = NoCalendar{}
	_ AttendancePort = NoAttendance{}
)
