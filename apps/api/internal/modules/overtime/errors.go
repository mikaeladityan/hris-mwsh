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
