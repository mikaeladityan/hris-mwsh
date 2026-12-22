// Package alias is a fixture for the settings key rule: the files import platform/settings under another name.
package alias

import platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// KeyDeclared is declared through a variable, under the alias.
var KeyDeclared = platformsettings.NewKey("test.alias_declared")

// Catalog declares one key only.
func Catalog() []platformsettings.Parameter {
	return []platformsettings.Parameter{
		{Key: KeyDeclared, OwnerModule: "test"},
		{Key: platformsettings.NewKey("test.alias_inline"), OwnerModule: "test"},
	}
}
