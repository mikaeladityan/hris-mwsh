package overtime

import (
	"bytes"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
)

// Pure rules of the order lifecycle (plan T56). No database.

func step(order int32, status, kind, employee, key string) store.OvertimeOrderStep {
	return store.OvertimeOrderStep{
		StepOrder: order, Status: status, ApproverKind: kind,
		ApproverEmployeeID: pgText(employee), PermissionKey: pgText(key),
	}
}

// The stored PENDING step is the current step. The pure advance names it WAITING, like the steps that come later.
func TestStepStatesMapPendingToWaiting(t *testing.T) {
	got := stepStates([]store.OvertimeOrderStep{
		step(1, "SKIPPED", "ATASAN", "", ""),
		step(2, "PENDING", "PERMISSION", "", "k"),
		step(3, "WAITING", "PERMISSION", "", "k2"),
	})
	want := []approval.StepState{
		{Order: 1, Status: approval.StepSkipped}, {Order: 2, Status: approval.StepWaiting}, {Order: 3, Status: approval.StepWaiting},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("state %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// AC5, S05: an ATASAN step belongs to its stored employee. A key never opens it. A PERMISSION step needs its own key.
func TestMayDecideStep(t *testing.T) {
	atasan := step(1, "PENDING", "ATASAN", "emp-dimas", "")
	hr := step(2, "PENDING", "PERMISSION", "", "overtime:hr-step:approve")
	waiting := step(3, "WAITING", "PERMISSION", "", "overtime:hr-step:approve")
	queueKey := []string{"overtime:order:approve"}
	hrKey := []string{"overtime:hr-step:approve"}

	cases := []struct {
		name     string
		step     store.OvertimeOrderStep
		employee string
		perms    []string
		want     bool
	}{
		{"stored Atasan", atasan, "emp-dimas", nil, true},
		{"other employee with every key", atasan, "emp-other", append(queueKey, hrKey...), false},
		{"queue key does not open the HR step", hr, "emp-dimas", queueKey, false},
		{"HR key opens the HR step", hr, "emp-sinta", hrKey, true},
		{"a step that waits is not decidable", waiting, "emp-sinta", hrKey, false},
	}
	for _, c := range cases {
		if got := mayDecideStep(c.step, c.employee, c.perms); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCallerInScope(t *testing.T) {
	all := approvalinbox.Caller{AllCompanies: true}
	listed := approvalinbox.Caller{CompanyIDs: []string{"x"}}
	if !callerInScope(all, "y") || !callerInScope(listed, "x") || callerInScope(listed, "y") || callerInScope(approvalinbox.Caller{}, "x") {
		t.Fatal("scope check is wrong")
	}
}

// S11: the hash binds the operation, the target, and every body part. A part moved to another place gives another hash.
func TestCommandHash(t *testing.T) {
	a := commandHash(OperationDecision, "o1", "true", "ok", "1")
	if !bytes.Equal(a, commandHash(OperationDecision, "o1", "true", "ok", "1")) {
		t.Fatal("same input, other hash")
	}
	for name, b := range map[string][]byte{
		"operation": commandHash(OperationCancel, "o1", "true", "ok", "1"),
		"target":    commandHash(OperationDecision, "o2", "true", "ok", "1"),
		"body":      commandHash(OperationDecision, "o1", "false", "ok", "1"),
		"shifted":   commandHash(OperationDecision, "o1", "true", "ok1", ""),
		// tobo-r1-s28-F1: each of the two parts alone changes the hash (the decision body is approve, note, step_order).
		"note only":       commandHash(OperationDecision, "o1", "true", "other", "1"),
		"step_order only": commandHash(OperationDecision, "o1", "true", "ok", "2"),
	} {
		if bytes.Equal(a, b) {
			t.Errorf("%s: hash is equal", name)
		}
	}
	if len(a) > 64 { // overtime_commands_request_hash_length_check
		t.Fatalf("hash is %d bytes", len(a))
	}
}

// A2, BR14: one predicate for the cancel service and for can_cancel of the detail.
func TestCanCancel(t *testing.T) {
	now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	order := func(status string, start time.Time) store.OvertimeOrder {
		return store.OvertimeOrder{
			Status: status, CreatedByAccountID: "creator",
			WindowStart: pgtype.Timestamptz{Time: start, Valid: true},
		}
	}
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	cases := []struct {
		name   string
		order  store.OvertimeOrder
		caller string
		key    bool
		actAs  bool
		want   bool
	}{
		{"pending", order("PENDING", future), "creator", true, false, true},
		{"approved", order("APPROVED", future), "creator", true, false, true},
		{"active", order("ACTIVE", future), "creator", true, false, true},
		{"other account", order("PENDING", future), "admin", true, false, false},
		{"key revoked", order("PENDING", future), "creator", false, false, false},
		{"act as", order("PENDING", future), "creator", true, true, false},
		{"started", order("ACTIVE", past), "creator", true, false, false},
		{"start is now", order("ACTIVE", now), "creator", true, false, false},
		{"cancelled", order("CANCELLED", future), "creator", true, false, false},
		{"rejected", order("REJECTED", future), "creator", true, false, false},
	}
	for _, c := range cases {
		if got := CanCancel(c.order, c.caller, c.key, c.actAs, now); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		// tobo-r1-s25-F2: the cancel service answers from the three parts. Their conjunction is can_cancel.
		parts := cancelIdentityOK(c.order, c.caller, c.key, c.actAs) && cancelStatusOK(c.order.Status) && windowNotStarted(c.order, now)
		if parts != c.want {
			t.Errorf("%s: the three parts give %v, want %v", c.name, parts, c.want)
		}
	}
}

// The time limit of the next step comes from the workflow version. The HR fallback step is not in it: it takes the limit
// of the last stored step, as PlanSteps copies it.
func TestLimitHoursOf(t *testing.T) {
	steps := []approval.Step{{Order: 1, TimeLimitHours: 12}, {Order: 2, TimeLimitHours: 48}}
	if limitHoursOf(steps, 1) != 12 || limitHoursOf(steps, 2) != 48 || limitHoursOf(steps, 3) != 48 {
		t.Fatal("limit lookup is wrong")
	}
	if limitHoursOf(nil, 1) != 0 {
		t.Fatal("no steps: no limit")
	}
}
