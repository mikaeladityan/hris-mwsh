package employee

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// alwaysRequired are the fields that the create function always needs (BR9). They match the `required` list
// of RequestEmployeeCreate. The idempotency key is not a form field, so it is not listed.
var alwaysRequired = []string{
	"company_id", "full_name", "join_date", "email", "division_id", "position_id",
	"location_id", "employee_type_id", "work_arrangement_id",
}

// FormConfig answers which fields the create form requires: the always-required fields, then each field that
// the Settings list `employee.required_fields` adds (BR9, AC14). The list is global-only, so it needs no company.
func (s *Service) FormConfig(ctx context.Context) (contract.ResponseEmployeeFormConfig, error) {
	if _, err := requestUser(ctx); err != nil {
		return contract.ResponseEmployeeFormConfig{}, err
	}
	extra, err := s.hr.RequiredFields(ctx, s.pool, s.businessDate())
	if err != nil {
		return contract.ResponseEmployeeFormConfig{}, fmt.Errorf("employee: read required fields: %w", err)
	}
	fields := make([]string, 0, len(alwaysRequired)+len(extra))
	fields = append(fields, alwaysRequired...)
	for _, name := range extra {
		if !contains(fields, name) {
			fields = append(fields, name)
		}
	}
	return contract.ResponseEmployeeFormConfig{RequiredFields: fields}, nil
}

func contains(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}
