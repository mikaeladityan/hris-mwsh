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

type notFoundBody struct {
	Success   bool   `json:"success"`
	Error     string `json:"error"`
	Message   string `json:"message"`
	Code      string `json:"code"`
	Path      string `json:"path"`
	Method    string `json:"method"`
	RequestID string `json:"requestId,omitempty"`
}

// WriteNotFound writes the body of the TypeScript `app.notFound`. It differs from the errorHandler
// body: `error` is "Not Found", and `path` and `method` name the request.
func WriteNotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, notFoundBody{
		Success:   false,
		Error:     "Not Found",
		Message:   "The requested resource does not exist",
		Code:      "NOT_FOUND",
		Path:      r.URL.Path,
		Method:    r.Method,
		RequestID: RequestIDFrom(r.Context()),
	})
}

// NewRouter returns the ServeMux of the API (net/http, Go 1.22 patterns such as "GET /api/x/{id}").
// A module's Register function mounts its routes on this mux.
//
// The catch-all "/" answers every unmatched path and every wrong method. Hono has no 405: it
// answers a known path with another method as "not found". Because "/" matches any method, the
// mux never builds its own 405 response with an Allow header.
func NewRouter() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", WriteNotFound)
	return mux
}

// Base wraps a router with the middleware every request passes first: request ID, then recover.
func Base(h http.Handler) http.Handler {
	return Chain(h, RequestID, Recover)
}
