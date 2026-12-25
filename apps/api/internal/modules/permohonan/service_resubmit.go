package permohonan

// The resubmit rules of a rejected request (plan T46; README BR9, AC8, AB10, AB16). The parent is looked up inside the
// rows of the requester first. A parent of another employee and an unknown id give the same RESUBMIT_INVALID, so no
// history leaks. Only an own parent is checked for the chain (RESUBMIT_LIMIT) and for status, kind, and sub-kind.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
)

// checkResubmitParent reads the parent and applies the BR9 rules. It runs inside the submit transaction, under the
// employee lock, so two resubmits of one parent run in turn. The unique index on previous_request_id is the last guard.
func checkResubmitParent(ctx context.Context, q *store.Queries, f formInput) error {
	if f.PreviousRequestID == "" {
		return nil
	}
	// One query by id and employee: a header of another employee is never read (BR9, S05).
	parent, err := q.GetOwnRequest(ctx, store.GetOwnRequestParams{ID: f.PreviousRequestID, EmployeeID: f.EmployeeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return domainError(CodeResubmitInvalid, "Pengajuan sebelumnya tidak dapat diajukan ulang")
	}
	if err != nil {
		return fmt.Errorf("permohonan: read resubmit parent: %w", err)
	}
	sub, err := parentSubKey(ctx, q, parent)
	if err != nil {
		return err
	}
	return checkResubmit(parent, sub, f)
}

// checkResubmit is the rule table. The foreign parent check stays as a second guard: the lookup above never returns one (AC8).
func checkResubmit(parent store.PermohonanRequest, parentSub string, f formInput) error {
	if parent.EmployeeID != f.EmployeeID {
		return domainError(CodeResubmitInvalid, "Pengajuan sebelumnya tidak dapat diajukan ulang")
	}
	if parent.PreviousRequestID.Valid {
		return domainError(CodeResubmitLimit, "Pengajuan ini sudah pernah diajukan ulang satu kali")
	}
	if parent.Status != store.PermohonanStatusREJECTED || parent.Kind != f.Kind || parentSub != formSubKey(f) {
		return domainError(CodeResubmitInvalid, "Pengajuan sebelumnya tidak dapat diajukan ulang")
	}
	return nil
}

// formSubKey is the type of a time off and the kind of an attendance request. A day change has none.
func formSubKey(f formInput) string {
	switch f.Kind {
	case store.PermohonanKindTIMEOFF:
		return f.LeaveTypeID
	case store.PermohonanKindATTENDANCE:
		return string(f.AttendanceKind)
	default:
		return ""
	}
}

// parentSubKey reads the sub-key from the detail row of the parent.
func parentSubKey(ctx context.Context, q *store.Queries, parent store.PermohonanRequest) (string, error) {
	switch parent.Kind {
	case store.PermohonanKindTIMEOFF:
		d, err := q.GetTimeOff(ctx, parent.ID)
		if err != nil {
			return "", fmt.Errorf("permohonan: read parent time off: %w", err)
		}
		return d.LeaveTypeID, nil
	case store.PermohonanKindATTENDANCE:
		d, err := q.GetAttendance(ctx, parent.ID)
		if err != nil {
			return "", fmt.Errorf("permohonan: read parent attendance: %w", err)
		}
		return string(d.AttendanceKind), nil
	default:
		return "", nil
	}
}
