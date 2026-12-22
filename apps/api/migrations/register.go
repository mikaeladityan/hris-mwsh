package migrations

import "github.com/pressly/goose/v3"

// The Go migrations are registered in this one place, in the goose global registry. A goose provider uses the
// registry by default, so every runner that imports this package sees them. No runner passes its own list, and
// none may use WithDisableGlobalRegistry (plan T37, ARC risk of 2026-12-23). The name carries the version,
// because the call does not come from the migration file.
func init() {
	goose.AddNamedMigrationNoTxContext("00014_username_backfill.go", upUsernameBackfill, downUsernameBackfill)
}
