package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func routerWithOneRoute() http.Handler {
	mux := httpx.NewRouter()
	mux.Handle("GET /api/things/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		httpx.WriteSuccess(w, http.StatusOK, map[string]string{"id": r.PathValue("id")})
		return nil
	}))
	return httpx.Base(mux)
}

// The TypeScript API answers an unmatched path or method with `app.notFound` (apps/api/src/app.ts),
// not with the errorHandler: the body has `error: "Not Found"` and carries `path` and `method`.
func TestUnknownPathAnswersLikeHonoNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/nope", nil)
	req.Header.Set("X-Request-Id", "req-1")
	routerWithOneRoute().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := decode(t, rec)
	want := map[string]any{
		"success": false, "error": "Not Found", "message": "The requested resource does not exist",
		"code": "NOT_FOUND", "path": "/api/nope", "method": "GET", "requestId": "req-1",
	}
	if len(body) != len(want) {
		t.Fatalf("body keys = %v, want %v", body, want)
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
}

// Hono has no 405: a known path with another method is "not found" with the same body.
func TestWrongMethodOnKnownPathAnswersNotFound(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := httptest.NewRecorder()
		routerWithOneRoute().ServeHTTP(rec, httptest.NewRequest(method, "/api/things/7", nil))

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", method, rec.Code)
		}
		if allow := rec.Header().Get("Allow"); allow != "" {
			t.Errorf("%s: Allow = %q, want none", method, allow)
		}
		body := decode(t, rec)
		if body["code"] != "NOT_FOUND" || body["error"] != "Not Found" || body["method"] != method || body["path"] != "/api/things/7" {
			t.Errorf("%s body = %v", method, body)
		}
	}
}

func TestKnownRouteStillMatches(t *testing.T) {
	rec := httptest.NewRecorder()
	routerWithOneRoute().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/things/7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

// Hono's validator throws an HTTPException for a malformed JSON body; the errorHandler maps it to this body.
func TestHTTPExceptionBody(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.WriteError(rec, httptest.NewRequest(http.MethodPost, "/", nil), httpx.HTTPException(400, "Malformed JSON in request body"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decode(t, rec)
	if body["error"] != "HttpException" || body["code"] != "HTTP_EXCEPTION" || body["message"] != "Malformed JSON in request body" {
		t.Fatalf("body = %v", body)
	}
}
