package employee

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
)

// maxNumberWidth is the widest sequence that fits the column employees.employee_number (VARCHAR 40: company
// code up to 20, date 8, sequence up to 9) and the CHECK of its format.
const maxNumberWidth = 9

// maxNumberTries is the number of sequence values that the generator tries before it answers 422
// EMPLOYEE_NUMBER_EXHAUSTED (BR42 item 4).
const maxNumberTries = 10

// fileNumberFormat is the format of a number that comes from a file (BR42 item 1). It equals the database CHECK.
var fileNumberFormat = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._/-]{0,39}$`)

// formatNumber builds the employee number of BR3: the company code, the join date as YYYYMMDD, and the
// sequence zero-padded to width. ok is false when the sequence does not fit the width (EMPLOYEE_NUMBER_EXHAUSTED).
// The code is the code of the create moment; a later change of it does not change a stored number (AC45).
func formatNumber(companyCode string, joinDate time.Time, sequence int32, width int) (number string, ok bool, err error) {
	if width < 1 || width > maxNumberWidth {
		return "", false, fmt.Errorf("employee number width %d is outside 1..%d", width, maxNumberWidth)
	}
	limit := int64(1)
	for range width {
		limit *= 10
	}
	if int64(sequence) >= limit {
		return "", false, nil
	}
	return fmt.Sprintf("%s%s%0*d", companyCode, joinDate.Format("20060102"), width, sequence), true, nil
}

// normalizeFileNumber trims the edge spaces and upper-cases the letters of a number from a file (BR42 item 1).
func normalizeFileNumber(raw string) string { return strings.ToUpper(strings.TrimSpace(raw)) }

// hasGeneratedShape reports whether number is a company code, then 8 digits that form a real date, then 1 to 9
// digits (BR42 item 3). Month 13 or an unknown code does not match. The codes are the codes of every company.
func hasGeneratedShape(number string, codes []string) bool {
	for _, code := range codes {
		rest, found := strings.CutPrefix(number, strings.ToUpper(code))
		if !found || len(rest) < 9 || len(rest) > 17 || !allDigits(rest) {
			continue
		}
		if _, err := time.Parse("20060102", rest[:8]); err == nil {
			return true
		}
	}
	return false
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// checkFileNumber answers 422 for a number from a file that has a bad format or the shape of a generated number.
// It does not check that the number is free: the unique index and the identifier row are that guard (BR42 item 4).
func checkFileNumber(ctx context.Context, q *store.Queries, number string) error {
	if !fileNumberFormat.MatchString(number) {
		return invalid("invalid_value", "Format nomor karyawan tidak valid", "employee_number")
	}
	codes, err := q.ListCompanyCodes(ctx)
	if err != nil {
		return fmt.Errorf("employee: read company codes: %w", err)
	}
	if hasGeneratedShape(number, codes) {
		return invalid("invalid_value", "Format nomor dipakai untuk nomor otomatis", "employee_number")
	}
	return nil
}

// nextNumber takes the next sequence of the company and formats the number (BR3). A formatted number that an
// employee already holds is skipped: the generator takes the next sequence value, at most maxNumberTries times
// (BR42 item 4). A sequence past the width, or ten skips, answer 422 EMPLOYEE_NUMBER_EXHAUSTED; the caller's
// rollback gives the counter back.
func (s *Service) nextNumber(ctx context.Context, tx pgx.Tx, q *store.Queries, company store.GetCompanyForCreateRow, joinDate, today time.Time) (string, error) {
	width, err := s.hr.NumberWidth(ctx, tx, today)
	if err != nil {
		return "", fmt.Errorf("employee: read number width: %w", err)
	}
	for range maxNumberTries {
		sequence, err := q.NextEmployeeNumber(ctx, company.ID)
		if err != nil {
			return "", fmt.Errorf("employee: next number: %w", err)
		}
		number, ok, err := formatNumber(company.Code, joinDate, sequence, width)
		if err != nil {
			return "", err
		}
		if !ok {
			break
		}
		taken, err := q.EmployeeNumberExists(ctx, number)
		if err != nil {
			return "", fmt.Errorf("employee: check generated number: %w", err)
		}
		if !taken {
			return number, nil
		}
	}
	return "", unprocessable(CodeNumberExhausted, "Urutan nomor karyawan perusahaan ini sudah penuh. Perlebar format nomor di Pengaturan lalu coba lagi")
}
