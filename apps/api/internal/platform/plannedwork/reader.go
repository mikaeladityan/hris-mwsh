package plannedwork

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Reader answers "what is planned for this employee on this date" (BR4 to BR10, BR19). It reads only, takes
// no lock, and holds no business value: every hour comes from a row and every limit from Settings (BR20).
// Several goroutines may share it.
type Reader struct {
	placements placement.Source
	settings   *settings.Reader
	calendar   Calendar
}

// Option configures a Reader.
type Option func(*Reader)

// WithSettings gives the reader the Settings reader. A half day (BR10) needs it.
func WithSettings(s *settings.Reader) Option { return func(r *Reader) { r.settings = s } }

// WithCalendar replaces the default calendar port, which answers "none" (plan N6).
func WithCalendar(c Calendar) Option { return func(r *Reader) { r.calendar = c } }

// NewReader returns a Reader.
func NewReader(opts ...Option) *Reader {
	r := &Reader{calendar: NoCalendar{}}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// ResolveWork returns the planned work of the employee on the local date (BR19). The caller passes a pool or a
// transaction and owns it. The date is read as a calendar date: its clock and zone are ignored.
//
// The order is: the employment period (BR39); a roster entry that readers may use (BR5, BR33); else the pattern of
// the nearest level (BR4); a SHIFT pattern with no entry answers NO_ROSTER_ENTRY. The calendar entries of the date
// then change a planned or day-off answer (BR8 to BR10). It never picks one of several matches: more than one
// entry, or more than one assignment at the winning level, answers SCHEDULE_AMBIGUOUS (BR6).
func (r *Reader) ResolveWork(ctx context.Context, d DBTX, employeeID string, workDate time.Time) (Answer, error) {
	day := dateOf(workDate)
	where, found, err := r.placements.EffectivePlacement(ctx, d, employeeID, day)
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: %w", err)
	}
	if !found {
		return Answer{}, ErrEmployeeNotFound
	}
	q := store.New(d)
	zone, zoneName, err := zoneOf(ctx, q, where.LocationID)
	if err != nil {
		return Answer{}, err
	}
	out := Answer{WorkDate: day, TimeZone: zoneName}

	outside, err := outsideEmployment(ctx, q, employeeID, day, zone)
	if err != nil {
		return Answer{}, err
	}
	if outside {
		return noMatch(out, ReasonOutsideEmployment), nil
	}

	in := calendarInput{subject: settings.Subject{
		EmployeeID: employeeID, CompanyID: where.CompanyID, LocationID: where.LocationID, DivisionID: where.DivisionID,
		PositionID: where.PositionID, EmployeeTypeID: where.EmployeeTypeID,
	}}
	out, err = r.resolveBase(ctx, q, out, where, &in)
	if err != nil {
		return Answer{}, err
	}
	if out.Status != StatusPlanned && out.Status != StatusDayOff {
		return out, nil
	}

	if in.days, err = r.calendar.DayEntries(ctx, d, where.CompanyID, where.LocationID, day); err != nil {
		return Answer{}, fmt.Errorf("plannedwork: read calendar: %w", err)
	}
	if out, err = r.applyCalendar(ctx, d, out, in); err != nil {
		return Answer{}, err
	}
	if zoneName != "" {
		out.setInstants(zone, zoneName)
	}
	return out, nil
}

// resolveBase answers from the roster entry or the pattern, before the calendar. It fills the substitute hours
// and the entry flag of in.
func (r *Reader) resolveBase(ctx context.Context, q *store.Queries, out Answer, where settings.Placement, in *calendarInput) (Answer, error) {
	pgDay := pgtype.Date{Time: out.WorkDate, Valid: true}
	entries, err := q.ListEffectiveRosterEntries(ctx, store.ListEffectiveRosterEntriesParams{EmployeeID: in.subject.EmployeeID, WorkDate: pgDay})
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: read roster entry: %w", err)
	}
	switch {
	case len(entries) > 1:
		out.Status = StatusScheduleAmbiguous
		return out, nil
	case len(entries) == 1:
		in.fromEntry = true
		return entryAnswer(out, entries[0]), nil
	}

	assignments, err := q.ListCoveringAssignments(ctx, store.ListCoveringAssignmentsParams{
		DivisionID: where.DivisionID, CompanyID: where.CompanyID, WorkDate: pgDay, EmployeeID: in.subject.EmployeeID,
		EmployeeTypeID: where.EmployeeTypeID, PositionID: where.PositionID, LocationID: where.LocationID,
	})
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: read assignments: %w", err)
	}
	winner, ambiguous := pickAssignment(assignments)
	switch {
	case ambiguous:
		out.Status = StatusScheduleAmbiguous
		return out, nil
	case winner == nil:
		return noMatch(out, ReasonNoAssignment), nil
	}
	out.AssignmentID = winner.ID

	version, err := q.GetPatternVersionAt(ctx, store.GetPatternVersionAtParams{PatternID: winner.PatternID, WorkDate: pgDay})
	if errors.Is(err, pgx.ErrNoRows) {
		return noMatch(out, ReasonNoPatternVersion), nil
	}
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: read pattern version: %w", err)
	}
	out.PatternVersionID = version.ID
	out.Kind = Kind(version.PatternType)
	in.substituteStart, in.substituteEnd = version.SubstituteStartLocal, version.SubstituteEndLocal

	if out.Kind == KindShift {
		// The roster entry step above found none that readers may use (BR6, AC47).
		return noMatch(out, ReasonNoRosterEntry), nil
	}
	row, err := q.GetPatternDay(ctx, store.GetPatternDayParams{VersionID: version.ID, Weekday: isoWeekday(out.WorkDate)})
	if err != nil {
		// A FIXED or FLEXIBLE version holds seven rows (BR1), so a missing row is a broken record, not a day off.
		return Answer{}, fmt.Errorf("plannedwork: read weekday %d of version %s: %w", isoWeekday(out.WorkDate), version.ID, err)
	}
	return patternAnswer(out, row), nil
}

// zoneOf loads the zone of the work location (BR7). With no location it returns UTC and an empty name: the
// answer then has no zone and no UTC instants.
func zoneOf(ctx context.Context, q *store.Queries, locationID string) (*time.Location, string, error) {
	if locationID == "" {
		return time.UTC, "", nil
	}
	name, err := q.GetLocationTimeZone(ctx, locationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.UTC, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("plannedwork: read location time zone: %w", err)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, "", fmt.Errorf("plannedwork: location zone %q: %w", name, err)
	}
	return loc, name, nil
}
