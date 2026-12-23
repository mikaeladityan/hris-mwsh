package middleware

import (
	"net/http"
	"strings"
	"unicode/utf16"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// maxQueryValueLength is the longest query value the API accepts, in UTF-16 units like the TypeScript check.
const maxQueryValueLength = 2000

// text/csv is the body of a plain CSV upload. The request validator still refuses it on every route whose spec has
// no text/csv body. No route has one today: the CSV imports use multipart/form-data.
var allowedContentTypes = []string{"application/json", "multipart/form-data", "application/x-www-form-urlencoded", "text/csv"}

func invalidInput(message string) *httpx.AppError {
	return &httpx.AppError{Status: http.StatusBadRequest, Class: "AppError", Code: "INVALID_INPUT", Message: message}
}

// Sanitize is the port of the TypeScript `sanitizer` middleware (BR1). It refuses a query value that holds
// a NUL byte (Postgres text cannot store it, so it would answer 500) or is longer than 2000 characters
// (it also bounds free-text search values), and a POST, PUT, or PATCH whose Content-Type is present and
// is not JSON, multipart, or a URL-encoded form. An absent Content-Type passes: the validator answers it.
func Sanitize() httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			for key, values := range r.URL.Query() {
				for _, value := range values {
					if strings.ContainsRune(value, 0) {
						return invalidInput("Invalid query parameter: " + key)
					}
					if len(value) > maxQueryValueLength && len(utf16.Encode([]rune(value))) > maxQueryValueLength {
						return invalidInput("Query parameter too long: " + key)
					}
				}
			}

			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
				if ct := r.Header.Get("Content-Type"); ct != "" && !containsAny(ct, allowedContentTypes) {
					return &httpx.AppError{Status: http.StatusUnsupportedMediaType, Class: "AppError", Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Unsupported content type"}
				}
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

func containsAny(s string, parts []string) bool {
	for _, part := range parts {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}
