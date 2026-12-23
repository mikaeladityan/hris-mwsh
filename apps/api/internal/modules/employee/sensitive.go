package employee

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// sensitiveFields is the one list of the sensitive fields of BR44, in the order of the activity line. A field that
// moves into or out of the set changes this list only.
var sensitiveFields = []string{"nik", "address_id_card", "address_residential"}

var nikFormat = regexp.MustCompile(`^[0-9]{16}$`)

// RevealSensitive returns the full NIK and the addresses of one employee to a holder of `employee:sensitive:read`
// (the route checks the key). It writes one activity line with the employee id, the number, and the field names:
// never a value (BR44). An employee outside the company list answers 404 (S05).
func (s *Service) RevealSensitive(ctx context.Context, id string) (contract.ResponseEmployeeSensitive, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployeeSensitive{}, err
	}
	var out contract.ResponseEmployeeSensitive
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		scope, err := rbac.CompanyScope(ctx, tx, user)
		if err != nil {
			return err
		}
		row, err := q.GetEmployeeSensitive(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(employeeNotFound)
		}
		if err != nil {
			return fmt.Errorf("employee: read sensitive fields: %w", err)
		}
		if !scope.Allows(row.CompanyID) {
			return notFound(employeeNotFound)
		}
		out = contract.ResponseEmployeeSensitive{
			Nik: textPtr(row.Nik), AddressIdCard: textPtr(row.AddressIDCard), AddressResidential: textPtr(row.AddressResidential),
		}
		description := fmt.Sprintf("Data sensitif karyawan %s (%s) dibuka: %s", row.EmployeeNumber, row.ID, strings.Join(sensitiveFields, ", "))
		return s.activity.LogTx(ctx, tx, activity.Update, description)
	})
	if err != nil {
		return contract.ResponseEmployeeSensitive{}, err
	}
	return out, nil
}

// checkSensitiveEdit applies BR44 item 3 to an edit: a body that holds a sensitive key needs `employee:sensitive:read`
// (403, before any other check), and a NIK must be 16 digits (422, with no value in the message). A null clears.
func checkSensitiveEdit(user auth.User, in contract.RequestEmployeeUpdate, present map[string]bool) error {
	touches := false
	for _, field := range sensitiveFields {
		touches = touches || present[field]
	}
	if !touches {
		return nil
	}
	if !rbac.HasPerm(user, rbac.EmployeeSensitiveRead) {
		return httpx.Forbidden("Anda tidak berhak mengubah data sensitif karyawan", "")
	}
	if present["nik"] && in.Nik != nil && !nikFormat.MatchString(*in.Nik) {
		return invalid("invalid_value", "NIK harus 16 digit angka", "nik")
	}
	return nil
}
