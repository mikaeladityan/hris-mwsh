package clean

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// rateKey reads a declared key a second time, as another file of the module would.
var rateKey = settings.NewKey("test.rate")

// Use reads both declared keys.
func Use() []settings.Key {
	return []settings.Key{KeyMaxItems, rateKey}
}
