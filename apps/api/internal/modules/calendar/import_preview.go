package calendar

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// EntryImportLimits reads the three caps of BR45 from Settings. The code holds no cap (BR21): a value out of range is
// a configuration fault, not a user error.
func (s *Service) EntryImportLimits(ctx context.Context) (EntryImportLimits, error) {
	today := s.businessToday()
	read := func(key settings.Key, min, max int) (int, error) {
		got, err := s.limits.Resolve(ctx, s.pool, key, settings.Subject{}, today)
		if err != nil {
			return 0, fmt.Errorf("read %s: %w", key, err)
		}
		var n int
		if err := json.Unmarshal(got.Value, &n); err != nil || n < min || n > max {
			return 0, fmt.Errorf("read %s: value %s is not %d to %d", key, got.Value, min, max)
		}
		return n, nil
	}
	rows, err := read(hrsettings.KeyCalendarImportMaxRows, 1, 2000)
	if err != nil {
		return EntryImportLimits{}, err
	}
	items, err := read(hrsettings.KeyCalendarImportMaxItems, 1, maxChangeItems)
	if err != nil {
		return EntryImportLimits{}, err
	}
	kib, err := read(hrsettings.KeyCalendarImportMaxFileKiB, 16, 2048)
	if err != nil {
		return EntryImportLimits{}, err
	}
	return EntryImportLimits{MaxRows: rows, MaxItems: items, MaxFileKiB: kib}, nil
}

// PreviewEntryImport checks every row of the table and stores a `previewed` run of the actor (BR40 to BR47). It
// reads the database in a fixed number of batched queries, however many rows the file has (D09). A row with an error
// does not stop the preview. The run keeps the valid rows, grouped by target calendar, with the reason.
func (s *Service) PreviewEntryImport(ctx context.Context, table *csvimport.Table, reason string) (contract.EntryImportPreview, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.EntryImportPreview{}, err
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxReasonRunes {
		return contract.EntryImportPreview{}, fieldIssue("reason", fmt.Sprintf("Alasan harus 1 sampai %d karakter", maxReasonRunes))
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return contract.EntryImportPreview{}, err
	}
	limits, err := s.EntryImportLimits(ctx)
	if err != nil {
		return contract.EntryImportPreview{}, err
	}

	rows := make([]entryImportRow, len(table.Rows))
	for i, r := range table.Rows {
		rows[i] = entryRowOf(table, r)
	}
	lk, err := s.loadImportLookups(ctx, scope, rows, earliestDate(rows, s.businessToday()))
	if err != nil {
		return contract.EntryImportPreview{}, err
	}

	issues := csvimport.NewIssues(0)
	var candidates []*entryCandidate
	for i, r := range table.Rows {
		if c := evaluateEntryRow(table, r, rows[i], lk, issues); c != nil {
			candidates = append(candidates, c)
		}
	}

	accepted, err := s.compareEntryRows(ctx, candidates, limits.MaxItems, issues)
	if err != nil {
		return contract.EntryImportPreview{}, err
	}
	return s.storeEntryPreview(ctx, user.ID, table, reason, lk, accepted, issues)
}

// earliestDate is the first date among the rows that parse, or the fallback. The assignment read starts there.
func earliestDate(rows []entryImportRow, fallback time.Time) time.Time {
	first := fallback
	for _, r := range rows {
		if d, err := time.Parse(time.DateOnly, r.Date); err == nil && d.Before(first) {
			first = d
		}
	}
	return first
}

// compareEntryRows runs the checks that compare rows, in file order: a repeated calendar, date, and overlapping
// scope (DUPLICATE_IN_FILE), a live entry of the calendar (ENTRY_EXISTS, BR10), and the cap of rows for one calendar
// (ITEM_LIMIT, BR45). It reads the live entries of all calendars in one query. It returns the rows that pass.
func (s *Service) compareEntryRows(ctx context.Context, candidates []*entryCandidate, maxItems int, issues *csvimport.Issues) ([]*entryCandidate, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	calendarSet, dateSet := uniqueSet{}, map[time.Time]bool{}
	for _, c := range candidates {
		calendarSet.add(c.Calendar.ID)
		dateSet[c.date] = true
	}
	dates := make([]time.Time, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	rows, err := store.New(s.pool).ListLiveEntryScopesOfCalendars(ctx, store.ListLiveEntryScopesOfCalendarsParams{
		CalendarIds: calendarSet.list(), Dates: dateArgs(dates),
	})
	if err != nil {
		return nil, fmt.Errorf("list live entries: %w", err)
	}
	live := liveByCalendarDate(rows)

	placed := map[string][][]string{} // calendar and date → the scope lists of the accepted rows
	perCalendar := map[string]int{}
	var accepted []*entryCandidate
	for _, c := range candidates {
		key := calendarDateKey(c.Calendar.ID, c.date)
		fail := func(code string, params map[string]string) {
			issues.Add(csvimport.Issue{Row: c.Row.Number, Column: colDate, Code: code, Severity: csvimport.SeverityError, Params: params})
		}
		switch {
		case overlapsAny(c.Scopes, placed[key]):
			fail(entryIssueDuplicate, nil)
			continue
		case overlapsLive(c.Scopes, live[key]):
			fail(entryIssueEntryExists, nil)
			continue
		case perCalendar[c.Calendar.ID] >= maxItems:
			fail(entryIssueItemLimit, map[string]string{"max": intString(maxItems)})
			continue
		}
		placed[key] = append(placed[key], c.Scopes)
		perCalendar[c.Calendar.ID]++
		accepted = append(accepted, c)
		if c.Shared {
			issues.Add(csvimport.Issue{Row: c.Row.Number, Column: colLocation, Code: entryIssueSharedCalendar, Severity: csvimport.SeverityWarning})
		}
	}
	return accepted, nil
}

func overlapsAny(scopes []string, others [][]string) bool {
	for _, o := range others {
		if scopesOverlap(scopes, o) {
			return true
		}
	}
	return false
}

func overlapsLive(scopes []string, entries []liveEntry) bool {
	for _, e := range entries {
		if scopesOverlap(scopes, e.Scopes) {
			return true
		}
	}
	return false
}

// storeEntryPreview builds the groups and the answer and stores the run with the payload of the valid rows.
func (s *Service) storeEntryPreview(ctx context.Context, accountID string, table *csvimport.Table, reason string, lk *importLookups, accepted []*entryCandidate, issues *csvimport.Issues) (contract.EntryImportPreview, error) {
	byCalendar := map[string]*entryImportGroup{}
	refs := map[string]*entryCandidate{}
	sample := []contract.ImportSampleRow{}
	for _, c := range accepted {
		g, ok := byCalendar[c.Calendar.ID]
		if !ok {
			g = &entryImportGroup{CalendarID: c.Calendar.ID, CompanyID: c.Company.ID}
			byCalendar[c.Calendar.ID] = g
			refs[c.Calendar.ID] = c
		}
		g.Items = append(g.Items, entryImportItem{
			Row: c.Row.Number, Date: c.Item.EntryDate, Effect: c.Item.Effect, DayTypeID: c.Item.DayTypeID, Name: c.Item.Name,
			WorkFrom: c.Item.WorkFrom, WorkUntil: c.Item.WorkUntil, EmployeeTypeIDs: c.Item.EmployeeTypes,
		})
		if len(sample) < sampleRowCount {
			cells := make(map[string]string, len(table.Headers))
			for i, h := range table.Headers {
				cells[h] = c.Row.cells[i]
			}
			sample = append(sample, contract.ImportSampleRow{RowNumber: c.Row.Number, Cells: cells})
		}
	}
	ids := make([]string, 0, len(byCalendar))
	for id := range byCalendar {
		ids = append(ids, id)
	}
	sort.Strings(ids) // ascending calendar id: the order of the job (BR42)

	payload := entryImportPayload{Reason: reason, Groups: make([]entryImportGroup, 0, len(ids))}
	groups := make([]contract.EntryImportGroup, 0, len(ids))
	for _, id := range ids {
		g := byCalendar[id]
		ref := refs[id]
		payload.Groups = append(payload.Groups, *g)
		var group contract.EntryImportGroup
		group.Calendar.Id, group.Calendar.Name = ref.Calendar.ID, ref.Calendar.Name
		group.Company.Id, group.Company.Code = ref.Company.ID, ref.Company.Code
		group.ItemCount = len(g.Items)
		group.Flow = approvalFlowBody(lk.flows[ref.Company.ID])
		groups = append(groups, group)
	}

	runID := importrun.NewID()
	expires := s.now().Add(importrun.PreviewTTL)
	body := contract.EntryImportPreview{
		ImportId: runID, TotalRows: len(table.Rows), ValidRows: len(accepted), ErrorRows: issues.ErrorRows(), WarningRows: issues.WarningRows(),
		Issues: importIssuesBody(issues), IssuesTotal: issues.Total(), Headers: table.Headers, SampleRows: sample,
		Groups: groups, ExpiresAt: jsontime.Time(expires),
	}
	previewJSON, err := json.Marshal(body)
	if err != nil {
		return contract.EntryImportPreview{}, err
	}
	var payloadJSON json.RawMessage
	if len(accepted) > 0 {
		if payloadJSON, err = json.Marshal(payload); err != nil {
			return contract.EntryImportPreview{}, err
		}
	}
	if _, err := importrun.NewStore(s.pool).WithClock(s.now).Create(ctx, s.pool, importrun.CreateParams{
		ID: runID, Scope: importrun.Scope{Module: importModule, ImportType: entryImportType, OwnerAccountID: accountID},
		TotalRows: len(accepted), ChunkTotal: len(groups), Preview: previewJSON, Payload: payloadJSON,
	}); err != nil {
		return contract.EntryImportPreview{}, err
	}
	return body, nil
}
