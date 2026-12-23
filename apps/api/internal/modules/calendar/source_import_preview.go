package calendar

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// The codes of `SourceImportIssueCode` (api.md endpoint 26). The platform adds FORMULA_CHARACTER.
const (
	sourceIssueDateInvalid    = "DATE_INVALID"
	sourceIssueYearOutOfRange = "YEAR_OUT_OF_RANGE"
	sourceIssueKindInvalid    = "KIND_INVALID"
	sourceIssueNameInvalid    = "NAME_INVALID"
	sourceIssueRequiredMiss   = "REQUIRED_MISSING"
	sourceIssueDuplicateDate  = "DUPLICATE_DATE"
	sourceIssueYearTooMany    = "YEAR_TOO_MANY_DAYS"
)

// sampleRowCount is the number of valid rows that the preview shows (platform BR8).
const sampleRowCount = 10

// sourceImportDay is one valid day of the stored payload. Row is the source line, kept for the job and its issues.
type sourceImportDay struct {
	Row  int    `json:"row"`
	Date string `json:"date"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// sourceImportPayload is the JSON payload of a source run: the valid days in file order (BR51).
type sourceImportPayload struct {
	Days []sourceImportDay `json:"days"`
}

// sourceCheck maps a code of the built `readCSVRow` (BR30, BR23) to its column and its issue code. The checks stay in
// source_csv.go; this table only names them for the preview. NAME_FORMULA has no entry: the platform formula check
// finds the cell first and gives FORMULA_CHARACTER.
var sourceCheck = map[string]struct{ column, code string }{
	CSVDateInvalid: {sourceColumnDate, sourceIssueDateInvalid},
	CSVDateRange:   {sourceColumnDate, sourceIssueYearOutOfRange},
	CSVKindInvalid: {sourceColumnKind, sourceIssueKindInvalid},
	CSVNameEmpty:   {sourceColumnName, sourceIssueRequiredMiss},
	CSVNameTooLong: {sourceColumnName, sourceIssueNameInvalid},
	CSVNameControl: {sourceColumnName, sourceIssueNameInvalid},
}

// PreviewSourceImport checks every row of the table and stores a `previewed` run of the actor (calendar BR51, BR54).
// A row with an error does not stop the preview. The run keeps the valid days; the execute needs 0 error rows.
func (s *Service) PreviewSourceImport(ctx context.Context, table *csvimport.Table) (contract.SourceImportPreview, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.SourceImportPreview{}, err
	}
	cols := [3]int{table.Col(sourceColumnDate), table.Col(sourceColumnKind), table.Col(sourceColumnName)}

	issues := csvimport.NewIssues(0)
	seen := map[string]bool{}
	perYear := map[int]int{}
	var valid []sourceImportDay
	sample := []contract.ImportSampleRow{}
	for _, row := range table.Rows {
		beforeTotal := issues.Total()
		csvimport.CheckRow(table, row, issues)
		cells := [3]string{row.Cells[cols[0]], row.Cells[cols[1]], row.Cells[cols[2]]}
		day, codes := readCSVRow(cells[:])
		for _, code := range codes {
			check, ok := sourceCheck[code]
			if !ok {
				continue
			}
			if cells[columnIndex(check.column)] == "" {
				check.code = sourceIssueRequiredMiss
			}
			it := csvimport.Issue{Row: row.Number, Column: check.column, Code: check.code, Severity: csvimport.SeverityError}
			if check.code == sourceIssueYearOutOfRange {
				it.Params = map[string]string{"min": strconv.Itoa(csvMinYear), "max": strconv.Itoa(csvMaxYear)}
			}
			issues.Add(it)
		}
		if issues.Total() > beforeTotal {
			continue // a row with an error is not a valid day
		}
		key := day.Date.Format(time.DateOnly)
		if seen[key] {
			issues.Add(csvimport.Issue{Row: row.Number, Column: sourceColumnDate, Code: sourceIssueDuplicateDate, Severity: csvimport.SeverityError})
			continue
		}
		if perYear[day.Date.Year()] >= maxSourceDaysPerYear {
			issues.Add(csvimport.Issue{
				Row: row.Number, Column: sourceColumnDate, Code: sourceIssueYearTooMany, Severity: csvimport.SeverityError,
				Params: map[string]string{"max": strconv.Itoa(maxSourceDaysPerYear)},
			})
			continue
		}
		seen[key] = true
		perYear[day.Date.Year()]++
		valid = append(valid, sourceImportDay{Row: row.Number, Date: key, Kind: day.Kind, Name: day.Name})
		if len(sample) < sampleRowCount {
			cellMap := make(map[string]string, len(table.Headers))
			for i, h := range table.Headers {
				cellMap[h] = row.Cells[i]
			}
			sample = append(sample, contract.ImportSampleRow{RowNumber: row.Number, Cells: cellMap})
		}
	}

	id := importrun.NewID()
	expires := s.now().Add(importrun.PreviewTTL)
	body := contract.SourceImportPreview{
		ImportId: id, TotalRows: len(table.Rows), ValidRows: len(valid), ErrorRows: issues.ErrorRows(), WarningRows: issues.WarningRows(),
		DayCount: len(valid), Issues: importIssuesBody(issues), IssuesTotal: issues.Total(), Headers: table.Headers,
		SampleRows: sample, Years: sourceImportYears(perYear), ExpiresAt: jsontime.Time(expires),
	}
	previewJSON, err := json.Marshal(body)
	if err != nil {
		return contract.SourceImportPreview{}, err
	}
	var payload json.RawMessage
	if len(valid) > 0 {
		if payload, err = json.Marshal(sourceImportPayload{Days: valid}); err != nil {
			return contract.SourceImportPreview{}, err
		}
	}
	scope := sourceImportScope(user.ID)
	if _, err := importrun.NewStore(s.pool).WithClock(s.now).Create(ctx, s.pool, importrun.CreateParams{
		ID: id, Scope: scope, TotalRows: len(valid), ChunkTotal: 1, Preview: previewJSON, Payload: payload,
	}); err != nil {
		return contract.SourceImportPreview{}, err
	}
	return body, nil
}

func columnIndex(name string) int {
	switch name {
	case sourceColumnDate:
		return 0
	case sourceColumnKind:
		return 1
	default:
		return 2
	}
}

// sourceImportYears is the table of the valid days by year, ascending.
func sourceImportYears(perYear map[int]int) []contract.SourceImportYear {
	years := make([]contract.SourceImportYear, 0, len(perYear))
	for y, n := range perYear {
		years = append(years, contract.SourceImportYear{Year: y, DayCount: n})
	}
	sort.Slice(years, func(i, j int) bool { return years[i].Year < years[j].Year })
	return years
}

// importIssuesBody turns the platform issue list into the wire form. It never holds cell text (platform BR26).
func importIssuesBody(is *csvimport.Issues) []contract.ImportRowIssue {
	items := is.Items()
	out := make([]contract.ImportRowIssue, 0, len(items))
	for _, it := range items {
		wire := contract.ImportRowIssue{Code: it.Code, RowNumber: it.Row, Severity: contract.ImportIssueSeverity(it.Severity)}
		if it.Column != "" {
			col := it.Column
			wire.Column = &col
		}
		if len(it.Params) > 0 {
			params := it.Params
			wire.Params = &params
		}
		out = append(out, wire)
	}
	return out
}
