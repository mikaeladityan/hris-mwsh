package user

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The messages are the Indonesian texts of the TypeScript API; the web app shows some of them.

func errUserNotFound() *httpx.AppError { return httpx.NotFound("User tidak ditemukan", "") }

func httpxConflict(message string) *httpx.AppError { return httpx.Conflict(message, "", nil) }

func errSelfManage() *httpx.AppError {
	return httpx.Forbidden("Tidak dapat mengelola akun sendiri", "")
}

func errProtectedTarget() *httpx.AppError {
	return httpx.Forbidden("Tidak dapat mengelola user dengan jabatan Developer atau System", "")
}

// issue is one entry of `details` of a validation error: the `{ code, path, message }` shape of a zod issue.
type issue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// errValidation is a 422 with one issue, for a rule that the OpenAPI schema cannot state (trim, list window, at least one field).
func errValidation(code, message string, path ...any) *httpx.AppError {
	if path == nil {
		path = []any{}
	}
	return httpx.Validation("Validasi gagal", []issue{{Code: code, Path: path, Message: message}})
}

// pgCode returns the SQLSTATE of a Postgres error, or "".
func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)
