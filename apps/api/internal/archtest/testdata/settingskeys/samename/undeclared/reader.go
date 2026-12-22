// Package undeclared is a fixture for the settings key rule: it reuses the variable name key of another
// package, but no catalog of this package declares its key.
package undeclared

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

var key = settings.NewKey("test.undeclared")

// Use reads a key that no catalog declares.
func Use() settings.Key { return key }
