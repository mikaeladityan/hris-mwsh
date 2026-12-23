// Package calendar is the reader of the calendar for other modules (ADR 0038, docs/modules/calendar BR12 to BR14).
// It answers what one local date is at one location for one employee type: a normal work day, a day off, or a
// half day with its times. The attendance module reads it; it never imports the calendar module (A02, A08).
//
// The reader reads only the database (BR24, C-AC36): it takes no HTTP client and calls no source. It holds no
// table, opens no transaction, and takes no lock. It returns the answer of one statement, so a range read sees one
// consistent state. It returns no shift data: a shift is the business of the attendance module (BR28).
package calendar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// ErrNoCalendar means that the location has no calendar on a date of the question: it has no assignment that
// covers the date, its company has no default calendar, or the location does not exist (BR12). The reader never
// answers with a value from code.
var ErrNoCalendar = errors.New("calendar: no calendar for the location")

// ErrInvalidRange means that the end date is before the start date, or that the range is longer than MaxRangeDays.
var ErrInvalidRange = errors.New("calendar: invalid date range")

// MaxRangeDays is the longest range that ResolveRange reads: one year with a leap day.
const MaxRangeDays = 366

// Effect is what a date means for work.
type Effect string

// The effects of an entry (BR2, BR28). A date with no entry is EffectWork.
const (
	EffectWork Effect = "WORK"
	EffectOff  Effect = "OFF"
	EffectHalf Effect = "HALF"
)

// Day is the answer for one local date.
type Day struct {
	// Date is the question date, at midnight UTC.
	Date time.Time
	// CalendarID is the calendar that applied on the date (BR12).
	CalendarID string
	// EntryID is the live entry that applies. It is empty when no entry matches: a normal work day (BR13).
	// A consumer that stores the id keeps the answer that it used (BR14).
	EntryID string
	// Effect is EffectWork when EntryID is empty.
	Effect Effect
	// WorkFrom and WorkUntil are "HH:MM" and are set only for EffectHalf; either may be nil (BR28).
	WorkFrom  *string
	WorkUntil *string
	// DayTypeID, DayTypeCode, DayTypeName, and EntryName are empty when EntryID is empty.
	DayTypeID   string
	DayTypeCode string
	DayTypeName string
	EntryName   string
}

// HasEntry reports whether an entry applies on the date.
func (d Day) HasEntry() bool { return d.EntryID != "" }

// Resolve answers the question for one local date. employeeTypeID is the id of the employee type of the person;
// an empty value matches the entries for every type only. A live entry for the type wins over one for every type.
// It returns ErrNoCalendar when the location has no calendar on the date (C-AC23).
func Resolve(ctx context.Context, db store.DBTX, locationID, employeeTypeID string, date time.Time) (Day, error) {
	days, err := ResolveRange(ctx, db, locationID, employeeTypeID, date, date)
	if err != nil {
		return Day{}, err
	}
	return days[0], nil
}

// ResolveRange answers the question for every date from `from` to `to`, both included, in date order. The calendar
// can change inside the range: each date uses the assignment that covers it (BR11, BR12). It returns ErrNoCalendar
// when any date has no calendar, and ErrInvalidRange for a bad range.
func ResolveRange(ctx context.Context, db store.DBTX, locationID, employeeTypeID string, from, to time.Time) ([]Day, error) {
	from, to = civil(from), civil(to)
	if to.Before(from) || int(to.Sub(from).Hours()/24)+1 > MaxRangeDays {
		return nil, ErrInvalidRange
	}
	rows, err := store.New(db).ResolveCalendarDays(ctx, store.ResolveCalendarDaysParams{
		LocationID: locationID, EmployeeTypeID: employeeTypeID,
		FromDate: pgtype.Date{Time: from, Valid: true}, ToDate: pgtype.Date{Time: to, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("calendar: resolve %s: %w", locationID, err)
	}
	if len(rows) == 0 {
		return nil, ErrNoCalendar // the location does not exist
	}
	out := make([]Day, 0, len(rows))
	for _, r := range rows {
		calendarID := r.AssignedCalendarID
		if !calendarID.Valid {
			calendarID = r.DefaultCalendarID
		}
		if !calendarID.Valid {
			return nil, ErrNoCalendar
		}
		day := Day{Date: civil(r.Day.Time), CalendarID: calendarID.String, Effect: EffectWork}
		if r.EntryID.Valid && r.Effect.Valid {
			day.EntryID = r.EntryID.String
			day.Effect = Effect(r.Effect.CalendarEffect)
			day.WorkFrom, day.WorkUntil = clock(r.WorkFrom), clock(r.WorkUntil)
			day.DayTypeID, day.DayTypeCode, day.DayTypeName = r.DayTypeID.String, r.DayTypeCode.String, r.DayTypeName.String
			day.EntryName = r.EntryName.String
		}
		out = append(out, day)
	}
	return out, nil
}

func civil(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// clock formats a TIME column as "HH:MM"; nil for NULL.
func clock(t pgtype.Time) *string {
	if !t.Valid {
		return nil
	}
	minutes := t.Microseconds / int64(time.Minute/time.Microsecond)
	text := fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
	return &text
}
