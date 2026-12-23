package plannedwork

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// BoardKey names one employee on one local date.
type BoardKey struct {
	EmployeeID string
	Date       time.Time
}

// PatternInfoBoard reads the pattern day and the arrangement mapping of many employees over the dates from..to in a
// fixed number of queries, never one query for each employee or date (D09). It reads no roster entry: the findings
// of a DRAFT roster use it (BR46, BR51). It follows the placement of each employee on each date: the range is cut
// where a placement can change. A date with no assignment, no version, or a SHIFT pattern answers Hours false. Every
// employee and date of the range has an answer.
func (r *Reader) PatternInfoBoard(ctx context.Context, d DBTX, employeeIDs []string, from, to time.Time) (map[BoardKey]PatternInfo, error) {
	from, to = dateOf(from), dateOf(to)
	out := map[BoardKey]PatternInfo{}
	if len(employeeIDs) == 0 {
		return out, nil
	}
	q := store.New(d)
	// A placement change inside the range moves the pattern and the arrangement from that date on (BR61, BR48): the
	// range is cut at each date on which a placement can change, and each part is read as one batch.
	boundaries, err := q.ListPlacementBoundaries(ctx, store.ListPlacementBoundariesParams{
		Ids: employeeIDs, FromDate: pgtype.Date{Time: from, Valid: true}, ToDate: pgtype.Date{Time: to, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("plannedwork: read placement boundaries: %w", err)
	}
	mappings := map[mappingKey]map[string]string{}
	start := from
	for _, b := range append(boundaries, pgtype.Date{Time: to.AddDate(0, 0, 1), Valid: true}) {
		end := b.Time.AddDate(0, 0, -1)
		if err := r.patternInfoPart(ctx, d, q, employeeIDs, start, end, mappings, out); err != nil {
			return nil, err
		}
		start = b.Time
	}
	return out, nil
}

// mappingKey is one Settings subject on one date.
type mappingKey struct {
	subject settings.Subject
	day     time.Time
}

// patternInfoPart answers the dates from..to, for which every employee keeps the placement of the date from.
func (r *Reader) patternInfoPart(ctx context.Context, d DBTX, q *store.Queries, employeeIDs []string, from, to time.Time, mappings map[mappingKey]map[string]string, out map[BoardKey]PatternInfo) error {
	pgFrom, pgTo := pgtype.Date{Time: from, Valid: true}, pgtype.Date{Time: to, Valid: true}
	placements, err := q.ListPlacementsBatch(ctx, store.ListPlacementsBatchParams{Ids: employeeIDs, OnDate: pgFrom})
	if err != nil {
		return fmt.Errorf("plannedwork: read placements: %w", err)
	}
	assignments, err := q.ListCoveringAssignmentsBatch(ctx, store.ListCoveringAssignmentsBatchParams{Ids: employeeIDs, OnDate: pgFrom, FromDate: pgFrom, ToDate: pgTo})
	if err != nil {
		return fmt.Errorf("plannedwork: read assignments: %w", err)
	}
	patternIDs := make([]string, 0, len(assignments))
	byEmployee := map[string][]store.ListCoveringAssignmentsBatchRow{}
	for _, a := range assignments {
		patternIDs = append(patternIDs, a.PatternID)
		byEmployee[a.EmployeeID] = append(byEmployee[a.EmployeeID], a)
	}
	versions, err := q.ListPatternVersionsRange(ctx, store.ListPatternVersionsRangeParams{PatternIds: patternIDs, FromDate: pgFrom, ToDate: pgTo})
	if err != nil {
		return fmt.Errorf("plannedwork: read pattern versions: %w", err)
	}
	versionIDs := make([]string, 0, len(versions))
	for _, v := range versions {
		versionIDs = append(versionIDs, v.ID)
	}
	slots, err := q.ListPatternDaySlots(ctx, versionIDs)
	if err != nil {
		return fmt.Errorf("plannedwork: read pattern days: %w", err)
	}
	type dayKey struct {
		version       string
		week, weekday int
	}
	type dayInfo struct{ periods, rows int }
	days := map[dayKey]dayInfo{}
	for _, s := range slots {
		k := dayKey{s.VersionID, int(s.WeekNo), int(s.Weekday)}
		info := days[k]
		info.rows++
		if !s.IsDayOff {
			info.periods++
		}
		days[k] = info
	}
	plans, err := r.arrangementPlans(ctx, q, placements)
	if err != nil {
		return err
	}

	for _, pl := range placements {
		for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
			info, err := r.arrangementOn(ctx, d, plans[pl.EmployeeID], date, mappings)
			if err != nil {
				return err
			}
			var candidates []store.ListCoveringAssignmentsRow
			for _, a := range byEmployee[pl.EmployeeID] {
				if !a.ValidFrom.Time.After(date) && date.Before(a.ValidUntil.Time) {
					candidates = append(candidates, store.ListCoveringAssignmentsRow{ID: a.ID, PatternID: a.PatternID, TargetLevel: a.TargetLevel, Depth: a.Depth})
				}
			}
			if winner, ambiguous := pickAssignment(candidates); winner != nil && !ambiguous {
				for _, v := range versions {
					if v.PatternID != winner.PatternID || v.ValidFrom.Time.After(date) || !date.Before(v.ValidUntil.Time) {
						continue
					}
					info.Kind = Kind(v.PatternType)
					if v.PatternType == string(KindShift) {
						continue
					}
					week := cycleWeekOf(date, v.CycleAnchor.Time, int(v.CycleWeeks))
					if day, ok := days[dayKey{v.ID, week, int(isoWeekday(date))}]; ok {
						info.Periods = day.periods
						info.Hours = day.periods > 0
						info.DayOff = day.periods == 0 && day.rows > 0
					}
				}
			}
			out[BoardKey{pl.EmployeeID, date}] = info
		}
	}
	return nil
}

// arrangementPlan is the Mode Kerja code of one employee and the Settings subject that its mapping is read for.
type arrangementPlan struct {
	code    string
	subject settings.Subject
}

// arrangementPlans reads the Mode Kerja item code of each placement in one read (BR48).
func (r *Reader) arrangementPlans(ctx context.Context, q *store.Queries, placements []store.ListPlacementsBatchRow) (map[string]arrangementPlan, error) {
	out := map[string]arrangementPlan{}
	if r.settings == nil {
		return out, nil
	}
	var itemIDs []string
	for _, p := range placements {
		if p.WorkArrangementID != "" {
			itemIDs = append(itemIDs, p.WorkArrangementID)
		}
	}
	codes := map[string]string{}
	if len(itemIDs) > 0 {
		rows, err := q.ListWorkArrangementCodes(ctx, itemIDs)
		if err != nil {
			return nil, fmt.Errorf("plannedwork: read work arrangements: %w", err)
		}
		for _, row := range rows {
			codes[row.ID] = row.Code
		}
	}
	for _, p := range placements {
		if code, ok := codes[p.WorkArrangementID]; ok {
			out[p.EmployeeID] = arrangementPlan{code: code, subject: settings.Subject{
				CompanyID: p.CompanyID, LocationID: p.LocationID, DivisionID: p.DivisionID, PositionID: p.PositionID, EmployeeTypeID: p.EmployeeTypeID,
			}}
		}
	}
	return out, nil
}

// arrangementOn maps the plan to a work place with the Settings mapping that applies on the date (BR48). The mapping
// is resolved once for each distinct subject and date. A plan with no code answers an empty PatternInfo.
func (r *Reader) arrangementOn(ctx context.Context, d DBTX, plan arrangementPlan, day time.Time, mappings map[mappingKey]map[string]string) (PatternInfo, error) {
	info := PatternInfo{}
	if plan.code == "" {
		return info, nil
	}
	key := mappingKey{subject: plan.subject, day: day}
	mapping, seen := mappings[key]
	if !seen {
		got, err := r.settings.Resolve(ctx, d, KeyWorkModeByArrangement, plan.subject, day)
		if err != nil {
			return info, fmt.Errorf("plannedwork: read %s: %w", KeyWorkModeByArrangement, err)
		}
		if err := json.Unmarshal(got.Value, &mapping); err != nil {
			return info, fmt.Errorf("plannedwork: read %s: %w", KeyWorkModeByArrangement, err)
		}
		mappings[key] = mapping
	}
	switch mapping[plan.code] {
	case arrangementAlwaysWFO:
		info.Arrangement = WorkModeWFO
	case arrangementAlwaysWFA:
		info.Arrangement = WorkModeWFA
	case arrangementScheduled:
		info.Scheduled = true
	}
	return info, nil
}
