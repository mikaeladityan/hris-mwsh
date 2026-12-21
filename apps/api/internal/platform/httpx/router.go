package httpx

import "net/http"

// Handler adapts a function that returns an error. The error goes through WriteError,
// so a handler returns httpx.NotFound(...) instead of writing the body itself.
func Handler(fn func(w http.ResponseWriter, r *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			WriteError(w, r, err)
		}
	})
}

// NewRouter returns the ServeMux of the API (net/http, Go 1.22 patterns such as "GET /api/x/{id}").
// A module's Register function mounts its routes on this mux. The catch-all gives unknown paths
// the same error body as every other error.
func NewRouter() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/", Handler(func(http.ResponseWriter, *http.Request) error {
		return NotFound("", "")
	}))
	return mux
}

// Base wraps a router with the middleware every request passes first: request ID, then recover.
func Base(h http.Handler) http.Handler {
	return Chain(h, RequestID, Recover)
}
