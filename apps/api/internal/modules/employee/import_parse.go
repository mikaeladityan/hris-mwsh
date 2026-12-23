package employee

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// Error codes of the import file (api.md → Error cases). The platform owns the codes and the status of each (BR61).
const (
	CodeImportHeaderInvalid = csvimport.CodeHeaderInvalid
	CodeImportFileInvalid   = csvimport.CodeFileInvalid
	CodeImportFileTooLarge  = csvimport.CodeFileTooLarge
	CodeImportRowLimit      = csvimport.CodeRowLimit
)

// ImportRow is one data row of the file. Number is the source line of the file: the header is line 1, and the comment
// rows and the blank rows count (BR68). Cells hold the trimmed text of the cell in the order of the column list (a
// column that the file lacks holds ""). The platform reader trimmed every cell, so a leading space, tab, or carriage
// return is gone before the formula check (BR63).
type ImportRow struct {
	Number int
	Cells  []string
}

// Cell returns the text of a column of the row.
func (r ImportRow) Cell(index int) string { return r.Cells[index] }

// Value returns the text of a column of the row by its key.
func (r ImportRow) Value(key contract.EmployeeImportColumn) string {
	return r.Cells[importColumnAt(key)]
}

// ImportSpec is the header spec of the employee import (BR26, BR60, BR69): the HRIS template columns, with the always
// required columns in Required and the others in Optional. The headers match without case and edge spaces. Its
// Choose picks the Talenta spec when the header equals the 35 Talenta headers (BR45). The spec has no signed
// column: the phone exception of BR48 stays in the row rule (BR63).
func ImportSpec() csvimport.Spec {
	spec := csvimport.Spec{Choose: chooseImportSpec}
	for _, c := range importColumns {
		if c.Required {
			spec.Required = append(spec.Required, string(c.Key))
		} else {
			spec.Optional = append(spec.Optional, string(c.Key))
		}
	}
	return spec
}

// ImportRowsFromTable maps the rows of a read table to the 27 cells of the column list. An HRIS file maps by the
// canonical header. A Talenta file maps by the targets of talentaColumns, and the 8 discarded columns are dropped
// here, before any check, log, or stage (S19, BR45, BR60): the cells of the table are cleared too. Row.Number is the
// source line (BR68).
func ImportRowsFromTable(t *csvimport.Table) []ImportRow {
	var positions []int
	talenta := isTalentaHeader(t.Headers)
	if talenta {
		positions = talentaPositions()
	} else {
		positions = make([]int, len(t.Headers))
		for i, name := range t.Headers {
			positions[i] = importColumnIndex(name)
		}
	}
	rows := make([]ImportRow, len(t.Rows))
	for i, src := range t.Rows {
		cells := make([]string, len(importColumns))
		for j, cell := range src.Cells {
			if p := positions[j]; p >= 0 {
				cells[p] = cell
			} else if talenta {
				src.Cells[j] = ""
			}
		}
		rows[i] = ImportRow{Number: src.Number, Cells: cells}
	}
	return rows
}
