package permohonan

import (
	"fmt"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Error codes of api.md → Error cases. A client keys on the code, so a code never changes.
const (
	CodeInsufficientBalance = "INSUFFICIENT_BALANCE"
	CodeBackdateLimit       = "BACKDATE_LIMIT"
	CodeAttachmentRequired  = "ATTACHMENT_REQUIRED"
	CodeAttachmentInvalid   = "ATTACHMENT_INVALID"
	CodeOverlap             = "OVERLAP"
	CodeNoWorkDay           = "NO_WORK_DAY"
	CodeTypeNotAllowed      = "TYPE_NOT_ALLOWED"
	CodePatternNotAllowed   = "PATTERN_NOT_ALLOWED"
	CodeDatePast            = "DATE_PAST"
	CodeDuplicateRequest    = "DUPLICATE_REQUEST"
	CodeDeadlinePassed      = "DEADLINE_PASSED"
	CodeEmployeeInactive    = "EMPLOYEE_INACTIVE"
	CodeFileTooLarge        = "FILE_TOO_LARGE"
	CodeNotFound            = "NOT_FOUND"
	// CodeNoWorkflow means that no version of the process of the kind applies on the submit date. It is a Settings
	// gap, not a client error, but the client can do nothing else than ask HR to set the process.
	CodeNoWorkflow = "NO_APPROVAL_FLOW"
	// CodeIdempotencyConflict is the same create key with another body (S11).
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	// CodeStaleStep means that a decision names a step that is not the current step (409, nothing changes).
	CodeStaleStep = "STALE_STEP"
	// CodeConflict is a request that is no longer PENDING, or a parallel decision that lost (409).
	CodeConflict = "CONFLICT"
	// CodeResubmitInvalid is a parent that is foreign, unknown, not REJECTED, or of another kind or sub-kind (BR9).
	CodeResubmitInvalid = "RESUBMIT_INVALID"
	// CodeResubmitLimit is an own parent that is a resubmit itself (BR9).
	CodeResubmitLimit = "RESUBMIT_LIMIT"
	// CodeDayPassed is a cancellation that names a day that is not after today (BR17, AC17). The contract lists it.
	CodeDayPassed = "DAY_PASSED"
	// CodePageTooDeep is a queue page whose page × take is above the merge window of 1,000 (BR20, AC36). The contract
	// names it in the header of paths/permohonan.yaml.
	CodePageTooDeep = "PAGE_TOO_DEEP"
)

// issue is one field problem of a 422 (the details of httpx.Validation).
type issue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// errValidation is a 422 VALIDATION_ERROR with one issue, for a rule that the OpenAPI schema cannot state.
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
	CodeInsufficientBalance: {http.StatusUnprocessableEntity, "ValidationError"},
	CodeBackdateLimit:       {http.StatusUnprocessableEntity, "ValidationError"},
	CodeAttachmentRequired:  {http.StatusUnprocessableEntity, "ValidationError"},
	CodeAttachmentInvalid:   {http.StatusUnprocessableEntity, "ValidationError"},
	CodeOverlap:             {http.StatusUnprocessableEntity, "ValidationError"},
	CodeNoWorkDay:           {http.StatusUnprocessableEntity, "ValidationError"},
	CodeTypeNotAllowed:      {http.StatusUnprocessableEntity, "ValidationError"},
	CodePatternNotAllowed:   {http.StatusUnprocessableEntity, "ValidationError"},
	CodeDatePast:            {http.StatusUnprocessableEntity, "ValidationError"},
	CodeDuplicateRequest:    {http.StatusUnprocessableEntity, "ValidationError"},
	CodeDeadlinePassed:      {http.StatusUnprocessableEntity, "ValidationError"},
	CodeEmployeeInactive:    {http.StatusUnprocessableEntity, "ValidationError"},
	CodeFileTooLarge:        {http.StatusRequestEntityTooLarge, "PayloadTooLargeError"},
	CodeNotFound:            {http.StatusNotFound, "NotFoundError"},
	CodeNoWorkflow:          {http.StatusUnprocessableEntity, "ValidationError"},
	CodeIdempotencyConflict: {http.StatusConflict, "ConflictError"},
	CodeStaleStep:           {http.StatusConflict, "ConflictError"},
	CodeConflict:            {http.StatusConflict, "ConflictError"},
	CodeResubmitInvalid:     {http.StatusUnprocessableEntity, "ValidationError"},
	CodeResubmitLimit:       {http.StatusUnprocessableEntity, "ValidationError"},
	CodeDayPassed:           {http.StatusUnprocessableEntity, "ValidationError"},
	CodePageTooDeep:         {http.StatusUnprocessableEntity, "ValidationError"},
}

// domainError returns the AppError of a documented code. A code that is not in the table is a programming error, so
// it panics at the first use, in a test, instead of answering a wrong status.
func domainError(code, message string) *httpx.AppError {
	meta, ok := domainStatus[code]
	if !ok {
		panic(fmt.Sprintf("permohonan: unknown error code %q", code))
	}
	return &httpx.AppError{Status: meta.status, Class: meta.class, Code: code, Message: message}
}
