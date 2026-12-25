package overtime

import (
	"errors"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Machine codes of docs/modules/overtime/api.md → Error cases. The services build the *httpx.AppError values; the codes
// live here so each code has one spelling. Later tasks add their codes to this block.
const (
	// CodeOverlap is the 422 of an order window that overlaps a PENDING, APPROVED, or ACTIVE order of the employee (BR7, AC9).
	CodeOverlap = "OVERLAP"
	// CodeDailyLimit and CodeWeeklyLimit are the 422 of a workday order over the caps of BR5.
	CodeDailyLimit  = "OVERTIME_DAILY_LIMIT"
	CodeWeeklyLimit = "OVERTIME_WEEKLY_LIMIT"
	// CodeNotEligible is the 422 of an employee that overtime.eligible excludes (BR3).
	CodeNotEligible = "NOT_ELIGIBLE"
	// CodePastDate is the 422 of an order for a date before today (BR1).
	CodePastDate = "PAST_DATE"
	// CodeInsideSchedule is the 422 of a window that overlaps a planned work window (BR1, AC22, AC29).
	CodeInsideSchedule = "INSIDE_SCHEDULE"
	// CodeWorkDateMismatch is the 422 of a body work_date that differs from the local date of the window start (BR1).
	CodeWorkDateMismatch = "WORK_DATE_MISMATCH"
	// CodeNotDirectReport is the 403 of an employee who is not a direct report of the caller on the work date (BR1).
	CodeNotDirectReport = "NOT_DIRECT_REPORT"
	// CodeIdempotencyConflict is the 409 of one key sent with another body (S11).
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	// CodeNoApprovalFlow is the 422 of a company with no effective workflow for the order process (BR2).
	CodeNoApprovalFlow = "NO_APPROVAL_FLOW"
)

// ErrReferenceTaken means that the generated "LMB-" reference exists already. The service retries with a new one (D03).
var ErrReferenceTaken = errors.New("overtime: order reference is taken")

// ErrCreateKeyTaken means that the account used this create key before. The service reads the stored order and
// answers the replay, or 409 when the request hash differs (S11).
var ErrCreateKeyTaken = errors.New("overtime: create idempotency key is taken")

// errOverlap is the answer of the exclusion constraint of the orders.
func errOverlap() *httpx.AppError {
	return &httpx.AppError{
		Status:  http.StatusUnprocessableEntity,
		Class:   "ValidationError",
		Code:    CodeOverlap,
		Message: "Jendela lembur bertabrakan dengan perintah lembur lain milik karyawan ini",
	}
}
