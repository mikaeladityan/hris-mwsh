package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The default decoder of text/csv parses the file as CSV records and refuses a row with another column count, with
// an error that has no line. The one route with a text/csv body (calendar source/csv) checks the file itself and
// answers with the line of each problem (BR31), so the validator reads the body as text and checks its size.
func init() {
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.PlainBodyDecoder)
}

// issue is one entry of `details` of a validation error: the `{ code, path, message }` shape of the
// zod issues that the TypeScript validator returned (ErrorBody in the spec).
type issue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// NewRequestValidator checks each request against its operation in the spec (ADR 0032 §2): the body,
// the query, and the path parameters, with their lengths, enums, and required fields. It answers like
// the TypeScript `validate()`: 422 ValidationError "Validasi gagal" with the issue list, and 400
// HttpException for a malformed JSON body. It does not check the security requirement: the guards do,
// in their own order. A request that matches no operation passes through, so the mux answers its own 404.
//
// Put it after the permission check on the route (plan N4), never at the top of the chain.
func NewRequestValidator(doc *openapi3.T) (httpx.Middleware, error) {
	router, err := legacy.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("validator: build router: %w", err)
	}
	opts := &openapi3filter.Options{
		AuthenticationFunc:  openapi3filter.NoopAuthenticationFunc,
		MultiError:          true,
		SkipSettingDefaults: true,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, pathParams, err := router.FindRoute(r)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			if err := checkJSON(r, route); err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			input := &openapi3filter.RequestValidationInput{Request: r, PathParams: pathParams, Route: route, Options: opts}
			if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
				httpx.WriteError(w, r, validationError(err))
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// checkJSON reads a JSON body once. A body that is not valid JSON is a 400, as in Hono. The body is
// put back, so the handler can read it. A read error that is already an AppError (413) passes on.
func checkJSON(r *http.Request, route *routers.Route) error {
	if route.Operation == nil || route.Operation.RequestBody == nil || r.Body == nil {
		return nil
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		return nil
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var appErr *httpx.AppError
		if errors.As(err, &appErr) {
			return appErr
		}
		return httpx.BadRequest("Request body could not be read", "")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if !json.Valid(raw) {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

func validationError(err error) error {
	// A body-size error from BodyLimit keeps its own status.
	var appErr *httpx.AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	issues := collectIssues(err, nil)
	if len(issues) == 0 {
		issues = []issue{{Code: "custom", Path: []any{}, Message: err.Error()}}
	}
	return httpx.Validation("Validasi gagal", issues)
}

// collectIssues flattens the kin-openapi error tree into zod-shaped issues.
func collectIssues(err error, prefix []any) []issue {
	if err == nil {
		return nil
	}
	// Each wrapper is matched by its exact type, so a MultiError keeps every entry and a
	// RequestError keeps the parameter name for the path.
	switch e := err.(type) { //nolint:errorlint // exact types on purpose: errors.As would skip a MultiError entry or a parameter name
	case openapi3.MultiError:
		var out []issue
		for _, inner := range e {
			out = append(out, collectIssues(inner, prefix)...)
		}
		return out
	case *openapi3filter.RequestError:
		return requestIssues(e, prefix)
	case *openapi3.SchemaError:
		return schemaIssues(e, prefix)
	case *openapi3filter.ParseError:
		path := append([]any{}, prefix...)
		path = append(path, e.Path()...)
		return []issue{{Code: "invalid_type", Path: path, Message: e.Error()}}
	}
	// Another wrapper (the 2020-12 validator wraps its tree): the first schema error below it.
	var schemaErr *openapi3.SchemaError
	if errors.As(err, &schemaErr) {
		return schemaIssues(schemaErr, prefix)
	}
	if inner := errors.Unwrap(err); inner != nil {
		return collectIssues(inner, prefix)
	}
	return []issue{{Code: "custom", Path: orEmpty(prefix), Message: err.Error()}}
}

func requestIssues(e *openapi3filter.RequestError, prefix []any) []issue {
	if e.Parameter != nil {
		prefix = append(append([]any{}, prefix...), e.Parameter.Name)
	}
	if e.Err != nil {
		if inner := collectIssues(e.Err, prefix); len(inner) > 0 {
			return inner
		}
	}
	return []issue{{Code: "custom", Path: orEmpty(prefix), Message: strings.TrimSpace(e.Reason)}}
}

// OpenAPI 3.1 specs go through the JSON Schema 2020-12 validator of kin-openapi. It reports the
// location inside Reason, as `at '/a/0/b': <detail>`, and a missing property only by its name.
var (
	reasonPattern  = regexp.MustCompile(`^at '([^']*)': (.*)$`)
	missingPattern = regexp.MustCompile(`^missing propert(?:y|ies):? '?([^',]+)'?`)
	keywordPattern = regexp.MustCompile(`^([A-Za-z]+): `)
	// A format validator that fails wraps its own message: `'bad' is not valid email: <message>`.
	formatPattern = regexp.MustCompile(`^.* is not valid [A-Za-z0-9-]+: (.+)$`)
)

// schemaIssues turns one SchemaError into issues. The 2020-12 validator puts one line per failure in
// Reason, after a header line; each line becomes an issue.
func schemaIssues(e *openapi3.SchemaError, prefix []any) []issue {
	var out []issue
	for _, line := range strings.Split(e.Reason, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if line == "" || strings.HasPrefix(line, "jsonschema validation failed") {
			continue
		}
		out = append(out, schemaIssue(e, line, prefix))
	}
	if len(out) == 0 {
		out = append(out, schemaIssue(e, e.Reason, prefix))
	}
	return out
}

func schemaIssue(e *openapi3.SchemaError, reason string, prefix []any) issue {
	path := append([]any{}, prefix...)
	detail := reason
	if m := reasonPattern.FindStringSubmatch(detail); m != nil {
		// The line names its own location; the error path would repeat it.
		path = append(path, parsePointer(m[1])...)
		detail = m[2]
	} else {
		for _, key := range e.JSONPointer() {
			path = append(path, key)
		}
	}
	keyword := e.SchemaField
	if m := formatPattern.FindStringSubmatch(detail); m != nil {
		detail = m[1]
		keyword = "format"
	}
	if m := missingPattern.FindStringSubmatch(detail); m != nil {
		path = append(path, m[1])
		keyword = "required"
	}
	if keyword == "" {
		switch m := keywordPattern.FindStringSubmatch(detail); {
		case m != nil:
			keyword = m[1]
		case strings.HasPrefix(detail, "value must be one of"):
			keyword = "enum"
		case strings.HasPrefix(detail, "got ") && strings.Contains(detail, ", want "):
			keyword = "type"
		}
	}
	return issue{Code: zodCode(keyword), Path: path, Message: detail}
}

// parsePointer splits a JSON Pointer into path keys. A numeric key is an array index, as in a zod path.
func parsePointer(pointer string) []any {
	var out []any
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		if part == "" {
			continue
		}
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		if n, err := strconv.Atoi(part); err == nil {
			out = append(out, n)
		} else {
			out = append(out, part)
		}
	}
	return out
}

func orEmpty(p []any) []any {
	if p == nil {
		return []any{}
	}
	return p
}

// zodCode maps the failed schema keyword to the nearest zod issue code.
func zodCode(keyword string) string {
	switch keyword {
	case "minLength", "minimum", "exclusiveMinimum", "minItems", "minProperties":
		return "too_small"
	case "maxLength", "maximum", "exclusiveMaximum", "maxItems", "maxProperties":
		return "too_big"
	case "enum", "const":
		return "invalid_value"
	case "format", "pattern":
		return "invalid_format"
	case "type", "required":
		return "invalid_type"
	default:
		return "custom"
	}
}
