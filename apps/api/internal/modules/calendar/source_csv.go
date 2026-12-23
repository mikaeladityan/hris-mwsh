package calendar

import (
	"strings"
	"time"
	"unicode/utf8"
)

// The check of one row of the source CSV (BR30, BR31, AB11). The platform reader (csvimport) reads the file, and the
// preview calls readCSVRow for each row (source_import_preview.go). The upload route and its parser are gone: the
// import follows the template, preview, review, and job pattern (BR51).
const (
	// MaxSourceCSVBytes is the size cap of an uploaded file: 64 KiB.
	MaxSourceCSVBytes = 64 << 10
	// The years that a date may have, as the snapshot check (BR30).
	csvMinYear = 2000
	csvMaxYear = 2100
	// csvFormulaLeaders are the first characters that a spreadsheet reads as a formula.
	csvFormulaLeaders = "=+-@"
)

// The codes of one row problem. The preview maps them to the issue codes of the contract.
const (
	CSVDateInvalid = "DATE_INVALID"
	CSVDateRange   = "DATE_OUT_OF_RANGE"
	CSVKindInvalid = "KIND_INVALID"
	CSVNameEmpty   = "NAME_EMPTY"
	CSVNameTooLong = "NAME_TOO_LONG"
	CSVNameFormula = "NAME_FORMULA"
	CSVNameControl = "NAME_CONTROL_CHARACTER"
)

// readCSVRow checks one data row and returns the day, or the codes of its problems.
//
// A name that starts with `=`, `+`, `-`, or `@` is refused: a spreadsheet would run it as a formula when HR exports
// the calendar again (AB11). A name with a control character is refused too.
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
