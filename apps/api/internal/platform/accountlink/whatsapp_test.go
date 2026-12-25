package accountlink_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
)

// AA-AC18: the digits of a wa.me link.
func TestWhatsAppNumber(t *testing.T) {
	tests := []struct {
		name, phone, code, want string
	}{
		{"local number", "08123456789", "62", "628123456789"},
		{"plus prefix", "+628123456789", "62", "628123456789"},
		{"spaces", "+62 812 345 6789", "62", "628123456789"},
		{"dashes and brackets", "(0812) 345-6789", "62", "628123456789"},
		{"another country code", "0123456789", "60", "60123456789"},
		{"international digits stay", "628123456789", "62", "628123456789"},
		{"empty", "", "62", ""},
		{"no digits", "n/a", "62", ""},
		{"one leading zero only", "0", "62", ""},
		{"7 digits is too short", "1234567", "62", ""},
		{"8 digits is the least", "12345678", "62", "12345678"},
		{"15 digits is the most", "123456789012345", "62", "123456789012345"},
		{"16 digits is too long", "1234567890123456", "62", ""},
		{"the code can push it over 15", "01234567890123", "628", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := accountlink.WhatsAppNumber(tc.phone, tc.code); got != tc.want {
				t.Fatalf("WhatsAppNumber(%q, %q) = %q, want %q", tc.phone, tc.code, got, tc.want)
			}
		})
	}
}
