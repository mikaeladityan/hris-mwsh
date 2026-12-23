package middleware_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The validator checks `format: email` itself (plan N6 item 5): the login handler and the user handlers
// no longer do. The rule is the default email regular expression of zod: no leading dot, no "..", one "@",
// a dotted domain, and a top-level domain of letters.
func TestValidatorChecksTheEmailFormat(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	const userBody = `{"password":"Password1!","role_id":"00000000-0000-4000-8000-000000000001","first_name":"Ana","email":`

	for _, email := range []string{
		`"bad"`, `"a@b"`, `"a@@example.test"`, `"@example.test"`, `"a@example.t"`, `".a@example.test"`,
		`"a..b@example.test"`, `"a b@example.test"`, `"a@exa mple.test"`, `"a@-example.test"`, `""`,
	} {
		// T49 (BR43): the login field `email` is a deprecated alias of `identifier` with no format check, because
		// it can hold an employee number or a username. Only an empty value fails (minLength 1).
		t.Run("login "+email, func(t *testing.T) {
			rec := serve(h, request(http.MethodPost, "/api/auth/login", `{"password":"pw","email":`+email+`}`, "Content-Type", "application/json"))
			if email == `""` {
				wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "Validasi gagal")
				return
			}
			if rec.Code != 200 {
				t.Fatalf("status = %d, want 200 (no format check on the login identifier): %s", rec.Code, rec.Body.String())
			}
		})
		t.Run("create user "+email, func(t *testing.T) {
			rec := serve(h, request(http.MethodPost, "/api/app/users", userBody+email+`}`, "Content-Type", "application/json"))
			wantError(t, rec, 422, "ValidationError", "VALIDATION_ERROR", "Validasi gagal")
			if !hasIssueAt(issues(t, decode(t, rec)), "email") {
				t.Fatalf("no issue at email: %s", rec.Body.String())
			}
		})
	}

	for _, email := range []string{`"a@example.test"`, `"first.last+tag@sub.example.co"`, `"A_B-c'd@Example.COM"`} {
		t.Run("valid "+email, func(t *testing.T) {
			rec := serve(h, request(http.MethodPost, "/api/auth/login", `{"password":"pw","email":`+email+`}`, "Content-Type", "application/json"))
			if rec.Code != 200 {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// The issue has the code invalid_format and names the email rule. The login body no longer carries the check (T49),
// so the test reads the user create body.
func TestValidatorEmailIssueMessage(t *testing.T) {
	h := httpx.Chain(bodyEcho(), specValidator(t))
	rec := serve(h, request(http.MethodPost, "/api/app/users", `{"password":"Password1!","role_id":"00000000-0000-4000-8000-000000000001","first_name":"Ana","email":"bad"}`, "Content-Type", "application/json"))
	list := issues(t, decode(t, rec))
	if message, _ := list[0]["message"].(string); len(list) != 1 || list[0]["code"] != "invalid_format" || !strings.Contains(message, "Invalid email address") {
		t.Fatalf("issues = %v, want one invalid_format issue that names \"Invalid email address\"", list)
	}
}
