package employee

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ChangeStatus moves the employee to another state and moves the account with it, in one transaction (BR5,
// BR6, BR12). Order of the checks: scope 404, own account 403, transition 422, reason 422. The transaction
// then takes the lock order of flow.md (D14): the employee row (step 3), then the account session lock (step 4).
//
// The state is read before the lock and compared after it. When another request moved the employee in
// between, the answer is 409: the actor decided on a state that no longer holds (E-AC8, D12).
func (s *Service) ChangeStatus(ctx context.Context, id string, in contract.RequestEmployeeStatusChange) (contract.ResponseEmployee, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	seen, err := s.visibleState(ctx, user, id)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	if seen.AccountID.Valid && seen.AccountID.String == user.ID {
		return contract.ResponseEmployee{}, httpx.Forbidden("Anda tidak dapat mengubah status karyawan milik akun Anda sendiri", "")
	}
	to := store.EmployeeStatus(in.ToStatus)
	if !transitionAllowed(seen.Status, to) {
		return contract.ResponseEmployee{}, invalid("invalid_transition",
			fmt.Sprintf("Status %s tidak dapat diubah menjadi %s", seen.Status, to), "to_status")
	}
	reason, err := store.New(s.pool).GetReasonForMove(ctx, in.ReasonId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !reason.Active) {
		return contract.ResponseEmployee{}, invalid("invalid_value", "Alasan tidak ditemukan atau tidak aktif", "reason_id")
	}
	if err != nil {
		return contract.ResponseEmployee{}, fmt.Errorf("employee: read reason: %w", err)
	}

	var out contract.ResponseEmployee
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		locked, err := q.LockEmployee(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(employeeNotFound)
		}
		if err != nil {
			return fmt.Errorf("employee: lock employee: %w", err)
		}
		if locked.Status != seen.Status {
			return errStateChanged()
		}
		if to == store.EmployeeStatusACTIVE {
			if err := s.checkRequiredFieldsPresent(ctx, tx, q, id); err != nil {
				return err
			}
		}
		if err := s.moveAccount(ctx, tx, q, locked, to); err != nil {
			return err
		}
		return s.recordMove(ctx, tx, q, user.ID, user.Email, locked, to, in, &out)
	})
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	return out, nil
}

func errStateChanged() *httpx.AppError {
	return httpx.Conflict("Status karyawan sudah diubah oleh permintaan lain. Muat ulang data lalu coba lagi", "", nil)
}

// visibleState reads the state of an employee that the actor may see. An unknown employee and one outside the
// company list answer the same 404 (BR14, S05).
func (s *Service) visibleState(ctx context.Context, user auth.User, id string) (store.GetEmployeeStateRow, error) {
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return store.GetEmployeeStateRow{}, err
	}
	row, err := store.New(s.pool).GetEmployeeState(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetEmployeeStateRow{}, notFound(employeeNotFound)
	}
	if err != nil {
		return store.GetEmployeeStateRow{}, fmt.Errorf("employee: read state: %w", err)
	}
	if !scope.Allows(row.CompanyID) {
		return store.GetEmployeeStateRow{}, notFound(employeeNotFound)
	}
	return row, nil
}

// checkRequiredFieldsPresent is the BR9 check of a move to ACTIVE: each field of the Settings list must be set.
// It answers 422 with the missing field names.
func (s *Service) checkRequiredFieldsPresent(ctx context.Context, tx pgx.Tx, q *store.Queries, id string) error {
	missing, err := s.missingRequiredFields(ctx, tx, q, id)
	if err != nil {
		return err
	}
	var issues []httpx.Issue
	for _, field := range missing {
		issues = append(issues, httpx.Issue{Code: codeRequiredFieldEmpty, Path: []any{field}, Message: "Kolom ini wajib diisi"})
	}
	if len(issues) > 0 {
		return httpx.Validation("Validasi gagal", issues)
	}
	return nil
}

// missingRequiredFields returns the names of the fields of the Settings list that the stored employee lacks.
func (s *Service) missingRequiredFields(ctx context.Context, tx pgx.Tx, q *store.Queries, id string) ([]string, error) {
	row, err := q.GetEmployeeView(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("employee: read employee: %w", err)
	}
	required, err := s.hr.RequiredFields(ctx, tx, s.businessDate())
	if err != nil {
		return nil, fmt.Errorf("employee: read required fields: %w", err)
	}
	have := map[string]bool{
		"birth_date":     row.BirthDate.Valid,
		"gender":         row.Gender.Valid,
		"phone":          row.Phone.Valid && row.Phone.String != "",
		"personal_email": row.PersonalEmail.Valid && row.PersonalEmail.String != "",
	}
	var missing []string
	for _, field := range required {
		if present, known := have[field]; known && !present {
			missing = append(missing, field)
		}
	}
	return missing, nil
}

// moveAccount applies the account effect of the new state (BR12). The caller holds the employee row (step 3).
func (s *Service) moveAccount(ctx context.Context, tx pgx.Tx, q *store.Queries, locked store.LockEmployeeRow, to store.EmployeeStatus) error {
	if !locked.AccountID.Valid {
		return nil
	}
	account := locked.AccountID.String
	switch effectOf(to) {
	case effectActivate:
		return mapAccountErr(accountadmin.SetStatus(ctx, tx, account, accountadmin.StatusActive))
	case effectSuspend:
		if err := accountadmin.LockSessions(ctx, tx, account); err != nil { // step 4
			return err
		}
		if err := accountadmin.SetStatus(ctx, tx, account, accountadmin.StatusSuspended); err != nil {
			return mapAccountErr(err)
		}
		return mapAccountErr(accountadmin.RevokeSessions(ctx, tx, account))
	case effectDelete:
		// Step 4 only. recordMove clears the link and deletes the account: employees.account_id restricts the
		// account row, so the link goes first.
		return accountadmin.LockSessions(ctx, tx, account)
	default:
		return nil
	}
}

func mapAccountErr(err error) error {
	if errors.Is(err, accountadmin.ErrNotFound) {
		return httpx.Conflict("Akun karyawan tidak ditemukan atau berada di status yang tidak dapat diubah", "", nil)
	}
	return err
}

// recordMove writes the state, the account delete of a CANCELLED employee, the history row, and the log line,
// then reads the response.
func (s *Service) recordMove(ctx context.Context, tx pgx.Tx, q *store.Queries, actorID, actorEmail string,
	locked store.LockEmployeeRow, to store.EmployeeStatus, in contract.RequestEmployeeStatusChange, out *contract.ResponseEmployee) error {

	clear := effectOf(to) == effectDelete && locked.AccountID.Valid
	n, err := q.UpdateEmployeeStatus(ctx, store.UpdateEmployeeStatusParams{
		ID: locked.ID, FromStatus: locked.Status, ToStatus: to, ClearAccount: clear,
	})
	if err != nil {
		return fmt.Errorf("employee: update status: %w", err)
	}
	if n == 0 {
		return errStateChanged()
	}
	if clear {
		if err := accountadmin.Delete(ctx, tx, locked.AccountID.String, deletableAccountStatuses...); err != nil {
			return mapAccountErr(err)
		}
	}
	if err := q.InsertStatusHistory(ctx, store.InsertStatusHistoryParams{
		EmployeeID: locked.ID, FromStatus: locked.Status, ToStatus: to, ReasonID: in.ReasonId,
		Note:           optionalText(deref(in.Note)),
		ActorAccountID: pgtype.Text{String: actorID, Valid: true}, ActorName: actorEmail,
	}); err != nil {
		return fmt.Errorf("employee: insert status history: %w", err)
	}
	// BR17: the number, the id, and the two states; no note and no reason text.
	description := fmt.Sprintf("Status karyawan %s (%s) diubah dari %s ke %s", locked.EmployeeNumber, locked.ID, locked.Status, to)
	if err := s.activity.LogTxCompanies(ctx, tx, []string{locked.CompanyID}, activity.Update, description); err != nil {
		return err
	}
	view, err := s.viewOn(ctx, q, locked.ID, pgDate(s.businessDate()))
	if err != nil {
		return err
	}
	*out = view
	return nil
}
