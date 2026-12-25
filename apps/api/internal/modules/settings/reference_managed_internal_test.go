package settings

import (
	"net/http"
	"testing"
)

// The generic write routes refuse a kind that a module owns with 409 and the stable code MANAGED_BY_MODULE
// (settings delta-time-off §3, top1-s0-F5). The error has no database dependency, so this test runs without one.
func TestManagedKindErrorIsA409WithTheStableCode(t *testing.T) {
	err := managedKindError("leave_type")

	if err.Status != http.StatusConflict {
		t.Fatalf("status = %d, want 409", err.Status)
	}
	if err.Code != "MANAGED_BY_MODULE" {
		t.Fatalf("code = %q, want MANAGED_BY_MODULE", err.Code)
	}
	if err.Message == "" {
		t.Fatal("message is empty")
	}
}
