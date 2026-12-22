// Package schedule is the schedule module: work patterns, rosters, and the shift lists of both (docs/modules/schedule).
// The planned-work reader lives in platform/plannedwork (A02, A08).
package schedule

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of api.md → Error cases that this module raises.
const (
	codePatternNameTaken     = "PATTERN_NAME_TAKEN"
	codeVersionBegun         = "VERSION_BEGUN"
	codeShiftInUse           = "SHIFT_IN_USE"
	codeStartBegun           = "START_BEGUN"
	codeStaleVersion         = "STALE_VERSION"
	codeIdempotencyKeyReused = "IDEMPOTENCY_KEY_REUSED"

	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"

	// Field limits equal the CHECK constraints of 00020 (the database is the backstop, the service answers 422).
	maxPatternNameLength  = 100
	maxShiftCodeLength    = 20
	maxShiftNameLength    = 100
	maxCancelReasonLength = 500
	weekdaysInPattern     = 7
	minutesPerDay         = 1440

	microsecondsPerMinute = int64(60 * 1000 * 1000)

	resultTypePattern = "pattern"
	resultTypeVersion = "version"
)

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

func notFoundPattern() *httpx.AppError { return httpx.NotFound("Pola kerja tidak ditemukan", "") }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// issue is one field problem of a 422 (details of httpx.Validation).
type issue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// unprocessable is a 422 that carries a stable machine code of api.md.
func unprocessable(message, code string, details any) *httpx.AppError {
	return &httpx.AppError{Status: 422, Class: "ValidationError", Code: code, Message: message, Details: details}
}

func invalid(field, message string) *httpx.AppError {
	return httpx.Validation("Data tidak valid", []issue{{Field: field, Message: message}})
}

// clockMinutes parses a local time "HH:MM" into minutes after midnight.
func clockMinutes(hhmm string) (int, bool) {
	// time.TimeOnly is the layout with seconds, so the text gets a zero seconds part; the length check
	// keeps the input at exactly HH:MM.
	t, err := time.Parse(time.TimeOnly, hhmm+":00")
	if err != nil || len(hhmm) != 5 {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// pgTime converts a local time "HH:MM" to a Postgres TIME. An empty text or a nil pointer is NULL.
func pgTime(hhmm *string) (pgtype.Time, error) {
	if hhmm == nil || *hhmm == "" {
		return pgtype.Time{}, nil
	}
	minutes, ok := clockMinutes(*hhmm)
	if !ok {
		return pgtype.Time{}, fmt.Errorf("local time %q is not HH:MM", *hhmm)
	}
	return pgtype.Time{Microseconds: int64(minutes) * microsecondsPerMinute, Valid: true}, nil
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func dayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func ptr[T any](v T) *T { return &v }
