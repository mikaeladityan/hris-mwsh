package plannedwork

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
)

// dayReads are the reads of the schedule data that the resolution of one date needs. ResolveWork reads them from
// the database one date at a time (queryReads). The range reads hold them in memory (rangeReads), so a range of
// any length costs a fixed number of queries (D09). Both feed the same resolution code, so the rules of the order
// (roster entry, day exception, pattern) live in one place (L224).
type dayReads interface {
	// rosterEntries returns the roster entries that readers may use (BR5, BR33).
	rosterEntries(ctx context.Context, employeeID string, day time.Time) ([]store.ListEffectiveRosterEntriesRow, error)
	// dayException returns the live day exception of the date, if any.
	dayException(ctx context.Context, employeeID string, day time.Time) (dayException, bool, error)
	// coveringAssignments returns the live assignments that cover arg.WorkDate and target the employee (BR4).
	coveringAssignments(ctx context.Context, arg store.ListCoveringAssignmentsParams) ([]store.ListCoveringAssignmentsRow, error)
	// patternVersionAt returns the live version of the pattern on the date.
	patternVersionAt(ctx context.Context, patternID string, day time.Time) (store.GetPatternVersionAtRow, bool, error)
	// patternDay returns the rows of one weekday of one week of the version, one for each period (BR61, BR62).
	patternDay(ctx context.Context, versionID string, week int, weekday int16) ([]store.ListPatternDayRow, error)
}

// queryReads reads one date at a time from the database.
type queryReads struct{ q *store.Queries }

func (r queryReads) rosterEntries(ctx context.Context, employeeID string, day time.Time) ([]store.ListEffectiveRosterEntriesRow, error) {
	rows, err := r.q.ListEffectiveRosterEntries(ctx, store.ListEffectiveRosterEntriesParams{EmployeeID: employeeID, WorkDate: pgtype.Date{Time: day, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read roster entry: %w", err)
	}
	return rows, nil
}

func (r queryReads) dayException(ctx context.Context, employeeID string, day time.Time) (dayException, bool, error) {
	row, err := r.q.GetLiveDayException(ctx, store.GetLiveDayExceptionParams{EmployeeID: employeeID, WorkDate: pgtype.Date{Time: day, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return dayException{}, false, nil
	}
	if err != nil {
		return dayException{}, false, fmt.Errorf("plannedwork: read day exception: %w", err)
	}
	return dayException{id: row.ID, kind: row.Kind, source: row.Source, localStart: row.LocalStart, localEnd: row.LocalEnd}, true, nil
}

func (r queryReads) coveringAssignments(ctx context.Context, arg store.ListCoveringAssignmentsParams) ([]store.ListCoveringAssignmentsRow, error) {
	rows, err := r.q.ListCoveringAssignments(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read assignments: %w", err)
	}
	return rows, nil
}

func (r queryReads) patternVersionAt(ctx context.Context, patternID string, day time.Time) (store.GetPatternVersionAtRow, bool, error) {
	row, err := r.q.GetPatternVersionAt(ctx, store.GetPatternVersionAtParams{PatternID: patternID, WorkDate: pgtype.Date{Time: day, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetPatternVersionAtRow{}, false, nil
	}
	if err != nil {
		return store.GetPatternVersionAtRow{}, false, fmt.Errorf("plannedwork: read pattern version: %w", err)
	}
	return row, true, nil
}

func (r queryReads) patternDay(ctx context.Context, versionID string, week int, weekday int16) ([]store.ListPatternDayRow, error) {
	rows, err := r.q.ListPatternDay(ctx, store.ListPatternDayParams{VersionID: versionID, WeekNo: int16(week), Weekday: weekday}) //nolint:gosec // the week is 1 to 4
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read weekday %d of version %s: %w", weekday, versionID, err)
	}
	return rows, nil
}

// patternDayKey names one weekday of one week of a version.
type patternDayKey struct {
	version       string
	week, weekday int
}

// rangeReads holds the rows of a range of dates of one employee in memory. It answers like queryReads, with no query.
// The assignments and versions are those of one placement (the caller cuts the range where the placement changes).
type rangeReads struct {
	entries     map[time.Time][]store.ListEffectiveRosterEntriesRow
	exceptions  map[time.Time]dayException
	assignments []store.ListCoveringAssignmentsRangeRow
	versions    []store.ListPatternVersionsRangeRow
	days        map[patternDayKey][]store.ListPatternDayRow
}

// newRangeReads indexes the rows that the range queries returned.
func newRangeReads(
	entries []store.ListEffectiveRosterEntriesRangeRow,
	exceptions []store.ListLiveDayExceptionsRangeRow,
	assignments []store.ListCoveringAssignmentsRangeRow,
	versions []store.ListPatternVersionsRangeRow,
	dayRows []store.ListPatternDayRowsOfVersionsRow,
) *rangeReads {
	r := &rangeReads{
		entries:     map[time.Time][]store.ListEffectiveRosterEntriesRow{},
		exceptions:  map[time.Time]dayException{},
		assignments: assignments,
		versions:    versions,
		days:        map[patternDayKey][]store.ListPatternDayRow{},
	}
	for _, e := range entries {
		day := dateOf(e.WorkDate.Time)
		r.entries[day] = append(r.entries[day], store.ListEffectiveRosterEntriesRow{
			EntryID: e.EntryID, RosterID: e.RosterID, RevisionNo: e.RevisionNo, PatternVersionID: e.PatternVersionID,
			IsDayOff: e.IsDayOff, PeriodNo: e.PeriodNo, HasShift: e.HasShift, WorkMode: e.WorkMode, WfaAreaID: e.WfaAreaID,
			WfaAreaName: e.WfaAreaName, EndsNextDay: e.EndsNextDay, ShiftCode: e.ShiftCode, LocalStart: e.LocalStart,
			LocalEnd: e.LocalEnd, PlannedMinutes: e.PlannedMinutes, BreakMinutes: e.BreakMinutes, BreakPaid: e.BreakPaid,
		})
	}
	for _, x := range exceptions {
		r.exceptions[dateOf(x.WorkDate.Time)] = dayException{id: x.ID, kind: x.Kind, source: x.Source, localStart: x.LocalStart, localEnd: x.LocalEnd}
	}
	for _, d := range dayRows {
		k := patternDayKey{d.VersionID, int(d.WeekNo), int(d.Weekday)}
		r.days[k] = append(r.days[k], store.ListPatternDayRow{
			PeriodNo: d.PeriodNo, IsDayOff: d.IsDayOff, StartLocal: d.StartLocal, EndLocal: d.EndLocal,
			EarliestStartLocal: d.EarliestStartLocal, LatestStartLocal: d.LatestStartLocal, CoreStartLocal: d.CoreStartLocal,
			CoreEndLocal: d.CoreEndLocal, MinWorkMinutes: d.MinWorkMinutes, FixedMinutes: d.FixedMinutes,
			BreakMinutes: d.BreakMinutes, BreakPaid: d.BreakPaid,
		})
	}
	return r
}

func (r *rangeReads) rosterEntries(_ context.Context, _ string, day time.Time) ([]store.ListEffectiveRosterEntriesRow, error) {
	return r.entries[dateOf(day)], nil
}

func (r *rangeReads) dayException(_ context.Context, _ string, day time.Time) (dayException, bool, error) {
	e, ok := r.exceptions[dateOf(day)]
	return e, ok, nil
}

// coveringAssignments keeps the assignments whose validity holds the date: [valid_from, valid_until).
func (r *rangeReads) coveringAssignments(_ context.Context, arg store.ListCoveringAssignmentsParams) ([]store.ListCoveringAssignmentsRow, error) {
	day := dateOf(arg.WorkDate.Time)
	var out []store.ListCoveringAssignmentsRow
	for _, a := range r.assignments {
		if !a.ValidFrom.Time.After(day) && day.Before(a.ValidUntil.Time) {
			out = append(out, store.ListCoveringAssignmentsRow{ID: a.ID, PatternID: a.PatternID, TargetLevel: a.TargetLevel, Depth: a.Depth})
		}
	}
	return out, nil
}

func (r *rangeReads) patternVersionAt(_ context.Context, patternID string, day time.Time) (store.GetPatternVersionAtRow, bool, error) {
	day = dateOf(day)
	for _, v := range r.versions {
		if v.PatternID == patternID && !v.ValidFrom.Time.After(day) && day.Before(v.ValidUntil.Time) {
			return store.GetPatternVersionAtRow{
				ID: v.ID, PatternType: v.PatternType, SubstituteStartLocal: v.SubstituteStartLocal,
				SubstituteEndLocal: v.SubstituteEndLocal, CycleWeeks: v.CycleWeeks, CycleAnchor: v.CycleAnchor,
			}, true, nil
		}
	}
	return store.GetPatternVersionAtRow{}, false, nil
}

func (r *rangeReads) patternDay(_ context.Context, versionID string, week int, weekday int16) ([]store.ListPatternDayRow, error) {
	return r.days[patternDayKey{versionID, week, int(weekday)}], nil
}

var (
	_ dayReads = queryReads{}
	_ dayReads = (*rangeReads)(nil)
)
