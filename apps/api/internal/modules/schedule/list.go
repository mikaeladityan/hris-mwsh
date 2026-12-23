package schedule

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// Default and largest page sizes of the lists (api.md → List query).
const (
	defaultTake = 25
	maxLookup   = 50
)

// PatternListQuery is the validated query of GET /patterns. The handler fills the defaults.
type PatternListQuery struct {
	Search, PatternType, CompanyID, SortBy, SortOrder string
	Active                                            *bool
	Page, Take                                        int32
	Echo                                              contract.QueryEcho
}

// AssignmentListQuery is the validated query of GET /assignments.
type AssignmentListQuery struct {
	Search, PatternID, TargetLevel, Status string
	Page, Take                             int32
	Echo                                   contract.QueryEcho
}

// LookupQuery is the validated query of GET /lookups/employees.
type LookupQuery struct {
	Search     string
	Page, Take int32
	Echo       contract.QueryEcho
}

// listScope reads the company scope of the caller as the two query arguments (BR21).
func (s *Service) listScope(ctx context.Context) (all bool, ids []string, err error) {
	user, err := requestUser(ctx)
	if err != nil {
		return false, nil, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return false, nil, err
	}
	if scope.IDs == nil {
		scope.IDs = []string{}
	}
	return scope.All, scope.IDs, nil
}

// today is the date in the default business zone. A list shows a status on this date; a write uses the stricter
// date of the zones of the company locations (latestToday).
func (s *Service) today() pgtype.Date { return pgDate(dayOf(s.now().In(s.zone))) }

func skipOf(page, take int32) int32 { return (page - 1) * take }

// ListPatterns answers one page of the patterns inside the company scope.
func (s *Service) ListPatterns(ctx context.Context, in PatternListQuery) (contract.ResponseSchedulePatternList, error) {
	all, ids, err := s.listScope(ctx)
	if err != nil {
		return contract.ResponseSchedulePatternList{}, err
	}
	params := store.ListPatternsParams{
		Today: s.today(), ScopeAll: all, CompanyIds: ids, Search: in.Search, PatternType: in.PatternType, CompanyID: in.CompanyID,
		SortBy: in.SortBy, SortOrder: in.SortOrder, Skip: skipOf(in.Page, in.Take), Take: in.Take,
	}
	if in.Active != nil {
		params.Active = pgtype.Bool{Bool: *in.Active, Valid: true}
	}
	rows, err := store.New(s.pool).ListPatterns(ctx, params)
	if err != nil {
		return contract.ResponseSchedulePatternList{}, fmt.Errorf("list patterns: %w", err)
	}
	out := contract.ResponseSchedulePatternList{
		Items: make([]contract.ResponseSchedulePatternListItem, 0, len(rows)), Page: int(in.Page), Take: int(in.Take), Query: in.Echo,
	}
	for _, r := range rows {
		item := contract.ResponseSchedulePatternListItem{
			Id: r.ID, Name: r.Name, PatternType: contract.SchedulePatternType(r.PatternType), Active: r.Active,
			Company: contract.ScheduleNamedRef{Id: r.CompanyID, Name: r.CompanyName}, CreatedAt: jsontime.Time(r.CreatedAt.Time),
		}
		if r.CurrentVersionStart.Valid {
			item.CurrentVersionStart = &openapi_types.Date{Time: r.CurrentVersionStart.Time}
		}
		out.Items = append(out.Items, item)
		out.Total = int(r.Total)
	}
	return out, nil
}

// ListAssignments answers one page of the assignments inside the company scope.
func (s *Service) ListAssignments(ctx context.Context, in AssignmentListQuery) (contract.ResponseScheduleAssignmentList, error) {
	all, ids, err := s.listScope(ctx)
	if err != nil {
		return contract.ResponseScheduleAssignmentList{}, err
	}
	q := store.New(s.pool)
	today := s.today()
	rows, err := q.ListAssignments(ctx, store.ListAssignmentsParams{
		Today: today, ScopeAll: all, CompanyIds: ids, Search: in.Search, PatternID: in.PatternID, TargetLevel: in.TargetLevel,
		Status: in.Status, Skip: skipOf(in.Page, in.Take), Take: in.Take,
	})
	if err != nil {
		return contract.ResponseScheduleAssignmentList{}, fmt.Errorf("list assignments: %w", err)
	}
	total, err := q.CountAssignments(ctx, store.CountAssignmentsParams{
		Today: today, ScopeAll: all, CompanyIds: ids, Search: in.Search, PatternID: in.PatternID, TargetLevel: in.TargetLevel, Status: in.Status,
	})
	if err != nil {
		return contract.ResponseScheduleAssignmentList{}, fmt.Errorf("count assignments: %w", err)
	}
	out := contract.ResponseScheduleAssignmentList{
		Items: make([]contract.ResponseScheduleAssignment, 0, len(rows)), Page: int(in.Page), Take: int(in.Take), Total: int(total), Query: in.Echo,
	}
	for _, r := range rows {
		out.Items = append(out.Items, assignmentView(r))
	}
	return out, nil
}

// GetAssignment answers one assignment inside the company scope, 404 outside it (BR21).
func (s *Service) GetAssignment(ctx context.Context, id string) (contract.ResponseScheduleAssignment, error) {
	all, ids, err := s.listScope(ctx)
	if err != nil {
		return contract.ResponseScheduleAssignment{}, err
	}
	rows, err := store.New(s.pool).ListAssignments(ctx, store.ListAssignmentsParams{
		Today: s.today(), ScopeAll: all, CompanyIds: ids, ID: id, Take: 1,
	})
	if err != nil {
		return contract.ResponseScheduleAssignment{}, fmt.Errorf("read assignment: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseScheduleAssignment{}, notFoundAssignment()
	}
	return assignmentView(rows[0]), nil
}

func assignmentView(r store.ListAssignmentsRow) contract.ResponseScheduleAssignment {
	item := contract.ResponseScheduleAssignment{
		Id: r.ID, Company: contract.ScheduleNamedRef{Id: r.CompanyID, Name: r.CompanyName},
		CreatedAt: jsontime.Time(r.CreatedAt.Time), Status: contract.ScheduleValidityStatus(r.Status),
		Target:      contract.ScheduleNamedRef{Id: r.TargetID, Name: r.TargetName},
		TargetLevel: contract.ScheduleTargetLevel(r.TargetLevel), ValidFrom: openapi_types.Date{Time: r.ValidFrom.Time},
	}
	item.Pattern.Id, item.Pattern.Name, item.Pattern.PatternType = r.PatternID, r.PatternName, contract.SchedulePatternType(r.PatternType)
	if r.ValidUntil.Valid {
		item.ValidUntil = &openapi_types.Date{Time: r.ValidUntil.Time}
	}
	if r.CancelledAt.Valid {
		item.CancelledAt = ptr(jsontime.Time(r.CancelledAt.Time))
		item.CancelReason = emptyToNil(r.CancelReason.String)
	}
	return item
}

// LookupEmployees answers one page of the employees inside the company scope for the assignment panel (BR21).
func (s *Service) LookupEmployees(ctx context.Context, in LookupQuery) (contract.ResponseScheduleEmployeeLookupList, error) {
	all, ids, err := s.listScope(ctx)
	if err != nil {
		return contract.ResponseScheduleEmployeeLookupList{}, err
	}
	rows, err := store.New(s.pool).LookupEmployees(ctx, store.LookupEmployeesParams{
		ScopeAll: all, CompanyIds: ids, Search: in.Search, Skip: skipOf(in.Page, in.Take), Take: in.Take,
	})
	if err != nil {
		return contract.ResponseScheduleEmployeeLookupList{}, fmt.Errorf("lookup employees: %w", err)
	}
	out := contract.ResponseScheduleEmployeeLookupList{
		Items: make([]contract.ResponseScheduleEmployeeLookupItem, 0, len(rows)), Page: int(in.Page), Take: int(in.Take), Query: in.Echo,
	}
	for _, r := range rows {
		out.Items = append(out.Items, contract.ResponseScheduleEmployeeLookupItem{
			Id: r.ID, EmployeeNumber: r.EmployeeNumber, Name: r.FullName, CompanyId: r.CompanyID,
		})
		out.Total = int(r.Total)
	}
	return out, nil
}
