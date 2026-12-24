package respcheck_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/respcheck"
)

const usernamePath = "/api/app/users/u1/username"

// serve runs one POST on the set-username operation through Wrap and returns what the validator reported.
func serve(t *testing.T, handler http.HandlerFunc) (*httptest.ResponseRecorder, []error) {
	t.Helper()
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var reported []error
	h, err := respcheck.Wrap(doc, handler, func(err error) { reported = append(reported, err) })
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, usernamePath, strings.NewReader(`{"username":"abc01"}`)))
	return rec, reported
}

// AC13, BR10: the QA mutation of the set-username handler. The handler answers 200 with a body
// type that the spec does not define for this operation; no compiler sees it, so the validator must.
func TestWrapFailsAResponseTypeThatTheSpecDoesNotDefine(t *testing.T) {
	rec, reported := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteSuccess(w, http.StatusOK, contract.MessageResult{Message: "wrong-type"})
	})

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "wrong-type") {
		t.Fatalf("the response must reach the client unchanged, got %d %s", rec.Code, rec.Body.String())
	}
	if len(reported) != 1 {
		t.Fatalf("reported %d errors, want 1: %v", len(reported), reported)
	}
}

func TestWrapFailsAStatusThatTheSpecDoesNotList(t *testing.T) {
	_, reported := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteSuccess(w, http.StatusTeapot, contract.ResponseSuccessFlag{Success: true})
	})
	if len(reported) != 1 {
		t.Fatalf("reported %d errors, want 1: %v", len(reported), reported)
	}
}

// The spec allows `data: null` on GET /api/app/me/signature (`oneOf` with `type: "null"`).
func TestWrapAcceptsANullThatTheSpecAllows(t *testing.T) {
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var reported []error
	h, err := respcheck.Wrap(doc, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteSuccess(w, http.StatusOK, nil)
	}), func(err error) { reported = append(reported, err) })
	if err != nil {
		t.Fatal(err)
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/app/me/signature", nil))
	if len(reported) != 0 {
		t.Fatalf("a null that the spec allows was reported: %v", reported)
	}
}

func TestWrapAcceptsTheResponseThatTheSpecDefines(t *testing.T) {
	_, reported := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteSuccess(w, http.StatusOK, contract.ResponseSuccessFlag{Success: true})
	})
	if len(reported) != 0 {
		t.Fatalf("a response that matches the spec was reported: %v", reported)
	}
}
