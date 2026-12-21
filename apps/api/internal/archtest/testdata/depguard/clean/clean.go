// Package clean is a lint fixture that breaks no rule.
package clean

import "log/slog"

// Hello logs through log/slog.
func Hello() {
	slog.Info("hello")
}
