// Package logging builds the process logger on log/slog with JSON output (ADR 0031 §9).
// A caller never logs a token, a password, or a cookie.
package logging

import (
	"io"
	"log/slog"
	"strings"
)

// New returns a JSON logger that writes to w at the named level. An unknown level means info.
func New(w io.Writer, level string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: parseLevel(level)}))
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
