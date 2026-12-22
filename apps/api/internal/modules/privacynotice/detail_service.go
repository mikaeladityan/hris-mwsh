package privacynotice

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// This file holds the read side of the detail and the figures of the list (api.md endpoints 1 and 3): the steps of
// the current round, the decision history, the flow preview of a draft, the acknowledgement summary, and
// `can_decide`.

// StepView is a step of the current round.
type StepView struct {
	Round              int
	StepOrder          int
	ApproverPermission string
	Status             string
	DueAt              *time.Time
	DecidedBy          *Ref
	DecidedAt          *time.Time
}

// HistoryEntry is a decision of any round (BR22).
type HistoryEntry struct {
	Round     int
	StepOrder int
	Actor     *Ref
	Decision  string
	Reason    *string
	DecidedAt time.Time
}

// FlowStep is a step of the preview of the review chain.
type FlowStep struct {
	Order                int
	ApproverPermission   string
	EscalationPermission string
	TimeLimitHours       int
}

// FlowWarning marks a step that no active account can decide.
type FlowWarning struct {
	Code      string
	StepOrder int
}

// FlowPreview is the review chain that a submit would follow today, with its warnings.
type FlowPreview struct {
	Steps    []FlowStep
	Warnings []FlowWarning
}

// AckSummary is the acknowledgement figures of a published version. NotAcknowledged is the audience members with no
// acknowledgement of this version.
type AckSummary struct {
	AckCount        int
	AudienceCount   int
	NotAcknowledged int
}

// Detail is one version with the review data (api.md endpoint 3).
type Detail struct {
	Version
	Author        *Ref
	CurrentStep   *int
	AckCount      int
	AudienceCount *int
	Steps         []StepView
	History       []HistoryEntry
	// ApprovalFlow is set for a draft only.
	ApprovalFlow *FlowPreview
	// Ack is set for a published version only.
	Ack       *AckSummary
	CanDecide bool
}

// reviewKeys are the three keys that open the step routes (api.md endpoints 7 and 8).
var reviewKeys = []string{rbac.PrivacyNoticeReviewSecurity, rbac.PrivacyNoticeReviewLegal, rbac.PrivacyNoticeApprove}

// heldReviewKeys returns the keys that the user may use on a step: every key of the token, because the escalation
// key of a step is any key of the workflow in Settings, not only a review key (BR4, mayDecide). A system account
// passes every key, so it also gets the three review keys. It is never nil, so the SQL array is never NULL.
func heldReviewKeys(user auth.User) []string {
	held := append([]string{}, user.Perms...)
	if user.IsSystem {
		held = append(held, reviewKeys...)
	}
	return held
}

// GetDetail returns one version with its steps, history, flow preview, and acknowledgement summary. A version whose
// audience holds a company outside the access list answers 404 (BR18, P-AC11).
func (s *Service) GetDetail(ctx context.Context, id string) (Detail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Detail{}, err
	}
	v, err := s.GetVersion(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	q := store.New(s.pool)
	d := Detail{Version: v, Steps: []StepView{}, History: []HistoryEntry{}}

	if name, err := q.GetAccountName(ctx, v.AuthorAccountID); err == nil {
		d.Author = &Ref{ID: v.AuthorAccountID, Name: name}
	} else if !isNoRows(err) {
		return Detail{}, err
	}

	// The steps of the current round. A draft that was rejected still shows the round it ended; the history holds
	// every round.
	var rows []store.ListStepsForDetailRow
	if v.SubmitRound > 0 {
		rows, err = q.ListStepsForDetail(ctx, store.ListStepsForDetailParams{VersionID: id, Round: int32(v.SubmitRound)}) //nolint:gosec // the submit round is a small count of submits
		if err != nil {
			return Detail{}, err
		}
	}
	for _, r := range rows {
		step := StepView{
			Round: int(r.Round), StepOrder: int(r.StepOrder), ApproverPermission: r.ApproverPermission,
			Status: string(r.Status), DueAt: timePtr(r.DueAt), DecidedAt: timePtr(r.DecidedAt),
		}
		if r.DecidedByID.Valid {
			step.DecidedBy = &Ref{ID: r.DecidedByID.String, Name: r.DecidedByName}
		}
		d.Steps = append(d.Steps, step)
	}

	history, err := q.ListDecisionHistory(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	for _, h := range history {
		entry := HistoryEntry{
			Round: int(h.Round), StepOrder: int(h.StepOrder), Decision: string(h.Decision), DecidedAt: h.DecidedAt.Time.UTC(),
		}
		if h.Reason.Valid {
			reason := h.Reason.String
			entry.Reason = &reason
		}
		if h.ActorID.Valid {
			entry.Actor = &Ref{ID: h.ActorID.String, Name: h.ActorName}
		}
		d.History = append(d.History, entry)
	}

	summaries := []VersionSummary{{ID: id, Status: v.Status}}
	if err := s.addListFigures(ctx, q, summaries); err != nil {
		return Detail{}, err
	}
	d.CurrentStep, d.AckCount, d.AudienceCount = summaries[0].CurrentStep, summaries[0].AckCount, summaries[0].AudienceCount

	switch v.Status {
	case string(store.PrivacyNoticeStatusDRAFT):
		if d.ApprovalFlow, err = s.flowPreview(ctx, v, user); err != nil {
			return Detail{}, err
		}
	case string(store.PrivacyNoticeStatusPUBLISHED):
		sum, err := q.ListAudienceSummaries(ctx, store.ListAudienceSummariesParams{
			VersionIds: []string{id}, BusinessDate: dateOf(s.businessToday()),
		})
		if err != nil {
			return Detail{}, err
		}
		d.Ack = &AckSummary{AckCount: d.AckCount}
		if len(sum) == 1 {
			d.Ack.AudienceCount = int(sum[0].AudienceCount)
			d.Ack.NotAcknowledged = int(sum[0].AudienceCount - sum[0].AcknowledgedCount)
		}
	case string(store.PrivacyNoticeStatusINREVIEW):
		d.CanDecide = s.canDecide(user, v, rowsForDecision(rows))
	}
	return d, nil
}

// addListFigures fills CurrentStep, AckCount, and AudienceCount of the items with three statements for the whole
// page (D09). Each item needs its Status and ID.
func (s *Service) addListFigures(ctx context.Context, q *store.Queries, items []VersionSummary) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	steps, err := q.ListCurrentStepNumbers(ctx, ids)
	if err != nil {
		return err
	}
	acks, err := q.ListAckCounts(ctx, ids)
	if err != nil {
		return err
	}
	audiences, err := q.ListAudienceSummaries(ctx, store.ListAudienceSummariesParams{
		VersionIds: ids, BusinessDate: dateOf(s.businessToday()),
	})
	if err != nil {
		return err
	}
	stepOf := make(map[string]int, len(steps))
	for _, r := range steps {
		stepOf[r.VersionID] = int(r.StepOrder)
	}
	ackOf := make(map[string]int, len(acks))
	for _, r := range acks {
		ackOf[r.VersionID] = int(r.AckCount)
	}
	audienceOf := make(map[string]int, len(audiences))
	for _, r := range audiences {
		audienceOf[r.VersionID] = int(r.AudienceCount)
	}
	for i := range items {
		if n, ok := stepOf[items[i].ID]; ok {
			items[i].CurrentStep = &n
		}
		items[i].AckCount = ackOf[items[i].ID]
		if items[i].Status == string(store.PrivacyNoticeStatusPUBLISHED) {
			n := audienceOf[items[i].ID]
			items[i].AudienceCount = &n
		}
	}
	return nil
}

// flowPreview is the review chain that a submit would follow today. A step that no other account holds in the
// audience scope gets a NO_ACTIVE_HOLDER warning (BR5). With no workflow the preview is empty: the code holds no
// default flow (D01), and the submit answers 422.
func (s *Service) flowPreview(ctx context.Context, v Version, _ auth.User) (*FlowPreview, error) {
	flow := &FlowPreview{Steps: []FlowStep{}, Warnings: []FlowWarning{}}
	wf, err := approval.EffectiveWorkflow(ctx, s.pool, hrsettings.ProcessPrivacyNoticePublication, nil, s.businessToday())
	if errors.Is(err, approval.ErrNoWorkflow) {
		return flow, nil
	}
	if err != nil {
		return nil, err
	}
	companies := make([]string, len(v.Companies))
	for i, c := range v.Companies {
		companies[i] = c.ID
	}
	for _, step := range wf.Steps {
		flow.Steps = append(flow.Steps, FlowStep{
			Order: step.Order, ApproverPermission: step.ApproverPermission,
			EscalationPermission: step.EscalationPermission, TimeLimitHours: step.TimeLimitHours,
		})
		holders, err := approval.Holders(ctx, s.pool, step.ApproverPermission, companies, v.AuthorAccountID)
		if err != nil {
			return nil, err
		}
		if len(holders) == 0 {
			flow.Warnings = append(flow.Warnings, FlowWarning{Code: "NO_ACTIVE_HOLDER", StepOrder: step.Order})
		}
	}
	return flow, nil
}

// canDecide reports whether the user may approve or reject the version now: it is in review, the user is not the
// author, and the user holds the key of the current step (or its escalation key after the due time).
func (s *Service) canDecide(user auth.User, v Version, rows []store.ListStepsOfRoundRow) bool {
	if v.AuthorAccountID == user.ID {
		return false
	}
	current, ok := currentStep(rows)
	return ok && s.mayDecide(user, current)
}

// rowsForDecision converts the detail rows to the rows that the decision helpers read.
func rowsForDecision(rows []store.ListStepsForDetailRow) []store.ListStepsOfRoundRow {
	out := make([]store.ListStepsOfRoundRow, len(rows))
	for i, r := range rows {
		out[i] = store.ListStepsOfRoundRow{
			StepOrder: r.StepOrder, ApproverPermission: r.ApproverPermission, EscalationPermission: r.EscalationPermission,
			Status: r.Status, DueAt: r.DueAt,
		}
	}
	return out
}

// dateOf is a business date (a UTC midnight) as a SQL date.
func dateOf(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }
