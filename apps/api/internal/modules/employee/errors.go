package employee

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of api.md → Error cases.
const (
	CodeNumberExhausted    = "EMPLOYEE_NUMBER_EXHAUSTED"
	CodeIdempotencyReused  = "IDEMPOTENCY_KEY_REUSED"
	codeRequiredFieldEmpty = "required"
)

// unprocessable is a 422 that carries a stable machine code.
func unprocessable(code, message string) *httpx.AppError {
	e := httpx.Validation(message, nil)
	e.Code = code
	return e
}

// invalid is a 422 with one issue, the `{ code, path, message }` shape of a zod issue.
func invalid(code, message string, path ...any) *httpx.AppError {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: code, Path: path, Message: message}})
}

func notFound(message string) *httpx.AppError { return httpx.NotFound(message, "") }
