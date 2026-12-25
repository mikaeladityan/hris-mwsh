package overtime

import (
	"crypto/sha256"
	"slices"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
)

// Pure rules of the order lifecycle (plan T56). They read no database and no clock.

// The operations of overtime_commands that the lifecycle writes (overtime_commands_operation_check).
const (
	OperationDecision = "DECISION"
	OperationAccept   = "ACCEPT"
	OperationDecline  = "DECLINE"
	OperationCancel   = "CANCEL"
	// OperationHolidayWorkDecision is the command row of a holiday work decision (plan T88).
	OperationHolidayWorkDecision = "HOLIDAY_WORK_DECISION"
)

// Order and step status values that the lifecycle reads. They equal the CHECK lists of 00048_overtime.sql.
const (
	statusPending   = "PENDING"
	statusApproved  = "APPROVED"
	statusActive    = "ACTIVE"
	stepApprovedRow = "APPROVED"
	stepRejectedRow = "REJECTED"
)

// commandHash binds the operation, the target, and every part of the body (S11). Each part ends with a separator, so a
// part moved to the next place gives another hash. The result is 32 bytes (overtime_commands_request_hash_length_check).
func commandHash(operation, targetID string, parts ...string) []byte {
	var b strings.Builder
	for _, p := range append([]string{operation, targetID}, parts...) {
		b.WriteString(p)
		b.WriteByte(0x1f)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return sum[:]
}

// stepStates maps the stored steps to the pure advance. The stored PENDING step decides now. The advance names the step
// that decides, and the steps that come later, WAITING.
func stepStates(steps []store.OvertimeOrderStep) []approval.StepState {
	out := make([]approval.StepState, len(steps))
	for i, s := range steps {
		status := approval.StepStatus(s.Status)
		if s.Status == statusPending {
			status = approval.StepWaiting
		}
		out[i] = approval.StepState{Order: int(s.StepOrder), Status: status}
	}
	return out
}

// mayDecideStep reports whether the caller may decide the stored step by its kind (S05). An ATASAN step belongs to the
// stored employee only. A PERMISSION step belongs to the holders of its own key: the queue key does not open it.
func mayDecideStep(s store.OvertimeOrderStep, callerEmployeeID string, callerPermissions []string) bool {
	planned := approval.PlannedStep{
		Order: int(s.StepOrder), ApproverKind: approval.ApproverKind(s.ApproverKind),
		ApproverEmployeeID: s.ApproverEmployeeID.String, ApproverPermission: s.PermissionKey.String,
		Status: approval.StepSkipped,
	}
	if s.Status == statusPending {
		planned.Status = approval.StepWaiting
	}
	holds := s.PermissionKey.Valid && slices.Contains(callerPermissions, s.PermissionKey.String)
	return approval.CanDecide(planned, callerEmployeeID, holds)
}

// callerInScope applies the company access list of the queue caller to a company (BR15, ADR 0035).
func callerInScope(c approvalinbox.Caller, companyID string) bool {
	return c.AllCompanies || slices.Contains(c.CompanyIDs, companyID)
}

// involvedIn reports whether the caller is the approver or a key holder of any step of the order. A caller who is not gets
// the same 404 as a missing order (S05). A closed step counts: the replay and the 409 of a later call need it.
func involvedIn(steps []store.OvertimeOrderStep, c approvalinbox.Caller) bool {
	return slices.ContainsFunc(steps, func(s store.OvertimeOrderStep) bool {
		if s.ApproverEmployeeID.Valid && c.EmployeeID != "" && s.ApproverEmployeeID.String == c.EmployeeID {
			return true
		}
		return s.PermissionKey.Valid && slices.Contains(c.Permissions, s.PermissionKey.String)
	})
}

// CanCancel is the one predicate of the cancel service and of can_cancel in the order detail (BR14, amendment A2). The
// caller is the creator account, holds the effective overtime:order:create key, and does not act as another account. The
// status is PENDING, APPROVED, or ACTIVE and the window has not started.
func CanCancel(order store.OvertimeOrder, accountID string, holdsCreateKey, actAs bool, now time.Time) bool {
	return cancelIdentityOK(order, accountID, holdsCreateKey, actAs) && cancelStatusOK(order.Status) && windowNotStarted(order, now)
}

// cancelIdentityOK is the caller part of the cancel rule: the creator account, with the create key, not in act-as. The
// cancel service answers 403 when it fails (BR14, tobo-r1-s25-F2).
func cancelIdentityOK(order store.OvertimeOrder, accountID string, holdsCreateKey, actAs bool) bool {
	return !actAs && holdsCreateKey && accountID != "" && order.CreatedByAccountID == accountID
}

// cancelStatusOK is the status part of the cancel rule: a live order. The cancel service answers 409 when it fails.
func cancelStatusOK(status string) bool {
	return status == statusPending || status == statusApproved || status == statusActive
}

// windowNotStarted is the time part of every command of the lifecycle: the window start is still ahead.
func windowNotStarted(order store.OvertimeOrder, now time.Time) bool {
	return order.WindowStart.Time.After(now)
}

// limitHoursOf returns the time limit of the workflow step with the order. The HR fallback step is not in the stored
// version: it takes the limit of the last step, as PlanSteps copies it. No steps give 0.
func limitHoursOf(steps []approval.Step, order int) int {
	var last int
	for _, s := range steps {
		if s.Order == order {
			return s.TimeLimitHours
		}
		last = s.TimeLimitHours
	}
	return last
}
