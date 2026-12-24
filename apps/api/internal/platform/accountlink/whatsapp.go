package accountlink

import "strings"

// E.164 allows 15 digits at most. A shorter number than 8 digits is no phone number (api.md → whatsapp_number).
const (
	minWhatsAppDigits = 8
	maxWhatsAppDigits = 15
)

// WhatsAppNumber turns a stored phone into the digits of a `wa.me` link, or returns "" when no usable number
// exists (AA-BR13, AA-AC18). It keeps the digits only (this also drops a leading `+`, spaces, and dashes), replaces
// one leading `0` with the default country code, and refuses a result shorter than 8 or longer than 15 digits.
// countryCode comes from the Settings key `auth.link.default_country_code`.
func WhatsAppNumber(phone, countryCode string) string {
	var digits strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	number := digits.String()
	if rest, ok := strings.CutPrefix(number, "0"); ok {
		number = countryCode + rest
	}
	if len(number) < minWhatsAppDigits || len(number) > maxWhatsAppDigits {
		return ""
	}
	return number
}
