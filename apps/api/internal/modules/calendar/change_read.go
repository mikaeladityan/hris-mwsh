package calendar

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The worklist scopes of api.md endpoint 8.
const (
	scopeWaitingMe = "waiting_me"
	scopeMine      = "mine"
	scopeDecided   = "decided"
)

// NamedRef is an id with a display name.
type NamedRef struct {
	ID   string
	Name string
}

// ChangeListInput is the query of the worklist. An empty Scope means "mine".
type ChangeListInput struct {
	Scope string
	Page  int
	Take  int
}

// ChangeListItem is one row of the worklist.
type ChangeListItem struct {
	ID          string
	Calendar    NamedRef
	Maker       *NamedRef
	Origin      string
	SubmittedAt time.Time
	ItemCount   int
	CurrentStep *int
	Status      string
}

// ChangeCounts are the numbers on the tabs of the worklist.
type ChangeCounts struct {
	WaitingMe int
	Mine      int
	Decided   int
}

// ChangeListPage is one page of a worklist scope with the counts of all scopes.
type ChangeListPage struct {
	Items  []ChangeListItem
	Counts ChangeCounts
	Page   int
	Take   int
	Total  int
}

// ListChanges lists the requests of the companies in the access list of the actor (BR16, ADR 0035). The scopes:
//
//   - waiting_me: PENDING requests whose current step key the actor holds (the escalation key after the due time),
//     where the actor is not the maker (BR7, BR11);
//   - mine: the requests that the actor made, in any status;
//   - decided: the requests where the actor decided a step.
//
// The counts cover the three scopes in the same company scope.
func (s *Service) ListChanges(ctx context.Context, in ChangeListInput) (ChangeListPage, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return ChangeListPage{}, err
	}
	switch in.Scope {
	case "":
		in.Scope = scopeMine
	case scopeWaitingMe, scopeMine, scopeDecided:
	default:
		return ChangeListPage{}, fieldIssue("scope", "Scope harus waiting_me, mine, atau decided")
	}
	if in.Page < 1 {
		in.Page = 1
	}
	if in.Take < 1 {
		in.Take = defaultTake
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return ChangeListPage{}, err
	}
	q := store.New(s.pool)
	now := pgtype.Timestamptz{Time: s.now(), Valid: true}
	companyIDs := scope.IDs
	if companyIDs == nil {
		companyIDs = []string{}
	}
	perms := user.Perms
	if perms == nil {
		perms = []string{}
	}
	counts, err := q.CountChangeWorklist(ctx, store.CountChangeWorklistParams{
		AccountID: user.ID, IsSystem: user.IsSystem, Perms: perms, Now: now, AllCompanies: scope.All, CompanyIds: companyIDs,
	})
	if err != nil {
		return ChangeListPage{}, fmt.Errorf("count changes: %w", err)
	}
	rows, err := q.ListChangeWorklist(ctx, store.ListChangeWorklistParams{
		Scope: in.Scope, SkipRows: int32((in.Page - 1) * in.Take), TakeRows: int32(in.Take), //nolint:gosec // the list window is capped by httpx.MaxListWindow
		AccountID: user.ID, IsSystem: user.IsSystem, Perms: perms, Now: now, AllCompanies: scope.All, CompanyIds: companyIDs,
	})
	if err != nil {
		return ChangeListPage{}, fmt.Errorf("list changes: %w", err)
	}

	page := ChangeListPage{
		Items: make([]ChangeListItem, 0, len(rows)), Page: in.Page, Take: in.Take,
		Counts: ChangeCounts{WaitingMe: int(counts.WaitingMe), Mine: int(counts.Mine), Decided: int(counts.Decided)},
	}
	switch in.Scope {
	case scopeWaitingMe:
		page.Total = page.Counts.WaitingMe
	case scopeMine:
		page.Total = page.Counts.Mine
	default:
		page.Total = page.Counts.Decided
	}
	for _, r := range rows {
		item := ChangeListItem{
			ID: r.ID, Calendar: NamedRef{ID: r.CalendarID, Name: r.CalendarName}, Origin: string(r.Origin),
			SubmittedAt: r.SubmittedAt.Time.UTC(), ItemCount: int(r.ItemCount), Status: string(r.Status),
		}
		if r.MakerAccountID.Valid {
			item.Maker = &NamedRef{ID: r.MakerAccountID.String, Name: r.MakerName}
		}
		if r.CurrentStep > 0 {
			n := int(r.CurrentStep)
			item.CurrentStep = &n
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

// DayTypeRef is a day type with its code.
type DayTypeRef struct {
	ID   string
	Code string
	Name string
}

// SourceValue is what the holiday source gave for an entry (BR26).
type SourceValue struct {
	Date    time.Time
	DayKind string
	Name    string
}

// ItemEntry is the current state of the entry that an item touches.
type ItemEntry struct {
	ID        string
	Date      time.Time
	Effect    string
	WorkFrom  *string
	WorkUntil *string
	Name      string
	Status    string
	Origin    string
	DayType   DayTypeRef
	Source    *SourceValue
}

// ChangeItemDetail is one item of a request as the detail shows it.
type ChangeItemDetail struct {
	Seq             int
	Action          string
	EntryID         *string
	EntryDate       *time.Time
	Effect          *string
	WorkFrom        *string
	WorkUntil       *string
	Name            *string
	DayType         *DayTypeRef
	EmployeeTypeIDs []string
	Entry           *ItemEntry
	Result          *string
}

// ChangeStepDetail is one step of a request as the detail shows it.
type ChangeStepDetail struct {
	Order              int
	ApproverPermission string
	Status             string
	DueAt              *time.Time
	DecidedBy          *NamedRef
	DecidedAt          *time.Time
	Reason             *string
}

// SourceRunRef is the run that made a SYNC request.
type SourceRunRef struct {
	ID         string
	FinishedAt *time.Time
}

// ChangeDetail is a request with its items, steps, proposer, and decider (api.md endpoint 10).
type ChangeDetail struct {
	ID          string
	Calendar    NamedRef
	Status      string
	Origin      string
	Reason      string
	SubmittedAt time.Time
	DecidedAt   *time.Time
	Maker       *NamedRef
	Decider     *NamedRef
	SourceRun   *SourceRunRef
	ItemCount   int
	CurrentStep *int
	CanDecide   bool
	Items       []ChangeItemDetail
	Steps       []ChangeStepDetail
}

// GetChange reads one request of a company in the access list (404 otherwise). CanDecide is true for a holder of
// the current step key (or the escalation key after the due time) who is not the maker, while the request is
// PENDING. The decider of an APPROVED request is the approver of its last step; of a REJECTED request, the rejecter.
func (s *Service) GetChange(ctx context.Context, id string) (ChangeDetail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return ChangeDetail{}, err
	}
	if _, err := s.loadChange(ctx, user, id); err != nil {
		return ChangeDetail{}, err
	}
	q := store.New(s.pool)
	header, err := q.GetChangeDetailHeader(ctx, id)
	if err != nil {
		return ChangeDetail{}, fmt.Errorf("get change detail %s: %w", id, err)
	}
	steps, err := q.ListChangeStepsDetail(ctx, id)
	if err != nil {
		return ChangeDetail{}, fmt.Errorf("list steps of %s: %w", id, err)
	}
	items, err := q.ListChangeItemsDetail(ctx, id)
	if err != nil {
		return ChangeDetail{}, fmt.Errorf("list items of %s: %w", id, err)
	}
	current, err := q.ListChangeSteps(ctx, id)
	if err != nil {
		return ChangeDetail{}, fmt.Errorf("list current steps of %s: %w", id, err)
	}

	out := ChangeDetail{
		ID: header.ID, Calendar: NamedRef{ID: header.CalendarID, Name: header.CalendarName}, Status: string(header.Status),
		Origin: string(header.Origin), Reason: header.Reason, SubmittedAt: header.SubmittedAt.Time.UTC(),
		DecidedAt: timeOf(header.DecidedAt), ItemCount: int(header.ItemCount),
		Items: make([]ChangeItemDetail, 0, len(items)), Steps: make([]ChangeStepDetail, 0, len(steps)),
	}
	if header.MakerAccountID.Valid {
		out.Maker = &NamedRef{ID: header.MakerAccountID.String, Name: header.MakerName}
	}
	if header.SourceRunID.Valid {
		out.SourceRun = &SourceRunRef{ID: header.SourceRunID.String, FinishedAt: timeOf(header.RunFinishedAt)}
	}
	for _, st := range current {
		if st.Status != store.CalendarStepStatusWAITING {
			continue
		}
		n := int(st.StepOrder)
		out.CurrentStep = &n
		out.CanDecide = header.Status == store.CalendarChangeStatusPENDING && header.MakerAccountID.String != user.ID && s.mayDecide(user, st)
		break
	}
	for _, st := range steps {
		step := ChangeStepDetail{
			Order: int(st.StepOrder), ApproverPermission: st.ApproverPermission, Status: string(st.Status),
			DueAt: timeOf(st.DueAt), DecidedAt: timeOf(st.DecidedAt),
		}
		if st.Reason.Valid {
			reason := st.Reason.String
			step.Reason = &reason
		}
		if st.DecidedBy.Valid {
			step.DecidedBy = &NamedRef{ID: st.DecidedBy.String, Name: st.DeciderName}
			// Steps come in order: the last decider of the right kind wins.
			if st.Status == store.CalendarStepStatusREJECTED || header.Status == store.CalendarChangeStatusAPPROVED {
				out.Decider = step.DecidedBy
			}
		}
		out.Steps = append(out.Steps, step)
	}
	result := itemResult(header.Status)
	for _, it := range items {
		out.Items = append(out.Items, itemDetail(it, result))
	}
	return out, nil
}

// itemResult is the outcome of every item after the decision of the request. A PENDING request has none.
func itemResult(status store.CalendarChangeStatus) *string {
	var text string
	switch status {
	case store.CalendarChangeStatusAPPROVED:
		text = "APPLIED"
	case store.CalendarChangeStatusREJECTED, store.CalendarChangeStatusEXPIRED, store.CalendarChangeStatusCANCELLED, store.CalendarChangeStatusSUPERSEDED:
		text = string(status)
	default:
		return nil
	}
	return &text
}

func timeOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}

func textOf(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

func dayOfPtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	v := dayOf(d)
	return &v
}

func itemDetail(it store.ListChangeItemsDetailRow, result *string) ChangeItemDetail {
	out := ChangeItemDetail{
		Seq: int(it.Seq), Action: string(it.Action), EntryID: textOf(it.EntryID), EntryDate: dayOfPtr(it.EntryDate),
		WorkFrom: clockText(it.WorkFrom), WorkUntil: clockText(it.WorkUntil), Name: textOf(it.Name),
		EmployeeTypeIDs: it.EmployeeTypeIds, Result: result,
	}
	if out.EmployeeTypeIDs == nil {
		out.EmployeeTypeIDs = []string{}
	}
	if it.Effect.Valid {
		v := string(it.Effect.CalendarEffect)
		out.Effect = &v
	}
	if it.DayTypeID.Valid {
		out.DayType = &DayTypeRef{ID: it.DayTypeID.String, Code: it.DayTypeCode.String, Name: it.DayTypeName.String}
	}
	if it.EntryID.Valid && it.EStatus.Valid && it.EEffect.Valid && it.EOrigin.Valid && it.EDate.Valid && it.EDayTypeID.Valid {
		entry := &ItemEntry{
			ID: it.EntryID.String, Date: dayOf(it.EDate), Effect: string(it.EEffect.CalendarEffect),
			WorkFrom: clockText(it.EWorkFrom), WorkUntil: clockText(it.EWorkUntil), Name: it.EName.String,
			Status: string(it.EStatus.CalendarEntryStatus), Origin: string(it.EOrigin.CalendarEntryOrigin),
			DayType: DayTypeRef{ID: it.EDayTypeID.String, Code: it.EDayTypeCode.String, Name: it.EDayTypeName.String},
		}
		if it.ESourceDate.Valid && it.ESourceName.Valid && it.ESourceDayKind.Valid {
			entry.Source = &SourceValue{Date: dayOf(it.ESourceDate), DayKind: string(it.ESourceDayKind.CalendarSourceDayKind), Name: it.ESourceName.String}
		}
		out.Entry = entry
	}
	return out
}
