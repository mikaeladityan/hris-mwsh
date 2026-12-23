// Package clean holds near misses that are no business value. The schedule archtest passes it.
package clean

import "strings"

type shiftDef struct {
	Start        string
	BreakMinutes int
}

const noBreak = 0

func near(minutes int, status string) (shiftDef, bool, string) {
	// A zero break, a break that comes from a parameter, text that is not a clock time or a severity.
	def := shiftDef{Start: "start", BreakMinutes: noBreak}
	def.BreakMinutes = minutes
	return def, strings.HasPrefix(status, "BLOCKED"), "10:5"
}
