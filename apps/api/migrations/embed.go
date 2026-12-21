// Package migrations embeds the goose SQL files, so cmd/migrate ships them in one binary (ADR 0031 §2).
package migrations

import "embed"

// FS holds every *.sql migration of the module.
//
//go:embed *.sql
var FS embed.FS
