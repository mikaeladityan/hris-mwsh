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
)

// Reader answers "what is planned for this employee on this date" (BR4 to BR6, BR19). It reads only, takes
// no lock, and holds no business value: every hour comes from a row (BR20). Several goroutines may share it.
type Reader struct {
	placements placement.Source
}

// NewReader returns a Reader.
func NewReader() *Reader { return &Reader{} }

// ResolveWork returns the planned work of the employee on the local date (BR19). The caller passes a pool or a
// transaction and owns it. The date is read as a calendar date: its clock and zone are ignored.
//
// The order is: a roster entry that readers may use (BR5, BR33); else the pattern of the nearest level
// (BR4); a SHIFT pattern with no entry answers NO_ROSTER_ENTRY. It never picks one of several matches: more
// than one entry, or more than one assignment at the winning level, answers SCHEDULE_AMBIGUOUS (BR6).
func (r *Reader) ResolveWork(ctx context.Context, d DBTX, employeeID string, workDate time.Time) (Answer, error) {
	day := dateOf(workDate)
	out := Answer{WorkDate: day}

	where, found, err := r.placements.EffectivePlacement(ctx, d, employeeID, day)
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: %w", err)
	}
	if !found {
		return Answer{}, ErrEmployeeNotFound
	}
	q := store.New(d)
	pgDay := pgtype.Date{Time: day, Valid: true}

	entries, err := q.ListEffectiveRosterEntries(ctx, store.ListEffectiveRosterEntriesParams{EmployeeID: employeeID, WorkDate: pgDay})
	if err != nil {
		return Answer{}, fmt.Errorf("plannedwork: read roster entry: %w", err)
	}
	switch {
	case len(entries) > 1:
		out.Status = StatusScheduleAmbiguous
		return out, nil
	case len(entries) == 1:
		return entryAnswer(out, entries[0]), nil
	}

	assignments, err := q.ListCoveringAssignments(ctx, store.ListCoveringAssignmentsParams{
		DivisionID: where.DivisionID, CompanyID: where.CompanyID, WorkDate: pgDay, EmployeeID: employeeID,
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

	if out.Kind == KindShift {
		// The roster entry step above found none that readers may use (BR6, AC47).
		return noMatch(out, ReasonNoRosterEntry), nil
	}
	row, err := q.GetPatternDay(ctx, store.GetPatternDayParams{VersionID: version.ID, Weekday: isoWeekday(day)})
	if err != nil {
		// A FIXED or FLEXIBLE version holds seven rows (BR1), so a missing row is a broken record, not a day off.
		return Answer{}, fmt.Errorf("plannedwork: read weekday %d of version %s: %w", isoWeekday(day), version.ID, err)
	}
	return patternAnswer(out, row), nil
}
