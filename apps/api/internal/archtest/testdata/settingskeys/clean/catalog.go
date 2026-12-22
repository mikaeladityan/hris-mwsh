// Package clean is a fixture for the settings key rule: every key that the code reads is declared.
package clean

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// KeyMaxItems is declared below through an identifier.
var KeyMaxItems = settings.NewKey("test.max_items")

// Catalog declares two keys: one through an identifier and one inline.
func Catalog() []settings.Parameter {
	return []settings.Parameter{
		{Key: KeyMaxItems, OwnerModule: "test"},
		{Key: settings.NewKey("test.rate"), OwnerModule: "test"},
	}
}
