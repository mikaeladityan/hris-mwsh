package auth

import "regexp"

// passwordRules are the four character rules of PasswordSchema (@hris/shared, user.schema.ts). The
// OpenAPI schema states them in a description only: its regular-expression engine has no lookahead,
// so the request validator checks the length and this list checks the classes.
var passwordRules = []struct {
	pattern *regexp.Regexp
	message string
}{
	{regexp.MustCompile(`[A-Z]`), "Password harus memiliki setidaknya satu huruf besar"},
	{regexp.MustCompile(`[a-z]`), "Password harus memiliki setidaknya satu huruf kecil"},
	{regexp.MustCompile(`[0-9]`), "Password harus memiliki setidaknya satu angka"},
	{regexp.MustCompile(`[^A-Za-z0-9]`), "Password harus memiliki setidaknya satu karakter spesial"},
}

// PasswordRuleViolations returns the message of each character rule that password breaks, in rule
// order. It returns nil when the password passes. A handler maps each message to one validation
// issue, as zod did with one regular expression per rule.
func PasswordRuleViolations(password string) []string {
	var out []string
	for _, rule := range passwordRules {
		if !rule.pattern.MatchString(password) {
			out = append(out, rule.message)
		}
	}
	return out
}
