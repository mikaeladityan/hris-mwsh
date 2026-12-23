package attendance

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// utf8BOM opens the CSV file, so a spreadsheet reads it as UTF-8 (S18). It is written as byte escapes (L187).
const utf8BOM = "\xEF\xBB\xBF"

// exportColumn is one column of the data pull. The CSV header holds the label, and the print data holds the key and the
// label. The columns hold the effective times only: no selfie, no GPS, and no original time (BR29).
type exportColumn struct {
	key, label string
	number     bool // a number cell is written as it is and never escaped
}

var exportColumns = []exportColumn{
	{key: "employee_number", label: "No. Karyawan"},
	{key: "employee_name", label: "Nama"},
	{key: "work_date", label: "Tanggal"},
	{key: "occurrence_no", label: "Periode", number: true},
	{key: "work_mode", label: "Mode Kerja"},
	{key: "location_name", label: "Lokasi"},
	{key: "time_zone", label: "Zona Waktu"},
	{key: "daily_status", label: "Status"},
	{key: "effective_in", label: "Masuk"},
	{key: "effective_out", label: "Keluar"},
	{key: "late_minutes", label: "Terlambat (menit)", number: true},
	{key: "early_leave_minutes", label: "Pulang Cepat (menit)", number: true},
	{key: "break_minutes", label: "Istirahat (menit)", number: true},
	{key: "anomalies", label: "Anomali"},
}

// exportData is the checked answer of a data pull: the cells follow exportColumns.
type exportData struct {
	from, until  time.Time
	divisionName *string
	cells        [][]string
}

// exportRange checks the range of a data pull (BR29): from is not after until, and at most exportMaxDays days.
func exportRange(from, until time.Time) error {
	if until.Before(from) {
		return errValidation("range_order", "Tanggal akhir tidak boleh sebelum tanggal awal", "until")
	}
	if int(until.Sub(from).Hours()/24)+1 > exportMaxDays {
		return domainError(CodeRangeTooLong, "Rentang paling lama 366 hari")
	}
	return nil
}

// exportRows reads the rows of a data pull in the scope of the caller (S05). The range check and the count run before any
// row is read, and a count above the cap refuses the request (S18).
func (s *service) exportRows(ctx context.Context, user auth.User, from, until time.Time, divisionID string) (exportData, error) {
	if err := exportRange(from, until); err != nil {
		return exportData{}, err
	}
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return exportData{}, err
	}
	q := store.New(s.pool)
	fromArg, untilArg := dateArg(from), dateArg(until.AddDate(0, 0, 1))
	count, err := q.CountRecords(ctx, store.CountRecordsParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, FromDate: fromArg, UntilDate: untilArg, DivisionID: textOf(divisionID),
	})
	if err != nil {
		return exportData{}, fmt.Errorf("attendance: count the export rows: %w", err)
	}
	if count > exportMaxRows {
		return exportData{}, domainError(CodeFilterTooBroad, "Terlalu banyak data. Persempit filter")
	}
	out := exportData{from: from, until: until, cells: [][]string{}}
	if divisionID != "" {
		name, err := q.GetDivisionName(ctx, divisionID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return exportData{}, fmt.Errorf("attendance: read the division: %w", err)
		}
		if err == nil {
			out.divisionName = &name
		}
	}
	if count == 0 {
		return out, nil
	}
	rows, err := q.ListRecords(ctx, store.ListRecordsParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, FromDate: fromArg, UntilDate: untilArg, DivisionID: textOf(divisionID),
		SortBy: "work_date", SortOrder: "asc", Skip: 0, Take: count,
	})
	if err != nil {
		return exportData{}, fmt.Errorf("attendance: read the export rows: %w", err)
	}
	for _, r := range rows {
		out.cells = append(out.cells, exportCells(r))
	}
	return out, nil
}

// exportCells is one record as the text cells of exportColumns. A time is local, in the zone of the work location.
func exportCells(r store.ListRecordsRow) []string {
	zone, err := time.LoadLocation(r.TimeZone)
	if err != nil {
		zone = time.UTC
	}
	local := func(v pgtype.Timestamptz) string {
		if !v.Valid {
			return ""
		}
		return v.Time.In(zone).Format(time.RFC3339)
	}
	return []string{
		r.EmployeeNumber, r.EmployeeName, r.WorkDate.Time.Format(time.DateOnly), fmt.Sprint(r.OccurrenceNo), r.WorkMode, r.LocationName,
		r.TimeZone, r.DailyStatus, local(r.EffectiveInAt), local(r.EffectiveOutAt),
		fmt.Sprint(r.LateMinutes), fmt.Sprint(r.EarlyLeaveMinutes), fmt.Sprint(r.BreakMinutes), strings.Join(r.Anomalies, ";"),
	}
}

// escapeCell prefixes an apostrophe to a text cell that a spreadsheet could read as a formula (S18).
func escapeCell(cell string) string {
	if csvimport.CheckFormula(cell) {
		return "'" + cell
	}
	return cell
}

// exportLine is the activity line of a data pull. It holds the format, the range, the filter, and the row count, and no row data (S18).
func exportLine(format string, d exportData, divisionID string) string {
	line := fmt.Sprintf("Attendance export %s: %s to %s, rows %d", format, d.from.Format(time.DateOnly), d.until.Format(time.DateOnly), len(d.cells))
	if divisionID != "" {
		line += ", division " + divisionID
	}
	return line
}

// exportCSV renders the data pull as a CSV file and writes the activity line.
func (s *service) exportCSV(ctx context.Context, user auth.User, from, until time.Time, divisionID string) ([]byte, error) {
	d, err := s.exportRows(ctx, user, from, until, divisionID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString(utf8BOM)
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	header := make([]string, len(exportColumns))
	for i, c := range exportColumns {
		header[i] = c.label
	}
	if err := w.Write(header); err != nil {
		return nil, fmt.Errorf("attendance: write the export header: %w", err)
	}
	record := make([]string, len(exportColumns))
	for _, row := range d.cells {
		for i, c := range exportColumns {
			record[i] = row[i]
			if !c.number {
				record[i] = escapeCell(row[i])
			}
		}
		if err := w.Write(record); err != nil {
			return nil, fmt.Errorf("attendance: write an export row: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("attendance: write the export file: %w", err)
	}
	if err := s.activity.LogTx(ctx, s.pool, activity.Create, exportLine("csv", d, divisionID)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// exportPrint answers the same rows as data for the print host. The cells are display text and are not escaped.
func (s *service) exportPrint(ctx context.Context, user auth.User, from, until time.Time, divisionID string) (contract.ResponseAttendancePrint, error) {
	d, err := s.exportRows(ctx, user, from, until, divisionID)
	if err != nil {
		return contract.ResponseAttendancePrint{}, err
	}
	columns := make([]contract.AttendancePrintColumn, len(exportColumns))
	for i, c := range exportColumns {
		columns[i] = contract.AttendancePrintColumn{Key: c.key, Label: c.label}
	}
	rows := make([]map[string]string, len(d.cells))
	for i, cells := range d.cells {
		row := make(map[string]string, len(exportColumns))
		for j, c := range exportColumns {
			row[c.key] = cells[j]
		}
		rows[i] = row
	}
	if err := s.activity.LogTx(ctx, s.pool, activity.Create, exportLine("print", d, divisionID)); err != nil {
		return contract.ResponseAttendancePrint{}, err
	}
	return contract.ResponseAttendancePrint{
		From: openapiDate(from), Until: openapiDate(until), DivisionName: d.divisionName, GeneratedAt: contract.AttendanceInstant(s.now()),
		Columns: columns, Rows: rows, Total: len(rows),
	}, nil
}
