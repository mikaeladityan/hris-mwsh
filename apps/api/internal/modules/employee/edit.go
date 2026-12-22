package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const employeeNotFound = "Karyawan tidak ditemukan"

// editFields are the personal fields that an edit can change, in the order of the activity line.
var editFields = []string{"full_name", "preferred_name", "birth_date", "gender", "phone", "personal_email"}

// checkNoRequiredFieldCleared keeps the minimum data (BR9): an edit answers 422 when it clears a field of the
// Settings list `employee.required_fields`. The full name is the one always-required field that an edit can
// touch; Edit refuses a blank one. A field that the body leaves out is not checked, so an employee that already
// lacks a field can still edit another one.
func (s *Service) checkNoRequiredFieldCleared(ctx context.Context, tx pgx.Tx, in contract.RequestEmployeeUpdate, present map[string]bool) error {
	cleared := map[string]bool{
		"birth_date":     present["birth_date"] && in.BirthDate == nil,
		"gender":         present["gender"] && in.Gender == nil,
		"phone":          present["phone"] && strings.TrimSpace(deref(in.Phone)) == "",
		"personal_email": present["personal_email"] && strings.TrimSpace(string(deref(in.PersonalEmail))) == "",
	}
	required, err := s.hr.RequiredFields(ctx, tx, s.businessDate())
	if err != nil {
		return fmt.Errorf("employee: read required fields: %w", err)
	}
	var issues []httpx.Issue
	for _, field := range required {
		if cleared[field] {
			issues = append(issues, httpx.Issue{Code: codeRequiredFieldEmpty, Path: []any{field}, Message: "Kolom ini wajib diisi"})
		}
	}
	if len(issues) > 0 {
		return httpx.Validation("Validasi gagal", issues)
	}
	return nil
}

// Edit changes the personal data of an employee (BR21). `present` names the keys that the body held: a present
// key with a null value clears an optional field, a missing key keeps the value. A final employee answers 409
// (BR7). The log line holds the number, the id, and the field names, never a value (BR17).
func (s *Service) Edit(ctx context.Context, id string, in contract.RequestEmployeeUpdate, present map[string]bool) (contract.ResponseEmployee, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	fullName := strings.TrimSpace(deref(in.FullName))
	if present["full_name"] && fullName == "" {
		return contract.ResponseEmployee{}, invalid("invalid_value", "Nama lengkap wajib diisi", "full_name")
	}

	var out contract.ResponseEmployee
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		row, err := q.LockEmployee(ctx, id)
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
		if !scope.Allows(row.CompanyID) {
			return notFound(employeeNotFound)
		}
		if row.Status == store.EmployeeStatusINACTIVE || row.Status == store.EmployeeStatusCANCELLED {
			return httpx.Conflict("Data karyawan yang sudah berstatus akhir tidak dapat diubah", "", nil)
		}

		if err := s.checkNoRequiredFieldCleared(ctx, tx, in, present); err != nil {
			return err
		}

		if err := q.UpdateEmployeePersonal(ctx, store.UpdateEmployeePersonalParams{
			ID:               id,
			SetFullName:      present["full_name"],
			FullName:         fullName,
			SetPreferredName: present["preferred_name"],
			PreferredName:    optionalText(deref(in.PreferredName)),
			SetBirthDate:     present["birth_date"],
			BirthDate:        optionalDate(in.BirthDate),
			SetGender:        present["gender"],
			Gender:           optionalGender(in.Gender),
			SetPhone:         present["phone"],
			Phone:            optionalText(deref(in.Phone)),
			SetPersonalEmail: present["personal_email"],
			PersonalEmail:    optionalText(string(deref(in.PersonalEmail))),
		}); err != nil {
			return fmt.Errorf("employee: update personal data: %w", err)
		}
		if present["full_name"] && row.AccountID.Valid {
			first, last := splitName(fullName)
			if err := q.UpdateProfileName(ctx, store.UpdateProfileNameParams{
				AccountID: row.AccountID.String, FirstName: first, LastName: optionalText(last),
			}); err != nil {
				return fmt.Errorf("employee: update profile name: %w", err)
			}
		}

		var changed []string
		for _, field := range editFields {
			if present[field] {
				changed = append(changed, field)
			}
		}
		description := fmt.Sprintf("Data pribadi karyawan %s (%s) diubah: %s", row.EmployeeNumber, row.ID, strings.Join(changed, ", "))
		if err := s.activity.LogTxCompanies(ctx, tx, []string{row.CompanyID}, activity.Update, description); err != nil {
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
