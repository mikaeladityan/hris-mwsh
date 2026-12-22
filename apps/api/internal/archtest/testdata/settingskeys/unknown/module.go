package unknown

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// Read uses a key that the catalog lacks. BR35 forbids it.
func Read() settings.Key {
	return settings.NewKey("test.unknown")
}
