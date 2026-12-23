package employee

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// ImportTemplateFile is the template of the import: the file name, the header row, and the two note rows (BR27, BR62).
// The handler sends it with `csvimport.ServeTemplate`.
type ImportTemplateFile struct {
	Filename string
	Headers  []string
	Notes    [][]string
}

// ImportTemplate returns the CSV template of BR27 with the required marks of the Settings list of the moment. It
// reads no batch and writes no activity line.
func (s *Service) ImportTemplate(ctx context.Context) (ImportTemplateFile, error) {
	required, err := s.hr.RequiredFields(ctx, s.pool, s.businessDate())
	if err != nil {
		return ImportTemplateFile{}, fmt.Errorf("employee import: read the required fields: %w", err)
	}
	headers, notes := BuildImportTemplate(required)
	return ImportTemplateFile{Filename: importTemplateFilename, Headers: headers, Notes: notes}, nil
}

// ImportConfig answers the import configuration (BR26, BR45): the one ordered column list with the required marks
// (the always-required columns plus `employee.required_fields`), the template version, the file limit, the two
// Settings limits, and the Talenta headers. The web keeps no copy of any of it. It reads no batch and no scope.
func (s *Service) ImportConfig(ctx context.Context) (contract.ResponseEmployeeImportConfig, error) {
	today := s.businessDate()
	required, err := s.hr.RequiredFields(ctx, s.pool, today)
	if err != nil {
		return contract.ResponseEmployeeImportConfig{}, fmt.Errorf("employee import: read the required fields: %w", err)
	}
	maxRows, err := s.hr.ImportMaxRows(ctx, s.pool, today)
	if err != nil {
		return contract.ResponseEmployeeImportConfig{}, fmt.Errorf("employee import: read the row limit: %w", err)
	}
	maxNew, err := s.hr.ImportMaxNewPositions(ctx, s.pool, today)
	if err != nil {
		return contract.ResponseEmployeeImportConfig{}, fmt.Errorf("employee import: read the new position limit: %w", err)
	}

	columns := make([]contract.ResponseEmployeeImportConfigColumn, len(importColumns))
	for i, c := range importColumns {
		columns[i] = contract.ResponseEmployeeImportConfigColumn{Key: c.Key, Required: ImportColumnRequired(c, required)}
	}
	talenta := TalentaHeaders()
	return contract.ResponseEmployeeImportConfig{
		Columns: columns, TemplateVersion: ImportTemplateVersion, MaxFileBytes: ImportMaxFileBytes,
		MaxRows: maxRows, MaxNewPositions: &maxNew, TalentaHeaders: &talenta,
	}, nil
}
