package settings

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// ---- Deciding ------------------------------------------------------------------------------------------

// decideInput is the body of an approve or a reject. The password never enters the request hash.
type decideInput struct {
	Password       *string
	Note           *string
	IdempotencyKey string
}

func errActAsBlocked() *httpx.AppError {
	return httpx.Forbidden("Aksi ini tidak tersedia saat act-as", "ACT_AS_BLOCKED")
}

func errChangeExpired() *httpx.AppError {
	return httpx.Conflict("Tanggal mulai perubahan sudah berjalan; perubahan kedaluwarsa", "CHANGE_EXPIRED", nil)
}

// Approve approves the current step of a change (BR15 to BR18). The last step applies the change.
func (s *Service) Approve(ctx context.Context, id string, in decideInput) (contract.ResponseSettingsChangeDetail, error) {
	return s.decide(ctx, id, true, in)
}

// Reject rejects a change at its current step (BR15, BR17).
func (s *Service) Reject(ctx context.Context, id string, in decideInput) (contract.ResponseSettingsChangeDetail, error) {
	return s.decide(ctx, id, false, in)
}

// decisionRun is what the steps of one decision share inside its transaction.
type decisionRun struct {
	user        auth.User
	scope       companyScope
	req         request
	row         store.ListChangesRow
	checkerName string
	today       time.Time
	out         *contract.ResponseSettingsChangeDetail
}

// decide runs one approve or reject: the checks before the transaction, then the transaction that
// expires, rejects, advances, or applies the change.
func (s *Service) decide(ctx context.Context, id string, approve bool, in decideInput) (contract.ResponseSettingsChangeDetail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	// A decision starts no approval during act-as (BR37). The route guard refuses it first; this is the second line.
	if user.Act != nil {
		return contract.ResponseSettingsChangeDetail{}, errActAsBlocked()
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	operation := "change.reject:" + id
	if approve {
		operation = "change.approve:" + id
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, operation, struct {
		Note *string `json:"note"`
	}{in.Note})
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	q := store.New(s.pool)
	if replay, err := req.peek(ctx, q); err != nil || replay != nil {
		if err != nil {
			return contract.ResponseSettingsChangeDetail{}, err
		}
		return s.loadDetail(ctx, q, scope, user, replay.resultID)
	}

	row, err := s.loadChangeRow(ctx, q, scope, user, id)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	step, err := s.currentStep(ctx, q, row)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	if err := checkDecidable(user, scope, row, step); err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	note, err := cleanNote(in.Note)
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	if approve {
		// The password check is slow by design (argon2id); it runs before the transaction and its locks.
		if err := s.checkPassword(ctx, q, user.ID, in.Password); err != nil {
			return contract.ResponseSettingsChangeDetail{}, err
		}
	}

	var out contract.ResponseSettingsChangeDetail
	expired := false
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if replay, err := req.begin(ctx, q); err != nil || replay != nil {
			if err != nil {
				return err
			}
			out, err = s.loadDetail(ctx, q, scope, user, replay.resultID)
			return err
		}
		checkerName, err := q.GetAccountName(ctx, user.ID)
		if err != nil {
			return fmt.Errorf("get checker name: %w", err)
		}
		today, err := s.businessToday(ctx, q)
		if err != nil {
			return err
		}
		run := decisionRun{user: user, scope: scope, req: req, row: row, checkerName: checkerName, today: today, out: &out}
		if approve {
			// Lock order (D14): the target lock first, then the change row inside DecideChangeStep.
			if err := s.lockChangeTarget(ctx, q, row); err != nil {
				return err
			}
			if !dayOf(row.EffectiveFrom.Time).After(today) {
				// BR18: the start date began, so the change expires. The expiry commits; the call then answers 409.
				expired = true
				return s.expireOnDecide(ctx, tx, q, run)
			}
		}
		if err := s.recordStepDecision(ctx, q, run, approve, note); err != nil {
			return err
		}
		if !approve {
			return s.rejectChange(ctx, tx, q, run)
		}
		return s.approveStep(ctx, tx, q, run)
	})
	if err != nil {
		return contract.ResponseSettingsChangeDetail{}, err
	}
	if expired {
		return contract.ResponseSettingsChangeDetail{}, errChangeExpired()
	}
	return out, nil
}

// expireOnDecide marks a change whose start date began as expired, writes the activity log (S02), and
// tells the maker. It applies nothing.
func (s *Service) expireOnDecide(ctx context.Context, tx pgx.Tx, q *store.Queries, run decisionRun) error {
	n, err := q.FinishChange(ctx, store.FinishChangeParams{ID: run.row.ID, Status: store.SettingsChangeStatusExpired})
	if err != nil {
		return fmt.Errorf("expire change: %w", err)
	}
	if n == 0 {
		return conflict("Perubahan sudah diputuskan")
	}
	// S02: the expiry changes state, so it writes the activity log in the same transaction.
	if err := s.logActivityFor(ctx, tx, run.row.RowCompanyID, activity.Update, `Perubahan "`+run.row.TargetKey+`" kedaluwarsa saat diputuskan (`+run.row.ID+`)`); err != nil {
		return err
	}
	return s.notifyMaker(ctx, tx, q, run.row, "Sistem", decisionExpired, run.today)
}

// recordStepDecision stores the decision on the current step. A step that another call decided first
// answers 409.
func (s *Service) recordStepDecision(ctx context.Context, q *store.Queries, run decisionRun, approve bool, note string) error {
	status := store.SettingsStepStatusApproved
	if !approve {
		status = store.SettingsStepStatusRejected
	}
	n, err := q.DecideChangeStep(ctx, store.DecideChangeStepParams{
		Status: status, DecidedBy: text(run.user.ID), Note: optionalText(note), ChangeID: run.row.ID, StepOrder: run.row.CurrentStep,
	})
	if err != nil {
		return fmt.Errorf("decide change step: %w", err)
	}
	if n == 0 {
		return conflict("Perubahan sudah diputuskan")
	}
	return nil
}

// rejectChange ends the change as rejected and tells the maker (BR15, BR17).
func (s *Service) rejectChange(ctx context.Context, tx pgx.Tx, q *store.Queries, run decisionRun) error {
	if err := s.finishChange(ctx, q, run.row.ID, store.SettingsChangeStatusRejected); err != nil {
		return err
	}
	if err := s.notifyMaker(ctx, tx, q, run.row, run.checkerName, decisionRejected, run.today); err != nil {
		return err
	}
	return s.finishDecision(ctx, tx, q, run, "ditolak")
}

// approveStep moves an approved step on: to the next waiting step, or, after the last one, to the apply.
func (s *Service) approveStep(ctx context.Context, tx pgx.Tx, q *store.Queries, run decisionRun) error {
	steps, err := q.ListChangeSteps(ctx, run.row.ID)
	if err != nil {
		return fmt.Errorf("list change steps: %w", err)
	}
	next := slices.IndexFunc(steps, func(st store.ListChangeStepsRow) bool {
		return st.StepOrder > run.row.CurrentStep && st.Status == store.SettingsStepStatusWaiting
	})
	if next >= 0 {
		return s.advanceToStep(ctx, tx, q, run, steps[next])
	}
	return s.applyApproved(ctx, tx, q, run)
}

// advanceToStep makes the next step current and starts it (BR23, BR25).
func (s *Service) advanceToStep(ctx context.Context, tx pgx.Tx, q *store.Queries, run decisionRun, nextStep store.ListChangeStepsRow) error {
	row := run.row
	n, err := q.AdvanceChange(ctx, store.AdvanceChangeParams{ID: row.ID, CurrentStep: nextStep.StepOrder})
	if err != nil {
		return fmt.Errorf("advance change: %w", err)
	}
	if n == 0 {
		return conflict("Perubahan sudah diputuskan")
	}
	err = s.startStep(ctx, tx, q, row.ID, store.ListWorkflowStepsRow{
		StepOrder: nextStep.StepOrder, ApproverPermission: text(nextStep.ApproverPermission),
		EscalationPermission: nextStep.EscalationPermission, Condition: nextStep.Condition, TimeLimitHours: nextStep.TimeLimitHours,
	}, row.MakerID, row.RowCompanyID, row.TargetName, run.today)
	if err != nil {
		return err
	}
	return s.finishDecision(ctx, tx, q, run, "disetujui pada langkah "+strconv.Itoa(int(row.CurrentStep)))
}

// applyApproved applies the change after its last approval, ends it as approved, and tells the maker (BR14).
func (s *Service) applyApproved(ctx context.Context, tx pgx.Tx, q *store.Queries, run decisionRun) error {
	row := run.row
	who := historyWho{
		makerID: row.MakerID, makerEmail: row.MakerEmail, checkerID: run.user.ID, checkerEmail: run.user.Email, changeID: row.ID,
	}
	if err := s.applyChange(ctx, q, row, who); err != nil {
		return err
	}
	if err := s.finishChange(ctx, q, row.ID, store.SettingsChangeStatusApproved); err != nil {
		return err
	}
	if err := s.notifyMaker(ctx, tx, q, row, run.checkerName, decisionApproved, run.today); err != nil {
		return err
	}
	return s.finishDecision(ctx, tx, q, run, "disetujui")
}

// finishDecision stores the idempotent result, writes the activity log, and loads the response.
func (s *Service) finishDecision(ctx context.Context, tx pgx.Tx, q *store.Queries, run decisionRun, what string) error {
	if err := run.req.finish(ctx, q, resultChange, run.row.ID); err != nil {
		return err
	}
	if err := s.logActivityFor(ctx, tx, run.row.RowCompanyID, activity.Update, `Perubahan "`+run.row.TargetKey+`" `+what); err != nil {
		return err
	}
	detail, err := s.loadDetail(ctx, q, run.scope, run.user, run.row.ID)
	if err != nil {
		return err
	}
	*run.out = detail
	return nil
}

func (s *Service) finishChange(ctx context.Context, q *store.Queries, id string, status store.SettingsChangeStatus) error {
	n, err := q.FinishChange(ctx, store.FinishChangeParams{ID: id, Status: status})
	if err != nil {
		return fmt.Errorf("finish change: %w", err)
	}
	if n == 0 {
		return conflict("Perubahan sudah diputuskan")
	}
	return nil
}

// currentStep reads the waiting step that a decision targets. A change that is not pending has none.
func (s *Service) currentStep(ctx context.Context, q *store.Queries, row store.ListChangesRow) (store.ListChangeStepsRow, error) {
	if row.Status == store.SettingsChangeStatusExpired {
		return store.ListChangeStepsRow{}, errChangeExpired()
	}
	if row.Status != store.SettingsChangeStatusPending {
		return store.ListChangeStepsRow{}, conflict("Perubahan sudah diputuskan")
	}
	steps, err := q.ListChangeSteps(ctx, row.ID)
	if err != nil {
		return store.ListChangeStepsRow{}, fmt.Errorf("list change steps: %w", err)
	}
	i := slices.IndexFunc(steps, func(st store.ListChangeStepsRow) bool { return st.StepOrder == row.CurrentStep })
	if i < 0 || steps[i].Status != store.SettingsStepStatusWaiting {
		return store.ListChangeStepsRow{}, conflict("Perubahan sudah diputuskan")
	}
	return steps[i], nil
}

// checkDecidable refuses the maker (BR15) and an account that does not hold the step (403).
func checkDecidable(user auth.User, scope companyScope, row store.ListChangesRow, step store.ListChangeStepsRow) error {
	if row.MakerID == user.ID {
		return httpx.Forbidden("Pembuat perubahan tidak dapat memutuskan perubahannya sendiri", "")
	}
	if !holdsStep(user, scope, row.RowCompanyID, step) {
		return httpx.Forbidden("Anda tidak berwenang memutuskan langkah ini", "")
	}
	return nil
}

func cleanNote(raw *string) (string, error) {
	if raw == nil {
		return "", nil
	}
	note := strings.TrimSpace(*raw)
	if utf8.RuneCountInString(note) > 500 {
		return "", invalid("too_big", "Catatan maksimal 500 karakter", "note")
	}
	return note, nil
}

// checkPassword verifies the password of the checker again before an approval (BR16). A wrong password
// answers 401 and the session stays. A missing password is a validation error.
func (s *Service) checkPassword(ctx context.Context, q *store.Queries, accountID string, password *string) error {
	if password == nil || *password == "" {
		return invalid("required", "Kata sandi wajib diisi", "password")
	}
	hash, err := q.GetAccountPassword(ctx, accountID)
	if err != nil {
		return fmt.Errorf("get account password: %w", err)
	}
	valid, err := auth.VerifyPassword(hash, *password)
	if err != nil {
		// A stored hash that cannot be parsed is a server fault, never a wrong password.
		return fmt.Errorf("verify account password: %w", err)
	}
	if !valid {
		return httpx.Unauthorized("Kata sandi salah", httpx.CodePasswordIncorrect)
	}
	return nil
}
