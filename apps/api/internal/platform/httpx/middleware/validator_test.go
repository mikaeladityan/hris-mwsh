package middleware_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func specValidator(t *testing.T) httpx.Middleware {
	t.Helper()
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	v, err := middleware.NewRequestValidator(doc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// bodyEcho answers the body that the handler can still read: the validator must leave it readable.
func bodyEcho() http.Handler {
	return httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		httpx.WriteSuccess(w, 200, map[string]string{"body": string(b)})
		return nil
	})
}

func issues(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	raw, ok := body["details"].([]any)
	if !ok || len(raw) == 0 {
		t.Fatalf("details = %v, want a list of issues", body["details"])
	}
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		out[i] = r.(map[string]any)
		for _, k := range []string{"code", "path", "message"} {
			if _, has := out[i][k]; !has {
				t.Fatalf("issue %v has no %q", out[i], k)
			}
		}
	}
	return out
}

func hasIssueAt(list []map[string]any, path ...string) bool {
	for _, issue := range list {
		p, _ := issue["path"].([]any)
		if len(p) != len(path) {
			continue
		}
		match := true
		for i := range p {
			if p[i] != path[i] {
				match = false
			}
		}
		if match {
			return true
		}
	}
	return false
}

func TestValidatorPassesAValidBodyAndLeavesItReadable(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	payload := `{"email":"a@example.test","password":"pw"}`
	rec := serve(h, request(http.MethodPost, "/api/auth/login", payload, "Content-Type", "application/json"))
	if rec.Code != 200 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := data(t, decode(t, rec))["body"]; got != payload {
		t.Fatalf("handler read %q, want the original body", got)
	}
}

// Same status and body as `validate("json", schema)`: 422, ValidationError, VALIDATION_ERROR, issues in details.
func TestValidatorAnswersLikeTheTypeScriptValidator(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	cases := []struct {
		name, body string
		path       []string
	}{
		{"missing required field", `{"email":"a@example.test"}`, []string{"password"}},
		{"empty password", `{"email":"a@example.test","password":""}`, []string{"password"}},
		{"password too long", `{"email":"a@example.test","password":"` + strings.Repeat("x", 129) + `"}`, []string{"password"}},
		{"email too long", `{"email":"` + strings.Repeat("a", 100) + `@example.test","password":"pw"}`, []string{"email"}},
		{"wrong type", `{"email":5,"password":"pw"}`, []string{"email"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(h, request(http.MethodPost, "/api/auth/login", tc.body, "Content-Type", "application/json"))
			wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "Validasi gagal")
			if !hasIssueAt(issues(t, decode(t, rec)), tc.path...) {
				t.Fatalf("no issue at %v in %s", tc.path, rec.Body.String())
			}
		})
	}
}

// Hono: `c.req.json()` throws, and the errorHandler maps the HTTPException to this body.
func TestValidatorMalformedJSONIsAnHTTPException(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	for _, body := range []string{`{"email":`, ``, `not json`} {
		rec := serve(h, request(http.MethodPost, "/api/auth/login", body, "Content-Type", "application/json"))
		wantError(t, rec, 400, "HttpException", "HTTP_EXCEPTION", "Malformed JSON in request body")
	}
}

func TestValidatorQuery(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	for _, tc := range []struct{ query, param string }{
		{"take=501", "take"},
		{"take=0", "take"},
		{"take=abc", "take"},
		{"page=0", "page"},
		{"status=GONE", "status"},
	} {
		rec := serve(h, get("/api/app/users?"+tc.query))
		wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "Validasi gagal")
		if !hasIssueAt(issues(t, decode(t, rec)), tc.param) {
			t.Fatalf("%s: no issue at %q in %s", tc.query, tc.param, rec.Body.String())
		}
	}
	for _, q := range []string{"", "take=500&page=2", "status=ACTIVE", "search=ann"} {
		if rec := serve(h, get("/api/app/users?"+q)); rec.Code != 200 {
			t.Fatalf("%q: status = %d: %s", q, rec.Code, rec.Body.String())
		}
	}
}

// The validator checks the body, not the credential: security is the job of the guards, in their own order.
func TestValidatorIgnoresTheSecurityRequirement(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	if rec := serve(h, get("/api/app/users")); rec.Code != 200 {
		t.Fatalf("a secured route without a token: %d", rec.Code)
	}
}

// A route the spec does not know passes through, so the mux answers its own 404.
func TestValidatorPassesAnUnknownRoute(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	if rec := serve(h, get("/api/not-in-the-spec")); rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
}

// N4: the validator sits after the permission check, so an unauthorized call answers 403 before 422.
func TestValidatorSitsAfterThePermissionCheck(t *testing.T) {
	f := newFixture(t)
	h := httpx.Chain(bodyEcho(), f.guard.Authenticate, middleware.RequirePerm("user:create"), specValidator(t))
	bad := request(http.MethodPost, "/api/app/users", `{}`, append([]string{"Content-Type", "application/json"}, bearer(f.access(t, "midacc"))...)...)
	wantError(t, serve(h, bad), 403, "ForbiddenError", "FORBIDDEN", "")
}

// The body limit runs first; the validator passes its 413 on unchanged.
func TestValidatorKeepsThePayloadTooLargeError(t *testing.T) {
	h := httpx.Chain(bodyEcho(), middleware.BodyLimit(16, "Body exceeds 16 bytes"), specValidator(t))
	req := request(http.MethodPost, "/api/auth/login", `{"email":"a@example.test","password":"pw"}`, "Content-Type", "application/json")
	req.ContentLength = -1
	wantError(t, serve(h, req), 413, "PayloadTooLargeError", "PAYLOAD_TOO_LARGE", "Body exceeds 16 bytes")
}
