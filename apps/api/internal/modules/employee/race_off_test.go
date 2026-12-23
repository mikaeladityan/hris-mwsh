//go:build !race

package employee_test

// raceEnabled is false without the race detector: the T10 measurement checks its time limits.
const raceEnabled = false
