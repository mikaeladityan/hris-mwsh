package permohonan

// The submit of a cancellation request (plan T47; flow.md → Cancellation; api.md → /me/requests/{id}/cancellations).
// A cancellation asks to give back future days of an own APPROVED TIME_OFF or DAY_CHANGE. It is a request of kind
// CANCELLATION that follows the workflow process of its target (BR17). One db.InTx holds, in this order:
//
//  1. the command-key lock (7_312_005);
//  2. the own-row check (404), then GetCommand: a hit replays the stored result (AC29);
//  3. the target header lock (LockApprovedTarget): a target that is not APPROVED is 409;
//  4. the chosen claims (422 DAY_PASSED, 409 for a released claim), the pinned workflow, the header, the steps, and the
//     chosen claims in permohonan_cancellation_days;
//  5. the notice to the first approver, the activity line, and InsertCommand as the last write.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// maxCancellationDays is the limit of the contract (RequestPermohonanCancellation.days).
const maxCancellationDays = 732

// cancellationInput is a cancellation after the handler read it. The handler takes the caller from the token.
type cancellationInput struct {
	User           auth.User
	TargetID       string
	Days           []cancellationDay
	Reason         string
	IdempotencyKey string
}

// SubmitCancellation files a cancellation request. The same key, target, and days return the first result (200). The
// same key with another target or another choice of dates is 409 IDEMPOTENCY_CONFLICT (S11).
func (s *service) SubmitCancellation(ctx context.Context, in cancellationInput) (decidedRequest, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" || len(key) > maxCreateKeyLength {
		return decidedRequest{}, errValidation("IDEMPOTENCY_KEY", "Kunci permintaan wajib diisi dan paling panjang 64 karakter", "idempotency_key")
	}
	if in.User.ID == "" || in.TargetID == "" {
		return decidedRequest{}, errors.New("permohonan: cancellation without a caller or a target")
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) > maxReasonRunes {
		return decidedRequest{}, errValidation("REASON", "Alasan paling panjang 1.000 karakter", "reason")
	}
	if len(in.Days) > maxCancellationDays {
		return decidedRequest{}, errValidation("DAYS", "Terlalu banyak tanggal", "days")
	}
	in.IdempotencyKey = key

	hash := cancellationHash(in.TargetID, in.Days, in.Reason)
	var out decidedRequest
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = s.submitCancellationTx(ctx, tx, in, hash)
		return err
	})
	if err != nil {
		return decidedRequest{}, err
	}
	return out, nil
}

// maxReasonRunes is the CHECK of permohonan_requests.reason.
const maxReasonRunes = 1000

func (s *service) submitCancellationTx(ctx context.Context, tx pgx.Tx, in cancellationInput, hash string) (decidedRequest, error) {
	q := store.New(tx)
	if err := q.LockCommandKey(ctx, commandKey(in.User.ID, scopeCancellation, in.IdempotencyKey)); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: lock command key: %w", err)
	}
	target, requester, err := readOwnRequest(ctx, q, in.User.ID, in.TargetID)
	if err != nil {
		return decidedRequest{}, err
	}
	if prior, found, err := findCommand(ctx, q, in.User.ID, scopeCancellation, in.IdempotencyKey); err != nil || found {
		if err != nil {
			return decidedRequest{}, err
		}
		return replayCommand(prior, in.TargetID, hash)
	}

	// The target header lock serializes two cancellations of one request, and a cancellation against a reject or an
	// expire of the target. A target that is not APPROVED is 409 (AC24).
	target, err = q.LockApprovedTarget(ctx, target.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return decidedRequest{}, domainError(CodeConflict, "Hanya pengajuan yang sudah disetujui yang dapat dibatalkan dengan permintaan pembatalan")
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: lock target: %w", err)
	}
	if target.Kind != store.PermohonanKindTIMEOFF && target.Kind != store.PermohonanKindDAYCHANGE {
		return decidedRequest{}, domainError(CodeConflict, "Jenis pengajuan ini tidak dapat dibatalkan dengan permintaan pembatalan")
	}

	claims, err := q.ListDayClaims(ctx, target.ID)
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: list day claims: %w", err)
	}
	today, err := s.localToday(ctx, tx, target.EmployeeID)
	if err != nil {
		return decidedRequest{}, err
	}
	chosen, err := chooseClaims(claims, in.Days, today)
	if err != nil {
		return decidedRequest{}, err
	}

	// The cancellation follows the process of its target (BR17), pinned at submit like any request (BR2).
	process, _ := processKey(target.Kind)
	wf, err := approval.EffectiveWorkflow(ctx, tx, process, &target.CompanyID, today)
	if errors.Is(err, approval.ErrNoWorkflow) {
		return decidedRequest{}, domainError(CodeNoWorkflow, "Alur persetujuan untuk jenis pengajuan ini belum diatur")
	}
	if err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: read workflow: %w", err)
	}
	checked := checkedRequest{Employee: employeeFacts{ID: target.EmployeeID, CompanyID: target.CompanyID, Active: true}, Today: today}
	plan, err := s.planSteps(ctx, tx, wf, checked, target.EmployeeID)
	if err != nil {
		return decidedRequest{}, err
	}
	current, ok := firstWaiting(plan)
	if !ok {
		return decidedRequest{}, errors.New("permohonan: the plan has no waiting step")
	}

	header, err := s.insertCancellationHeader(ctx, q, in, hash, target, wf.VersionID, current.Order, today)
	if err != nil {
		return decidedRequest{}, err
	}
	if err := insertSteps(ctx, q, header.ID, plan, current, s.Now()); err != nil {
		return decidedRequest{}, err
	}
	// One statement for the chosen claims, inside the target lock (D09, tobp2-r1-r1-s22-F1).
	claimIDs := make([]string, 0, len(chosen))
	for _, c := range chosen {
		claimIDs = append(claimIDs, c.ID)
	}
	if err := q.InsertCancellationDays(ctx, store.InsertCancellationDaysParams{RequestID: header.ID, TargetRequestID: target.ID, ClaimIds: claimIDs}); err != nil {
		return decidedRequest{}, fmt.Errorf("permohonan: insert cancellation days: %w", err)
	}

	if err := s.notifyFirstApprover(ctx, tx, header, current, requester.FullName, []string{in.User.ID, requester.AccountID.String}); err != nil {
		return decidedRequest{}, err
	}
	if err := s.Activity.LogTx(ctx, tx, activity.Create, fmt.Sprintf("Mengajukan pembatalan %s %s untuk %s", kindLabel(target.Kind), target.Reference, requester.FullName)); err != nil {
		return decidedRequest{}, err
	}
	return s.storeCommandResult(ctx, q, in.User.ID, scopeCancellation, in.IdempotencyKey, target.ID, hash, header.ID)
}

func (s *service) insertCancellationHeader(ctx context.Context, q *store.Queries, in cancellationInput, hash string, target store.PermohonanRequest, versionID string, currentStep int, today time.Time) (store.PermohonanRequest, error) {
	row, err := insertRequest(ctx, q, store.InsertRequestParams{
		EmployeeID: target.EmployeeID, CompanyID: target.CompanyID, Kind: store.PermohonanKindCANCELLATION,
		CurrentStepOrder:  pgtype.Int4{Int32: int32(currentStep), Valid: true}, //nolint:gosec // a step order is at most 11
		WorkflowVersionID: versionID, SubmitDate: pgDate(today), Reason: db.TextOrNull(in.Reason),
		CancelsRequestID: db.TextOrNull(target.ID), CreatedByAccountID: in.User.ID,
		// The create key column is shared with the create route. A key that a create used before is a reuse (S11).
		IdempotencyKey: in.IdempotencyKey, RequestHash: hash,
	}, randomReference)
	if isUniqueViolation(err, constraintCreateKey) {
		return store.PermohonanRequest{}, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk pengajuan lain")
	}
	if err != nil {
		return store.PermohonanRequest{}, fmt.Errorf("permohonan: insert cancellation: %w", err)
	}
	return row, nil
}
