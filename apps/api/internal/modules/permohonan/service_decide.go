package permohonan

// The decision of the current step (plan T45; docs/modules/permohonan/flow.md → Main flow, Lock order; api.md → Decision
// key rules). One db.InTx holds, in this order:
//
//  1. the command-key lock (7_312_005), before any read of the request;
//  2. the company access check of the caller (404 when the request is out of scope, AC31);
//  3. GetCommand: a hit replays the stored result and ends here (AC29);
//  4. the header lock of a PENDING request (BR24), the step precondition, and the approver and creator checks;
//  5. DecideCurrentStep, then ActivateStep of the next step, or the applier once on the last approval, or the release of
//     the claims and the hold on a rejection;
//  6. the notices and the activity line, and InsertCommand as the last write (S02, S11).
//
// The attachment re-check of an approval (BR13, plan T86, service_chain.go) runs between step 4 and step 5. It takes the
// employee lock (7_312_003) after the header lock.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	// scopeDecision is the "scope" column of permohonan_commands for a decision.
	scopeDecision = "DECISION"
	maxNoteLength = 500
)

// requestApplier runs the effect of an approved request in the transaction of the approval (flow.md → Applier per
// kind, BR8). The implementation of plan T46 chooses by kind. A failure rolls the whole decision back.
type requestApplier interface {
	Apply(ctx context.Context, tx dbtx, header store.PermohonanRequest, actorAccountID string) error
}

// decideInput is a decision after the handler read it. The handler takes the caller from the token and the step order
// and the key from the body. The step order is a precondition only: the server takes the step from the database (S10).
type decideInput struct {
	User           auth.User
	RequestID      string
	StepOrder      int
	Decision       approval.Decision
	Note           string
	IdempotencyKey string
}

// decidedRequest is the result of a decision. Replayed is true when the command was stored before.
type decidedRequest struct {
	Request  store.PermohonanRequest `json:"request"`
	Steps    []store.PermohonanStep  `json:"steps"`
	Replayed bool                    `json:"-"`
}

// Decide approves or rejects the current step. The same key, target, and body return the first result (200). The same
// key with another decision, step, note, or target is 409 IDEMPOTENCY_CONFLICT (S11).
func (s *service) Decide(ctx context.Context, in decideInput) (decidedRequest, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" || len(key) > maxCreateKeyLength {
		return decidedRequest{}, errValidation("IDEMPOTENCY_KEY", "Kunci permintaan wajib diisi dan paling panjang 64 karakter", "idempotency_key")
	}
	if in.User.ID == "" || in.RequestID == "" {
		return decidedRequest{}, errors.New("permohonan: decide without a caller or a request")
	}
	if in.Decision != approval.DecisionApprove && in.Decision != approval.DecisionReject {
		return decidedRequest{}, errValidation("DECISION", "Keputusan harus APPROVE atau REJECT", "decision")
	}
	if in.StepOrder < 1 {
		return decidedRequest{}, errValidation("STEP_ORDER", "Urutan langkah tidak valid", "step_order")
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > maxNoteLength {
		return decidedRequest{}, errValidation("NOTE", "Catatan paling panjang 500 karakter", "note")
	}
	in.IdempotencyKey = key

	hash := decisionHash(in.RequestID, in.Decision, in.StepOrder, in.Note)
	var out decidedRequest
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = s.decideTx(ctx, tx, in, hash)
		return err
	})
	if err != nil {
		return decidedRequest{}, err
	}
	return out, nil
}

// decisionHash covers the scope, the target, and the canonical body (data.md → permohonan_commands), so the same key
// on another target or with another body never matches (AC29).
func decisionHash(requestID string, decision approval.Decision, stepOrder int, note string) string {
	raw, err := json.Marshal([]any{scopeDecision, requestID, string(decision), stepOrder, note})
	if err != nil {
		panic("permohonan: decision hash: " + err.Error())
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// commandKey is the text of the advisory lock: the account, the operation, and the key (flow.md lock order, rule 0).
func commandKey(accountID, scope, key string) string {
	return accountID + "|" + scope + "|" + key
}

func (s *service) decideTx(ctx context.Context, tx pgx.Tx, in decideInput, hash string) (decidedRequest, error) {
	q := store.New(tx)
	if err := q.LockCommandKey(ctx, commandKey(in.User.ID, scopeDecision, in.IdempotencyKey)); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: lock command key: %w", err)
	}

	// The company access list is read now, never taken from the step (flow.md rule 6). A request out of scope is 404.
	target, err := q.GetRequest(ctx, in.RequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return decidedRequest{}, domainError(CodeNotFound, "Pengajuan tidak ditemukan")
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read request: %w", err)
	}
	scope, err := rbac.CompanyScope(ctx, tx, in.User)
	if err != nil {
		return decidedRequest{}, err
	}
	if !scope.Allows(target.CompanyID) {
		return decidedRequest{}, domainError(CodeNotFound, "Pengajuan tidak ditemukan")
	}

	// A stored command replays, also after the request left PENDING (AC29).
	prior, err := q.GetCommand(ctx, store.GetCommandParams{AccountID: in.User.ID, Scope: scopeDecision, IdempotencyKey: in.IdempotencyKey})
	switch {
	case err == nil:
		return replayDecision(prior, in.RequestID, hash)
	case !errors.Is(err, pgx.ErrNoRows):
		return decidedRequest{}, fmt.Errorf("permohonan: read command: %w", err)
	}

	header, err := q.LockPendingRequest(ctx, in.RequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return decidedRequest{}, httpx.Conflict("Pengajuan sudah tidak menunggu persetujuan", CodeConflict, nil)
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: lock request: %w", err)
	}
	steps, err := q.ListSteps(ctx, header.ID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: list steps: %w", err)
	}
	current, err := currentStep(header, steps, in.StepOrder)
	if err != nil {
		return decidedRequest{}, err
	}
	requester, err := q.GetEmployeeAccount(ctx, header.EmployeeID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read requester account: %w", err)
	}
	if err := s.authorizeStep(ctx, q, in.User, header, current, requester.AccountID.String); err != nil {
		return decidedRequest{}, err
	}

	// BR13: an approval re-checks the attachment rule under the employee lock (plan T86). A rejection needs no file.
	if in.Decision == approval.DecisionApprove {
		if err := s.recheckAttachment(ctx, tx, q, header); err != nil {
			return decidedRequest{}, err
		}
	}

	plan, err := planDecision(steps, in.StepOrder, in.Decision)
	if errors.Is(err, approval.ErrStepNotWaiting) || errors.Is(err, approval.ErrNotCurrent) || errors.Is(err, approval.ErrUnknownStep) {
		return decidedRequest{}, domainError(CodeStaleStep, "Langkah ini sudah bukan langkah yang menunggu keputusan")
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: advance steps: %w", err)
	}

	_, err = q.DecideCurrentStep(ctx, store.DecideCurrentStepParams{
		Status:             stepStatusOf(in.Decision),
		DecidedByAccountID: db.TextOrNull(in.User.ID),
		StepOrder:          pgtype.Int4{Int32: int32(in.StepOrder), Valid: true}, //nolint:gosec // a step order is at most 11
		Note:               db.TextOrNull(in.Note),
		RequestID:          header.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The header lock holds, so this is a stale step that the checks above did not see. Fail closed.
		return decidedRequest{}, domainError(CodeStaleStep, "Langkah ini sudah bukan langkah yang menunggu keputusan")
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: decide step: %w", err)
	}

	excluded := []string{header.CreatedByAccountID, requester.AccountID.String}
	switch plan.Outcome {
	case approval.OutcomePending:
		err = s.openNextStep(ctx, tx, header, plan.NextOrder, requester.FullName, excluded)
	case approval.OutcomeApproved:
		err = s.approveFinal(ctx, tx, header, in.User.ID, requester)
	default:
		err = s.rejectRequest(ctx, tx, header, requester)
	}
	if err != nil {
		return decidedRequest{}, err
	}

	if err := s.Activity.LogTx(ctx, tx, activity.Update, decideDescription(header, requester.FullName, in.Decision)); err != nil {
		return decidedRequest{}, err
	}
	return s.storeDecision(ctx, q, in, hash)
}

// replayDecision returns the stored result of a command. Another target or another body on the key is 409 (S11).
func replayDecision(prior store.PermohonanCommand, requestID, hash string) (decidedRequest, error) {
	if prior.RequestID != requestID || prior.RequestHash != hash {
		return decidedRequest{}, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk keputusan lain")
	}
	var out decidedRequest
	if err := json.Unmarshal(prior.ResponseSnapshot, &out); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read stored decision: %w", err)
	}
	out.Replayed = true
	return out, nil
}

// currentStep finds the step that the caller saw. The submitted order is a precondition: any other value is 409
// STALE_STEP and nothing changes (api.md).
func currentStep(header store.PermohonanRequest, steps []store.PermohonanStep, order int) (store.PermohonanStep, error) {
	stale := domainError(CodeStaleStep, "Langkah ini sudah bukan langkah yang menunggu keputusan")
	if !header.CurrentStepOrder.Valid || int(header.CurrentStepOrder.Int32) != order {
		return store.PermohonanStep{}, stale
	}
	for _, step := range steps {
		if int(step.StepOrder) == order {
			return step, nil
		}
	}
	return store.PermohonanStep{}, stale
}

// authorizeStep checks who decides (BR3, BR5). Neither the requester nor the creator decides, for both step kinds. An
// ATASAN step belongs to the stored employee and needs the queue key; a key step belongs to the holders of its key.
// The company access list was checked before (404). A wrong caller is 403.
func (s *service) authorizeStep(ctx context.Context, q *store.Queries, user auth.User, header store.PermohonanRequest, step store.PermohonanStep, requesterAccount string) error {
	if user.ID == requesterAccount || user.ID == header.CreatedByAccountID {
		return httpx.Forbidden("Anda tidak dapat memutuskan pengajuan yang Anda ajukan atau yang diajukan untuk Anda", "")
	}
	planned := approval.PlannedStep{
		ApproverKind: approval.KindPermission, ApproverPermission: step.ApproverPermission.String,
		ApproverEmployeeID: step.ResolvedApproverEmployeeID.String, Status: approval.StepWaiting,
	}
	holdsKey := rbac.HasPerm(user, step.ApproverPermission.String)
	callerEmployee := ""
	if step.ApproverKind == store.PermohonanApproverKindATASAN {
		planned.ApproverKind = approval.KindAtasan
		// The queue key opens the Atasan step; the stored employee decides it (CanDecide ignores the key for this kind).
		if !rbac.HasPerm(user, rbac.PermohonanApprove) {
			return httpx.Forbidden("Anda tidak berhak memutuskan langkah ini", "")
		}
		id, err := q.GetEmployeeIDByAccount(ctx, db.TextOrNull(user.ID))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("permohonan: read caller employee: %w", err)
		}
		callerEmployee = id
	}
	if !approval.CanDecide(planned, callerEmployee, holdsKey) {
		return httpx.Forbidden("Anda tidak berhak memutuskan langkah ini", "")
	}
	return nil
}

// planDecision states the rule of the step advance with the pure approval.Advance (A09). The maker check is left to
// authorizeStep, which also covers the creator.
func planDecision(steps []store.PermohonanStep, order int, decision approval.Decision) (approval.Result, error) {
	states := make([]approval.StepState, len(steps))
	for i, st := range steps {
		states[i] = approval.StepState{Order: int(st.StepOrder), Status: approval.StepStatus(st.Status)}
	}
	return approval.Advance(approval.Input{Steps: states, Order: order, Decision: decision})
}

// statusAfter is the request status that an outcome gives.
func statusAfter(outcome approval.Outcome) store.PermohonanStatus {
	switch outcome {
	case approval.OutcomeApproved:
		return store.PermohonanStatusAPPROVED
	case approval.OutcomeRejected:
		return store.PermohonanStatusREJECTED
	default:
		return store.PermohonanStatusPENDING
	}
}
