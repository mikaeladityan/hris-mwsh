package permohonan

// The notice to the first approver and the activity line of a submit (plan T84; README BR21, BR22).
//
// Open item: BR21 says that the texts are Settings templates. The catalog of the Platform SHA holds no template key of
// permohonan (task T23 lists parameters only), so the texts below are code defaults. A later task moves them behind a
// template key without a change of the recipients or the timing.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// kindLabel is the Indonesian name of a kind in a notice and in the activity line.
func kindLabel(kind store.PermohonanKind) string {
	switch kind {
	case store.PermohonanKindTIMEOFF:
		return "cuti atau izin"
	case store.PermohonanKindDAYCHANGE:
		return "perubahan hari kerja"
	case store.PermohonanKindATTENDANCE:
		return "koreksi absensi"
	default:
		return "pengajuan"
	}
}

// approverLink is the screen where the approver reads the request (ui.md).
func approverLink(requestID string) string { return "/permohonan/persetujuan/" + requestID }

// notifyFirstApprover tells the approver of the current step. An ATASAN step names one employee. A key step names the
// holders of the key inside the company, without the requester and the creator (BR5). The notice is a row of the
// same transaction, so a rollback removes it, and a replay never reaches this code (AC2).
func (s *service) notifyFirstApprover(ctx context.Context, tx dbtx, header store.PermohonanRequest, current approval.PlannedStep, requesterName string, excludedAccounts []string) error {
	var recipients []string
	if current.ApproverKind == approval.KindAtasan {
		row, err := store.New(tx).GetEmployeeAccount(ctx, current.ApproverEmployeeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("permohonan: the Atasan %s has no employee row", current.ApproverEmployeeID)
		}
		if err != nil {
			return fmt.Errorf("permohonan: read Atasan account: %w", err)
		}
		if row.AccountID.Valid {
			// The notice names the requester, the kind, and the reference. The Atasan must hold permohonan:approve
			// and cover the company, as the key holders do: another Atasan cannot read the request (404) or has no
			// right to its detail, so the notice stays unsent (BR20, S05, tobp2-r1-r1-s28-F1, tobp2-r2-r2-s10-F1).
			holders, err := approval.Holders(ctx, tx, rbac.PermohonanApprove, []string{header.CompanyID}, "")
			if err != nil {
				return err
			}
			if slices.Contains(holders, row.AccountID.String) {
				recipients = []string{row.AccountID.String}
			}
		}
	} else {
		holders, err := approval.Holders(ctx, tx, current.ApproverPermission, []string{header.CompanyID}, "")
		if err != nil {
			return err
		}
		for _, id := range holders {
			if !slices.Contains(excludedAccounts, id) {
				recipients = append(recipients, id)
			}
		}
	}
	if len(recipients) == 0 {
		// A step with no holder stays WAITING and escalates by its time limit (flow.md rule 5).
		return nil
	}
	return notify.Insert(ctx, tx, recipients,
		"Pengajuan menunggu persetujuan",
		fmt.Sprintf("%s mengajukan %s (%s). Buka pengajuan untuk memutuskan.", requesterName, kindLabel(header.Kind), header.Reference),
		approverLink(header.ID))
}

// submitDescription is the activity line of a submit.
func submitDescription(header store.PermohonanRequest, requesterName string, onBehalf bool) string {
	text := fmt.Sprintf("Mengajukan %s %s untuk %s", kindLabel(header.Kind), header.Reference, requesterName)
	if onBehalf {
		text += " atas nama HR"
	}
	return text
}
