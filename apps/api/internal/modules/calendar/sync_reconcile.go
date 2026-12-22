package calendar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
)

// reconcileResult is what one calendar adds to the counts of the run.
type reconcileResult struct {
	requests         int
	skippedOverrides int
	skippedPast      int
}

// reconcileCalendar runs BR34 for one calendar that follows the source, inside the promotion transaction. The lock
// order is the one of the final approval and the expiry job (BR39): the calendar lock, then the pending request row,
// then its step rows. It supersedes the pending SYNC request, diffs the snapshot with the live entries (never with
// pending requests), and creates one new request when the diff has an item.
func (s *Service) reconcileCalendar(ctx context.Context, tx pgx.Tx, q *store.Queries, runID string, cal store.ListFollowingCalendarsRow, snap snapshot) (reconcileResult, error) {
	if err := q.TakeCalendarLock(ctx, store.TakeCalendarLockParams{Namespace: calendarLockNamespace, CalendarID: cal.ID}); err != nil {
		return reconcileResult{}, fmt.Errorf("take calendar lock %s: %w", cal.ID, err)
	}
	if err := s.supersedePendingSync(ctx, tx, q, cal); err != nil {
		return reconcileResult{}, err
	}

	from := time.Date(int(snap.years[0]), time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(int(snap.years[len(snap.years)-1]), time.December, 31, 0, 0, 0, 0, time.UTC)
	liveRows, err := q.ListLiveSourceEntries(ctx, store.ListLiveSourceEntriesParams{CalendarID: cal.ID, FromDate: dateArg(from), ToDate: dateArg(to)})
	if err != nil {
		return reconcileResult{}, fmt.Errorf("list live source entries of %s: %w", cal.ID, err)
	}
	protectedRows, err := q.ListProtectedSourceDates(ctx, store.ListProtectedSourceDatesParams{CalendarID: cal.ID, FromDate: dateArg(from), ToDate: dateArg(to)})
	if err != nil {
		return reconcileResult{}, fmt.Errorf("list protected dates of %s: %w", cal.ID, err)
	}
	begun, err := s.mostAdvancedLocalDate(ctx, q, cal.CompanyID)
	if err != nil {
		return reconcileResult{}, err
	}

	in := diffInput{days: snap.days, years: snap.years, dayTypes: snap.dayTypes, begun: begun, protected: map[string]bool{}}
	for _, r := range liveRows {
		in.live = append(in.live, liveSource{ID: r.ID, Date: dayOf(r.EntryDate), Name: r.Name, Kind: string(r.SourceDayKind.CalendarSourceDayKind)})
	}
	for _, d := range protectedRows {
		in.protected[dayOf(d).Format(time.DateOnly)] = true
	}
	out := diffCalendar(in)
	res := reconcileResult{skippedOverrides: out.skippedOverrides, skippedPast: out.skippedPast}
	if len(out.items) == 0 {
		return res, nil
	}
	if len(out.items) > maxSyncItems {
		return reconcileResult{}, syncFail(SyncCodeTooManyItems, "calendar %s has %d items, the limit is %d", cal.ID, len(out.items), maxSyncItems)
	}
	if err := s.createSyncRequest(ctx, tx, q, runID, cal, out.items); err != nil {
		return reconcileResult{}, err
	}
	res.requests = 1
	return res, nil
}

// supersedePendingSync gives the pending SYNC request of the calendar the status SUPERSEDED. Its open steps become
// SKIPPED and the holders of its first step key are told (BR34, BR36). A calendar with none changes nothing.
func (s *Service) supersedePendingSync(ctx context.Context, tx pgx.Tx, q *store.Queries, cal store.ListFollowingCalendarsRow) error {
	id, err := q.LockPendingSyncChange(ctx, cal.ID)
	if isNoRows(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock pending sync request of %s: %w", cal.ID, err)
	}
	if _, err := q.LockChangeSteps(ctx, id); err != nil {
		return fmt.Errorf("lock steps of %s: %w", id, err)
	}
	if err := q.CloseOpenChangeSteps(ctx, store.CloseOpenChangeStepsParams{Status: store.CalendarStepStatusSKIPPED, ChangeID: id}); err != nil {
		return fmt.Errorf("skip steps of %s: %w", id, err)
	}
	if err := s.endChange(ctx, q, id, store.CalendarChangeStatusSUPERSEDED); err != nil {
		return err
	}
	if err := s.sendAdvanced(ctx, tx, ChangeAdvancedEvent{ChangeID: id, CalendarID: cal.ID, CompanyID: cal.CompanyID, Outcome: OutcomeSuperseded}); err != nil {
		return err
	}
	return s.logActivity(ctx, tx, fmt.Sprintf("Calendar sync request superseded for %q", cal.Name))
}

// createSyncRequest writes the SYNC request: no maker, the run id, the items, and the steps of the effective flow
// (frozen here, BR6). It then queues the notification of the first step (J02).
func (s *Service) createSyncRequest(ctx context.Context, tx pgx.Tx, q *store.Queries, runID string, cal store.ListFollowingCalendarsRow, items []changeItem) error {
	company := cal.CompanyID
	wf, err := approval.EffectiveWorkflow(ctx, tx, hrsettings.ProcessCalendarChangeApproval, &company, s.businessToday())
	if errors.Is(err, approval.ErrNoWorkflow) || (err == nil && len(wf.Steps) == 0) {
		return syncFail(SyncCodeNoApprovalFlow, "company %s has no approval flow for calendar changes", company)
	}
	if err != nil {
		return err
	}
	now := s.now()
	changeID, err := q.InsertSyncChange(ctx, store.InsertSyncChangeParams{
		CalendarID: cal.ID, SourceRunID: pgtype.Text{String: runID, Valid: true}, Reason: syncReason,
		WorkflowVersionID: wf.VersionID, SubmittedAt: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("insert sync change for %s: %w", cal.ID, err)
	}
	for i, it := range items {
		if err := q.InsertChangeItem(ctx, itemParams(changeID, i+1, it)); err != nil {
			return fmt.Errorf("insert sync item %d of %s: %w", i+1, changeID, err)
		}
	}
	for i, step := range wf.Steps {
		if err := q.InsertChangeStep(ctx, stepParams(changeID, "", step, i == 0, now)); err != nil {
			return fmt.Errorf("insert sync step %d of %s: %w", step.Order, changeID, err)
		}
	}
	if s.notifier != nil {
		out, err := readChange(ctx, q, changeID)
		if err != nil {
			return err
		}
		event := ChangeSubmittedEvent{ChangeID: changeID, CalendarID: cal.ID, CompanyID: company, FirstStep: out.Steps[0]}
		if err := s.notifier.ChangeSubmitted(ctx, tx, event); err != nil {
			return fmt.Errorf("queue the sync notification: %w", err)
		}
	}
	return s.logActivity(ctx, tx, fmt.Sprintf("Calendar sync request created for %q (run %s, %d items)", cal.Name, runID, len(items)))
}

// liveSource is a live entry of the origin SOURCE. Name is the entry name, which equals the source name that the
// last approved request wrote (cut to the entry limit).
type liveSource struct {
	ID   string
	Date time.Time
	Name string
	Kind string
}

// diffInput is everything that the diff reads. It holds no I/O, so the rules of BR25 and BR35 are plain tests.
type diffInput struct {
	days      []SourceDay
	years     []int32
	dayTypes  map[string]string // source kind -> day type id
	live      []liveSource      // live SOURCE entries, in date order
	protected map[string]bool   // protected dates of BR35, as YYYY-MM-DD
	begun     time.Time         // the most advanced local date of the company (BR8)
}

type diffResult struct {
	items            []changeItem
	skippedOverrides int
	skippedPast      int
}

// diffCalendar compares the snapshot with the live SOURCE entries of the covered years (BR25):
//
//   - a source day with no live entry is an ADD;
//   - a source day whose name or kind differs from the live entry is a CHANGE (only the changed field is set);
//   - a live SOURCE entry that the source no longer lists is a REMOVE.
//
// A protected date gets no item and counts in skippedOverrides (BR27, BR35). A date that has begun at a location gets
// no item and counts in skippedPast (BR8, C-AC53). A date that needs no item counts nowhere. The items are in date
// order. The entry name limit is 100 characters, so the source name is cut before it is compared or stored.
func diffCalendar(in diffInput) diffResult {
	covered := map[int]bool{}
	for _, y := range in.years {
		covered[int(y)] = true
	}
	liveByDate := map[string]liveSource{}
	for _, l := range in.live {
		if _, ok := liveByDate[l.Date.Format(time.DateOnly)]; !ok {
			liveByDate[l.Date.Format(time.DateOnly)] = l
		}
	}

	type candidate struct {
		date time.Time
		item changeItem
	}
	var res diffResult
	var found []candidate
	consider := func(date time.Time, item changeItem) {
		switch {
		case in.protected[date.Format(time.DateOnly)]:
			res.skippedOverrides++
		case !date.After(in.begun):
			res.skippedPast++
		default:
			found = append(found, candidate{date, item})
		}
	}

	listed := map[string]bool{}
	for _, d := range in.days {
		key := d.Date.Format(time.DateOnly)
		listed[key] = true
		name := truncateRunes(d.Name, itemNameRunes)
		live, ok := liveByDate[key]
		switch {
		case !ok:
			consider(d.Date, changeItem{Action: ActionAdd, EntryDate: key, Effect: "OFF", DayTypeID: in.dayTypes[d.Kind], Name: name})
		case live.Name != name || live.Kind != d.Kind:
			item := changeItem{Action: ActionChange, EntryID: live.ID}
			if live.Name != name {
				item.Name = name
			}
			if live.Kind != d.Kind {
				item.DayTypeID = in.dayTypes[d.Kind]
			}
			consider(d.Date, item)
		}
	}
	for _, l := range in.live {
		if covered[l.Date.Year()] && !listed[l.Date.Format(time.DateOnly)] {
			consider(l.Date, changeItem{Action: ActionRemove, EntryID: l.ID})
		}
	}

	slices.SortStableFunc(found, func(a, b candidate) int { return a.date.Compare(b.date) })
	for _, c := range found {
		res.items = append(res.items, c.item)
	}
	return res
}
