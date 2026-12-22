package calendar

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// The source CSV import follows the platform pattern (calendar BR51): template, preview, review, job. Its limits are
// fixed by BR30. They are invariants of the source client, not Settings parameters (api.md endpoint 25).
const (
	// importModule is the module of every run of this package (platform BR10).
	importModule = "calendar"
	// sourceImportType is the import type of the source CSV run.
	sourceImportType = "source"

	sourceImportTemplateVersion = 1
	// sourceImportMinRowBytes is the shortest data row that can be valid ("2000-01-01,COLLECTIVE_LEAVE,a" and a line
	// end, rounded down). It gives the row cap that the byte cap allows.
	sourceImportMinRowBytes = 30
	// sourceImportMaxRows is the largest file that fits the byte cap (api.md endpoint 25).
	sourceImportMaxRows = MaxSourceCSVBytes / sourceImportMinRowBytes
	// sourceImportMultipartOverhead is the room for the multipart framing above the file bytes (S06).
	sourceImportMultipartOverhead = 8 << 10
)

// The column names of the source CSV. The list is one list in the API; the web keeps no copy (calendar BR50).
const (
	sourceColumnDate = "DATE"
	sourceColumnKind = "KIND"
	sourceColumnName = "NAME"
)

var sourceImportHeaders = []string{sourceColumnDate, sourceColumnKind, sourceColumnName}

// sourceImportScope is the run scope of an actor's source import (platform BR10).
func sourceImportScope(accountID string) importrun.Scope {
	return importrun.Scope{Module: importModule, ImportType: sourceImportType, OwnerAccountID: accountID}
}

// sourceImportSpec is the platform column spec. The header match ignores case, so `date,kind,name` still works.
func sourceImportSpec() csvimport.Spec {
	return csvimport.Spec{Required: sourceImportHeaders}
}

// sourceImportLimits are the fixed limits of BR30: 64 KiB, and the rows that fit.
func sourceImportLimits() csvimport.Limits {
	return csvimport.Limits{MaxBytes: MaxSourceCSVBytes, MaxRows: sourceImportMaxRows}
}

// SourceImportConfig is the body of endpoint 25: the columns and the fixed limits.
func SourceImportConfig() contract.ResponseCalendarSourceImportConfig {
	columns := make([]contract.CalendarImportColumn, 0, len(sourceImportHeaders))
	for _, name := range sourceImportHeaders {
		columns = append(columns, contract.CalendarImportColumn{Name: name, Required: true})
	}
	return contract.ResponseCalendarSourceImportConfig{
		TemplateVersion: sourceImportTemplateVersion,
		Columns:         columns,
		MaxFileKib:      MaxSourceCSVBytes >> 10,
		MaxDaysPerYear:  maxSourceDaysPerYear,
		MaxRows:         sourceImportMaxRows,
	}
}
