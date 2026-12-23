package announcement

import (
	"context"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
)

// Bounds of the employee lookup (api.md #15): the picker shows a short list.
const (
	lookupDefaultTake = 10
	lookupMaxTake     = 20
)

// likeEscaper escapes the wildcards of an ILIKE pattern, so a search text is always literal text.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// EmployeeLookup searches the employees of the company scope for the picker of the mode "employees" (BR27). An
// employee of a company outside the scope is never returned. take 0 means the default; a take over the maximum is 422.
func (s *Service) EmployeeLookup(ctx context.Context, search string, take int) ([]contract.ResponseAnnouncementEmployeeLookupItem, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return nil, err
	}
	if take == 0 {
		take = lookupDefaultTake
	}
	if take < 1 || take > lookupMaxTake {
		return nil, issue("out_of_range", "take harus 1 sampai 20", "take")
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return nil, err
	}
	rows, err := store.New(s.pool).SearchEmployeesInScope(ctx, store.SearchEmployeesInScopeParams{
		HasAllCompanies: scope.All,
		CompanyIds:      nonNilStrings(scope.IDs),
		Search:          likeEscaper.Replace(strings.TrimSpace(search)),
		Take:            int32(take),
	})
	if err != nil {
		return nil, err
	}
	items := make([]contract.ResponseAnnouncementEmployeeLookupItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, contract.ResponseAnnouncementEmployeeLookupItem{
			Id: r.ID, EmployeeNumber: r.EmployeeNumber, FullName: r.FullName,
			Company: contract.AnnouncementCompanyRef{Id: r.CompanyID, Code: r.CompanyCode, Name: r.CompanyName},
		})
	}
	return items, nil
}
