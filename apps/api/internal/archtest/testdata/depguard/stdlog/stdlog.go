// Package stdlog is a lint fixture. The standard log package is banned: logs use log/slog.
package stdlog

import "log"

// Hello writes through the banned package.
func Hello() {
	log.Println("hello")
}
