package calendar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// entryRowSkip is a row that the job did not turn into an item, with its issue (BR47).
type entryRowSkip struct {
	Row          int
	Column, Code string
}

// groupOutcome is the result of one calendar group: the request that the group made (nil when it made none), the
// number of rows that became items, and the skipped rows.
type groupOutcome struct {
	Request *contract.EntryImportRequest
	Created int
	Skipped []entryRowSkip
}

func itemOf(it entryImportItem) changeItem {
	return changeItem{
		Action: ActionAdd, EntryDate: it.Date, Effect: it.Effect, DayTypeID: it.DayTypeID, Name: it.Name,
		WorkFrom: it.WorkFrom, WorkUntil: it.WorkUntil, EmployeeTypes: it.EmployeeTypeIDs,
	}
}

func skipAll(g entryImportGroup, column, code string) []entryRowSkip {
	out := make([]entryRowSkip, 0, len(g.Items))
	for _, it := range g.Items {
		out = append(out, entryRowSkip{Row: it.Row, Column: column, Code: code})
	}
	return out
}

// recheckGroup checks every row of a group again against the current state (BR47, BR8, BR10, BR43): the calendar is
// active, the date has not begun at a location of the company, the day type and the employee types are active, and
// no live entry of the calendar overlaps. A row that fails is skipped; the others are kept in file order. It reads
// only, so the caller chooses the transaction.
func (s *Service) recheckGroup(ctx context.Context, q *store.Queries, g entryImportGroup) (store.GetCalendarRowRow, []entryImportItem, []entryRowSkip, error) {
	cal, err := q.GetCalendarRow(ctx, g.CalendarID)
	if isNoRows(err) || (err == nil && !cal.Active) {
		return cal, nil, skipAll(g, colCalendar, entryIssueCalendarMissing), nil
	}
	if err != nil {
		return cal, nil, nil, fmt.Errorf("get calendar %s: %w", g.CalendarID, err)
	}
	begun, err := s.mostAdvancedLocalDate(ctx, q, cal.CompanyID)
	if err != nil {
		return cal, nil, nil, err
	}
	dayTypes, types, dates := uniqueSet{}, uniqueSet{}, []pgtype.Date{}
	for _, it := range g.Items {
		dayTypes.add(it.DayTypeID)
		for _, id := range it.EmployeeTypeIDs {
			types.add(id)
		}
		d, _ := time.Parse(time.DateOnly, it.Date)
		dates = append(dates, dateArg(d))
	}
	activeDayTypes, err := activeItems(ctx, q, kindDayType, dayTypes)
	if err != nil {
		return cal, nil, nil, err
	}
	activeTypes, err := activeItems(ctx, q, kindEmployeeType, types)
	if err != nil {
		return cal, nil, nil, err
	}
	liveRows, err := q.ListLiveEntryScopes(ctx, store.ListLiveEntryScopesParams{CalendarID: g.CalendarID, Dates: dates, EntryIds: []string{}})
	if err != nil {
		return cal, nil, nil, fmt.Errorf("list live entries: %w", err)
	}
	live := groupEntries(liveRows)

	var kept []entryImportItem
	var skipped []entryRowSkip
	for _, it := range g.Items {
		date, _ := time.Parse(time.DateOnly, it.Date)
		skip := func(column, code string) {
			skipped = append(skipped, entryRowSkip{Row: it.Row, Column: column, Code: code})
		}
		switch {
		case !date.After(begun):
			skip(colDate, entryIssueDateBegun)
		case !activeDayTypes[it.DayTypeID]:
			skip(colDayType, entryIssueDayTypeInvalid)
		case !allActive(activeTypes, it.EmployeeTypeIDs):
			skip(colEmployeeTypes, entryIssueTypeInvalid)
		case liveOverlap(live, date, scopeOf(it.EmployeeTypeIDs)):
			skip(colDate, entryIssueEntryExists)
		default:
			kept = append(kept, it)
		}
	}
	return cal, kept, skipped, nil
}

func activeItems(ctx context.Context, q *store.Queries, kind string, ids uniqueSet) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	found, err := q.ListActiveListItemIDs(ctx, store.ListActiveListItemIDsParams{Kind: kind, Ids: ids.list()})
	if err != nil {
		return nil, fmt.Errorf("list %s items: %w", kind, err)
	}
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}

func allActive(active map[string]bool, ids []string) bool {
	for _, id := range ids {
		if !active[id] {
			return false
		}
	}
	return true
}

func liveOverlap(live []liveEntry, date time.Time, scopes []string) bool {
	for _, e := range live {
		if e.Date.Equal(date) && scopesOverlap(scopes, e.Scopes) {
			return true
		}
	}
	return false
}

// writeEntryGroup makes the change request of one calendar group in the transaction of its chunk (BR42). The locks
// come in the order of the manual submit (D14): the account row, the idempotency lock, then the calendar lock. A
// request that an earlier attempt made (the key exists) is returned as it is and makes no second one (BR48). The
// rows are checked again under the calendar lock. A group with no row left makes no request.
func (s *Service) writeEntryGroup(ctx context.Context, tx pgx.Tx, ownerID, importID, reason string, g entryImportGroup) (groupOutcome, error) {
	q := store.New(tx)
	key := EntryImportRequestKey(importID, g.CalendarID)
	if _, err := q.LockAccountForRequest(ctx, ownerID); err != nil {
		if isNoRows(err) {
			return groupOutcome{}, fmt.Errorf("%w: the owner account %s no longer exists", importrun.ErrInvalidPayload, ownerID)
		}
		return groupOutcome{}, fmt.Errorf("lock request account: %w", err)
	}
	if err := q.TakeRequestLock(ctx, store.TakeRequestLockParams{Namespace: requestLockNamespace, RequestKey: ownerID + ":" + key}); err != nil {
		return groupOutcome{}, fmt.Errorf("take request lock: %w", err)
	}
	if out, found, err := s.recoverGroup(ctx, q, ownerID, importID, g); err != nil || found {
		return out, err
	}
	if err := q.TakeCalendarLock(ctx, store.TakeCalendarLockParams{Namespace: calendarLockNamespace, CalendarID: g.CalendarID}); err != nil {
		return groupOutcome{}, fmt.Errorf("take calendar lock: %w", err)
	}
	cal, kept, skipped, err := s.recheckGroup(ctx, q, g)
	if err != nil {
		return groupOutcome{}, err
	}
	out := groupOutcome{Skipped: skipped}
	if len(kept) == 0 {
		return out, nil
	}
	wf, err := approval.EffectiveWorkflow(ctx, tx, hrsettings.ProcessCalendarChangeApproval, &cal.CompanyID, s.businessToday())
	noFlow := errors.Is(err, approval.ErrNoWorkflow)
	if err != nil && !noFlow {
		return groupOutcome{}, err
	}
	if noFlow || len(wf.Steps) == 0 {
		return groupOutcome{Skipped: append(skipped, skipAll(entryImportGroup{Items: kept}, colCompany, entryIssueNoFlow)...)}, nil
	}
	email, err := q.GetAccountEmail(ctx, ownerID)
	if err != nil {
		return groupOutcome{}, fmt.Errorf("get the email of the owner: %w", err)
	}
	items := make([]changeItem, 0, len(kept))
	for _, it := range kept {
		items = append(items, itemOf(it))
	}
	hash, err := requestHash(g.CalendarID, reason, items)
	if err != nil {
		return groupOutcome{}, err
	}
	change, err := s.insertChange(ctx, tx, newChange{
		UserID: ownerID, CalendarID: g.CalendarID, CalendarName: cal.Name, CompanyID: cal.CompanyID, Reason: reason, Key: key, Hash: hash,
		Items: items, Workflow: wf, ActorEmail: email, Via: "import",
	})
	if err != nil {
		return groupOutcome{}, err
	}
	out.Created = len(items)
	out.Request = requestBody(change.ID, g.CalendarID, cal.Name, len(items))
	return out, nil
}

func requestBody(changeID, calendarID, calendarName string, items int) *contract.EntryImportRequest {
	r := &contract.EntryImportRequest{ChangeId: changeID, ItemCount: items}
	r.Calendar.Id, r.Calendar.Name = calendarID, calendarName
	return r
}

// recoverGroup finds the request that an earlier attempt made for the group by its key. It returns the outcome of that
// request: the item count, and as skipped the rows of the payload that have no item in it (BR48). The codes of those
// rows come from a new check; a row that passes now keeps the code ENTRY_EXISTS, because its item is missing.
func (s *Service) recoverGroup(ctx context.Context, q *store.Queries, ownerID, importID string, g entryImportGroup) (groupOutcome, bool, error) {
	row, err := q.GetCalendarRequest(ctx, store.GetCalendarRequestParams{AccountID: ownerID, IdempotencyKey: EntryImportRequestKey(importID, g.CalendarID)})
	if isNoRows(err) {
		return groupOutcome{}, false, nil
	}
	if err != nil {
		return groupOutcome{}, false, fmt.Errorf("get calendar request: %w", err)
	}
	made, err := q.ListChangeItemKeys(ctx, row.ChangeID)
	if err != nil {
		return groupOutcome{}, false, fmt.Errorf("list items of %s: %w", row.ChangeID, err)
	}
	have := map[string]int{}
	for _, m := range made {
		have[rowKey(dayOf(m.EntryDate).Format(time.DateOnly), m.Name.String, string(m.Effect.CalendarEffect))]++
	}
	var unmatched entryImportGroup
	unmatched.CalendarID = g.CalendarID
	for _, it := range g.Items {
		k := rowKey(it.Date, it.Name, it.Effect)
		if have[k] > 0 {
			have[k]--
			continue
		}
		unmatched.Items = append(unmatched.Items, it)
	}
	out := groupOutcome{Created: len(made)}
	cal, err := q.GetCalendarRow(ctx, g.CalendarID)
	if err != nil {
		return groupOutcome{}, false, fmt.Errorf("get calendar %s: %w", g.CalendarID, err)
	}
	out.Request = requestBody(row.ChangeID, g.CalendarID, cal.Name, len(made))
	if len(unmatched.Items) > 0 {
		_, _, skipped, err := s.recheckGroup(ctx, q, unmatched)
		if err != nil {
			return groupOutcome{}, false, err
		}
		seen := map[int]bool{}
		for _, sk := range skipped {
			seen[sk.Row] = true
		}
		for _, it := range unmatched.Items {
			if !seen[it.Row] {
				skipped = append(skipped, entryRowSkip{Row: it.Row, Column: colDate, Code: entryIssueEntryExists})
			}
		}
		out.Skipped = skipped
	}
	return out, true, nil
}

func rowKey(date, name, effect string) string { return date + "|" + name + "|" + effect }
