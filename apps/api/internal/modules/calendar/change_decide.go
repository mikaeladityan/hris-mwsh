package calendar

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Error codes of api.md → Error codes that a decision raises.
const (
	codeChangeExpired    = "CHANGE_EXPIRED"
	codeChangeSuperseded = "CHANGE_SUPERSEDED"
	codeStepNotCurrent   = "STEP_NOT_CURRENT"
	codeNotPending       = "NOT_PENDING"
	codeNotCancellable   = "NOT_CANCELLABLE"
)

// What a DecisionNotifier is told.
const (
	OutcomeStepOpened = "STEP_OPENED"
	OutcomeApproved   = "APPROVED"
	OutcomeRejected   = "REJECTED"
	OutcomeExpired    = "EXPIRED"
	OutcomeCancelled  = "CANCELLED"
	OutcomeEscalated  = "ESCALATED"
	// OutcomeSuperseded is a SYNC request that a newer run replaced (BR34).
	OutcomeSuperseded = "SUPERSEDED"
)

// DecisionNotifier queues the notification of a decision (BR17) with the transaction of the decision, so the
// job and the decision commit together or not at all (J02). An error from it rolls the decision back. T16
// supplies the River-backed implementation.
type DecisionNotifier interface {
	ChangeAdvanced(ctx context.Context, tx pgx.Tx, event ChangeAdvancedEvent) error
}

// ChangeAdvancedEvent is what the notifier needs. MakerID is empty for a SYNC request, and then the holders of the
// first step key are told (BR36). NextStep is set only for OutcomeStepOpened. WaitingStep is the step that waited
// when the request was cancelled (OutcomeCancelled) or that passed its time limit (OutcomeEscalated). ActorID is
// empty for OutcomeExpired and OutcomeEscalated.
type ChangeAdvancedEvent struct {
	ChangeID    string
	CalendarID  string
	CompanyID   string
	MakerID     string
	Outcome     string
	ActorID     string
	NextStep    *ChangeStep
	WaitingStep *ChangeStep
}

// WithDecisionNotifier sets the notifier of decisions and returns the service.
func (s *Service) WithDecisionNotifier(n DecisionNotifier) *Service {
	s.decisions = n
	return s
}

// decision is what one approve or reject needs, read before any lock. The steps of a request never change after
// the submit (BR6), so the step that this decision targets is fixed here; the conditional UPDATE under the locks
// is what decides the race (D12).
type decision struct {
	user    auth.User
	header  store.GetChangeForDecisionRow
	steps   []store.ListChangeStepsRow
	current store.ListChangeStepsRow
}

func (d decision) makerID() string { return d.header.MakerAccountID.String }

// advance runs the pure rule of platform/approval on the steps read before the locks. A maker that decides its
// own request answers 403 (BR7); a step that is not the current one answers 409 STEP_NOT_CURRENT.
func (d decision) advance(what approval.Decision) (approval.Result, error) {
	states := make([]approval.StepState, len(d.steps))
	for i, st := range d.steps {
		states[i] = approval.StepState{Order: int(st.StepOrder), Status: approval.StepStatus(st.Status)}
	}
	result, err := approval.Advance(approval.Input{
		Steps: states, Order: int(d.current.StepOrder), Decision: what, ActorID: d.user.ID, MakerID: d.makerID(),
	})
	switch {
	case errors.Is(err, approval.ErrSelfDecision):
		return approval.Result{}, httpx.Forbidden("Pembuat permintaan tidak boleh memutuskan permintaannya sendiri", "")
	case errors.Is(err, approval.ErrStepNotWaiting), errors.Is(err, approval.ErrNotCurrent), errors.Is(err, approval.ErrUnknownStep):
		return approval.Result{}, stepNotCurrent()
	case err != nil:
		return approval.Result{}, err
	}
	return result, nil
}

func stepNotCurrent() *httpx.AppError {
	return httpx.Conflict("Langkah ini sudah diputuskan atau belum menjadi langkah saat ini", codeStepNotCurrent, nil)
}

func notFoundChange() *httpx.AppError {
	return httpx.NotFound("Permintaan perubahan tidak ditemukan", "")
}

// statusConflict is the 409 for a request that is not PENDING (BR34, BR39).
func statusConflict(status store.CalendarChangeStatus) *httpx.AppError {
	switch status {
	case store.CalendarChangeStatusEXPIRED:
		return httpx.Conflict("Permintaan sudah kedaluwarsa", codeChangeExpired, nil)
	case store.CalendarChangeStatusSUPERSEDED:
		return httpx.Conflict("Permintaan sudah digantikan oleh permintaan sinkronisasi yang lebih baru", codeChangeSuperseded, nil)
	default:
		return httpx.Conflict("Permintaan sudah tidak menunggu keputusan", codeNotPending, nil)
	}
}

// loadChange reads the request and checks the company scope: a request out of scope answers 404 (ADR 0035, S05).
func (s *Service) loadChange(ctx context.Context, user auth.User, id string) (store.GetChangeForDecisionRow, error) {
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return store.GetChangeForDecisionRow{}, err
	}
	header, err := store.New(s.pool).GetChangeForDecision(ctx, id)
	if isNoRows(err) || (err == nil && !scope.Allows(header.CompanyID)) {
		return store.GetChangeForDecisionRow{}, notFoundChange()
	}
	if err != nil {
		return store.GetChangeForDecisionRow{}, fmt.Errorf("get change %s: %w", id, err)
	}
	return header, nil
}

// loadDecision reads the request, its steps, and the step that waits now, and checks that the actor may decide it:
// the request is PENDING (409), the actor holds the key of the step or, after its due time, the escalation key
// (403, BR7).
func (s *Service) loadDecision(ctx context.Context, user auth.User, id string) (decision, error) {
	header, err := s.loadChange(ctx, user, id)
	if err != nil {
		return decision{}, err
	}
	if header.Status != store.CalendarChangeStatusPENDING {
		return decision{}, statusConflict(header.Status)
	}
	steps, err := store.New(s.pool).ListChangeSteps(ctx, id)
	if err != nil {
		return decision{}, fmt.Errorf("list steps of %s: %w", id, err)
	}
	d := decision{user: user, header: header, steps: steps}
	found := false
	for _, st := range steps {
		if st.Status == store.CalendarStepStatusWAITING {
			d.current, found = st, true
			break
		}
	}
	if !found {
		return decision{}, httpx.Conflict("Permintaan sudah tidak menunggu keputusan", codeNotPending, nil)
	}
	if !s.mayDecide(user, d.current) {
		return decision{}, httpx.Forbidden("Akun ini tidak memegang izin untuk langkah persetujuan ini", "")
	}
	return d, nil
}

// mayDecide reports whether the user holds the step key, or the escalation key once the step is past its due time.
func (s *Service) mayDecide(user auth.User, step store.ListChangeStepsRow) bool {
	if rbac.HasPerm(user, step.ApproverPermission) {
		return true
	}
	return step.EscalationPermission.Valid && step.DueAt.Valid && !s.now().Before(step.DueAt.Time) && rbac.HasPerm(user, step.EscalationPermission.String)
}

// lockRequest takes the request row lock and then the step row locks (BR39) and answers 409 when the request is
// not PENDING under the lock. Whether the step still waits is decided by the conditional UPDATE (D12), not here.
func lockRequest(ctx context.Context, q *store.Queries, d decision) error {
	status, err := q.LockChangeForUpdate(ctx, d.header.ID)
	if err != nil {
		return fmt.Errorf("lock change %s: %w", d.header.ID, err)
	}
	if status != store.CalendarChangeStatusPENDING {
		return statusConflict(status)
	}
	if _, err := q.LockChangeSteps(ctx, d.header.ID); err != nil {
		return fmt.Errorf("lock steps of %s: %w", d.header.ID, err)
	}
	return nil
}

// decideStep is the conditional update of the step (D12). 0 rows means another decision won.
func (s *Service) decideStep(ctx context.Context, q *store.Queries, d decision, status store.CalendarStepStatus, reason string) error {
	p := store.DecideChangeStepParams{
		Status: status, DecidedBy: pgtype.Text{String: d.user.ID, Valid: true}, DecidedAt: pgtype.Timestamptz{Time: s.now(), Valid: true},
		ChangeID: d.header.ID, StepOrder: d.current.StepOrder,
	}
	if reason != "" {
		p.Reason = pgtype.Text{String: reason, Valid: true}
	}
	n, err := q.DecideChangeStep(ctx, p)
	if err != nil {
		return fmt.Errorf("decide step %d of %s: %w", d.current.StepOrder, d.header.ID, err)
	}
	if n != 1 {
		return stepNotCurrent()
	}
	return nil
}

// endChange sets the final status. 0 rows means the request was not PENDING any more: the answer follows the
// status found (BR39); the caller rolls back.
func (s *Service) endChange(ctx context.Context, q *store.Queries, id string, status store.CalendarChangeStatus) error {
	n, err := q.EndChange(ctx, store.EndChangeParams{Status: status, DecidedAt: pgtype.Timestamptz{Time: s.now(), Valid: true}, ID: id})
	if err != nil {
		return fmt.Errorf("end change %s: %w", id, err)
	}
	if n == 1 {
		return nil
	}
	found, err := q.GetChangeHeader(ctx, id)
	if err != nil {
		return fmt.Errorf("get change %s: %w", id, err)
	}
	return statusConflict(found.Status)
}

func (s *Service) notifyAdvanced(ctx context.Context, tx pgx.Tx, d decision, outcome, actorID string, next *ChangeStep) error {
	return s.sendAdvanced(ctx, tx, ChangeAdvancedEvent{
		ChangeID: d.header.ID, CalendarID: d.header.CalendarID, CompanyID: d.header.CompanyID, MakerID: d.makerID(),
		Outcome: outcome, ActorID: actorID, NextStep: next,
	})
}

func (s *Service) sendAdvanced(ctx context.Context, tx pgx.Tx, event ChangeAdvancedEvent) error {
	if s.decisions == nil {
		return nil
	}
	if err := s.decisions.ChangeAdvanced(ctx, tx, event); err != nil {
		return fmt.Errorf("queue the %s notification: %w", strings.ToLower(event.Outcome), err)
	}
	return nil
}

// logActivity writes the activity line of a decision. A job has no request user: its line names the system (BR20).
func (s *Service) logActivity(ctx context.Context, tx pgx.Tx, description string) error {
	if _, ok := auth.UserFrom(ctx); ok {
		return s.activity.LogTx(ctx, tx, activity.Update, description)
	}
	return s.activity.LogAsTx(ctx, tx, systemActor, "", activity.Update, description)
}

// systemActor is the name in the activity log of a change that no person made, such as an expiry by the job.
const systemActor = "system"

// ApproveChange approves the step that waits now (api.md endpoint 11). At an earlier step it takes the request row
// and the step rows, closes the step, and opens the next one. At the last step it takes the calendar lock first, then
// the request row and the step rows (BR39, the order of the expiry job), checks the dates, applies every item, and
// ends the request in the one transaction (BR9).
//
// A date that has begun expires the request: the expiry commits, nothing applies, and the answer is 409
// CHANGE_EXPIRED (BR8, BR39). A conflict at the apply rolls everything back and answers 409 CONFLICT; the request
// stays PENDING (BR9, BR10).
func (s *Service) ApproveChange(ctx context.Context, id string) (Change, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Change{}, err
	}
	d, err := s.loadDecision(ctx, user, id)
	if err != nil {
		return Change{}, err
	}
	result, err := d.advance(approval.DecisionApprove)
	if err != nil {
		return Change{}, err
	}
	if result.Outcome == approval.OutcomeApproved {
		return s.approveLastStep(ctx, d)
	}
	return s.approveEarlierStep(ctx, d, result.NextOrder)
}

func (s *Service) approveEarlierStep(ctx context.Context, d decision, nextOrder int) (Change, error) {
	var out Change
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := lockRequest(ctx, q, d); err != nil {
			return err
		}
		if err := s.decideStep(ctx, q, d, store.CalendarStepStatusAPPROVED, ""); err != nil {
			return err
		}
		// The next step becomes current: it gets its due time (BR6).
		for _, st := range d.steps {
			if int(st.StepOrder) != nextOrder || !st.TimeLimitHours.Valid {
				continue
			}
			due := s.now().Add(time.Duration(st.TimeLimitHours.Int32) * time.Hour)
			if err := q.OpenChangeStep(ctx, store.OpenChangeStepParams{DueAt: pgtype.Timestamptz{Time: due, Valid: true}, ChangeID: d.header.ID, StepOrder: st.StepOrder}); err != nil {
				return fmt.Errorf("open step %d of %s: %w", nextOrder, d.header.ID, err)
			}
		}
		var err error
		if out, err = readChange(ctx, q, d.header.ID); err != nil {
			return err
		}
		var next *ChangeStep
		for i := range out.Steps {
			if out.Steps[i].Order == nextOrder {
				next = &out.Steps[i]
			}
		}
		if err := s.notifyAdvanced(ctx, tx, d, OutcomeStepOpened, d.user.ID, next); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Calendar change approved at step %d for %q", d.current.StepOrder, d.header.CalendarName))
	})
	return out, err
}

func (s *Service) approveLastStep(ctx context.Context, d decision) (Change, error) {
	var out Change
	expired := false
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// The calendar lock comes first, then the request row, then the step rows (BR39).
		if err := q.TakeCalendarLock(ctx, store.TakeCalendarLockParams{Namespace: calendarLockNamespace, CalendarID: d.header.CalendarID}); err != nil {
			return fmt.Errorf("take calendar lock: %w", err)
		}
		if err := lockRequest(ctx, q, d); err != nil {
			return err
		}
		items, err := q.ListChangeItemsForApply(ctx, d.header.ID)
		if err != nil {
			return fmt.Errorf("list items of %s: %w", d.header.ID, err)
		}
		begun, err := s.mostAdvancedLocalDate(ctx, q, d.header.CompanyID)
		if err != nil {
			return err
		}
		if _, hit := firstBegun(items, begun); hit {
			// The request expires as a whole. This commits: the transaction returns nil (BR8, BR39).
			expired = true
			return s.expire(ctx, tx, q, d)
		}
		if err := s.decideStep(ctx, q, d, store.CalendarStepStatusAPPROVED, ""); err != nil {
			return err
		}
		if err := s.endChange(ctx, q, d.header.ID, store.CalendarChangeStatusAPPROVED); err != nil {
			return err
		}
		if err := s.applyChange(ctx, q, d.header.ID, d.header.CalendarID, d.header.Origin, items); err != nil {
			return err
		}
		if out, err = readChange(ctx, q, d.header.ID); err != nil {
			return err
		}
		if err := s.notifyAdvanced(ctx, tx, d, OutcomeApproved, d.user.ID, nil); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Calendar change approved and applied for %q (%d items)", d.header.CalendarName, len(items)))
	})
	if err != nil {
		return Change{}, err
	}
	if expired {
		return Change{}, statusConflict(store.CalendarChangeStatusEXPIRED)
	}
	return out, nil
}

// expire ends the request as EXPIRED and its open steps as EXPIRED with no decider (BR39). The caller holds the
// calendar lock and the request row lock and commits.
func (s *Service) expire(ctx context.Context, tx pgx.Tx, q *store.Queries, d decision) error {
	if err := q.CloseOpenChangeSteps(ctx, store.CloseOpenChangeStepsParams{Status: store.CalendarStepStatusEXPIRED, ChangeID: d.header.ID}); err != nil {
		return fmt.Errorf("expire steps of %s: %w", d.header.ID, err)
	}
	if err := s.endChange(ctx, q, d.header.ID, store.CalendarChangeStatusEXPIRED); err != nil {
		return err
	}
	if err := s.notifyAdvanced(ctx, tx, d, OutcomeExpired, "", nil); err != nil {
		return err
	}
	return s.logActivity(ctx, tx, fmt.Sprintf("Calendar change expired for %q", d.header.CalendarName))
}

// RejectChange rejects the request at the step that waits now (api.md endpoint 12). The decision of any step ends
// the request, and the later steps are skipped. It takes no calendar lock: it changes no entry.
func (s *Service) RejectChange(ctx context.Context, id, reason string) (Change, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Change{}, err
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > maxReasonRunes {
		return Change{}, fieldIssue("reason", fmt.Sprintf("Alasan paling panjang %d karakter", maxReasonRunes))
	}
	d, err := s.loadDecision(ctx, user, id)
	if err != nil {
		return Change{}, err
	}
	if _, err := d.advance(approval.DecisionReject); err != nil {
		return Change{}, err
	}
	var out Change
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := lockRequest(ctx, q, d); err != nil {
			return err
		}
		if err := s.decideStep(ctx, q, d, store.CalendarStepStatusREJECTED, reason); err != nil {
			return err
		}
		if err := q.CloseOpenChangeSteps(ctx, store.CloseOpenChangeStepsParams{Status: store.CalendarStepStatusSKIPPED, ChangeID: d.header.ID}); err != nil {
			return fmt.Errorf("skip steps of %s: %w", d.header.ID, err)
		}
		if err := s.endChange(ctx, q, d.header.ID, store.CalendarChangeStatusREJECTED); err != nil {
			return err
		}
		var err error
		if out, err = readChange(ctx, q, d.header.ID); err != nil {
			return err
		}
		if err := s.notifyAdvanced(ctx, tx, d, OutcomeRejected, d.user.ID, nil); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Calendar change rejected at step %d for %q", d.current.StepOrder, d.header.CalendarName))
	})
	return out, err
}

// CancelChange cancels a PENDING request (api.md endpoint 13). Only the maker may cancel. A SYNC request has no
// maker: it answers 409 NOT_CANCELLABLE for any account (BR36). The open steps are skipped.
func (s *Service) CancelChange(ctx context.Context, id string) (Change, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Change{}, err
	}
	header, err := s.loadChange(ctx, user, id)
	if err != nil {
		return Change{}, err
	}
	if header.Origin == store.CalendarChangeOriginSYNC || !header.MakerAccountID.Valid {
		return Change{}, httpx.Conflict("Permintaan sinkronisasi tidak dapat dibatalkan", codeNotCancellable, nil)
	}
	if header.MakerAccountID.String != user.ID {
		return Change{}, httpx.Forbidden("Hanya pembuat permintaan yang dapat membatalkannya", "")
	}
	var out Change
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		status, err := q.LockChangeForUpdate(ctx, id)
		if err != nil {
			return fmt.Errorf("lock change %s: %w", id, err)
		}
		if status != store.CalendarChangeStatusPENDING {
			return httpx.Conflict("Permintaan sudah tidak menunggu keputusan", codeNotPending, nil)
		}
		// The step rows come after the request row, as in a decision (BR39, D14).
		if _, err := q.LockChangeSteps(ctx, id); err != nil {
			return fmt.Errorf("lock steps of %s: %w", id, err)
		}
		// The step that waits is read before it is skipped: the holders of its key hear of the cancel (BR17).
		current, err := readChange(ctx, q, id)
		if err != nil {
			return err
		}
		var waiting *ChangeStep
		for i := range current.Steps {
			if current.Steps[i].Status == string(store.CalendarStepStatusWAITING) {
				waiting = &current.Steps[i]
				break
			}
		}
		if err := q.CloseOpenChangeSteps(ctx, store.CloseOpenChangeStepsParams{Status: store.CalendarStepStatusSKIPPED, ChangeID: id}); err != nil {
			return fmt.Errorf("skip steps of %s: %w", id, err)
		}
		if err := s.endChange(ctx, q, id, store.CalendarChangeStatusCANCELLED); err != nil {
			return err
		}
		if out, err = readChange(ctx, q, id); err != nil {
			return err
		}
		if err := s.sendAdvanced(ctx, tx, ChangeAdvancedEvent{
			ChangeID: id, CalendarID: header.CalendarID, CompanyID: header.CompanyID, MakerID: header.MakerAccountID.String,
			Outcome: OutcomeCancelled, ActorID: user.ID, WaitingStep: waiting,
		}); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Calendar change cancelled for %q", header.CalendarName))
	})
	return out, err
}
