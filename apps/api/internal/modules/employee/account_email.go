package employee

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// SetAccountEmail gives the placeholder account of an employee a real login email (BR56). It is the only way a
// placeholder becomes a real email; a real email is never changed here. Order of the checks: scope 404, own
// account 403, no account 404, placeholder 409, email shape and domain 422 (the shape is read first, before any
// lock). Lock order (D14): the employee row (step 3), then the account session lock (step 4). The password, the
// flag, the status, and the deadline period do not change. The activity line holds neither the old nor the new
// email (BR17, BR41).
func (s *Service) SetAccountEmail(ctx context.Context, id string, in contract.RequestEmployeeAccountEmail) (contract.ResponseEmployee, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	email := accountadmin.LoginIdentifier(accountadmin.KindEmail, in.Email)
	if err := checkLoginEmail(email); err != nil {
		return contract.ResponseEmployee{}, err
	}

	var out contract.ResponseEmployee
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		locked, err := q.LockEmployee(ctx, id) // step 3
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(employeeNotFound)
		}
		if err != nil {
			return fmt.Errorf("employee: lock employee: %w", err)
		}
		scope, err := rbac.CompanyScope(ctx, tx, user)
		if err != nil {
			return err
		}
		if !scope.Allows(locked.CompanyID) {
			return notFound(employeeNotFound)
		}
		if locked.AccountID.Valid && locked.AccountID.String == user.ID {
			return httpx.Forbidden("Anda tidak dapat mengubah email akun milik Anda sendiri", "")
		}
		if !locked.AccountID.Valid {
			return notFound("Akun karyawan tidak ditemukan")
		}
		account := locked.AccountID.String
		if err := accountadmin.LockSessions(ctx, tx, account); err != nil { // step 4
			return err
		}
		switch err := accountadmin.SetPlaceholderEmail(ctx, tx, account, email); {
		case errors.Is(err, accountadmin.ErrNotPlaceholder):
			return httpx.Conflict("Akun karyawan ini sudah memakai email asli", "", nil)
		case err != nil:
			return err
		}
		// The token claim carries the email, so the person logs in again.
		if err := accountadmin.RevokeSessions(ctx, tx, account); err != nil {
			return mapAccountErr(err)
		}
		description := fmt.Sprintf("Email akun karyawan %s (%s) diatur", locked.EmployeeNumber, locked.ID)
		if err := s.activity.LogTx(ctx, tx, activity.Update, description); err != nil {
			return err
		}
		out, err = s.viewOn(ctx, q, id, pgDate(s.businessDate()))
		return err
	})
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	return out, nil
}

// checkLoginEmail answers 422 for an email that is not a plain address or that has the reserved domain (BR43).
func checkLoginEmail(email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return invalid("invalid_value", "Format email tidak valid", "email")
	}
	if accountadmin.IsPlaceholderEmail(email) {
		return invalid("invalid_value", "Domain email ini tidak dapat dipakai", "email")
	}
	return nil
}
