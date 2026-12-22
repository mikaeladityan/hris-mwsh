package employee

import (
	"fmt"
	"time"
)

// maxNumberWidth is the widest sequence that fits the column employees.employee_number (VARCHAR 40: company
// code up to 20, date 8, sequence up to 9) and the CHECK of its format.
const maxNumberWidth = 9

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
