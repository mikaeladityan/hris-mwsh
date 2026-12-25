package employee

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// fillLinkFields sets the activation time and the account link fields of the summary (AA-BR18). The state comes from
// the latest link row of the account. The id, the purpose, and the expiry are set only for a live link: an expired,
// used, or voided one leaves them null. An activated account with a live RESET link shows both (AA-AC28).
func (s *Service) fillLinkFields(ctx context.Context, summary *contract.EmployeeAccountSummary, activatedAt pgtype.Timestamptz) error {
	if activatedAt.Valid {
		at := jsontime.Time(activatedAt.Time)
		summary.ActivatedAt = &at
	}
	link, err := accountlink.ReadState(ctx, s.pool, summary.Id)
	if err != nil {
		return fmt.Errorf("employee: read the link state: %w", err)
	}
	state := contract.AccountLinkState(link.State)
	summary.LinkState = &state
	if link.State != accountlink.StateLive {
		return nil
	}
	purpose := contract.AccountLinkPurpose(link.Purpose)
	expires := jsontime.Time(link.ExpiresAt)
	summary.LinkId, summary.LinkPurpose, summary.LinkExpiresAt = &link.LinkID, &purpose, &expires
	return nil
}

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
