package permohonan

// The attachment re-check at approval (plan T86, BR13, AC30, flow.md lock order rule 0a). A neighbouring sick day can be
// approved while this request waits, so the chain of consecutive days can reach the Settings number only after the submit.
// The check counts the approved days on both sides of the request, under the employee lock of permohonan (7_312_003)
// that the submit also takes, so two sick requests of one employee are approved one after the other. The number comes
// from the type snapshot of the request (BR12), never from the type in force now.

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
)

// recheckAttachment refuses an approval that needs a file the request does not have: 422 ATTACHMENT_REQUIRED, and the
// request stays PENDING because the decision transaction rolls back. A kind other than TIME_OFF and a type with no
// attachment rule take no lock and pass.
func (s *service) recheckAttachment(ctx context.Context, tx pgx.Tx, q *store.Queries, header store.PermohonanRequest) error {
	if header.Kind != store.PermohonanKindTIMEOFF {
		return nil
	}
	detail, err := q.GetTimeOff(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: read time off detail: %w", err)
	}
	var snap typeSnapshot
	if err := json.Unmarshal(detail.TypeSnapshot, &snap); err != nil {
		return fmt.Errorf("permohonan: read type snapshot: %w", err)
	}
	if !snap.AttachmentRequired && snap.AttachmentFromDay <= 0 {
		return nil
	}

	// Lock order: the command key and the header lock are held. The employee lock comes next, before the lock of leave
	// that the applier takes (flow.md rule 0a).
	if err := q.LockEmployeeRequests(ctx, header.EmployeeID); err != nil {
		return fmt.Errorf("permohonan: lock employee requests: %w", err)
	}
	files, err := q.ListAttachments(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: list attachments: %w", err)
	}
	if len(files) > 0 {
		return nil
	}
	claims, err := q.ListDayClaims(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: list day claims: %w", err)
	}
	dates := liveClaimDates(claims)
	if len(dates) == 0 {
		return nil
	}
	needed, err := s.attachmentNeededAtApproval(ctx, tx, s.reads(tx), snap, header.EmployeeID, detail.LeaveTypeID, dates)
	if err != nil {
		return err
	}
	if needed {
		return domainError(CodeAttachmentRequired, "Lampiran wajib diunggah untuk pengajuan ini")
	}
	return nil
}

// attachmentNeededAtApproval is true when the snapshot demands a file, or when the chain of consecutive days of the
// type around the request, with the approved days on both sides, reaches the number of the snapshot. dates are the
// live days of the request in date order.
func (s *service) attachmentNeededAtApproval(ctx context.Context, d dbtx, reads validationReads, snap typeSnapshot, employeeID, typeID string, dates []time.Time) (bool, error) {
	if snap.AttachmentRequired {
		return true, nil
	}
	if snap.AttachmentFromDay <= 0 || len(dates) == 0 {
		return false, nil
	}
	chain, err := s.consecutiveDays(ctx, d, reads, employeeID, typeID, dates, snap.AttachmentFromDay)
	if err != nil {
		return false, err
	}
	return chain >= snap.AttachmentFromDay, nil
}

// liveClaimDates is the list of distinct dates of the live claims, in date order (ListDayClaims sorts by date).
func liveClaimDates(claims []store.PermohonanDayClaim) []time.Time {
	var out []time.Time
	for _, c := range claims {
		if c.ReleasedAt.Valid || !c.WorkDate.Valid {
			continue
		}
		date := dateOnly(c.WorkDate.Time)
		if n := len(out); n > 0 && out[n-1].Equal(date) {
			continue
		}
		out = append(out, date)
	}
	return out
}
