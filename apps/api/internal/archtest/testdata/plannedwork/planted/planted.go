// Package planted holds the business literals that the schedule archtest must flag (AC29, BR20).
package planted

type shiftDef struct {
	Start        string
	BreakMinutes int
}

const defaultBreak = 60

func plant() (shiftDef, string, string, int) {
	breakAfter := 0
	breakAfter = 30
	return shiftDef{Start: "09:00", BreakMinutes: 45}, "22:00:00", "BLOCK", defaultBreak + breakAfter + len("WARN")
}
