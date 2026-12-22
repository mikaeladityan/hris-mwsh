package privacynotice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	platformnotice "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Error codes of api.md → Error codes that a decision raises.
const (
	codeSelfApproval   = "SELF_APPROVAL"
	codeStepNotCurrent = "STEP_NOT_CURRENT"

	maxReasonLength = 500

	// KindPublishNotify is the River kind of the job that notifies the audience of a publication (plan N8, J01).
	// T28 adds the worker; the final approval inserts the job with InsertTx. A kind name is stored in river_job.
	KindPublishNotify = "privacy_notice_publish_notify"

	decisionLabelApproved = "disetujui"
	decisionLabelRejected = "ditolak"
)

// PublishNotifyArgs is the payload of the publication job: the id of the version only (J04).
type PublishNotifyArgs struct {
	VersionID string `json:"version_id"`
}

// Kind is the job kind name.
func (PublishNotifyArgs) Kind() string { return KindPublishNotify }

// InsertOpts makes one job for each version: a second publish never happens, and a retry is the same job.
func (PublishNotifyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: escalationAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// ApproveStep approves the current step of a version in review (api.md endpoint 7). The last approval publishes the
// version in the same transaction (BR7).
func (s *Service) ApproveStep(ctx context.Context, id string) (Version, error) {
	return s.decide(ctx, id, approval.DecisionApprove, "")
}

// RejectStep rejects the current step (api.md endpoint 8). The reason is 1 to 500 characters. The version returns to
// DRAFT, the later steps are skipped, and the next submit starts a new round at step 1 (BR4).
func (s *Service) RejectStep(ctx context.Context, id, reason string) (Version, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxReasonLength || !utf8.ValidString(reason) || strings.ContainsRune(reason, 0) {
		return Version{}, httpx.Validation("Alasan penolakan harus 1 sampai 500 karakter", nil)
	}
	return s.decide(ctx, id, approval.DecisionReject, reason)
}

// decide runs one decision in one transaction. The version row is locked first (the lock order of the submit), the
// current step is the first WAITING step of the current round, and the step is closed with a conditional update, so
// two parallel decisions on one step have one winner (D12, D14). The pure approval.Advance states the rule that the
// update enforces.
//
// The actor must hold the key of the step. After the due time, the holder of the escalation key may decide too
// (BR17). The author never decides: the answer is 403 SELF_APPROVAL, also for an author that holds the key (BR4).
func (s *Service) decide(ctx context.Context, id string, decision approval.Decision, reason string) (Version, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Version{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Version{}, err
	}
	if err := requireVisible(ctx, store.New(s.pool), scope, id); err != nil {
		return Version{}, err
	}

	var out Version
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		locked, err := q.LockVersionForUpdate(ctx, id)
		if isNoRows(err) {
			return notFoundVersion()
		}
		if err != nil {
			return err
		}
		if err := requireVisible(ctx, q, scope, id); err != nil {
			return err
		}
		if locked.Status != store.PrivacyNoticeStatusINREVIEW {
			return stepNotCurrent()
		}
		v, err := readVersion(ctx, q, id)
		if err != nil {
			return err
		}
		rows, err := q.ListStepsOfRound(ctx, store.ListStepsOfRoundParams{VersionID: id, Round: int32(v.SubmitRound)}) //nolint:gosec // the submit round is a small count of submits
		if err != nil {
			return err
		}
		current, ok := currentStep(rows)
		if !ok {
			return stepNotCurrent()
		}
		if user.ID == v.AuthorAccountID {
			return httpx.Forbidden("Pembuat versi tidak boleh memutuskan langkah peninjauannya sendiri", codeSelfApproval)
		}
		if !s.mayDecide(user, current) {
			if holdsClosedStep(user, rows) {
				// The actor holds the key of a step that a parallel decision closed first: the step it meant is
				// no longer current, which is a 409 and not a refusal of its permission (P-AC5).
				return stepNotCurrent()
			}
			return httpx.Forbidden("Anda tidak memegang izin langkah ini", "")
		}
		states := make([]approval.StepState, len(rows))
		for i, r := range rows {
			states[i] = approval.StepState{Order: int(r.StepOrder), Status: approval.StepStatus(r.Status)}
		}
		result, err := approval.Advance(approval.Input{
			Steps: states, Order: int(current.StepOrder), Decision: decision, ActorID: user.ID, MakerID: v.AuthorAccountID,
		})
		if err != nil {
			return mapAdvanceError(err)
		}

		round := int32(v.SubmitRound) //nolint:gosec // the submit round is a small count of submits
		status, kind, label := store.PrivacyNoticeStepStatusAPPROVED, store.PrivacyNoticeDecisionKindAPPROVED, decisionLabelApproved
		if decision == approval.DecisionReject {
			status, kind, label = store.PrivacyNoticeStepStatusREJECTED, store.PrivacyNoticeDecisionKindREJECTED, decisionLabelRejected
		}
		n, err := q.DecideStep(ctx, store.DecideStepParams{
			Status: status, ActorAccountID: pgtype.Text{String: user.ID, Valid: true},
			VersionID: id, Round: round, StepOrder: current.StepOrder,
		})
		if err != nil {
			return fmt.Errorf("decide step: %w", err)
		}
		if n == 0 {
			return stepNotCurrent() // a parallel decision closed the step first
		}
		if err := q.InsertDecision(ctx, store.InsertDecisionParams{
			VersionID: id, Round: round, StepOrder: current.StepOrder, ActorAccountID: user.ID, Decision: kind,
			Reason: db.TextOrNull(reason),
		}); err != nil {
			return fmt.Errorf("insert decision: %w", err)
		}

		today := s.businessToday()
		checker, err := q.GetAccountName(ctx, user.ID)
		if err != nil {
			return fmt.Errorf("get checker name: %w", err)
		}
		vars := map[string]string{
			"checker_name": checker, "subject": v.Title, "step_order": fmt.Sprint(current.StepOrder), "decision": label,
		}
		switch result.Outcome {
		case approval.OutcomeRejected:
			if err := s.finishReject(ctx, tx, q, v, round, current.StepOrder, vars, today); err != nil {
				return err
			}
		case approval.OutcomeApproved:
			if err := s.finishPublish(ctx, tx, q, v, vars, today); err != nil {
				return err
			}
		default:
			if err := s.openNextStep(ctx, tx, q, v, round, result.NextOrder, rows, vars, today); err != nil {
				return err
			}
		}
		if out, err = readVersion(ctx, q, id); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Privacy notice %s step %d %s (round %d)", id, current.StepOrder, label, round))
	})
	return out, err
}

// finishReject skips the later steps, returns the version to DRAFT, and tells the author (BR4, BR17).
func (s *Service) finishReject(ctx context.Context, tx pgx.Tx, q *store.Queries, v Version, round int32, order int16,
	vars map[string]string, today time.Time) error {
	if err := q.SkipLaterSteps(ctx, store.SkipLaterStepsParams{VersionID: v.ID, Round: round, StepOrder: order}); err != nil {
		return fmt.Errorf("skip later steps: %w", err)
	}
	n, err := q.ReturnVersionToDraft(ctx, v.ID)
	if err != nil {
		return fmt.Errorf("return version to draft: %w", err)
	}
	if n == 0 {
		return stepNotCurrent()
	}
	return s.notifyTemplate(ctx, tx, q, hrsettings.TemplatePrivacyRejected, []string{v.AuthorAccountID}, vars, versionLink(v.ID), today)
}

// finishPublish sets PUBLISHED and the published time, inserts the job that notifies the audience with InsertTx
// (J02, BR16), and tells the author (BR7, BR17). The title, the body, and the hash stay as the submit fixed them; a
// database trigger refuses a later change.
func (s *Service) finishPublish(ctx context.Context, tx pgx.Tx, q *store.Queries, v Version, vars map[string]string, today time.Time) error {
	// BR13: an acknowledgement in flight waits for this commit and then sees the new current version.
	if err := q.TakePublishLock(ctx, platformnotice.PublishLockNamespace); err != nil {
		return fmt.Errorf("take publish lock: %w", err)
	}
	if _, err := q.PublishVersion(ctx, v.ID); err != nil {
		if isNoRows(err) {
			return stepNotCurrent()
		}
		return fmt.Errorf("publish version: %w", err)
	}
	if s.jobs != nil {
		if _, err := s.jobs.InsertTx(ctx, tx, PublishNotifyArgs{VersionID: v.ID}, nil); err != nil {
			return fmt.Errorf("insert publish notify job: %w", err)
		}
	}
	return s.notifyTemplate(ctx, tx, q, hrsettings.TemplatePrivacyPublished, []string{v.AuthorAccountID}, vars, versionLink(v.ID), today)
}

// openNextStep starts the time limit of the next step, inserts its escalation job, and tells the holders of its
// key (BR17). A step with no holder any more sends none: the escalation covers it.
func (s *Service) openNextStep(ctx context.Context, tx pgx.Tx, q *store.Queries, v Version, round int32, next int,
	rows []store.ListStepsOfRoundRow, vars map[string]string, today time.Time) error {
	if _, err := q.StartStep(ctx, store.StartStepParams{VersionID: v.ID, Round: round, StepOrder: int16(next)}); err != nil { //nolint:gosec // a step order is 1 to 3
		return fmt.Errorf("start step %d: %w", next, err)
	}
	var nextRow store.ListStepsOfRoundRow
	for _, r := range rows {
		if int(r.StepOrder) == next {
			nextRow = r
		}
	}
	if err := s.insertEscalationJob(ctx, tx, q, v.ID, round, approval.Step{Order: next, TimeLimitHours: int(nextRow.TimeLimitHours)}); err != nil {
		return err
	}
	companies := make([]string, len(v.Companies))
	for i, c := range v.Companies {
		companies[i] = c.ID
	}
	holders, err := approval.Holders(ctx, tx, nextRow.ApproverPermission, companies, v.AuthorAccountID)
	if err != nil {
		return err
	}
	return s.notifyTemplate(ctx, tx, q, hrsettings.TemplatePrivacyStepDecided, holders, vars, versionLink(v.ID), today)
}

// mayDecide reports whether the user holds the key of the step, or the escalation key once the step is past due.
func (s *Service) mayDecide(user auth.User, step store.ListStepsOfRoundRow) bool {
	if rbac.HasPerm(user, step.ApproverPermission) {
		return true
	}
	pastDue := step.DueAt.Valid && !step.DueAt.Time.After(s.now())
	return pastDue && step.EscalationPermission != "" && rbac.HasPerm(user, step.EscalationPermission)
}

// holdsClosedStep reports whether the user holds the key of a step of the round that is no longer WAITING.
func holdsClosedStep(user auth.User, rows []store.ListStepsOfRoundRow) bool {
	for _, r := range rows {
		if r.Status != store.PrivacyNoticeStepStatusWAITING && rbac.HasPerm(user, r.ApproverPermission) {
			return true
		}
	}
	return false
}

// currentStep is the first WAITING step of the round. A step is current only when every earlier step ended.
func currentStep(rows []store.ListStepsOfRoundRow) (store.ListStepsOfRoundRow, bool) {
	for _, r := range rows {
		if r.Status == store.PrivacyNoticeStepStatusWAITING {
			return r, true
		}
	}
	return store.ListStepsOfRoundRow{}, false
}

func mapAdvanceError(err error) error {
	switch {
	case errors.Is(err, approval.ErrSelfDecision):
		return httpx.Forbidden("Pembuat versi tidak boleh memutuskan langkah peninjauannya sendiri", codeSelfApproval)
	case errors.Is(err, approval.ErrStepNotWaiting), errors.Is(err, approval.ErrNotCurrent), errors.Is(err, approval.ErrUnknownStep):
		return stepNotCurrent()
	}
	return err
}

func stepNotCurrent() *httpx.AppError {
	return httpx.Conflict("Langkah ini bukan langkah yang sedang berjalan, atau versi tidak dalam peninjauan", codeStepNotCurrent, nil)
}
