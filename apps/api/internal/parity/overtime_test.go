package parity

import (
	"strings"
	"testing"
)

// W2 (plan T67, amendment 9b): overtime is the last module that internal/app mounts, so no prefix stays unmounted. The
// run time walks (401, permission key, guards) then cover every overtime operation that has a route.
func TestOvertimeParityRoutes(t *testing.T) {
	if len(timeOffUnmountedPrefixes) != 0 {
		t.Fatalf("timeOffUnmountedPrefixes = %v, want empty", timeOffUnmountedPrefixes)
	}
	// Amendment 9: every operation of the time off contract has a route, the two overtime queue items of permohonan included.
	if len(timeOffPendingOperations) != 0 {
		t.Fatalf("timeOffPendingOperations = %v, want empty", timeOffPendingOperations)
	}
	walked := 0
	for _, op := range operations(t) {
		if !strings.HasPrefix(op.Path, "/api/app/overtime/") {
			continue
		}
		if skipsRuntimeWalk(op) {
			t.Errorf("%s skips the run time walk, but overtime is mounted", op)
			continue
		}
		walked++
	}
	if walked == 0 {
		t.Fatal("no overtime operation is walked at run time")
	}
}
