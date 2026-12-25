package parity

import (
	"slices"
	"strings"
	"testing"
)

// W2 (plan T66, amendment 9b): permohonan is mounted, so its prefix is not on the unmounted list and the run time walks
// (401, permission key, guards) cover every permohonan operation except the two overtime inbox operations. Those two stay
// in timeOffPendingOperations until the approvalinbox integration task. A route that sets a status by itself (P-AB12) has
// no operation in the contract, so TestTheMuxHasNoRouteThatTheContractLacks fails for it.
func TestPermohonanParityRoutes(t *testing.T) {
	if slices.Contains(timeOffUnmountedPrefixes, "/api/app/permohonan/") {
		t.Fatal(`"/api/app/permohonan/" is still in timeOffUnmountedPrefixes`)
	}
	walked := 0
	for _, op := range operations(t) {
		if !strings.HasPrefix(op.Path, "/api/app/permohonan/") {
			continue
		}
		if skipsRuntimeWalk(op) {
			if !isTimeOffPending(op) || !strings.Contains(op.Path, "/inbox/overtime-orders/") {
				t.Errorf("%s skips the run time walk but is not a pending overtime inbox operation", op)
			}
			continue
		}
		walked++
	}
	if walked == 0 {
		t.Fatal("no permohonan operation is walked at run time")
	}
}
