package dbtest

import (
	"net/http"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/respcheck"
)

var (
	specOnce sync.Once
	spec     *openapi3.T
	specErr  error
)

// Spec returns the parsed OpenAPI document, parsed once per test binary. Parsing takes about 0.3 s under -race
// and a test that builds a handler per test paid it twice each time. The request validator and the response
// check only read the document, so tests share it. A test must not change it.
func Spec(tb testing.TB) *openapi3.T {
	tb.Helper()
	specOnce.Do(func() { spec, specErr = contract.GetSpec() })
	if specErr != nil {
		tb.Fatal(specErr)
	}
	return spec
}

// ValidateResponses wraps a route test handler so that each response is checked against its
// operation in the OpenAPI spec (ADR 0032 §2, AC13). A response that the spec does not define
// fails the test with t.Errorf. Wrap the outermost handler, after httpx.Base.
func ValidateResponses(tb testing.TB, h http.Handler) http.Handler {
	tb.Helper()
	checked, err := respcheck.Wrap(Spec(tb), h, func(err error) {
		tb.Helper()
		tb.Errorf("%v", err)
	})
	if err != nil {
		tb.Fatal(err)
	}
	return checked
}
