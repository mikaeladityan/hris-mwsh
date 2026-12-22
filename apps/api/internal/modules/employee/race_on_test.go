//go:build race

package employee_test

// raceEnabled is true when the test binary is built with the race detector. The detector slows the code by
// design, so a time limit of the T10 measurement cannot hold under it.
const raceEnabled = true
