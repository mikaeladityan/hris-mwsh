package alias

import platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// Read uses a key that the catalog lacks. BR35 forbids it, whatever the import name is.
func Read() platformsettings.Key {
	return platformsettings.NewKey("test.alias_missing")
}
