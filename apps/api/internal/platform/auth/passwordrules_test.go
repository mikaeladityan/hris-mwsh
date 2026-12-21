package auth_test

import (
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// PasswordSchema of @hris/shared (user.schema.ts): one message per missing character class.
func TestPasswordRuleViolations(t *testing.T) {
	const (
		upper   = "Password harus memiliki setidaknya satu huruf besar"
		lower   = "Password harus memiliki setidaknya satu huruf kecil"
		digit   = "Password harus memiliki setidaknya satu angka"
		special = "Password harus memiliki setidaknya satu karakter spesial"
	)
	for _, tc := range []struct {
		name, password string
		want           []string
	}{
		{"all four classes", "Password1!", nil},
		{"no upper case", "password1!", []string{upper}},
		{"no lower case", "PASSWORD1!", []string{lower}},
		{"no digit", "Password!!", []string{digit}},
		{"no special", "Password11", []string{special}},
		{"digits only", "12345678", []string{upper, lower, special}},
		{"empty", "", []string{upper, lower, digit, special}},
		{"a space is special", "Password 1", nil},
		{"a non-ASCII letter counts as special", "Passwordé1", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := auth.PasswordRuleViolations(tc.password); !slices.Equal(got, tc.want) {
				t.Fatalf("PasswordRuleViolations(%q) = %q, want %q", tc.password, got, tc.want)
			}
		})
	}
}
