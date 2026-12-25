package permohonan

// The two overtime order routes of the queue (plan T51 and the approvalinbox integration task). The module overtime owns
// the order. This file builds the caller from the token and calls the registered source through the port, so no module
// imports another (A02, A03).

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// overtimeSource returns the registered source of the overtime orders. No source gives the 404 of a missing item: the
// queue then shows no overtime item (AC34).
func (s *service) overtimeSource() (approvalinbox.Source, error) {
	if s.Inbox != nil {
		if src, ok := s.Inbox.Source(kindOvertimeOrder); ok {
			return src, nil
		}
	}
	return nil, domainError(CodeNotFound, "Perintah lembur tidak ditemukan")
}

// inboxCaller builds the queue caller from the request user: the account, the employee of the account, the keys of the
// token, and the company access list. All of them are read here, never taken from the request (S05, S10).
func (s *service) inboxCaller(ctx context.Context, user auth.User) (approvalinbox.Caller, error) {
	employeeID, err := store.New(s.Pool).GetEmployeeIDByAccount(ctx, db.TextOrNull(user.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return approvalinbox.Caller{}, fmt.Errorf("permohonan: read caller employee: %w", err)
	}
	scope, err := rbac.CompanyScope(ctx, s.Pool, user)
	if err != nil {
		return approvalinbox.Caller{}, fmt.Errorf("permohonan: company scope: %w", err)
	}
	return approvalinbox.Caller{
		AccountID: user.ID, EmployeeID: employeeID, Permissions: user.Perms, AllCompanies: scope.All, CompanyIDs: scope.IDs,
	}, nil
}

// InboxOvertimeOrder reads one overtime order item of the queue.
func (s *service) InboxOvertimeOrder(ctx context.Context, user auth.User, id string) (approvalinbox.Detail, error) {
	src, err := s.overtimeSource()
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	caller, err := s.inboxCaller(ctx, user)
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	return src.Get(ctx, s.Pool, caller, id)
}

// DecideOvertimeOrder decides the current step of an overtime order in one transaction. The source checks the step, the
// company access list, and the key, and writes the activity line of the decision in the same transaction (S02).
func (s *service) DecideOvertimeOrder(ctx context.Context, user auth.User, id string, in approvalinbox.Decision) (approvalinbox.Detail, error) {
	src, err := s.overtimeSource()
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	caller, err := s.inboxCaller(ctx, user)
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	var detail approvalinbox.Detail
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		detail, err = src.Decide(ctx, tx, caller, id, in)
		return err
	})
	if err != nil {
		return approvalinbox.Detail{}, err
	}
	return detail, nil
}
