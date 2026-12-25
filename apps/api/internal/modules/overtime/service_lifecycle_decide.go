package overtime

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The decision of one step (plan T56, flow §3 rule 1). It runs in the transaction of the queue handler, through
// approvalinbox.Source.Decide.

// noteMaxRunes mirrors overtime_order_steps_note_length_check.
const noteMaxRunes = 500

// Notice texts. BR16 asks for Settings templates; no template renderer exists in platform/ yet, so the text is fixed here
// and the renderer is a follow-up.
const (
	// noticeLink is the page of the employee: the own order list. The creator reads the order in the order list instead
	// (creatorNoticeLink), because the own page answers 404 for an order of another employee (BR17, AC20).
	noticeLink              = "/me/permohonan/lembur/"
	creatorNoticeLink       = "/lembur/perintah/"
	titleApprovalWaiting    = "Perintah lembur menunggu persetujuan"
	titleDecision           = "Keputusan perintah lembur"
	titleAcceptanceRequest  = "Perintah lembur menunggu penerimaan Anda"
	messageApprovalWaiting  = "Perintah lembur %s menunggu persetujuan Anda."
	messageCreatorApproved  = "Perintah lembur %s disetujui."
	messageCreatorRejected  = "Perintah lembur %s ditolak."
	messageAcceptanceNeeded = "Perintah lembur %s sudah disetujui. Terima atau tolak perintah ini sebelum jendela dimulai."
)

// decide applies one decision to the current step. The order row lock gives one winner when two approvers decide at once
// (AB9, D12): the second call reads the locked row and answers 409.
//
// A replay of the same key and body writes nothing. It sets *replayed to true and *stored to the answer that the first call
// stored ("" for a command that stored none: a replay never takes the place of the first call). The first call leaves
// *replayed false and *stored empty: the caller reads the answer and stores it (S11, towire-r2-s2-F2).
func (s *Service) decide(ctx context.Context, tx dbstore.DBTX, caller approvalinbox.Caller, id string, in approvalinbox.Decision, replayed *bool, stored *string) error {
	if in.IdempotencyKey == "" {
		return fieldIssue("idempotency_key", "Kunci permintaan wajib diisi")
	}
	note := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(note) > noteMaxRunes {
		return fieldIssue("reason", "Alasan terlalu panjang")
	}
	q := store.New(tx)

	order, _, err := s.readForCaller(ctx, q, caller, id)
	if err != nil {
		return err
	}
	if order, err = q.LockOrder(ctx, id); err != nil {
		return fmt.Errorf("overtime: lock order: %w", err)
	}
	// The steps are read again under the lock: a parallel decision may have moved them.
	steps, err := q.ListOrderSteps(ctx, id)
	if err != nil {
		return fmt.Errorf("overtime: read steps: %w", err)
	}

	hash := commandHash(OperationDecision, id, strconv.FormatBool(in.Approve), note, strconv.Itoa(in.StepOrder))
	found, firstAnswer, err := s.replayStored(ctx, q, caller.AccountID, OperationDecision, in.IdempotencyKey, hash)
	if err != nil || found {
		*replayed = found
		*stored = firstAnswer
		return err // a replay answers the first result and adds no row and no notice
	}

	now := s.now()
	// After the lock: the order is still PENDING and its window has not started (AC27).
	if order.Status != statusPending || !order.CurrentStepOrder.Valid {
		return errConflict(CodeAlreadyDecided, "Perintah lembur sudah diputuskan atau berakhir")
	}
	if !order.WindowStart.Time.After(now) {
		return errConflict(CodeOrderStarted, "Jendela lembur sudah dimulai")
	}
	current := int(order.CurrentStepOrder.Int32)
	if in.StepOrder != current {
		return errConflict(CodeAlreadyDecided, "Langkah persetujuan sudah diputuskan")
	}
	if isCreator(order, caller) {
		return httpx.Forbidden("Pembuat perintah lembur tidak boleh memutuskan perintahnya sendiri", CodeSelfDecision)
	}
	stepRow, ok := stepByOrder(steps, current)
	if !ok {
		return fmt.Errorf("overtime: order %s has no step %d", id, current)
	}
	if !mayDecideStep(stepRow, caller.EmployeeID, caller.Permissions) {
		return httpx.Forbidden("Anda bukan penyetuju langkah ini", "")
	}

	decision, status := approval.DecisionReject, stepRejectedRow
	if in.Approve {
		decision, status = approval.DecisionApprove, stepApprovedRow
	}
	result, err := approval.Advance(approval.Input{Steps: stepStates(steps), Order: current, Decision: decision, ActorID: caller.EmployeeID})
	if err != nil {
		return fmt.Errorf("overtime: advance steps: %w", err)
	}

	rows, err := q.DecideStep(ctx, store.DecideStepParams{
		OrderID: id, StepOrder: int32(current), Status: status, AccountID: caller.AccountID, Now: pgTime(now), //nolint:gosec // 1 to 11
		Note: pgNote(note),
	})
	if err != nil {
		return fmt.Errorf("overtime: decide step: %w", err)
	}
	if rows == 0 {
		return errConflict(CodeAlreadyDecided, "Langkah persetujuan sudah diputuskan")
	}

	switch result.Outcome {
	case approval.OutcomeRejected:
		err = s.closeRejected(ctx, tx, q, order, now)
	case approval.OutcomeApproved:
		err = s.closeApproved(ctx, tx, q, order, now)
	default:
		err = s.openNextStep(ctx, tx, q, order, result.NextOrder, now)
	}
	if err != nil {
		return err
	}

	if _, err := q.InsertCommand(ctx, store.InsertCommandParams{
		ActorAccountID: caller.AccountID, Operation: OperationDecision, IdempotencyKey: in.IdempotencyKey, RequestHash: hash, TargetID: id,
	}); err != nil {
		return mapCommandWriteError(err)
	}
	verb := "Menyetujui"
	if !in.Approve {
		verb = "Menolak"
	}
	return s.activity.LogTxCompanies(ctx, tx, []string{order.CompanyID}, activity.Update,
		fmt.Sprintf("%s perintah lembur %s pada langkah %d", verb, order.Reference, current))
}

// readForCaller reads the order and its steps and answers 404 for a missing order, an order outside the company access
// list, and an order in which the caller has no step (S05). The three cases look alike.
func (s *Service) readForCaller(ctx context.Context, q *store.Queries, caller approvalinbox.Caller, id string) (store.OvertimeOrder, []store.OvertimeOrderStep, error) {
	notFound := httpx.NotFound("Perintah lembur tidak ditemukan", "")
	order, err := q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.OvertimeOrder{}, nil, notFound
	}
	if err != nil {
		return store.OvertimeOrder{}, nil, fmt.Errorf("overtime: read order: %w", err)
	}
	if !callerInScope(caller, order.CompanyID) {
		return store.OvertimeOrder{}, nil, notFound
	}
	steps, err := q.ListOrderSteps(ctx, id)
	if err != nil {
		return store.OvertimeOrder{}, nil, fmt.Errorf("overtime: read steps: %w", err)
	}
	// The creator reads the order too, so a decision by the creator answers 403 SELF_DECISION and not 404 (AC5).
	if !involvedIn(steps, caller) && !isCreator(order, caller) {
		return store.OvertimeOrder{}, nil, notFound
	}
	return order, steps, nil
}

// isCreator is true for the employee and for the account that created the order. Admin has no exception (AB2, S14).
func isCreator(order store.OvertimeOrder, caller approvalinbox.Caller) bool {
	return (caller.EmployeeID != "" && caller.EmployeeID == order.CreatedByEmployeeID) || caller.AccountID == order.CreatedByAccountID
}

func stepByOrder(steps []store.OvertimeOrderStep, order int) (store.OvertimeOrderStep, bool) {
	for _, s := range steps {
		if int(s.StepOrder) == order {
			return s, true
		}
	}
	return store.OvertimeOrderStep{}, false
}

// closeRejected sets REJECTED, closes the steps that wait, and tells the creator. The employee gets nothing (BR17).
func (s *Service) closeRejected(ctx context.Context, tx dbstore.DBTX, q *store.Queries, order store.OvertimeOrder, now time.Time) error {
	if rows, err := q.RejectOrder(ctx, store.RejectOrderParams{ID: order.ID, Now: pgTime(now)}); err != nil {
		return fmt.Errorf("overtime: reject order: %w", err)
	} else if rows == 0 {
		return errConflict(CodeAlreadyDecided, "Perintah lembur sudah diputuskan atau berakhir")
	}
	if _, err := q.SkipOpenSteps(ctx, store.SkipOpenStepsParams{OrderID: order.ID, Now: pgTime(now)}); err != nil {
		return fmt.Errorf("overtime: close steps: %w", err)
	}
	return notify.Insert(ctx, tx, []string{order.CreatedByAccountID}, titleDecision, fmt.Sprintf(messageCreatorRejected, order.Reference), creatorNoticeLink+order.ID)
}

// closeApproved sets APPROVED. The creator gets one decision notice and the employee one acceptance request (BR17).
func (s *Service) closeApproved(ctx context.Context, tx dbstore.DBTX, q *store.Queries, order store.OvertimeOrder, now time.Time) error {
	if rows, err := q.ApproveOrder(ctx, store.ApproveOrderParams{ID: order.ID, Now: pgTime(now)}); err != nil {
		return fmt.Errorf("overtime: approve order: %w", err)
	} else if rows == 0 {
		return errConflict(CodeAlreadyDecided, "Perintah lembur sudah diputuskan atau berakhir")
	}
	link := noticeLink + order.ID
	if err := notify.Insert(ctx, tx, []string{order.CreatedByAccountID}, titleDecision, fmt.Sprintf(messageCreatorApproved, order.Reference), creatorNoticeLink+order.ID); err != nil {
		return err
	}
	accounts, err := s.accountsOf(ctx, q, order.EmployeeID)
	if err != nil {
		return err
	}
	return notify.Insert(ctx, tx, accounts, titleAcceptanceRequest, fmt.Sprintf(messageAcceptanceNeeded, order.Reference), link)
}

// openNextStep activates the next step with its due time, moves the pointer of the order, and tells the next approver.
func (s *Service) openNextStep(ctx context.Context, tx dbstore.DBTX, q *store.Queries, order store.OvertimeOrder, next int, now time.Time) error {
	workflow, err := dbstore.New(tx).ListApprovalWorkflowSteps(ctx, order.WorkflowVersionID)
	if err != nil {
		return fmt.Errorf("overtime: read workflow steps: %w", err)
	}
	limits := make([]approval.Step, len(workflow))
	for i, w := range workflow {
		limits[i] = approval.Step{Order: int(w.StepOrder), TimeLimitHours: int(w.TimeLimitHours)}
	}
	if rows, err := q.ActivateStep(ctx, store.ActivateStepParams{
		OrderID: order.ID, StepOrder: int32(next), Now: pgTime(now), //nolint:gosec // 1 to 11
		DueAt: pgTime(dueAt(now, limitHoursOf(limits, next))),
	}); err != nil {
		return fmt.Errorf("overtime: activate step: %w", err)
	} else if rows == 0 {
		return fmt.Errorf("overtime: step %d of order %s did not wait", next, order.ID)
	}
	if rows, err := q.SetOrderCurrentStep(ctx, store.SetOrderCurrentStepParams{ID: order.ID, CurrentStepOrder: int32(next), Now: pgTime(now)}); err != nil { //nolint:gosec // 1 to 11
		return fmt.Errorf("overtime: move current step: %w", err)
	} else if rows == 0 {
		return errConflict(CodeAlreadyDecided, "Perintah lembur sudah diputuskan atau berakhir")
	}
	steps, err := q.ListOrderSteps(ctx, order.ID)
	if err != nil {
		return fmt.Errorf("overtime: read steps: %w", err)
	}
	row, ok := stepByOrder(steps, next)
	if !ok {
		return fmt.Errorf("overtime: order %s has no step %d", order.ID, next)
	}
	recipients, err := s.approversOf(ctx, tx, q, order, row)
	if err != nil {
		return err
	}
	return notify.Insert(ctx, tx, recipients, titleApprovalWaiting, fmt.Sprintf(messageApprovalWaiting, order.Reference), queueLink)
}

// approversOf lists the accounts that decide a step: the account of the stored Atasan, or the active holders of the step key
// inside the company of the order. The creator never receives it (BR17, S14).
func (s *Service) approversOf(ctx context.Context, tx dbstore.DBTX, q *store.Queries, order store.OvertimeOrder, step store.OvertimeOrderStep) ([]string, error) {
	return stepApprovers(ctx, tx, q, order, step)
}

// stepApprovers is approversOf without a Service, so the notifier of a new order uses the same recipients (BR17).
func stepApprovers(ctx context.Context, tx dbstore.DBTX, q *store.Queries, order store.OvertimeOrder, step store.OvertimeOrderStep) ([]string, error) {
	if step.ApproverEmployeeID.Valid {
		accounts, err := employeeAccounts(ctx, q, step.ApproverEmployeeID.String)
		if err != nil {
			return nil, err
		}
		// An Atasan whose company access was revoked cannot read the order, so the notice must not name it (S05).
		inScope, err := q.AccountsWithCompanyAccess(ctx, store.AccountsWithCompanyAccessParams{
			AccountIds: accounts, AllKey: rbac.CompanyAccessAll, CompanyID: order.CompanyID,
		})
		if err != nil {
			return nil, fmt.Errorf("overtime: read company access of the approvers: %w", err)
		}
		return withoutAccount(inScope, order.CreatedByAccountID), nil
	}
	return approval.Holders(ctx, tx, step.PermissionKey.String, []string{order.CompanyID}, order.CreatedByAccountID)
}

// accountsOf returns the account of an employee, or nothing when the employee has none.
func (s *Service) accountsOf(ctx context.Context, q *store.Queries, employeeID string) ([]string, error) {
	return employeeAccounts(ctx, q, employeeID)
}

func employeeAccounts(ctx context.Context, q *store.Queries, employeeID string) ([]string, error) {
	rows, err := q.EmployeeAccounts(ctx, []string{employeeID})
	if err != nil {
		return nil, fmt.Errorf("overtime: read accounts: %w", err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.AccountID.Valid {
			out = append(out, r.AccountID.String)
		}
	}
	return out, nil
}

func withoutAccount(accounts []string, exclude string) []string {
	out := make([]string, 0, len(accounts))
	for _, a := range accounts {
		if a != exclude {
			out = append(out, a)
		}
	}
	return out
}
