package employee

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// listQuery is the validated query of the list. Empty text means "no filter".
type listQuery struct {
	Page, Take                int32
	Search, CompanyID, Status string
	DivisionID, LocationID    string
	SortBy, SortOrder         string
	Echo                      contract.QueryEcho
}

// List lists the employees in the company scope of the actor (BR14, BR22). The division, the position, and the
// location are the ones of the primary assignment in force today.
func (s *Service) List(ctx context.Context, q listQuery) (contract.ResponseEmployeeList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployeeList{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return contract.ResponseEmployeeList{}, err
	}
	ids := scope.IDs
	if ids == nil {
		ids = []string{}
	}
	namePattern, numberPattern := searchPatterns(q.Search)
	today := pgDate(s.businessDate())
	queries := store.New(s.pool)

	rows, err := queries.ListEmployees(ctx, store.ListEmployeesParams{
		TypeCode: placement.PrimaryTypeCode, Today: today, ScopeAll: scope.All, CompanyIds: ids,
		CompanyID: filterText(q.CompanyID), Status: filterText(q.Status),
		DivisionID: filterText(q.DivisionID), LocationID: filterText(q.LocationID),
		NamePattern: namePattern, NumberPattern: numberPattern,
		SortBy: q.SortBy, SortOrder: q.SortOrder, RowLimit: q.Take, RowOffset: (q.Page - 1) * q.Take,
	})
	if err != nil {
		return contract.ResponseEmployeeList{}, fmt.Errorf("employee: list: %w", err)
	}
	total, err := queries.CountEmployees(ctx, store.CountEmployeesParams{
		TypeCode: placement.PrimaryTypeCode, Today: today, ScopeAll: scope.All, CompanyIds: ids,
		CompanyID: filterText(q.CompanyID), Status: filterText(q.Status),
		DivisionID: filterText(q.DivisionID), LocationID: filterText(q.LocationID),
		NamePattern: namePattern, NumberPattern: numberPattern,
	})
	if err != nil {
		return contract.ResponseEmployeeList{}, fmt.Errorf("employee: count: %w", err)
	}

	items := make([]contract.ResponseEmployeeListItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseEmployeeListItem{
			Id: row.ID, EmployeeNumber: row.EmployeeNumber, FullName: row.FullName, PreferredName: textPtr(row.PreferredName),
			Status:   contract.EmployeeStatus(row.Status),
			JoinDate: openapi_types.Date{Time: dateOf(row.JoinDate.Time)},
			Company:  contract.EmployeeCompanyRef{Id: row.CompanyID, Code: row.CompanyCode, Name: row.CompanyName},
			Division: namedRef(row.DivisionID, row.DivisionName), Position: namedRef(row.PositionID, row.PositionName),
			Location: namedRef(row.LocationID, row.LocationName),
		}
	}
	return contract.ResponseEmployeeList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}, nil
}

// namedRef is a reference that the query left empty when the employee has no assignment in force.
func namedRef(id, name string) *contract.EmployeeNamedRef {
	if id == "" {
		return nil
	}
	return &contract.EmployeeNamedRef{Id: id, Name: name}
}

func filterText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

// searchPatterns builds the two ILIKE patterns of a search: a substring of the name and a prefix of the number.
// It escapes the wildcards, so a search is a literal text and never a pattern.
func searchPatterns(search string) (name, number pgtype.Text) {
	search = strings.TrimSpace(search)
	if search == "" {
		return pgtype.Text{}, pgtype.Text{}
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
	return pgtype.Text{String: "%" + escaped + "%", Valid: true}, pgtype.Text{String: escaped + "%", Valid: true}
}
