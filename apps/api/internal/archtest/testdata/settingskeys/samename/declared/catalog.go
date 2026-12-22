// Package declared is a fixture for the settings key rule: it declares its key through a variable named key.
package declared

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

var key = settings.NewKey("test.declared")

// Catalog declares test.declared through the variable key.
func Catalog() []settings.Parameter {
	return []settings.Parameter{{Key: key, OwnerModule: "test"}}
}
