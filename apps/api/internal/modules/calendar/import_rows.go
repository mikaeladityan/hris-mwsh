package calendar

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// The entry CSV import (calendar BR40 to BR53, api.md endpoints 20 to 24). This file holds the column list, the raw
// row, and the payload that the preview stores for the job.

// entryImportType is the import type of the entry import run (platform BR10).
const entryImportType = "entries"

// entryListSeparator is the separator inside the cell EMPLOYEE_TYPE_CODES (api.md endpoint 20).
const entryListSeparator = "|"

// The column names, one list in the API (calendar BR50). The web keeps no copy.
const (
	colCompany       = "COMPANY_CODE"
	colCalendar      = "CALENDAR_NAME"
	colLocation      = "LOCATION_CODE"
	colDate          = "DATE"
	colEffect        = "EFFECT"
	colDayType       = "DAY_TYPE_CODE"
	colName          = "NAME"
	colWorkFrom      = "WORK_FROM"
	colWorkUntil     = "WORK_UNTIL"
	colEmployeeTypes = "EMPLOYEE_TYPE_CODES"
)

// entryImportHeaders is the ordered column list of the template and the config.
var entryImportHeaders = []string{
	colCompany, colCalendar, colLocation, colDate, colEffect, colDayType, colName, colWorkFrom, colWorkUntil, colEmployeeTypes,
}

// entryImportRequired are the columns that a file must have and a row must fill (api.md endpoint 20).
var entryImportRequired = []string{colCompany, colDate, colEffect, colDayType, colName}

// EntryImportSpec is the platform column spec. No column is a number or a phone, so a leading + or - is a formula
// character everywhere (calendar BR53).
func EntryImportSpec() csvimport.Spec {
	required := make(map[string]bool, len(entryImportRequired))
	for _, c := range entryImportRequired {
		required[c] = true
	}
	var optional []string
	for _, c := range entryImportHeaders {
		if !required[c] {
			optional = append(optional, c)
		}
	}
	return csvimport.Spec{Required: entryImportRequired, Optional: optional}
}

// entryImportRow is one data row by column name. An absent optional column is an empty cell.
type entryImportRow struct {
	Number                                             int
	Company, Calendar, Location, Date, Effect, DayType string
	Name, WorkFrom, WorkUntil, EmployeeTypes           string
	cells                                              []string
}

func entryRowOf(t *csvimport.Table, row csvimport.Row) entryImportRow {
	cell := func(name string) string {
		if i := t.Col(name); i >= 0 && i < len(row.Cells) {
			return row.Cells[i]
		}
		return ""
	}
	return entryImportRow{
		Number: row.Number, Company: cell(colCompany), Calendar: cell(colCalendar), Location: cell(colLocation),
		Date: cell(colDate), Effect: cell(colEffect), DayType: cell(colDayType), Name: cell(colName),
		WorkFrom: cell(colWorkFrom), WorkUntil: cell(colWorkUntil), EmployeeTypes: cell(colEmployeeTypes), cells: row.Cells,
	}
}

// entryImportItem is one valid row in the stored payload. The job checks it again and turns it into an ADD item
// (BR42, BR47). Row is the source line, kept for the issue of a skipped row.
type entryImportItem struct {
	Row             int      `json:"row"`
	Date            string   `json:"date"`
	Effect          string   `json:"effect"`
	DayTypeID       string   `json:"day_type_id"`
	Name            string   `json:"name"`
	WorkFrom        string   `json:"work_from,omitempty"`
	WorkUntil       string   `json:"work_until,omitempty"`
	EmployeeTypeIDs []string `json:"employee_type_ids,omitempty"`
}

// entryImportGroup holds the valid rows of one target calendar, in file order. One group is one change request.
type entryImportGroup struct {
	CalendarID string            `json:"calendar_id"`
	CompanyID  string            `json:"company_id"`
	Items      []entryImportItem `json:"items"`
}

// entryImportPayload is the payload of an entries run: the reason and the groups in ascending calendar id (BR42). An
// error row is never in it (BR47).
type entryImportPayload struct {
	Reason string             `json:"reason"`
	Groups []entryImportGroup `json:"groups"`
}

// EntryImportLimits are the Settings values of BR45 at one call.
type EntryImportLimits struct {
	MaxRows    int
	MaxItems   int
	MaxFileKiB int
}
