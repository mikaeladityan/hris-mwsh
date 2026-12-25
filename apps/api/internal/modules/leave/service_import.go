package leave

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// The adjustment upload (BR16, BR17). This file holds the columns, the template, the day parser, and the limits. The
// preview is in service_import_preview.go. The execute job comes in T82.

const (
	// importModule and adjustImportType are the scope of the run in `import_runs` (platform BR10).
	importModule      = "leave"
	adjustImportType  = "adjustments"
	adjustImportChunk = 50 // rows of one chunk transaction of the job (T82 reads the value from the stored payload)
	adjustSampleRows  = 10 // valid rows that the preview shows (platform BR8)

	// adjustImportMaxBytes is the file size limit of BR17: 5 MiB. The platform ceiling is 10 MiB.
	adjustImportMaxBytes int64 = 5 << 20
)

// The column names, one list in the API (BR16).
const (
	colEmployeeNumber = "EMPLOYEE_NUMBER"
	colDays           = "DAYS"
)

var adjustImportHeaders = []string{colEmployeeNumber, colDays}

// The row issue codes of `LeaveAdjustmentIssueCode`. The platform adds FORMULA_CHARACTER.
const (
	issueRequiredMissing   = string(contract.LeaveAdjustmentIssueCodeREQUIREDMISSING)
	issueDaysInvalid       = string(contract.LeaveAdjustmentIssueCodeDAYSINVALID)
	issueDaysStep          = string(contract.LeaveAdjustmentIssueCodeDAYSSTEP)
	issueDaysZero          = string(contract.LeaveAdjustmentIssueCodeDAYSZERO)
	issueEmployeeNotFound  = string(contract.LeaveAdjustmentIssueCodeEMPLOYEENOTFOUND)
	issueEmployeeInactive  = string(contract.LeaveAdjustmentIssueCodeEMPLOYEEINACTIVE)
	issueDuplicateEmployee = string(contract.LeaveAdjustmentIssueCodeDUPLICATEEMPLOYEE)
	issueSelfAdjust        = string(contract.LeaveAdjustmentIssueCodeSELFADJUST)
	issueWouldGoNegative   = string(contract.LeaveAdjustmentIssueCodeWOULDGONEGATIVE)
)

// AdjustImportSpec is the platform column spec. Both headers must be in the file. DAYS is a signed number column, so a
// leading + or - is not a formula character there (platform BR7). Any other cell that starts with `=`, `@`, `+`, or `-`
// is a row issue.
func AdjustImportSpec() csvimport.Spec {
	return csvimport.Spec{Required: adjustImportHeaders, SignedColumns: []string{colDays}}
}

// adjustImportTemplateFile is the file name of the template download.
const adjustImportTemplateFile = "template-penyesuaian-saldo-cuti.csv"

// adjustImportNoteRows are the rows after the header. The reader skips every row that starts with `#`, so an unedited
// template has no data row (platform BR5).
var adjustImportNoteRows = [][]string{
	{"#PETUNJUK", "Baris yang diawali tanda # dilewati. Satu baris menyesuaikan saldo cuti tahunan satu karyawan. DAYS adalah angka kelipatan 0,5, positif atau negatif, bukan 0. Alasan diisi satu kali di layar unggah."},
	{"#NOMOR-KARYAWAN", "2.5"},
}

// WriteAdjustImportTemplate sends the template: the BOM, CRLF, the header row, and the note rows.
func WriteAdjustImportTemplate(w http.ResponseWriter) error {
	return csvimport.ServeTemplate(w, adjustImportTemplateFile, adjustImportHeaders, adjustImportNoteRows)
}

// ImportSettings reads the Settings value of the upload. A narrow interface, like Settings: internal/app binds the
// real reader (plan T65), and a test binds a fixed number.
type ImportSettings interface {
	// AdjustImportMaxRows is leave.adjust_import.max_rows: the most data rows of one file (BR17, BR21).
	AdjustImportMaxRows(ctx context.Context) (int, error)
}

// AdjustImporter reads, checks, and stores the previews of the adjustment upload (BR16, BR17).
type AdjustImporter struct {
	pool     *pgxpool.Pool
	settings ImportSettings
	now      func() time.Time
	loc      *time.Location
	activity *activity.Writer
}

// NewAdjustImporter returns the importer. A nil clock reads the system time and a nil location is UTC.
func NewAdjustImporter(pool *pgxpool.Pool, settings ImportSettings, now func() time.Time, loc *time.Location) *AdjustImporter {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.UTC
	}
	return &AdjustImporter{pool: pool, settings: settings, now: now, loc: loc, activity: activity.New(pool, slog.Default())}
}

func (a *AdjustImporter) businessDate() time.Time {
	y, m, d := a.now().In(a.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Limits are the limits of one file: 5 MiB and the row cap of Settings (BR17). A cap outside the platform ceiling is a
// configuration fault, not a user error (platform BR2).
func (a *AdjustImporter) Limits(ctx context.Context) (csvimport.Limits, error) {
	rows, err := a.settings.AdjustImportMaxRows(ctx)
	if err != nil {
		return csvimport.Limits{}, fmt.Errorf("leave: read leave.adjust_import.max_rows: %w", err)
	}
	lim := csvimport.Limits{MaxBytes: adjustImportMaxBytes, MaxRows: rows}
	if err := lim.Check(); err != nil {
		return csvimport.Limits{}, fmt.Errorf("leave: adjustment import limits: %w", err)
	}
	return lim, nil
}

// codeKey is the lookup form of an employee number: the stored numbers are upper case, and the file may use any case.
func codeKey(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// parseAdjustDays reads the days cell into signed half-day units (BR16). It answers an issue code when the cell is not
// usable: DAYS_INVALID for a cell that is not a plain decimal or is over 1,000 days, DAYS_STEP for a value that is not a
// step of 0.5, and DAYS_ZERO for 0. A comma works as the decimal mark when the cell has no dot. The code reads the digits
// and never a float, so the step check is exact.
func parseAdjustDays(cell string) (int32, string) {
	s := cell
	negative := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		negative = s[0] == '-'
		s = s[1:]
	}
	whole, frac := s, ""
	if i := strings.IndexAny(s, ".,"); i >= 0 {
		whole, frac = s[:i], s[i+1:]
		if frac == "" || strings.ContainsAny(frac, ".,") {
			return 0, issueDaysInvalid
		}
	}
	if whole == "" || !allDigits(whole) || (frac != "" && !allDigits(frac)) {
		return 0, issueDaysInvalid
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > 4 { // a value of 10,000 or more is over the limit; the next check is exact for 4 digits
		return 0, issueDaysInvalid
	}
	var days int32
	for _, r := range whole {
		days = days*10 + int32(r-'0')
	}
	half := int32(0)
	switch strings.TrimRight(frac, "0") {
	case "":
	case "5":
		half = 1
	default:
		return 0, issueDaysStep
	}
	units := days*2 + half
	if units == 0 {
		return 0, issueDaysZero
	}
	if units > maxAdjustUnits {
		return 0, issueDaysInvalid
	}
	if negative {
		units = -units
	}
	return units, ""
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
