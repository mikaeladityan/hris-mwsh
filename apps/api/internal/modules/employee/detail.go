package employee

import (
	"context"
	"errors"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Get reads one employee with the account summary and the primary assignment in force today. An employee
// outside the company list of the actor answers 404, as an unknown one does (BR14, S05).
func (s *Service) Get(ctx context.Context, id string) (contract.ResponseEmployee, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	out, err := s.viewOn(ctx, store.New(s.pool), id, pgDate(s.businessDate()))
	if errors.Is(err, errEmployeeGone) {
		return contract.ResponseEmployee{}, notFound(employeeNotFound)
	}
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	if !scope.Allows(out.Company.Id) {
		return contract.ResponseEmployee{}, notFound(employeeNotFound)
	}
	return out, nil
}
