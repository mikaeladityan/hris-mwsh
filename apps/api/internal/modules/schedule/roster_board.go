package schedule

import (
	"context"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// GetBoard answers the board of a location and a period start (BR54). A chain with a roster answers its current
// revision. A chain with none answers a blank board that holds what applies and writes nothing: the roster row is made
// at the first save (AC118). The board carries the version of each employee row (BR60).
func (s *Service) GetBoard(ctx context.Context, locationID string, periodStart time.Time) (contract.ResponseScheduleBoard, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleBoard{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleBoard{}, err
	}
	q := store.New(s.pool)
	loc, err := q.GetLocation(ctx, locationID)
	if isNoRows(err) {
		return contract.ResponseScheduleBoard{}, httpx.NotFound(locationNotFoundMsg, "")
	}
	if err != nil {
		return contract.ResponseScheduleBoard{}, fmt.Errorf("read location: %w", err)
	}
	if err := s.authorizeLocation(ctx, q, user, scope, loc.CompanyID, loc.ID); err != nil {
		return contract.ResponseScheduleBoard{}, locationDenied(err)
	}
	start := dayOf(periodStart)
	id, err := q.LatestRevisionOfChain(ctx, store.LatestRevisionOfChainParams{LocationID: loc.ID, PeriodStart: pgDate(start)})
	if err == nil {
		roster, err := s.GetRoster(ctx, id)
		if err != nil {
			return contract.ResponseScheduleBoard{}, err
		}
		board := boardOf(roster)
		claims, err := s.boardTimeOff(ctx, s.pool, board.Employees, board.PeriodStart.Time, board.PeriodEnd.Time)
		if err != nil {
			return contract.ResponseScheduleBoard{}, err
		}
		board.TimeOff = &claims
		return board, nil
	}
	if !isNoRows(err) {
		return contract.ResponseScheduleBoard{}, fmt.Errorf("read chain: %w", err)
	}
	return s.blankBoard(ctx, q, loc, start)
}

// boardOf copies a roster answer into the board answer of a chain that has a roster.
func boardOf(r contract.ResponseScheduleRoster) contract.ResponseScheduleBoard {
	versions := contract.ScheduleEmployeeVersions{}
	if r.EmployeeVersions != nil {
		versions = *r.EmployeeVersions
	}
	wfa := []contract.ScheduleNamedRef{}
	if r.WfaAreas != nil {
		wfa = *r.WfaAreas
	}
	return contract.ResponseScheduleBoard{
		CalendarDays: r.CalendarDays, Company: r.Company, CorrectionReason: r.CorrectionReason, EmployeeVersions: versions,
		Employees: r.Employees, Entries: r.Entries, Findings: r.Findings, Id: ptr(r.Id), IsCurrent: ptr(r.IsCurrent),
		Location: r.Location, PatternVersionId: r.PatternVersionId, PeriodEnd: r.PeriodEnd, PeriodStart: r.PeriodStart,
		ReturnReason: r.ReturnReason, RevisionKind: ptr(r.RevisionKind), RevisionNo: ptr(r.RevisionNo), Revisions: r.Revisions,
		RowVersion: ptr(r.RowVersion), Shifts: r.Shifts, Status: ptr(r.Status), UpdatedAt: ptr(r.UpdatedAt),
		UpdatedByName: r.UpdatedByName, WarnReasons: r.WarnReasons, WfaAreas: wfa,
	}
}

// blankBoard answers the board of a chain with no roster: the period length from Settings, the shift list of the SHIFT
// version that applies (none when the location has no SHIFT assignment, BR50), and the employees of the location.
func (s *Service) blankBoard(ctx context.Context, q *store.Queries, loc store.GetLocationRow, start time.Time) (contract.ResponseScheduleBoard, error) {
	// A stored roster passed this check at create, so its start is never before the first Settings version. This
	// blank board has no roster: a start before that version answers 422 on period_start, the same as create.
	days, err := s.rosterPeriod(ctx, s.pool, loc.CompanyID, loc.ID, start)
	if err != nil {
		return contract.ResponseScheduleBoard{}, err
	}
	end := start.AddDate(0, 0, days-1)
	out := contract.ResponseScheduleBoard{
		CalendarDays: []contract.ScheduleCalendarDay{}, Company: contract.ScheduleNamedRef{Id: loc.CompanyID, Name: loc.CompanyName},
		EmployeeVersions: contract.ScheduleEmployeeVersions{}, Employees: []contract.ScheduleBoardEmployee{},
		Entries: []contract.ScheduleEntry{}, Findings: []contract.ScheduleFinding{}, Revisions: []contract.ScheduleRevisionItem{},
		Shifts: []contract.ScheduleShift{}, WarnReasons: []contract.ScheduleWarnReason{}, WfaAreas: []contract.ScheduleNamedRef{},
		Location:    contract.ScheduleLocationRef{Id: loc.ID, Code: loc.Code, Name: loc.Name, CompanyId: loc.CompanyID, TimeZone: loc.TimeZone},
		PeriodStart: openapi_types.Date{Time: start}, PeriodEnd: openapi_types.Date{Time: end},
	}
	versionID, err := q.ShiftVersionForLocation(ctx, store.ShiftVersionForLocationParams{OnDate: pgDate(start), CompanyID: loc.CompanyID, LocationID: loc.ID})
	if err != nil && !isNoRows(err) {
		return out, fmt.Errorf("find shift version: %w", err)
	}
	if err == nil {
		out.PatternVersionId = &versionID
		shifts, err := q.ListShifts(ctx, versionID)
		if err != nil {
			return out, fmt.Errorf("list shifts: %w", err)
		}
		for _, sh := range shifts {
			out.Shifts = append(out.Shifts, contract.ScheduleShift{
				Id: sh.ID, Code: sh.Code, Name: sh.Name, StartTime: sh.StartTime, EndTime: sh.EndTime, EndsNextDay: sh.EndsNextDay,
				BreakMinutes: int(sh.BreakMinutes), BreakPaid: sh.BreakPaid, Used: sh.Used,
			})
		}
	}
	board, err := q.ListBoardEmployees(ctx, store.ListBoardEmployeesParams{
		CompanyID: loc.CompanyID, RosterID: "", LocationID: loc.ID, PeriodStart: pgDate(start), PeriodEnd: pgDate(end),
	})
	if err != nil {
		return out, fmt.Errorf("list board: %w", err)
	}
	ids := make([]string, 0, len(board))
	for _, e := range board {
		ids = append(ids, e.ID)
	}
	infos, err := s.planned.PatternInfoBoard(ctx, s.pool, ids, start, start)
	if err != nil {
		return out, fmt.Errorf("read board patterns: %w", err)
	}
	empty := emptyVersion()
	for _, e := range board {
		item := contract.ScheduleBoardEmployee{Id: e.ID, EmployeeNumber: e.EmployeeNumber, Name: e.FullName}
		if e.DivisionID != "" {
			item.Division = &contract.ScheduleNamedRef{Id: e.DivisionID, Name: e.DivisionName}
		}
		info := infos[plannedwork.BoardKey{EmployeeID: e.ID, Date: start}]
		if info.Kind != plannedwork.KindNone {
			item.PatternType = ptr(contract.SchedulePatternType(info.Kind))
		}
		out.Employees = append(out.Employees, item)
		out.EmployeeVersions[e.ID] = empty
	}
	areas, err := q.ListActiveWfaAreas(ctx)
	if err != nil {
		return out, fmt.Errorf("list areas: %w", err)
	}
	for _, a := range areas {
		out.WfaAreas = append(out.WfaAreas, contract.ScheduleNamedRef{Id: a.ID, Name: a.Name})
	}
	claims, err := s.boardTimeOff(ctx, s.pool, out.Employees, start, end)
	if err != nil {
		return out, err
	}
	out.TimeOff = &claims
	return out, nil
}
