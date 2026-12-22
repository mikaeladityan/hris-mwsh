package plannedwork

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
)

// nextStartHorizonDays is how many days after the instant NextPlannedStart looks (change request S4). It is a bound
// of the read, not a business value.
const nextStartHorizonDays = 14

// NextPlannedStart returns the next planned start after the instant, within nextStartHorizonDays days, or false when
// no work is planned in that time (change request S4, BR62). A date with several periods counts every period: the
// answer is the first start after the instant. It reads the entries, the assignments, the versions, and the weekday
// rows of the whole horizon in four queries, never one query for each day (D09).
//
// It follows the placement and the zone of the employee on the date of the instant. It does not read the calendar:
// an OFF or HALF calendar entry inside the horizon is not applied. The attendance module judges a clock-in against
// the answer of ResolveWork for the date; this read only finds the next shift to show or to wake on.
func (r *Reader) NextPlannedStart(ctx context.Context, d DBTX, employeeID string, after time.Time) (time.Time, bool, error) {
	where, found, err := r.placements.EffectivePlacement(ctx, d, employeeID, dateOf(after))
	if err != nil {
		return time.Time{}, false, fmt.Errorf("plannedwork: %w", err)
	}
	if !found {
		return time.Time{}, false, ErrEmployeeNotFound
	}
	q := store.New(d)
	zone, _, err := zoneOf(ctx, q, where.LocationID)
	if err != nil {
		return time.Time{}, false, err
	}
	first := dateOf(after.In(zone))
	last := first.AddDate(0, 0, nextStartHorizonDays)
	from, to := pgtype.Date{Time: first, Valid: true}, pgtype.Date{Time: last, Valid: true}

	entries, err := q.ListEffectiveRosterEntriesRange(ctx, store.ListEffectiveRosterEntriesRangeParams{EmployeeID: employeeID, FromDate: from, ToDate: to})
	if err != nil {
		return time.Time{}, false, fmt.Errorf("plannedwork: read roster entries: %w", err)
	}
	assignments, err := q.ListCoveringAssignmentsRange(ctx, store.ListCoveringAssignmentsRangeParams{
		DivisionID: where.DivisionID, CompanyID: where.CompanyID, EmployeeID: employeeID, EmployeeTypeID: where.EmployeeTypeID,
		PositionID: where.PositionID, LocationID: where.LocationID, FromDate: from, ToDate: to,
	})
	if err != nil {
		return time.Time{}, false, fmt.Errorf("plannedwork: read assignments: %w", err)
	}
	patternIDs := make([]string, 0, len(assignments))
	for _, a := range assignments {
		patternIDs = append(patternIDs, a.PatternID)
	}
	versions, err := q.ListPatternVersionsRange(ctx, store.ListPatternVersionsRangeParams{PatternIds: patternIDs, FromDate: from, ToDate: to})
	if err != nil {
		return time.Time{}, false, fmt.Errorf("plannedwork: read pattern versions: %w", err)
	}
	versionIDs := make([]string, 0, len(versions))
	for _, v := range versions {
		versionIDs = append(versionIDs, v.ID)
	}
	days, err := q.ListPatternDaysOfVersions(ctx, versionIDs)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("plannedwork: read pattern days: %w", err)
	}

	type key struct {
		version      string
		week, wday   int
		periodNumber int
	}
	hours := map[key]string{}
	byDay := map[string][]key{}
	for _, row := range days {
		k := key{row.VersionID, int(row.WeekNo), int(row.Weekday), int(row.PeriodNo)}
		hours[k] = row.LocalStart
		dayKey := fmt.Sprintf("%s|%d|%d", row.VersionID, row.WeekNo, row.Weekday)
		byDay[dayKey] = append(byDay[dayKey], k)
	}
	entriesOf := map[time.Time][]store.ListEffectiveRosterEntriesRangeRow{}
	for _, e := range entries {
		entriesOf[e.WorkDate.Time] = append(entriesOf[e.WorkDate.Time], e)
	}

	var best time.Time
	consider := func(date time.Time, hhmm string) {
		minutes, ok := minutesOf(hhmm)
		if !ok {
			return
		}
		y, m, dd := date.Date()
		start := time.Date(y, m, dd, 0, minutes, 0, 0, zone)
		if start.After(after) && (best.IsZero() || start.Before(best)) {
			best = start
		}
	}
	for i := 0; i <= nextStartHorizonDays; i++ {
		date := first.AddDate(0, 0, i)
		dayEntries := entriesOf[date]
		usedShift, dayOff := false, false
		for _, e := range dayEntries {
			switch {
			case e.IsDayOff:
				dayOff = true
			case e.HasShift:
				usedShift = true
				consider(date, e.LocalStart)
			}
		}
		if dayOff || usedShift {
			continue
		}
		var candidates []store.ListCoveringAssignmentsRow
		for _, a := range assignments {
			if !a.ValidFrom.Time.After(date) && date.Before(a.ValidUntil.Time) {
				candidates = append(candidates, store.ListCoveringAssignmentsRow{ID: a.ID, PatternID: a.PatternID, TargetLevel: a.TargetLevel, Depth: a.Depth})
			}
		}
		winner, ambiguous := pickAssignment(candidates)
		if winner == nil || ambiguous {
			continue
		}
		for _, v := range versions {
			if v.PatternID != winner.PatternID || v.ValidFrom.Time.After(date) || !date.Before(v.ValidUntil.Time) || v.PatternType == string(KindShift) {
				continue
			}
			week := cycleWeekOf(date, v.CycleAnchor.Time, int(v.CycleWeeks))
			for _, k := range byDay[fmt.Sprintf("%s|%d|%d", v.ID, week, isoWeekday(date))] {
				consider(date, hours[k])
			}
		}
	}
	return best, !best.IsZero(), nil
}
