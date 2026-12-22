package employee_test

import (
	"strings"
	"testing"
	"unicode"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// AC111 unit part (BR53): 10,000 generated passwords have no formula start, no look-alike, no duplicate, and
// each one passes the password policy.
func TestAC111_TenThousandGeneratedPasswordsAreCleanAndUnique(t *testing.T) {
	seen := make(map[string]struct{}, 10000)
	for i := 0; i < 10000; i++ {
		p, err := employee.GenerateImportPassword()
		if err != nil {
			t.Fatal(err)
		}
		if _, dup := seen[p]; dup {
			t.Fatalf("duplicate password after %d values", i)
		}
		seen[p] = struct{}{}
		if len(p) != 14 {
			t.Fatalf("length = %d, want 14", len(p))
		}
		if strings.ContainsAny(p[:1], "=+-@\t\r\n") {
			t.Fatalf("password starts with a formula character: %q", p[:1])
		}
		if strings.ContainsAny(p, "Il1O0o \t\r\n,\"") {
			t.Fatalf("password holds a look-alike, white-space, or CSV separator character")
		}
		if !unicode.IsLetter(rune(p[0])) && !unicode.IsDigit(rune(p[0])) {
			t.Fatalf("password starts with %q, want a letter or a digit", p[:1])
		}
		if v := auth.PasswordPolicyViolations(p); len(v) > 0 {
			t.Fatalf("policy violations: %v", v)
		}
		var upper, lower, digit bool
		for _, r := range p {
			upper, lower, digit = upper || unicode.IsUpper(r), lower || unicode.IsLower(r), digit || unicode.IsDigit(r)
		}
		if !upper || !lower || !digit {
			t.Fatalf("password lacks a character class (upper %v, lower %v, digit %v)", upper, lower, digit)
		}
	}
}

// The bounded pool hashes every value and keeps the order.
func TestHashImportPasswordsKeepsTheOrderAndEachHashVerifiesItsValue(t *testing.T) {
	plain := []string{"Aa1-first-value", "Bb2-second-value", "Cc3-third-value", "Dd4-fourth-value", "Ee5-fifth-value"}

	hashes, err := employee.HashImportPasswords(t.Context(), plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(hashes) != len(plain) {
		t.Fatalf("%d hashes, want %d", len(hashes), len(plain))
	}
	for i, h := range hashes {
		for j, p := range plain {
			ok, err := auth.VerifyPassword(h, p)
			if err != nil {
				t.Fatal(err)
			}
			if ok != (i == j) {
				t.Fatalf("hash %d verifies value %d = %v, want %v", i, j, ok, i == j)
			}
		}
	}
}
