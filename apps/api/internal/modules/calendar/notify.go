package calendar

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// systemMakerName is what a notification says for a request with no maker (BR36).
const systemMakerName = "Sistem (sinkronisasi)"

// Decision words of the template calendar.change_decided.
const (
	decisionApproved   = "disetujui"
	decisionRejected   = "ditolak"
	decisionExpired    = "kedaluwarsa"
	decisionCancelled  = "dibatalkan"
	decisionSuperseded = "digantikan oleh sinkronisasi terbaru"
)

// changeLink is the screen of a request.
func changeLink(id string) string { return "/calendar/changes/" + id }

// notifier writes the notifications of the change requests and schedules the escalation job. It implements
// ChangeNotifier and DecisionNotifier and runs in the transaction of the submit, the decision, or the job.
//
// The escalation job commits with its step, so a failed insert rolls the decision back (J02). A notification
// failure never does (BR17): the rows are written in a savepoint, and a failure rolls back the savepoint, is logged,
// and leaves the decision alone.
type notifier struct {
	log    *slog.Logger
	jobs   *river.Client[pgx.Tx]
	pusher *notify.Pusher
	now    func() time.Time
	zone   *time.Location
}

func newNotifier(d deps.Deps) *notifier {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	zoneName := d.Config.BusinessTimeZone
	if zoneName == "" {
		zoneName = defaultBusinessZone
	}
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &notifier{log: logger, jobs: d.Jobs, pusher: d.Pusher, now: now, zone: zone}
}

// NewNotifyingService builds the service with the real notifier: the escalation job and the notification rows.
func NewNotifyingService(d deps.Deps) *Service {
	n := newNotifier(d)
	return NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone).WithNotifier(n).WithDecisionNotifier(n).
		WithSourceSync(settings.NewReader(), d.Jobs, sourceFetcherOf(d))
}

// ChangeSubmitted schedules the escalation of the first step and tells the holders of its key (BR17).
func (n *notifier) ChangeSubmitted(ctx context.Context, tx pgx.Tx, event ChangeSubmittedEvent) error {
	if err := n.scheduleEscalation(ctx, tx, event.ChangeID, event.FirstStep); err != nil {
		return err
	}
	n.safely(ctx, tx, "submit", func(sp pgx.Tx) error {
		return n.tellHolders(ctx, sp, event.ChangeID, event.CalendarID, event.CompanyID, event.MakerID, event.FirstStep)
	})
	return nil
}

// ChangeAdvanced handles every other event of a request.
func (n *notifier) ChangeAdvanced(ctx context.Context, tx pgx.Tx, event ChangeAdvancedEvent) error {
	if event.Outcome == OutcomeStepOpened && event.NextStep != nil {
		if err := n.scheduleEscalation(ctx, tx, event.ChangeID, *event.NextStep); err != nil {
			return err
		}
	}
	n.safely(ctx, tx, strings.ToLower(event.Outcome), func(sp pgx.Tx) error { return n.advance(ctx, sp, event) })
	return nil
}

// safely runs fn in a savepoint. A failure is logged and rolled back to the savepoint, so the transaction goes on.
func (n *notifier) safely(ctx context.Context, tx pgx.Tx, what string, fn func(pgx.Tx) error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		n.log.WarnContext(ctx, "calendar notification skipped: no savepoint", "event", what, "error", err.Error())
		return
	}
	if err := fn(sp); err != nil {
		_ = sp.Rollback(ctx)
		n.log.WarnContext(ctx, "calendar notification failed", "event", what, "error", err.Error())
		return
	}
	if err := sp.Commit(ctx); err != nil {
		n.log.WarnContext(ctx, "calendar notification failed to commit", "event", what, "error", err.Error())
	}
}

// scheduleEscalation inserts the escalation job of a step that has an escalation key and a due time. The job runs
// at the due time; a rerun, a decided step, or a step that is not current changes nothing (J03).
func (n *notifier) scheduleEscalation(ctx context.Context, tx pgx.Tx, changeID string, step ChangeStep) error {
	if n.jobs == nil || step.EscalationPermission == nil || step.DueAt == nil {
		return nil
	}
	_, err := n.jobs.InsertTx(ctx, tx, StepEscalationArgs{ChangeID: changeID, StepOrder: int32(step.Order)}, &river.InsertOpts{ScheduledAt: *step.DueAt}) //nolint:gosec // a step order is a small count of steps
	if err != nil {
		return fmt.Errorf("insert escalation job: %w", err)
	}
	return nil
}

func (n *notifier) advance(ctx context.Context, tx pgx.Tx, e ChangeAdvancedEvent) error {
	switch e.Outcome {
	case OutcomeStepOpened:
		if e.NextStep == nil {
			return nil
		}
		return n.tellHolders(ctx, tx, e.ChangeID, e.CalendarID, e.CompanyID, e.MakerID, *e.NextStep)
	case OutcomeEscalated:
		if e.WaitingStep == nil || e.WaitingStep.EscalationPermission == nil {
			return nil
		}
		return n.tellEscalation(ctx, tx, e)
	case OutcomeApproved:
		return n.tellDecision(ctx, tx, e, decisionApproved)
	case OutcomeRejected:
		return n.tellDecision(ctx, tx, e, decisionRejected)
	case OutcomeExpired:
		return n.tellDecision(ctx, tx, e, decisionExpired)
	case OutcomeSuperseded:
		return n.tellDecision(ctx, tx, e, decisionSuperseded)
	case OutcomeCancelled:
		if err := n.tellDecision(ctx, tx, e, decisionCancelled); err != nil {
			return err
		}
		// The holders of the step that waited hear of the cancel too (BR17).
		if e.WaitingStep == nil {
			return nil
		}
		holders, err := approval.Holders(ctx, tx, e.WaitingStep.ApproverPermission, []string{e.CompanyID}, e.MakerID)
		if err != nil {
			return err
		}
		return n.sendDecided(ctx, tx, e, decisionCancelled, holders)
	}
	return nil
}

// tellHolders tells the holders of the key of the step that a request waits for them. The maker is left out (BR7).
func (n *notifier) tellHolders(ctx context.Context, tx pgx.Tx, changeID, calendarID, companyID, makerID string, step ChangeStep) error {
	holders, err := approval.Holders(ctx, tx, step.ApproverPermission, []string{companyID}, makerID)
	if err != nil {
		return err
	}
	q := store.New(tx)
	vars, err := n.vars(ctx, q, calendarID, makerID, "")
	if err != nil {
		return err
	}
	vars["step_order"] = fmt.Sprint(step.Order)
	return n.send(ctx, tx, q, hrsettings.TemplateCalendarChangeSubmitted, holders, vars, changeLink(changeID))
}

func (n *notifier) tellEscalation(ctx context.Context, tx pgx.Tx, e ChangeAdvancedEvent) error {
	holders, err := approval.Holders(ctx, tx, *e.WaitingStep.EscalationPermission, []string{e.CompanyID}, e.MakerID)
	if err != nil {
		return err
	}
	q := store.New(tx)
	vars, err := n.vars(ctx, q, e.CalendarID, e.MakerID, "")
	if err != nil {
		return err
	}
	vars["step_order"] = fmt.Sprint(e.WaitingStep.Order)
	return n.send(ctx, tx, q, hrsettings.TemplateCalendarStepEscalated, holders, vars, changeLink(e.ChangeID))
}

// tellDecision tells the maker how the request ended. A request with no maker tells the holders of the key of its
// first step inside the company scope, at the time of the event (BR36).
func (n *notifier) tellDecision(ctx context.Context, tx pgx.Tx, e ChangeAdvancedEvent, decision string) error {
	q := store.New(tx)
	recipients := []string{e.MakerID}
	if e.MakerID == "" {
		steps, err := q.ListChangeSteps(ctx, e.ChangeID)
		if err != nil {
			return fmt.Errorf("list steps of %s: %w", e.ChangeID, err)
		}
		if len(steps) == 0 {
			return nil
		}
		recipients, err = approval.Holders(ctx, tx, steps[0].ApproverPermission, []string{e.CompanyID}, e.ActorID)
		if err != nil {
			return err
		}
	}
	return n.sendDecided(ctx, tx, e, decision, recipients)
}

// sendDecided writes the decided template to the recipients.
func (n *notifier) sendDecided(ctx context.Context, tx pgx.Tx, e ChangeAdvancedEvent, decision string, recipients []string) error {
	q := store.New(tx)
	vars, err := n.vars(ctx, q, e.CalendarID, e.MakerID, e.ActorID)
	if err != nil {
		return err
	}
	vars["decision"] = decision
	return n.send(ctx, tx, q, hrsettings.TemplateCalendarChangeDecided, recipients, vars, changeLink(e.ChangeID))
}

// vars are the placeholders that the templates allow: maker_name, checker_name, and subject (the calendar name).
func (n *notifier) vars(ctx context.Context, q *store.Queries, calendarID, makerID, checkerID string) (map[string]string, error) {
	cal, err := q.GetCalendarRow(ctx, calendarID)
	if err != nil {
		return nil, fmt.Errorf("get calendar %s: %w", calendarID, err)
	}
	vars := map[string]string{"maker_name": systemMakerName, "checker_name": "Sistem", "subject": cal.Name}
	if makerID != "" {
		if vars["maker_name"], err = displayName(ctx, q, makerID); err != nil {
			return nil, err
		}
	}
	if checkerID != "" {
		if vars["checker_name"], err = displayName(ctx, q, checkerID); err != nil {
			return nil, err
		}
	}
	return vars, nil
}

func displayName(ctx context.Context, q *store.Queries, accountID string) (string, error) {
	name, err := q.GetAccountDisplayName(ctx, accountID)
	if isNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get account name %s: %w", accountID, err)
	}
	return name, nil
}

// send writes one notification per account from the template that is in force today (Settings BR25). An empty list
// writes nothing. A missing template is an error: the catalog sync seeds one per key.
func (n *notifier) send(ctx context.Context, tx pgx.Tx, q *store.Queries, key string, accountIDs []string, vars map[string]string, link string) error {
	ids := make([]string, 0, len(accountIDs))
	for _, id := range accountIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	today := civilDate(n.now().In(n.zone))
	tpl, err := q.GetEffectiveTemplateVersion(ctx, store.GetEffectiveTemplateVersionParams{TemplateKey: key, OnDate: pgtype.Date{Time: today, Valid: true}})
	if isNoRows(err) {
		return fmt.Errorf("template %q has no effective version", key)
	}
	if err != nil {
		return fmt.Errorf("get template %q: %w", key, err)
	}
	title := truncateRunes(renderText(tpl.Title, vars), 200)
	return n.pusher.InsertAndPush(ctx, tx, today, ids, title, renderText(tpl.Body, vars), link)
}

// renderText fills the {placeholder} marks of a template.
func renderText(text string, vars map[string]string) string {
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
