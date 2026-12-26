package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
)

// AppError is an error the client may see. It maps to the error body of the TypeScript
// `errorHandler`: `error` is the class name, `code` is the stable machine code.
type AppError struct {
	Status  int
	Class   string
	Code    string
	Message string
	// Details is optional: validation issues, or a conflict detail.
	Details any
	// RetryAfterSec, when positive, sets the Retry-After header (503 only).
	RetryAfterSec int
}

func (e *AppError) Error() string { return e.Class + ": " + e.Message }

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// NotFound is a 404. An empty message or code takes the default.
func NotFound(message, code string) *AppError {
	return &AppError{404, "NotFoundError", or(code, "NOT_FOUND"), or(message, "Resource not found"), nil, 0}
}

// BadRequest is a 400.
func BadRequest(message, code string) *AppError {
	return &AppError{400, "BadRequestError", or(code, "BAD_REQUEST"), or(message, "Bad request"), nil, 0}
}

// CodePasswordIncorrect is the code of a 401 for a wrong password on a route that asks for it again: the reauth, the
// password change, and the settings approval. The session stays live; a stale token keeps UNAUTHORIZED (SR-BR5).
const CodePasswordIncorrect = "PASSWORD_INCORRECT"

// Unauthorized is a 401.
func Unauthorized(message, code string) *AppError {
	return &AppError{401, "UnauthorizedError", or(code, "UNAUTHORIZED"), or(message, "Unauthorized"), nil, 0}
}

// Forbidden is a 403.
func Forbidden(message, code string) *AppError {
	return &AppError{403, "ForbiddenError", or(code, "FORBIDDEN"), or(message, "Forbidden"), nil, 0}
}

// Validation is a 422 with the issue list in details.
func Validation(message string, details any) *AppError {
	return &AppError{422, "ValidationError", "VALIDATION_ERROR", or(message, "Validation failed"), details, 0}
}

// Conflict is a 409. Details may be nil.
func Conflict(message, code string, details any) *AppError {
	return &AppError{409, "ConflictError", or(code, "CONFLICT"), or(message, "Conflict"), details, 0}
}

// TooManyRequests is a 429.
func TooManyRequests(message, code string) *AppError {
	return &AppError{429, "TooManyRequestsError", or(code, "TOO_MANY_REQUESTS"), or(message, "Too many requests"), nil, 0}
}

// PayloadTooLarge is a 413.
func PayloadTooLarge(message, code string) *AppError {
	return &AppError{413, "PayloadTooLargeError", or(code, "PAYLOAD_TOO_LARGE"), or(message, "Payload too large"), nil, 0}
}

// Storage is a 502 for a failed object storage call.
func Storage(message, code string) *AppError {
	return &AppError{502, "StorageError", or(code, "STORAGE_ERROR"), or(message, "Storage operation failed"), nil, 0}
}

// ServiceUnavailable is a 503. A positive retryAfterSec sets the Retry-After header.
func ServiceUnavailable(message, code string, retryAfterSec int) *AppError {
	return &AppError{503, "ServiceUnavailableError", or(code, "SERVICE_UNAVAILABLE"), or(message, "Service temporarily unavailable"), nil, retryAfterSec}
}

// HTTPException is the body of Hono's `HTTPException` (for example a malformed JSON body, status 400).
func HTTPException(status int, message string) *AppError {
	return &AppError{status, "HttpException", "HTTP_EXCEPTION", message, nil, 0}
}

type errorBody struct {
	Success   bool   `json:"success"`
	Error     string `json:"error"`
	Message   string `json:"message"`
	Code      string `json:"code"`
	Details   any    `json:"details,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

// WriteError writes the error body. An AppError (also when wrapped) keeps its status and code.
// Any other error becomes a 500 whose body hides the cause; the cause goes to the log only.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	requestID := RequestIDFrom(r.Context())

	var appErr *AppError
	if errors.As(err, &appErr) {
		// An AppError keeps its own status.
	} else if errors.Is(err, context.DeadlineExceeded) {
		// The request deadline of the Timeout middleware passed (S1-F11). The TypeScript hono/timeout
		// answered a 504 HttpException.
		slog.WarnContext(r.Context(), "request deadline exceeded", "error", err.Error(), "requestId", requestID)
		appErr = HTTPException(http.StatusGatewayTimeout, "Gateway Timeout")
	} else {
		slog.ErrorContext(r.Context(), "unhandled error", "error", err.Error(), "requestId", requestID)
		appErr = &AppError{500, "InternalServerError", "INTERNAL_SERVER_ERROR", "Internal Server Error", nil, 0}
	}

	if appErr.RetryAfterSec > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(appErr.RetryAfterSec))
	}
	writeJSON(w, appErr.Status, errorBody{
		Success:   false,
		Error:     appErr.Class,
		Message:   appErr.Message,
		Code:      appErr.Code,
		Details:   appErr.Details,
		RequestID: requestID,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		slog.Error("encode response", "error", err.Error())
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"success":false,"error":"InternalServerError","message":"Internal Server Error","code":"INTERNAL_SERVER_ERROR"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}
