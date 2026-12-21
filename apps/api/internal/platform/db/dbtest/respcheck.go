package dbtest

import (
	"net/http"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/respcheck"
)

// ValidateResponses wraps a route test handler so that each response is checked against its
// operation in the OpenAPI spec (ADR 0032 §2, AC13). A response that the spec does not define
// fails the test with t.Errorf. Wrap the outermost handler, after httpx.Base.
func ValidateResponses(tb testing.TB, h http.Handler) http.Handler {
	tb.Helper()
	doc, err := contract.GetSpec()
	if err != nil {
		tb.Fatal(err)
	}
	checked, err := respcheck.Wrap(doc, h, func(err error) {
		tb.Helper()
		tb.Errorf("%v", err)
	})
	if err != nil {
		tb.Fatal(err)
	}
	return checked
}
