package schedule

import (
	"context"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// GetRoster answers one roster with its shifts, board, entries, revisions, and reasons (BR11, BR24). The findings and
// the calendar days is an empty list here: the calendar port fills it later. The findings come from the conflict rules.
// A holder of only schedule:roster:manage reads the roster of its own location only; any other roster is 404.
func (s *Service) GetRoster(ctx context.Context, id string) (contract.ResponseScheduleRoster, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	q := store.New(s.pool)
	head, err := q.GetRoster(ctx, id)
	if isNoRows(err) {
		return contract.ResponseScheduleRoster{}, notFoundRoster()
	}
	if err != nil {
		return contract.ResponseScheduleRoster{}, fmt.Errorf("read roster: %w", err)
	}
	if err := s.authorizeLocation(ctx, q, user, scope, head.CompanyID, head.LocationID); err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	out := contract.ResponseScheduleRoster{
		Id: head.ID, Company: contract.ScheduleNamedRef{Id: head.CompanyID, Name: head.CompanyName},
		Location: contract.ScheduleLocationRef{
			Id: head.LocationID, Code: head.LocationCode, Name: head.LocationName, CompanyId: head.CompanyID, TimeZone: head.TimeZone,
		},
		PeriodStart: openapi_types.Date{Time: head.PeriodStart.Time}, PeriodEnd: openapi_types.Date{Time: head.PeriodEnd.Time},
		RevisionNo: int(head.RevisionNo), RevisionKind: contract.ScheduleRevisionKind(head.RevisionKind),
		Status: contract.ScheduleRosterStatus(head.Status), IsCurrent: head.IsCurrent, RowVersion: int(head.RowVersion),
		PatternVersionId: emptyToNil(head.PatternVersionID.String), CorrectionReason: emptyToNil(head.CorrectionReason.String),
		ReturnReason: emptyToNil(head.ReturnReason.String), UpdatedByName: emptyToNil(head.UpdatedByName),
		UpdatedAt:    jsontime.Time(head.UpdatedAt.Time),
		CalendarDays: []contract.ScheduleCalendarDay{}, Findings: []contract.ScheduleFinding{},
	}
	if err := s.fillRoster(ctx, q, head, &out); err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	if out.Findings, err = s.findingsOf(ctx, s.pool, head); err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	return out, nil
}

func (s *Service) fillRoster(ctx context.Context, q *store.Queries, head store.GetRosterRow, out *contract.ResponseScheduleRoster) error {
	shifts, err := q.ListShifts(ctx, head.PatternVersionID.String)
	if err != nil {
		return fmt.Errorf("list shifts: %w", err)
	}
	out.Shifts = make([]contract.ScheduleShift, 0, len(shifts))
	for _, sh := range shifts {
		out.Shifts = append(out.Shifts, contract.ScheduleShift{
			Id: sh.ID, Code: sh.Code, Name: sh.Name, StartTime: sh.StartTime, EndTime: sh.EndTime, EndsNextDay: sh.EndsNextDay,
			BreakMinutes: int(sh.BreakMinutes), BreakPaid: sh.BreakPaid, Used: sh.Used,
		})
	}
	board, err := q.ListBoardEmployees(ctx, store.ListBoardEmployeesParams{
		CompanyID: head.CompanyID, RosterID: head.ID, LocationID: head.LocationID, PeriodStart: head.PeriodStart, PeriodEnd: head.PeriodEnd,
	})
	if err != nil {
		return fmt.Errorf("list board: %w", err)
	}
	out.Employees = make([]contract.ScheduleBoardEmployee, 0, len(board))
	ids := make([]string, 0, len(board))
	for _, e := range board {
		ids = append(ids, e.ID)
	}
	// One batched read for the pattern type and the arrangement rule of every board employee on the first day (D09).
	infos, err := s.planned.PatternInfoBoard(ctx, s.pool, ids, head.PeriodStart.Time, head.PeriodStart.Time)
	if err != nil {
		return fmt.Errorf("read board patterns: %w", err)
	}
	for _, e := range board {
		item := contract.ScheduleBoardEmployee{Id: e.ID, EmployeeNumber: e.EmployeeNumber, Name: e.FullName}
		if e.DivisionID != "" {
			item.Division = &contract.ScheduleNamedRef{Id: e.DivisionID, Name: e.DivisionName}
		}
		info := infos[plannedwork.BoardKey{EmployeeID: e.ID, Date: head.PeriodStart.Time}]
		if info.Kind != plannedwork.KindNone {
			item.PatternType = ptr(contract.SchedulePatternType(info.Kind))
		}
		switch {
		case info.Arrangement == plannedwork.WorkModeWFO:
			item.ArrangementRule = ptr(contract.ScheduleArrangementRuleALWAYSWFO)
		case info.Arrangement == plannedwork.WorkModeWFA:
			item.ArrangementRule = ptr(contract.ScheduleArrangementRuleALWAYSWFA)
		case info.Scheduled:
			item.ArrangementRule = ptr(contract.ScheduleArrangementRuleSCHEDULED)
		}
		out.Employees = append(out.Employees, item)
	}
	versions, err := employeeVersions(ctx, q, head.ID, ids)
	if err != nil {
		return err
	}
	out.EmployeeVersions = ptr(contract.ScheduleEmployeeVersions(versions))
	areas, err := q.ListActiveWfaAreas(ctx)
	if err != nil {
		return fmt.Errorf("list areas: %w", err)
	}
	wfa := make([]contract.ScheduleNamedRef, 0, len(areas))
	for _, a := range areas {
		wfa = append(wfa, contract.ScheduleNamedRef{Id: a.ID, Name: a.Name})
	}
	out.WfaAreas = &wfa
	entries, err := q.ListRosterEntries(ctx, head.ID)
	if err != nil {
		return fmt.Errorf("list entries: %w", err)
	}
	out.Entries = make([]contract.ScheduleEntry, 0, len(entries))
	for _, e := range entries {
		item := contract.ScheduleEntry{
			EmployeeId: e.EmployeeID, WorkDate: openapi_types.Date{Time: e.WorkDate.Time}, IsDayOff: e.IsDayOff, PeriodNo: ptr(int(e.PeriodNo)),
		}
		if e.ShiftID.Valid {
			item.ShiftId, item.ShiftCode = ptr(e.ShiftID.String), ptr(e.ShiftCode.String)
		}
		if e.WorkMode != "" {
			item.WorkMode = ptr(contract.ScheduleWorkMode(e.WorkMode))
		}
		if e.WfaAreaID.Valid {
			item.WfaAreaId, item.WfaAreaName = ptr(e.WfaAreaID.String), ptr(e.WfaAreaName)
		}
		out.Entries = append(out.Entries, item)
	}
	revisions, err := q.ListRosterRevisions(ctx, store.ListRosterRevisionsParams{LocationID: head.LocationID, PeriodStart: head.PeriodStart})
	if err != nil {
		return fmt.Errorf("list revisions: %w", err)
	}
	out.Revisions = make([]contract.ScheduleRevisionItem, 0, len(revisions))
	for _, r := range revisions {
		item := contract.ScheduleRevisionItem{
			Id: r.ID, RevisionNo: int(r.RevisionNo), RevisionKind: contract.ScheduleRevisionKind(r.RevisionKind),
			Status: contract.ScheduleRosterStatus(r.Status), IsCurrent: r.IsCurrent, CorrectionReason: emptyToNil(r.CorrectionReason.String),
		}
		if r.LockedAt.Valid {
			item.LockedAt, item.LockedByName = ptr(jsontime.Time(r.LockedAt.Time)), emptyToNil(r.LockedByName)
		}
		out.Revisions = append(out.Revisions, item)
	}
	reasons, err := q.ListRosterWarnReasons(ctx, head.ID)
	if err != nil {
		return fmt.Errorf("list warn reasons: %w", err)
	}
	out.WarnReasons = make([]contract.ScheduleWarnReason, 0, len(reasons))
	for _, r := range reasons {
		out.WarnReasons = append(out.WarnReasons, contract.ScheduleWarnReason{RuleCode: contract.ScheduleRuleCode(r.RuleCode), Reason: r.Reason})
	}
	return nil
}

// RosterCandidates answers the ACTIVE employees of the roster company that are not on the board, for "Tambah
// Pegawai" (AC46). The same location rules as GetRoster apply.
func (s *Service) RosterCandidates(ctx context.Context, id string, in LookupQuery) (contract.ResponseScheduleEmployeeCandidateList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleEmployeeCandidateList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleEmployeeCandidateList{}, err
	}
	q := store.New(s.pool)
	head, err := q.GetRoster(ctx, id)
	if isNoRows(err) {
		return contract.ResponseScheduleEmployeeCandidateList{}, notFoundRoster()
	}
	if err != nil {
		return contract.ResponseScheduleEmployeeCandidateList{}, fmt.Errorf("read roster: %w", err)
	}
	if err := s.authorizeLocation(ctx, q, user, scope, head.CompanyID, head.LocationID); err != nil {
		return contract.ResponseScheduleEmployeeCandidateList{}, err
	}
	rows, err := q.ListRosterCandidates(ctx, store.ListRosterCandidatesParams{
		CompanyID: head.CompanyID, RosterID: id, LocationID: head.LocationID, PeriodStart: head.PeriodStart, PeriodEnd: head.PeriodEnd,
		Search: in.Search, Skip: skipOf(in.Page, in.Take), Take: in.Take,
	})
	if err != nil {
		return contract.ResponseScheduleEmployeeCandidateList{}, fmt.Errorf("list candidates: %w", err)
	}
	out := contract.ResponseScheduleEmployeeCandidateList{
		Items: make([]contract.ScheduleEmployeeRef, 0, len(rows)), Page: int(in.Page), Take: int(in.Take), Query: in.Echo,
	}
	for _, r := range rows {
		out.Items = append(out.Items, contract.ScheduleEmployeeRef{Id: r.ID, EmployeeNumber: r.EmployeeNumber, Name: r.FullName})
		out.Total = int(r.Total)
	}
	return out, nil
}
