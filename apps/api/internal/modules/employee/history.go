package employee

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// StatusHistory lists every state change of an employee, newest first. The list is not paged (api.md). An
// employee outside the company list of the actor answers 404.
func (s *Service) StatusHistory(ctx context.Context, id string) (contract.ResponseEmployeeStatusHistory, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployeeStatusHistory{}, err
	}
	if _, err := s.visibleState(ctx, user, id); err != nil {
		return contract.ResponseEmployeeStatusHistory{}, err
	}
	rows, err := store.New(s.pool).ListStatusHistory(ctx, id)
	if err != nil {
		return contract.ResponseEmployeeStatusHistory{}, fmt.Errorf("employee: list status history: %w", err)
	}
	items := make([]contract.ResponseEmployeeStatusHistoryItem, len(rows))
	for i, row := range rows {
		items[i] = contract.ResponseEmployeeStatusHistoryItem{
			Id: row.ID, FromStatus: contract.EmployeeStatus(row.FromStatus), ToStatus: contract.EmployeeStatus(row.ToStatus),
			Reason: contract.EmployeeNamedRef{Id: row.ReasonID, Name: row.ReasonName},
			Note:   textPtr(row.Note), ActorName: row.ActorName, CreatedAt: jsontime.Time(row.CreatedAt.Time),
		}
	}
	return contract.ResponseEmployeeStatusHistory{Items: items}, nil
}
