// Package dynamic is a fixture for the settings key rule: a key built from a variable cannot be checked.
package dynamic

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// Read builds a key from a variable. The rule needs a string literal.
func Read(name string) settings.Key {
	return settings.NewKey(name)
}
