package permohonan

// The escalation of a step past its time limit (plan T49; README BR21, AC21; flow.md → Jobs).
//
// Only the current WAITING step of a PENDING request has a due_at, so a decided, a closed, or a later step never
// matches. Each candidate runs in its own db.InTx, in this order:
//
//  1. the header lock of a PENDING request, skipping a header that is locked (BR24);
//  2. MarkStepEscalated: one conditional UPDATE that sets escalated_at. No row means that the step escalated, was
//     decided, or is no longer current, and the item ends with no notice (D12);
//  3. the notice to the holders of the escalation key of the step, in the same transaction.
//
// An escalation never decides the step and never changes the status of the request.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
)

// escalationTitle is the title of the notice. The texts are code defaults until a template key exists (see the open
// item in service_create_notify.go).
const escalationTitle = "Persetujuan melewati batas waktu"

// escalateRun escalates every current step past its due_at. One failed step does not stop the others. The run returns
// the joined errors, so River retries them.
func (s *service) escalateRun(ctx context.Context) (runResult, error) {
	var (
		res  runResult
		errs []error
	)
	now := s.Now().UTC()
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		rows, err := store.New(s.Pool).ListEscalatable(ctx, store.ListEscalatableParams{
			Now: pgtype.Timestamptz{Time: now, Valid: true}, AfterID: after, RowLimit: jobBatchSize,
		})
		if err != nil {
			return res, fmt.Errorf("permohonan: list escalatable steps: %w", err)
		}
		for _, row := range rows {
			done, err := s.escalateOne(ctx, row, now)
			switch {
			case err != nil:
				res.Failed++
				errs = append(errs, fmt.Errorf("step %s: %w", row.ID, err))
			case done:
				res.Done++
			default:
				res.Skipped++
			}
		}
		if len(rows) < jobBatchSize {
			break
		}
		after = rows[len(rows)-1].ID
	}
	return res, errors.Join(errs...)
}

// escalateOne escalates one step in its own transaction. done is false when the step is skipped.
func (s *service) escalateOne(ctx context.Context, row store.ListEscalatableRow, now time.Time) (bool, error) {
	done := false
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		done = false
		q := store.New(tx)
		header, err := q.LockPendingRequestSkipLocked(ctx, row.RequestID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("permohonan: lock request: %w", err)
		}
		step, err := q.MarkStepEscalated(ctx, store.MarkStepEscalatedParams{Now: pgtype.Timestamptz{Time: now, Valid: true}, ID: row.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("permohonan: mark step escalated: %w", err)
		}
		if err := s.notifyEscalation(ctx, tx, header, step); err != nil {
			return err
		}
		done = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return done, nil
}

// notifyEscalation tells the holders of the escalation key of the step. The key and the company scope are the ones of
// the first notice: the holders of the key inside the company of the request, without the requester and the creator
// (BR5). A step with no such holder gets no notice, and it stays escalated once.
func (s *service) notifyEscalation(ctx context.Context, tx dbtx, header store.PermohonanRequest, step store.PermohonanStep) error {
	q := store.New(tx)
	permission, err := q.GetStepEscalationPermission(ctx, store.GetStepEscalationPermissionParams{
		VersionID: header.WorkflowVersionID, StepOrder: step.StepOrder,
	})
	if err != nil {
		return fmt.Errorf("permohonan: read escalation key of step %d: %w", step.StepOrder, err)
	}
	requester, err := q.GetEmployeeAccount(ctx, header.EmployeeID)
	if err != nil {
		return fmt.Errorf("permohonan: read requester account: %w", err)
	}
	holders, err := approval.Holders(ctx, tx, permission, []string{header.CompanyID}, "")
	if err != nil {
		return err
	}
	excluded := []string{header.CreatedByAccountID}
	if requester.AccountID.Valid {
		excluded = append(excluded, requester.AccountID.String)
	}
	recipients := slices.DeleteFunc(holders, func(id string) bool { return slices.Contains(excluded, id) })
	if len(recipients) == 0 {
		return nil
	}
	return notify.Insert(ctx, tx, recipients, escalationTitle,
		fmt.Sprintf("Pengajuan %s (%s) dari %s belum diputuskan dan sudah melewati batas waktu. Buka pengajuan untuk memutuskan.",
			kindLabel(header.Kind), header.Reference, requester.FullName),
		approverLink(header.ID))
}
