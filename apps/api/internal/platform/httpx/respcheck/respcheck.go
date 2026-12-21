// Package respcheck validates each HTTP response against its operation in the OpenAPI spec.
//
// It is a test aid (ADR 0032 §2, AC13): a route test wraps its handler with Wrap, and a response
// that the spec does not define for that operation reaches the report function, which fails the
// test. Production code never imports this package, and it does not import "testing".
package respcheck

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// Wrap returns a handler that serves next, then validates the status, the headers, and the body of
// the response against the spec. Each mismatch goes to report; the response still reaches the client.
// A request that matches no operation is not checked: the route-table tests own that case.
func Wrap(doc *openapi3.T, next http.Handler, report func(error)) (http.Handler, error) {
	router, err := legacy.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("respcheck: build router: %w", err)
	}
	opts := &openapi3filter.Options{
		AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		MultiError:         true,
		// Without this flag a status that the spec does not list passes silently.
		IncludeResponseStatus: true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// FindRoute reads the request line only; resolve it before the handlers change the request.
		route, pathParams, routeErr := router.FindRoute(r)

		cw := &captureWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(cw, r)

		if routeErr != nil {
			return
		}
		input := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: &openapi3filter.RequestValidationInput{
				Request: r, PathParams: pathParams, Route: route, Options: opts,
			},
			Status:  cw.status,
			Header:  cw.Header().Clone(),
			Body:    io.NopCloser(bytes.NewReader(cw.body.Bytes())),
			Options: opts,
		}
		if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
			report(fmt.Errorf("response of %s %s (%d) does not match the spec: %w", r.Method, r.URL.Path, cw.status, err))
		}
	}), nil
}

// captureWriter passes every call to the real writer and keeps the status and the body.
type captureWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        bytes.Buffer
}

func (c *captureWriter) WriteHeader(status int) {
	if !c.wroteHeader {
		c.status = status
		c.wroteHeader = true
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *captureWriter) Write(p []byte) (int, error) {
	c.wroteHeader = true
	c.body.Write(p)
	return c.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach the real writer.
func (c *captureWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }
