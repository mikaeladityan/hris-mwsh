package plannedwork

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// rangeMaxDays is the longest range that the range reads accept. It is a bound of the read, not a business value:
// the longest consumer is a leave request, which the Settings key leave.type.max_days_per_request caps at 366.
const rangeMaxDays = 732

// ErrInvalidRange means the range ends before it starts, or it is longer than rangeMaxDays.
var ErrInvalidRange = errors.New("plannedwork: invalid date range")

// Window is one planned work period of a date in the zone of the work location. StartsAt and EndsAt are UTC
// instants; they are zero when the employee has no placement location on the date (no zone). The window of a shift
// that runs past midnight ends on the next local date (BR7).
type Window struct {
	OccurrenceNo int
	LocalStart   string
	LocalEnd     string
	EndsNextDay  bool
	StartsAt     time.Time
	EndsAt       time.Time
}

// Day is the planned work of one employee on one date, as the range reads answer it. Status and Reason are those of
// ResolveWork. Windows lists every period of a PLANNED date in time order, after the calendar step, and is empty for
// any other status.
type Day struct {
	Date             time.Time
	Status           Status
	Reason           Reason
	Windows          []Window
	ExceptionID      string
	ExceptionSource  ExceptionSource
	HolidayWork      bool
	CalendarEntryIDs []string
}

// Works is true when the date has planned work. A rest day, a calendar OFF day, a day off by exception, and a date
// with no schedule do not work.
func (d Day) Works() bool { return d.Status == StatusPlanned }

// checkRange accepts a range of one to rangeMaxDays dates.
func checkRange(from, to time.Time) error {
	if to.Before(from) {
		return fmt.Errorf("%w: the end %s is before the start %s", ErrInvalidRange, to.Format(time.DateOnly), from.Format(time.DateOnly))
	}
	if days := int(to.Sub(from).Hours()/24) + 1; days > rangeMaxDays {
		return fmt.Errorf("%w: %d dates, the bound is %d", ErrInvalidRange, days, rangeMaxDays)
	}
	return nil
}

// countWorking counts the dates that work.
func countWorking(days []Day) int {
	n := 0
	for _, d := range days {
		if d.Works() {
			n++
		}
	}
	return n
}

// CountWorkDays counts the planned work days of the employee from..to, both included, and returns the answer of each
// date (settings delta of time off §5, leave BR9). A rest day, a calendar OFF day, a day off by exception, and a date
// outside the employment do not count; a HALF calendar day counts as one work day. It reads the range in a fixed number
// of queries (see PlannedWindows).
func (r *Reader) CountWorkDays(ctx context.Context, d DBTX, employeeID string, from, to time.Time) (int, []Day, error) {
	days, err := r.PlannedWindows(ctx, d, employeeID, from, to)
	if err != nil {
		return 0, nil, err
	}
	return countWorking(days), days, nil
}

// PlannedWindows returns the planned work of the employee on each date from..to, both included, with the UTC
// window of each period. It follows the same rules as ResolveWork (roster entry, day exception, pattern, calendar),
// because both run the same resolution on rows from the database or from memory.
//
// It reads the employment period, the roster entries, the day exceptions, and the placement boundaries of the whole
// range, then the assignments, the pattern versions, the weekday rows, and the calendar of each part of the range
// where the placement does not change. The number of queries depends on the number of placement changes, never on
// the number of dates (D09). A calendar port without RangeCalendar is read once for each date.
//
// Overtime asks for the day before its window start, because a shift of that day can run past midnight.
func (r *Reader) PlannedWindows(ctx context.Context, d DBTX, employeeID string, from, to time.Time) ([]Day, error) {
	from, to = dateOf(from), dateOf(to)
	if err := checkRange(from, to); err != nil {
		return nil, err
	}
	q := store.New(d)
	period, err := q.GetEmploymentPeriod(ctx, employeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEmployeeNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read employment period: %w", err)
	}
	pgFrom, pgTo := pgtype.Date{Time: from, Valid: true}, pgtype.Date{Time: to, Valid: true}
	entries, err := q.ListEffectiveRosterEntriesRange(ctx, store.ListEffectiveRosterEntriesRangeParams{EmployeeID: employeeID, FromDate: pgFrom, ToDate: pgTo})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read roster entries: %w", err)
	}
	exceptions, err := q.ListLiveDayExceptionsRange(ctx, store.ListLiveDayExceptionsRangeParams{EmployeeID: employeeID, FromDate: pgFrom, ToDate: pgTo})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read day exceptions: %w", err)
	}
	boundaries, err := q.ListPlacementBoundaries(ctx, store.ListPlacementBoundariesParams{Ids: []string{employeeID}, FromDate: pgFrom, ToDate: pgTo})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read placement boundaries: %w", err)
	}

	whole := rangeLoad{employeeID: employeeID, period: period, entries: entries, exceptions: exceptions}
	out := make([]Day, 0, int(to.Sub(from).Hours()/24)+1)
	start := from
	for _, b := range append(boundaries, pgtype.Date{Time: to.AddDate(0, 0, 1), Valid: true}) {
		next := dateOf(b.Time)
		part, err := r.planPart(ctx, d, q, whole, start, next.AddDate(0, 0, -1))
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
		start = next
	}
	return out, nil
}

// rangeLoad is what the whole range shares: the employee, the employment period, and the rows that do not depend on
// the placement.
type rangeLoad struct {
	employeeID string
	period     store.GetEmploymentPeriodRow
	entries    []store.ListEffectiveRosterEntriesRangeRow
	exceptions []store.ListLiveDayExceptionsRangeRow
}

// planPart plans the dates from..to, for which the employee keeps the placement of the date from.
func (r *Reader) planPart(ctx context.Context, d DBTX, q *store.Queries, whole rangeLoad, from, to time.Time) ([]Day, error) {
	where, found, err := r.placements.EffectivePlacement(ctx, d, whole.employeeID, from)
	if err != nil {
		return nil, fmt.Errorf("plannedwork: %w", err)
	}
	if !found {
		return nil, ErrEmployeeNotFound
	}
	zone, zoneName, err := zoneOf(ctx, q, where.LocationID)
	if err != nil {
		return nil, err
	}
	pgFrom, pgTo := pgtype.Date{Time: from, Valid: true}, pgtype.Date{Time: to, Valid: true}
	assignments, err := q.ListCoveringAssignmentsRange(ctx, store.ListCoveringAssignmentsRangeParams{
		DivisionID: where.DivisionID, CompanyID: where.CompanyID, EmployeeID: whole.employeeID, EmployeeTypeID: where.EmployeeTypeID,
		PositionID: where.PositionID, LocationID: where.LocationID, FromDate: pgFrom, ToDate: pgTo,
	})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read assignments: %w", err)
	}
	patternIDs := make([]string, 0, len(assignments))
	for _, a := range assignments {
		patternIDs = append(patternIDs, a.PatternID)
	}
	versions, err := q.ListPatternVersionsRange(ctx, store.ListPatternVersionsRangeParams{PatternIds: patternIDs, FromDate: pgFrom, ToDate: pgTo})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read pattern versions: %w", err)
	}
	versionIDs := make([]string, 0, len(versions))
	for _, v := range versions {
		versionIDs = append(versionIDs, v.ID)
	}
	dayRows, err := q.ListPatternDayRowsOfVersions(ctx, versionIDs)
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read pattern days: %w", err)
	}
	calendar, err := r.calendarRange(ctx, d, where.CompanyID, where.LocationID, from, to)
	if err != nil {
		return nil, err
	}
	reads := newRangeReads(whole.entries, whole.exceptions, assignments, versions, dayRows)
	return r.planDays(ctx, d, reads, rangePart{
		employeeID: whole.employeeID, from: from, to: to, where: where, zone: zone, zoneName: zoneName,
		calendar: calendar, period: whole.period,
	})
}

// calendarRange reads the calendar entries of the dates from..to, keyed by date. It uses RangeCalendar when the port
// has it, and one DayEntries call for each date otherwise.
func (r *Reader) calendarRange(ctx context.Context, d DBTX, companyID, locationID string, from, to time.Time) (map[time.Time][]CalendarDay, error) {
	out := map[time.Time][]CalendarDay{}
	if rc, ok := r.calendar.(RangeCalendar); ok {
		got, err := rc.RangeEntries(ctx, d, companyID, locationID, from, to)
		if err != nil {
			return nil, fmt.Errorf("plannedwork: read calendar: %w", err)
		}
		for day, entries := range got {
			out[dateOf(day)] = entries
		}
		return out, nil
	}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		entries, err := r.calendar.DayEntries(ctx, d, companyID, locationID, day)
		if err != nil {
			return nil, fmt.Errorf("plannedwork: read calendar: %w", err)
		}
		if len(entries) > 0 {
			out[day] = entries
		}
	}
	return out, nil
}

// rangePart is one part of a range with one placement.
type rangePart struct {
	employeeID string
	from, to   time.Time
	where      settings.Placement
	zone       *time.Location
	zoneName   string
	calendar   map[time.Time][]CalendarDay
	period     store.GetEmploymentPeriodRow
}

// planDays resolves each date of the part through reads, then the calendar, with no query of its own. It is
// ResolveWork without the work place step (BR47), which no range reader needs.
func (r *Reader) planDays(ctx context.Context, d DBTX, reads dayReads, p rangePart) ([]Day, error) {
	zone := p.zone
	if zone == nil {
		zone = time.UTC
	}
	subject := settings.Subject{
		EmployeeID: p.employeeID, CompanyID: p.where.CompanyID, LocationID: p.where.LocationID, DivisionID: p.where.DivisionID,
		PositionID: p.where.PositionID, EmployeeTypeID: p.where.EmployeeTypeID,
	}
	var out []Day
	for date := p.from; !date.After(p.to); date = date.AddDate(0, 0, 1) {
		base := Answer{WorkDate: date, TimeZone: p.zoneName}
		if outsidePeriod(p.period, date, zone) {
			out = append(out, dayOf(noMatch(base, ReasonOutsideEmployment)))
			continue
		}
		in := calendarInput{subject: subject}
		occ, err := r.resolveBase(ctx, reads, base, p.where, &in)
		if err != nil {
			return nil, err
		}
		if occ[0].Status != StatusPlanned && occ[0].Status != StatusDayOff {
			out = append(out, dayOf(occ[0]))
			continue
		}
		in.days = p.calendar[date]
		if occ, err = r.applyCalendar(ctx, d, occ, in); err != nil {
			return nil, err
		}
		if p.zoneName != "" {
			for i := range occ {
				occ[i].setInstants(zone, p.zoneName)
			}
		}
		out = append(out, dayOf(assemble(occ)))
	}
	return out, nil
}

// dayOf turns an answer into the Day of the range reads.
func dayOf(a Answer) Day {
	day := Day{
		Date: a.WorkDate, Status: a.Status, Reason: a.Reason, ExceptionID: a.ExceptionID, ExceptionSource: a.ExceptionSource,
		HolidayWork: a.HolidayWork, CalendarEntryIDs: a.CalendarEntryIDs,
	}
	if a.Status != StatusPlanned {
		return day
	}
	occurrences := a.Occurrences
	if len(occurrences) == 0 {
		occurrences = []Answer{a}
	}
	for _, o := range occurrences {
		day.Windows = append(day.Windows, Window{
			OccurrenceNo: o.OccurrenceNo, LocalStart: o.LocalStart, LocalEnd: o.LocalEnd, EndsNextDay: o.EndsNextDay,
			StartsAt: o.StartsAt, EndsAt: o.EndsAt,
		})
	}
	return day
}
