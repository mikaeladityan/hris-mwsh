// Package unknown is a fixture for the settings key rule: a module reads a key that no catalog declares.
package unknown

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// Catalog declares one key only.
func Catalog() []settings.Parameter {
	return []settings.Parameter{
		{Key: settings.NewKey("test.max_items"), OwnerModule: "test"},
	}
}
