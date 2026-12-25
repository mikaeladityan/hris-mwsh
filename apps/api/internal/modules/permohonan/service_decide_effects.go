package permohonan

// The effects of a decision (plan T45): the next step, the last approval, a rejection, the notices, and the stored
// command. Each function runs in the transaction of the decision and takes the header lock before it (BR24).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

func stepStatusOf(decision approval.Decision) store.PermohonanStepStatus {
	if decision == approval.DecisionApprove {
		return store.PermohonanStepStatusAPPROVED
	}
	return store.PermohonanStepStatusREJECTED
}

// stepLimitHours is the time limit of the step order in the pinned workflow version (BR21). The HR fallback step is
// not in the version: it takes the limit of the last step, as PlanSteps does at submit. No rows give 0.
func stepLimitHours(rows []store.ListWorkflowStepLimitsRow, order int) int {
	if len(rows) == 0 {
		return 0
	}
	for _, r := range rows {
		if int(r.StepOrder) == order {
			return int(r.TimeLimitHours)
		}
	}
	return int(rows[len(rows)-1].TimeLimitHours)
}

// openNextStep makes the next WAITING step current: the header moves, the step gets "activated_at" and "due_at", and
// its approver gets one notice (AC2). The next approver is never the requester or the creator (BR5).
func (s *service) openNextStep(ctx context.Context, tx dbtx, header store.PermohonanRequest, next int, requesterName string, excluded []string) error {
	q := store.New(tx)
	if _, err := q.SetCurrentStepOrder(ctx, store.SetCurrentStepOrderParams{
		ID: header.ID, CurrentStepOrder: pgtype.Int4{Int32: int32(next), Valid: true}, //nolint:gosec // a step order is at most 11
	}); err != nil {
		return fmt.Errorf("permohonan: move current step: %w", err)
	}
	limits, err := q.ListWorkflowStepLimits(ctx, header.WorkflowVersionID)
	if err != nil {
		return fmt.Errorf("permohonan: read step limits: %w", err)
	}
	// One moment for both columns, so the gap is the workflow limit (BR21, tobp2-r1-r1-s11-F1).
	now := s.Now().UTC()
	due := now.Add(time.Duration(stepLimitHours(limits, next)) * time.Hour)
	opened, err := q.ActivateStep(ctx, store.ActivateStepParams{
		RequestID: header.ID, StepOrder: int32(next), //nolint:gosec // a step order is at most 11
		Moment: pgtype.Timestamptz{Time: now, Valid: true}, DueAt: pgtype.Timestamptz{Time: due, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("permohonan: activate step %d: %w", next, err)
	}
	planned := approval.PlannedStep{
		Order: next, ApproverKind: approval.KindPermission, ApproverPermission: opened.ApproverPermission.String,
		ApproverEmployeeID: opened.ResolvedApproverEmployeeID.String,
	}
	if opened.ApproverKind == store.PermohonanApproverKindATASAN {
		planned.ApproverKind = approval.KindAtasan
	}
	return s.notifyFirstApprover(ctx, tx, header, planned, requesterName, excluded)
}

// approveFinal ends the request as APPROVED and runs the applier of the kind once (BR8). The applier is the only
// ledger or schedule call of an approval. A missing applier fails closed, so no request is approved without its effect.
// The requester gets one notice.
func (s *service) approveFinal(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string, requester store.GetEmployeeAccountRow) error {
	q := store.New(tx)
	if _, err := q.FinishRequest(ctx, store.FinishRequestParams{ID: header.ID, Status: store.PermohonanStatusAPPROVED}); err != nil {
		return wrapFinish(err)
	}
	finished, err := q.GetRequest(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: read approved request: %w", err)
	}
	if s.Applier == nil {
		return errors.New("permohonan: no applier is wired for an approval")
	}
	if err := s.Applier.Apply(ctx, tx, finished, actorAccountID); err != nil {
		var app *httpx.AppError
		if errors.As(err, &app) {
			return app
		}
		return fmt.Errorf("permohonan: apply request: %w", err)
	}
	return s.notifyRequester(ctx, tx, header, requester, "disetujui")
}

// rejectRequest ends the request as REJECTED. It closes the later WAITING steps, releases the claims, and releases the
// hold of a deducting TIME_OFF (flow.md → balance effect). The requester gets one notice.
func (s *service) rejectRequest(ctx context.Context, tx dbtx, header store.PermohonanRequest, requester store.GetEmployeeAccountRow) error {
	q := store.New(tx)
	// The CHECK of the step table allows SKIPPED for an ATASAN step only, so every later step closes as CANCELLED.
	if _, err := q.CloseWaitingSteps(ctx, store.CloseWaitingStepsParams{RequestID: header.ID, Status: store.PermohonanStepStatusCANCELLED}); err != nil {
		return fmt.Errorf("permohonan: close later steps: %w", err)
	}
	if _, err := q.ReleaseDayClaims(ctx, header.ID); err != nil {
		return fmt.Errorf("permohonan: release claims: %w", err)
	}
	if err := s.releaseHold(ctx, tx, header); err != nil {
		return err
	}
	if _, err := q.FinishRequest(ctx, store.FinishRequestParams{ID: header.ID, Status: store.PermohonanStatusREJECTED}); err != nil {
		return wrapFinish(err)
	}
	return s.notifyRequester(ctx, tx, header, requester, "ditolak")
}

func wrapFinish(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		// The header lock holds, so a request that is no longer PENDING here is a broken invariant.
		return httpx.Conflict("Pengajuan sudah tidak menunggu persetujuan", CodeConflict, nil)
	}
	return fmt.Errorf("permohonan: finish request: %w", err)
}

// releaseHold gives the held units back. A kind with no hold, and a type that deducts nothing, make no call.
func (s *service) releaseHold(ctx context.Context, tx dbtx, header store.PermohonanRequest) error {
	if header.Kind != store.PermohonanKindTIMEOFF {
		return nil
	}
	detail, err := store.New(tx).GetTimeOff(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: read time off detail: %w", err)
	}
	var snap typeSnapshot
	if err := json.Unmarshal(detail.TypeSnapshot, &snap); err != nil {
		return fmt.Errorf("permohonan: read type snapshot: %w", err)
	}
	if timeoffports.Deducts(snap.Deducts) == timeoffports.DeductsNone {
		return nil
	}
	_, err = s.Ledger.Release(ctx, tx, header.ID)
	var app *httpx.AppError
	if errors.As(err, &app) {
		return app
	}
	if err != nil {
		return fmt.Errorf("permohonan: release hold: %w", err)
	}
	return nil
}

// notifyRequester tells the requester about the end of the request. The notice is a row of the same transaction.
// A requester with no account (a cancelled employee) gets none.
func (s *service) notifyRequester(ctx context.Context, tx dbtx, header store.PermohonanRequest, requester store.GetEmployeeAccountRow, outcome string) error {
	if !requester.AccountID.Valid {
		return nil
	}
	return notify.Insert(ctx, tx, []string{requester.AccountID.String},
		"Pengajuan "+outcome,
		fmt.Sprintf("Pengajuan %s (%s) %s.", kindLabel(header.Kind), header.Reference, outcome),
		requesterLink(header.ID))
}

// requesterLink is the screen where the requester reads the own request (ui.md).
func requesterLink(requestID string) string { return "/me/permohonan/" + requestID }

// decideDescription is the activity line of a decision.
func decideDescription(header store.PermohonanRequest, requesterName string, decision approval.Decision) string {
	verb := "Menyetujui"
	if decision == approval.DecisionReject {
		verb = "Menolak"
	}
	return fmt.Sprintf("%s %s %s untuk %s", verb, kindLabel(header.Kind), header.Reference, requesterName)
}

// storeDecision reads the result, stores it as the command, and returns it. InsertCommand is the last write of the
// transaction, so a replay finds the committed result and nothing else (S11).
func (s *service) storeDecision(ctx context.Context, q *store.Queries, in decideInput, hash string) (decidedRequest, error) {
	header, err := q.GetRequest(ctx, in.RequestID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read decided request: %w", err)
	}
	steps, err := q.ListSteps(ctx, in.RequestID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: list steps: %w", err)
	}
	out := decidedRequest{Request: header, Steps: steps}
	snapshot, err := json.Marshal(out)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: store decision snapshot: %w", err)
	}
	if _, err := q.InsertCommand(ctx, store.InsertCommandParams{
		AccountID: in.User.ID, Scope: scopeDecision, IdempotencyKey: in.IdempotencyKey,
		RequestID: in.RequestID, RequestHash: hash, ResponseSnapshot: snapshot,
	}); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: store command: %w", err)
	}
	return out, nil
}
