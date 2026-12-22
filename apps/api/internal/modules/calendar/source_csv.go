package calendar

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// CSV limits and codes (BR30, BR31, AB11).
const (
	// MaxSourceCSVBytes is the size cap of an uploaded file: 64 KiB.
	MaxSourceCSVBytes = 64 << 10
	// maxCSVIssues bounds the list of a 422, so a hostile file cannot build a large answer.
	maxCSVIssues = 20
	// csvColumns is the column count of the header and of each row: date, kind, name.
	csvColumns = 3
	// The years that a date may have, as the snapshot check (BR30).
	csvMinYear = 2000
	csvMaxYear = 2100
	// csvFormulaLeaders are the first characters that a spreadsheet reads as a formula.
	csvFormulaLeaders = "=+-@"
)

// The codes of `details.errors[].code`. Line 0 is a problem of the whole file.
const (
	CSVTooLarge      = "FILE_TOO_LARGE"
	CSVEncoding      = "ENCODING_INVALID"
	CSVMalformed     = "MALFORMED"
	CSVHeader        = "HEADER_INVALID"
	CSVColumnCount   = "COLUMN_COUNT"
	CSVDateInvalid   = "DATE_INVALID"
	CSVDateRange     = "DATE_OUT_OF_RANGE"
	CSVKindInvalid   = "KIND_INVALID"
	CSVNameEmpty     = "NAME_EMPTY"
	CSVNameTooLong   = "NAME_TOO_LONG"
	CSVNameFormula   = "NAME_FORMULA"
	CSVNameControl   = "NAME_CONTROL_CHARACTER"
	CSVDuplicateDate = "DUPLICATE_DATE"
	CSVTooManyDays   = "TOO_MANY_DAYS"
	CSVNoRows        = "NO_ROWS"
)

// CSVIssue is one problem of the file: the line (1 is the header) and a short code.
type CSVIssue struct {
	Line int    `json:"line"`
	Code string `json:"code"`
}

// parseSourceCSV reads the whole file and returns its days and covered years, or every problem it found (at most
// maxCSVIssues). It stores nothing (BR30, BR31). The file has a header `date,kind,name` and one day per row.
//
// A name that starts with `=`, `+`, `-`, or `@` is refused: a spreadsheet would run it as a formula when HR exports
// the calendar again (AB11). A name with a control character is refused too.
func parseSourceCSV(text string) ([]SourceDay, []int, []CSVIssue) {
	var issues []CSVIssue
	add := func(line int, code string) bool {
		if len(issues) < maxCSVIssues {
			issues = append(issues, CSVIssue{Line: line, Code: code})
		}
		return len(issues) < maxCSVIssues
	}
	if len(text) > MaxSourceCSVBytes {
		return nil, nil, []CSVIssue{{Line: 0, Code: CSVTooLarge}}
	}
	if !utf8.ValidString(text) {
		return nil, nil, []CSVIssue{{Line: 0, Code: CSVEncoding}}
	}
	text = strings.TrimPrefix(text, "\uFEFF")

	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1 // the service counts the columns itself, so the line is reported
	r.ReuseRecord = false

	var (
		days    []SourceDay
		seen    = map[string]bool{}
		perYear = map[int]int{}
		first   = true
	)
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var parseErr *csv.ParseError
			line := 0
			if errors.As(err, &parseErr) {
				line = parseErr.StartLine
			}
			add(line, CSVMalformed)
			return nil, nil, issues // a broken quote makes the later lines unreliable
		}
		line, _ := r.FieldPos(0)
		if first {
			first = false
			if len(record) != csvColumns || !headerIs(record) {
				add(line, CSVHeader)
				return nil, nil, issues
			}
			continue
		}
		if len(record) == 1 && strings.TrimSpace(record[0]) == "" {
			continue // a blank line
		}
		if len(record) != csvColumns {
			if !add(line, CSVColumnCount) {
				break
			}
			continue
		}
		day, rowIssues := readCSVRow(record)
		for _, code := range rowIssues {
			if !add(line, code) {
				break
			}
		}
		if len(rowIssues) > 0 {
			continue
		}
		key := day.Date.Format(time.DateOnly)
		if seen[key] {
			add(line, CSVDuplicateDate)
			continue
		}
		seen[key] = true
		if perYear[day.Date.Year()]++; perYear[day.Date.Year()] > maxSourceDaysPerYear {
			add(line, CSVTooManyDays)
			continue
		}
		days = append(days, day)
	}
	if first || (len(days) == 0 && len(issues) == 0) {
		add(1, CSVNoRows)
	}
	if len(issues) > 0 {
		return nil, nil, issues
	}
	years := make([]int, 0, len(perYear))
	for y := range perYear {
		years = append(years, y)
	}
	return days, years, nil
}

func headerIs(record []string) bool {
	for i, want := range []string{"date", "kind", "name"} {
		if !strings.EqualFold(strings.TrimSpace(record[i]), want) {
			return false
		}
	}
	return true
}

// readCSVRow checks one data row and returns the day, or the codes of its problems.
func readCSVRow(record []string) (SourceDay, []string) {
	var codes []string
	date, err := time.Parse(time.DateOnly, strings.TrimSpace(record[0]))
	switch {
	case err != nil:
		codes = append(codes, CSVDateInvalid)
	case date.Year() < csvMinYear || date.Year() > csvMaxYear:
		codes = append(codes, CSVDateRange)
	}
	kind := strings.TrimSpace(record[1])
	if kind != SourceKindNational && kind != SourceKindCollective {
		codes = append(codes, CSVKindInvalid)
	}
	name := strings.TrimSpace(record[2])
	switch {
	case name == "":
		codes = append(codes, CSVNameEmpty)
	case utf8.RuneCountInString(name) > sourceNameRunes:
		codes = append(codes, CSVNameTooLong)
	case strings.ContainsRune(csvFormulaLeaders, rune(name[0])):
		codes = append(codes, CSVNameFormula)
	case strings.ContainsFunc(name, isControl):
		codes = append(codes, CSVNameControl)
	}
	return SourceDay{Date: date, Kind: kind, Name: name}, codes
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

// csvFailure is the 422 of a bad file: `details.errors[]` with the line and the code of each problem.
func csvFailure(issues []CSVIssue) error {
	return httpx.Validation("Berkas CSV tidak valid", map[string]any{"errors": issues})
}

// UploadSourceCSV checks the whole file, then runs the same promotion as the worker in one transaction (BR31, BR33,
// C-AC49, C-AC64). A bad file stores nothing and answers 422 with the lines. A run that is QUEUED or RUNNING answers
// 409 SYNC_RUNNING before any write. A company with no approval flow answers 422 NO_APPROVAL_FLOW. A failed
// transaction stores nothing and answers 500. It applies no entry.
func (s *Service) UploadSourceCSV(ctx context.Context, text string) (PromoteResult, error) {
	if _, err := requestUser(ctx); err != nil {
		return PromoteResult{}, err
	}
	days, years, issues := parseSourceCSV(text)
	if len(issues) > 0 {
		return PromoteResult{}, csvFailure(issues)
	}
	res, err := s.PromoteSnapshot(ctx, PromoteInput{Years: years, Days: days})
	if err != nil {
		var appErr *httpx.AppError
		if SyncErrorCode(err) == SyncCodeNoApprovalFlow {
			// A company with no approval flow is a business state the user can fix, not a server fault.
			return PromoteResult{}, &httpx.AppError{
				Status: 422, Class: "ValidationError", Code: codeNoApprovalFlow,
				Message: "Alur persetujuan perubahan kalender belum diatur untuk salah satu perusahaan",
			}
		}
		if !errors.As(err, &appErr) {
			s.log.WarnContext(ctx, "calendar csv upload failed", "error_code", SyncErrorCode(err), "error", err.Error())
		}
		return PromoteResult{}, err
	}
	return res, nil
}
