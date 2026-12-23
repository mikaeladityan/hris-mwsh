package employee

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ReactivateAccount enables again the account that the password deadline disabled (BR39). It works only when the
// employee is ACTIVE and the account carries the mark of BR37; the account keeps its flag and its password and gets a
// new period. Order of the checks: scope 404, no account 404, employee not ACTIVE 409, no mark 409. Lock order (D14):
// the employee row (step 3), then the conditional update of the account row. The action sets no session state, so it
// takes no session lock (flow.md). The activity line holds the number and the id, no personal value (BR41).
func (s *Service) ReactivateAccount(ctx context.Context, id string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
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
		if !locked.AccountID.Valid {
			return notFound("Akun karyawan tidak ditemukan")
		}
		if locked.Status != store.EmployeeStatusACTIVE {
			return errNotReactivatable()
		}
		switch err := accountadmin.Reactivate(ctx, tx, locked.AccountID.String); {
		case errors.Is(err, accountadmin.ErrNotLocked):
			return errNotReactivatable()
		case err != nil:
			return err
		}
		description := fmt.Sprintf("Akun karyawan %s (%s) diaktifkan kembali", locked.EmployeeNumber, locked.ID)
		return s.activity.LogTx(ctx, tx, activity.Update, description)
	})
}

func errNotReactivatable() *httpx.AppError {
	return httpx.Conflict("Akun karyawan ini tidak dinonaktifkan oleh batas waktu kata sandi atau karyawan belum berstatus aktif", "", nil)
}
