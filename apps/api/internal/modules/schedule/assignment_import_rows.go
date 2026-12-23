package schedule

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// The assignment CSV import (BR40 to BR45, api.md → CSV import of assignments). This file holds the column list, the
// template, the raw row, and the payload that the preview stores for the job (T46).

const (
	// importModule and assignmentImportType are the scope of the run in `import_runs` (platform BR10).
	importModule          = "schedule"
	assignmentImportType  = "assignments"
	assignmentImportChunk = 200 // rows of one chunk transaction of the job
	sampleRowCount        = 10  // valid rows that the preview shows (platform BR8)
)

// The column names, one list in the API (BR41). The web keeps no copy: it reads them from the config.
const (
	colCompanyCode = "COMPANY_CODE"
	colPatternName = "PATTERN_NAME"
	colTargetLevel = "TARGET_LEVEL"
	colTarget      = "TARGET"
	colValidFrom   = "VALID_FROM"
	colValidUntil  = "VALID_UNTIL"
)

// assignmentImportHeaders is the ordered column list of the template and the config.
var assignmentImportHeaders = []string{colCompanyCode, colPatternName, colTargetLevel, colTarget, colValidFrom, colValidUntil}

// assignmentImportLevels are the values that TARGET_LEVEL accepts (BR41), in the order of the contract enum.
var assignmentImportLevels = []contract.ScheduleTargetLevel{
	contract.ScheduleTargetLevelCOMPANY, contract.ScheduleTargetLevelLOCATION, contract.ScheduleTargetLevelDIVISION,
	contract.ScheduleTargetLevelPOSITION, contract.ScheduleTargetLevelEMPLOYEETYPE, contract.ScheduleTargetLevelEMPLOYEE,
}

// The row issue codes of `ScheduleAssignmentImportIssueCode`. The platform adds FORMULA_CHARACTER.
const (
	issueRequiredMissing    = "REQUIRED_MISSING"
	issueCompanyNotFound    = "COMPANY_NOT_FOUND"
	issuePatternNotFound    = "PATTERN_NOT_FOUND"
	issueLevelInvalid       = "LEVEL_INVALID"
	issueTargetRequired     = "TARGET_REQUIRED"
	issueTargetNotAllowed   = "TARGET_NOT_ALLOWED"
	issueTargetNotFound     = "TARGET_NOT_FOUND"
	issueTargetAmbiguous    = "TARGET_AMBIGUOUS"
	issueTargetCompanyOther = "TARGET_COMPANY_MISMATCH"
	issueDateInvalid        = "DATE_INVALID"
	issueDateBegun          = "DATE_BEGUN"
	issuePeriodInvalid      = "PERIOD_INVALID"
	issueOverlapLive        = "OVERLAP_LIVE"
	issueOverlapInFile      = "OVERLAP_IN_FILE"
)

// AssignmentImportSpec is the platform column spec. All six headers must be in the file; TARGET and VALID_UNTIL may
// be empty in a row. No column is a number or a phone, so a leading + or - is a formula character everywhere (BR41).
func AssignmentImportSpec() csvimport.Spec {
	return csvimport.Spec{Required: assignmentImportHeaders}
}

// AssignmentImportColumns answers the columns of the config (api.md endpoint config).
func AssignmentImportColumns() []contract.ScheduleAssignmentImportColumn {
	cols := make([]contract.ScheduleAssignmentImportColumn, 0, len(assignmentImportHeaders))
	for _, h := range assignmentImportHeaders {
		cols = append(cols, contract.ScheduleAssignmentImportColumn{Name: contract.ScheduleAssignmentImportHeader(h), Required: true})
	}
	return cols
}

// AssignmentImportLevels answers the target levels of the config.
func AssignmentImportLevels() []contract.ScheduleTargetLevel {
	return append([]contract.ScheduleTargetLevel(nil), assignmentImportLevels...)
}

// assignmentImportTemplateFile is the file name of the template download (BR41, AC86).
const assignmentImportTemplateFile = "template-impor-penetapan-pola.csv"

// assignmentImportNoteRows are the rows after the header. The reader skips every row that starts with `#`, so an
// unedited template has no data row (platform BR5).
var assignmentImportNoteRows = [][]string{
	{"#PETUNJUK", "Baris yang diawali tanda # dilewati. Satu baris menetapkan satu pola ke satu target. TARGET_LEVEL: COMPANY, LOCATION, DIVISION, POSITION, EMPLOYEE_TYPE, atau EMPLOYEE. TARGET kosong untuk COMPANY. VALID_UNTIL kosong berarti tanpa akhir."},
	{"#KODE-PERUSAHAAN", "Pola Kantor", "LOCATION", "KODE-LOKASI", "2027-04-01", ""},
}

// WriteAssignmentImportTemplate sends the template: the BOM, CRLF, the header row, and the note rows (BR41, AC86).
func WriteAssignmentImportTemplate(w http.ResponseWriter) error {
	return csvimport.ServeTemplate(w, assignmentImportTemplateFile, assignmentImportHeaders, assignmentImportNoteRows)
}

// assignmentImportRow is one data row by column name.
type assignmentImportRow struct {
	Number                                       int
	Company, Pattern, Level, Target, From, Until string
	cells                                        []string
}

func assignmentRowOf(t *csvimport.Table, row csvimport.Row) assignmentImportRow {
	cell := func(name string) string {
		if i := t.Col(name); i >= 0 && i < len(row.Cells) {
			return row.Cells[i]
		}
		return ""
	}
	return assignmentImportRow{
		Number: row.Number, Company: cell(colCompanyCode), Pattern: cell(colPatternName), Level: cell(colTargetLevel),
		Target: cell(colTarget), From: cell(colValidFrom), Until: cell(colValidUntil), cells: row.Cells,
	}
}

// codeKey is the lookup form of a code or an employee number: the stored values are upper case (the format checks of
// the tables), and the file may use any case.
func codeKey(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// nameKey is the lookup form of a pattern, division, or position name. The queries compare lower(name).
func nameKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// assignmentImportItem is one valid row in the stored payload. The job checks it again before it writes it (BR43).
// Row is the source line, kept for the issue of a skipped row. TargetID is empty for a COMPANY target.
type assignmentImportItem struct {
	Row       int    `json:"row"`
	CompanyID string `json:"company_id"`
	PatternID string `json:"pattern_id"`
	Level     string `json:"target_level"`
	TargetID  string `json:"target_id,omitempty"`
	From      string `json:"valid_from"`
	Until     string `json:"valid_until,omitempty"`
}

// assignmentImportPayload is the payload of an assignments run: the valid rows in file order. An error row is never
// in it (Q-I2).
type assignmentImportPayload struct {
	// ChunkRows is the rows of one chunk. The preview stores it, so the job cuts the same spans on every retry.
	ChunkRows int                    `json:"chunk_rows"`
	Items     []assignmentImportItem `json:"items"`
}

// chunkRows is the rows of one chunk transaction of the job.
func (s *Service) chunkRows() int {
	if s.importChunkRows > 0 {
		return s.importChunkRows
	}
	return assignmentImportChunk
}

// targetKey is the key of the exclusion constraint for the item: the target id, or the company id for a COMPANY target.
func (it assignmentImportItem) targetKey() string {
	if it.TargetID == "" {
		return it.CompanyID
	}
	return it.TargetID
}
