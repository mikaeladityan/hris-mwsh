package attendance

import (
	"fmt"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of api.md → Error cases. A client keys on the code, so a code never changes.
const (
	CodeAlreadyClockedIn       = "ALREADY_CLOCKED_IN"
	CodeBreakAlreadyOpen       = "BREAK_ALREADY_OPEN"
	CodeStaleVersion           = "STALE_VERSION"
	CodeVersionInUse           = "VERSION_IN_USE"
	CodeIdempotencyConflict    = "IDEMPOTENCY_CONFLICT"
	CodePayloadTooLarge        = "PAYLOAD_TOO_LARGE"
	CodeNoPlannedWork          = "NO_PLANNED_WORK"
	CodeDayOff                 = "DAY_OFF"
	CodeOutsideEmployment      = "OUTSIDE_EMPLOYMENT"
	CodeNoGeofence             = "NO_GEOFENCE"
	CodeOutsideWindow          = "OUTSIDE_WINDOW"
	CodeLowAccuracy            = "LOW_ACCURACY"
	CodeChallengeInvalid       = "CHALLENGE_INVALID"
	CodeNoteRequired           = "NOTE_REQUIRED"
	CodeSuspiciousPunch        = "SUSPICIOUS_PUNCH"
	CodePrivacyNotAcknowledged = "PRIVACY_NOT_ACKNOWLEDGED"
	CodeNotClockedIn           = "NOT_CLOCKED_IN"
	CodeNoOpenBreak            = "NO_OPEN_BREAK"
	CodeRecordClosed           = "RECORD_CLOSED"
	CodeFilterTooBroad         = "FILTER_TOO_BROAD"
	CodeRangeTooLong           = "RANGE_TOO_LONG"
	CodeDeadlinePassed         = "DEADLINE_PASSED"
	CodeRateLimited            = "RATE_LIMITED"
	CodeNotFound               = "NOT_FOUND"
)

// Postgres error codes that the module maps to an answer.
const (
	pgUniqueViolation    = "23505"
	pgExclusionViolation = "23P01"
)

// issue is one field problem of a 422 (the details of httpx.Validation).
type issue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// errValidation is a 422 with one issue, for a rule that the OpenAPI schema cannot state.
func errValidation(code, message string, path ...any) *httpx.AppError {
	if path == nil {
		path = []any{}
	}
	return httpx.Validation("Validasi gagal", []issue{{Code: code, Path: path, Message: message}})
}

// domainStatus is the HTTP status and the error class of each domain code (api.md → Error cases).
var domainStatus = map[string]struct {
	status int
	class  string
}{
	CodeAlreadyClockedIn:       {http.StatusConflict, "ConflictError"},
	CodeBreakAlreadyOpen:       {http.StatusConflict, "ConflictError"},
	CodeStaleVersion:           {http.StatusConflict, "ConflictError"},
	CodeVersionInUse:           {http.StatusConflict, "ConflictError"},
	CodeIdempotencyConflict:    {http.StatusConflict, "ConflictError"},
	CodePayloadTooLarge:        {http.StatusRequestEntityTooLarge, "PayloadTooLargeError"},
	CodeNoPlannedWork:          {http.StatusUnprocessableEntity, "ValidationError"},
	CodeDayOff:                 {http.StatusUnprocessableEntity, "ValidationError"},
	CodeOutsideEmployment:      {http.StatusUnprocessableEntity, "ValidationError"},
	CodeNoGeofence:             {http.StatusUnprocessableEntity, "ValidationError"},
	CodeOutsideWindow:          {http.StatusUnprocessableEntity, "ValidationError"},
	CodeLowAccuracy:            {http.StatusUnprocessableEntity, "ValidationError"},
	CodeChallengeInvalid:       {http.StatusUnprocessableEntity, "ValidationError"},
	CodeNoteRequired:           {http.StatusUnprocessableEntity, "ValidationError"},
	CodeSuspiciousPunch:        {http.StatusUnprocessableEntity, "ValidationError"},
	CodePrivacyNotAcknowledged: {http.StatusUnprocessableEntity, "ValidationError"},
	CodeNotClockedIn:           {http.StatusUnprocessableEntity, "ValidationError"},
	CodeNoOpenBreak:            {http.StatusUnprocessableEntity, "ValidationError"},
	CodeRecordClosed:           {http.StatusUnprocessableEntity, "ValidationError"},
	CodeFilterTooBroad:         {http.StatusUnprocessableEntity, "ValidationError"},
	CodeRangeTooLong:           {http.StatusUnprocessableEntity, "ValidationError"},
	CodeDeadlinePassed:         {http.StatusUnprocessableEntity, "ValidationError"},
	CodeRateLimited:            {http.StatusTooManyRequests, "TooManyRequestsError"},
	CodeNotFound:               {http.StatusNotFound, "NotFoundError"},
}

// domainError returns the AppError of a documented code. A code that is not in the table is a programming error, so
// it panics at the first use, in a test, instead of answering a wrong status.
func domainError(code, message string, details ...any) *httpx.AppError {
	meta, ok := domainStatus[code]
	if !ok {
		panic(fmt.Sprintf("attendance: unknown error code %q", code))
	}
	e := &httpx.AppError{Status: meta.status, Class: meta.class, Code: code, Message: message}
	if len(details) > 0 {
		e.Details = details[0]
	}
	return e
}

// errRecordNotFound is the one body of a missing record and of a record outside the scope (AC62, BR27). The same
// text for both, so a caller cannot probe which ids exist.
func errRecordNotFound() *httpx.AppError {
	return domainError(CodeNotFound, "Data absensi tidak ditemukan")
}
