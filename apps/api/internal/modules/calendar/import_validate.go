package calendar

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The codes of `EntryImportIssueCode` (api.md endpoint 22). The platform adds FORMULA_CHARACTER.
const (
	entryIssueRequired        = "REQUIRED_MISSING"
	entryIssueCompanyNotFound = "COMPANY_NOT_FOUND"
	entryIssueCalendarMissing = "CALENDAR_NOT_FOUND"
	entryIssueLocationMissing = "LOCATION_NOT_FOUND"
	entryIssueNoCalendar      = "NO_CALENDAR"
	entryIssueTargetMismatch  = "TARGET_MISMATCH"
	entryIssueSharedCalendar  = "LOCATION_SHARED_CALENDAR"
	entryIssueDateInvalid     = "DATE_INVALID"
	entryIssueDateBegun       = "DATE_BEGUN"
	entryIssueEffectInvalid   = "EFFECT_INVALID"
	entryIssueDayTypeInvalid  = "DAY_TYPE_INVALID"
	entryIssueNameInvalid     = "NAME_INVALID"
	entryIssueTimeInvalid     = "TIME_INVALID"
	entryIssueTimeRequired    = "TIME_REQUIRED"
	entryIssueTimeNotAllowed  = "TIME_NOT_ALLOWED"
	entryIssueTimeOrder       = "TIME_ORDER"
	entryIssueTypeInvalid     = "EMPLOYEE_TYPE_INVALID"
	entryIssueDuplicate       = "DUPLICATE_IN_FILE"
	entryIssueEntryExists     = "ENTRY_EXISTS"
	entryIssueItemLimit       = "ITEM_LIMIT"
	entryIssueNoFlow          = "NO_APPROVAL_FLOW"
)

type companyRef struct{ ID, Code string }

type calendarRef struct {
	ID, CompanyID, Name string
	IsDefault           bool
}

type assignmentRef struct {
	CalendarID string
	Start      time.Time
	End        *time.Time // nil: unbounded
}

// importLookups is everything the rows need from the database, read once for the whole file (D09).
type importLookups struct {
	companies   map[string]companyRef             // upper-case code → company in the access list
	calendars   map[string]map[string]calendarRef // company id → lower-case name → active calendar
	defaults    map[string]calendarRef            // company id → default calendar
	locations   map[string]map[string]string      // company id → upper-case code → location id
	locCount    map[string]int                    // company id → number of active and inactive locations
	assignments map[string][]assignmentRef        // location id → assignments, by start date
	dayTypes    map[string]string                 // code → id
	empTypes    map[string]string                 // code → id
	begun       map[string]time.Time              // company id → most advanced local date (BR8)
	flows       map[string]*ApprovalFlow          // company id → effective flow; nil when none
}

// loadImportLookups runs the batched reads for the codes of the file. A company outside the access list is left out,
// so it is the same as an unknown code (BR41, ADR 0035).
func (s *Service) loadImportLookups(ctx context.Context, scope rbac.Scope, rows []entryImportRow, fromDate time.Time) (*importLookups, error) {
	q := store.New(s.pool)
	lk := &importLookups{
		companies: map[string]companyRef{}, calendars: map[string]map[string]calendarRef{}, defaults: map[string]calendarRef{},
		locations: map[string]map[string]string{}, locCount: map[string]int{}, assignments: map[string][]assignmentRef{},
		dayTypes: map[string]string{}, empTypes: map[string]string{}, begun: map[string]time.Time{}, flows: map[string]*ApprovalFlow{},
	}

	companyCodes, dayCodes, typeCodes := uniqueSet{}, uniqueSet{}, uniqueSet{}
	for _, r := range rows {
		if r.Company != "" {
			companyCodes.add(strings.ToUpper(r.Company))
		}
		if r.DayType != "" {
			dayCodes.add(r.DayType)
		}
		for _, c := range splitCodes(r.EmployeeTypes) {
			typeCodes.add(c)
		}
	}

	var companyIDs []string
	if len(companyCodes) > 0 {
		found, err := q.ListCompaniesByCode(ctx, companyCodes.list())
		if err != nil {
			return nil, fmt.Errorf("list companies: %w", err)
		}
		for _, c := range found {
			if scope.Allows(c.ID) {
				lk.companies[c.Code] = companyRef{ID: c.ID, Code: c.Code}
				companyIDs = append(companyIDs, c.ID)
			}
		}
	}
	if len(companyIDs) > 0 {
		if err := s.loadCompanyLookups(ctx, q, lk, companyIDs, fromDate); err != nil {
			return nil, err
		}
	}
	for kind, pair := range map[string]struct {
		codes uniqueSet
		into  map[string]string
	}{kindDayType: {dayCodes, lk.dayTypes}, kindEmployeeType: {typeCodes, lk.empTypes}} {
		if len(pair.codes) == 0 {
			continue
		}
		items, err := q.ListActiveListItemsByCode(ctx, store.ListActiveListItemsByCodeParams{Kind: kind, Codes: pair.codes.list()})
		if err != nil {
			return nil, fmt.Errorf("list %s items: %w", kind, err)
		}
		for _, it := range items {
			pair.into[it.Code] = it.ID
		}
	}
	return lk, nil
}

// loadCompanyLookups reads the calendars, locations, assignments, time zones, and approval flows of the companies.
func (s *Service) loadCompanyLookups(ctx context.Context, q *store.Queries, lk *importLookups, companyIDs []string, fromDate time.Time) error {
	cals, err := q.ListActiveCalendarsOfCompanies(ctx, companyIDs)
	if err != nil {
		return fmt.Errorf("list calendars: %w", err)
	}
	for _, c := range cals {
		ref := calendarRef{ID: c.ID, CompanyID: c.CompanyID, Name: c.Name, IsDefault: c.IsDefault}
		if lk.calendars[c.CompanyID] == nil {
			lk.calendars[c.CompanyID] = map[string]calendarRef{}
		}
		lk.calendars[c.CompanyID][strings.ToLower(c.Name)] = ref
		if c.IsDefault {
			lk.defaults[c.CompanyID] = ref
		}
	}
	locs, err := q.ListLocationsOfCompanies(ctx, companyIDs)
	if err != nil {
		return fmt.Errorf("list locations: %w", err)
	}
	for _, l := range locs {
		if lk.locations[l.CompanyID] == nil {
			lk.locations[l.CompanyID] = map[string]string{}
		}
		lk.locations[l.CompanyID][strings.ToUpper(l.Code)] = l.ID
		lk.locCount[l.CompanyID]++
	}
	assigns, err := q.ListOpenAssignmentsOfCompanies(ctx, store.ListOpenAssignmentsOfCompaniesParams{CompanyIds: companyIDs, FromDate: dateArg(fromDate)})
	if err != nil {
		return fmt.Errorf("list assignments: %w", err)
	}
	for _, a := range assigns {
		ref := assignmentRef{CalendarID: a.CalendarID, Start: dayOf(a.StartDate)}
		if a.EndDate.Valid {
			end := dayOf(a.EndDate)
			ref.End = &end
		}
		lk.assignments[a.LocationID] = append(lk.assignments[a.LocationID], ref)
	}

	zones, err := q.ListActiveLocationZonesOfCompanies(ctx, companyIDs)
	if err != nil {
		return fmt.Errorf("list location zones: %w", err)
	}
	for _, id := range companyIDs {
		lk.begun[id] = s.businessToday()
	}
	hasZone := map[string]bool{}
	for _, z := range zones {
		zone, err := time.LoadLocation(z.TimeZone)
		if err != nil {
			return fmt.Errorf("location of company %s has an unknown time zone %q: %w", z.CompanyID, z.TimeZone, err)
		}
		today := civilDate(s.now().In(zone))
		if !hasZone[z.CompanyID] || today.After(lk.begun[z.CompanyID]) {
			lk.begun[z.CompanyID] = today
		}
		hasZone[z.CompanyID] = true
	}
	// One flow read per company, not per row (BR46).
	for _, id := range companyIDs {
		flow, err := s.approvalFlow(ctx, id, s.businessToday())
		if err != nil {
			return err
		}
		if flow != nil && len(flow.Steps) == 0 {
			flow = nil
		}
		lk.flows[id] = flow
	}
	return nil
}

// entryCandidate is a row that passed every check that needs no other row. The second pass adds the checks that
// compare rows (duplicates, live entries, the item cap).
type entryCandidate struct {
	Row      entryImportRow
	Company  companyRef
	Calendar calendarRef
	Item     changeItem
	Shared   bool
	Scopes   []string
	date     time.Time
}

// rowIssues adds the issues of one row and remembers whether it got an error.
type rowIssues struct {
	list   *csvimport.Issues
	number int
	failed bool
}

func (ri *rowIssues) fail(column, code string, params map[string]string) {
	ri.failed = true
	ri.list.Add(csvimport.Issue{Row: ri.number, Column: column, Code: code, Severity: csvimport.SeverityError, Params: params})
}

// evaluateEntryRow runs every check of one row that needs only the lookups (BR41, BR43, BR45, BR46). It returns nil
// when the row has an error issue. Issues never hold cell text (platform BR26).
func evaluateEntryRow(table *csvimport.Table, raw csvimport.Row, row entryImportRow, lk *importLookups, list *csvimport.Issues) *entryCandidate {
	ri := &rowIssues{list: list, number: row.Number}
	before := list.Total()
	csvimport.CheckRow(table, raw, list)
	ri.failed = list.Total() > before

	for _, req := range []struct{ column, value string }{
		{colCompany, row.Company}, {colDate, row.Date}, {colEffect, row.Effect}, {colDayType, row.DayType}, {colName, row.Name},
	} {
		if req.value == "" {
			ri.fail(req.column, entryIssueRequired, nil)
		}
	}

	var company companyRef
	if row.Company != "" {
		ref, ok := lk.companies[strings.ToUpper(row.Company)]
		if !ok {
			ri.fail(colCompany, entryIssueCompanyNotFound, nil)
		}
		company = ref
	}

	var date time.Time
	if row.Date != "" {
		d, err := time.Parse(time.DateOnly, row.Date)
		if err != nil {
			ri.fail(colDate, entryIssueDateInvalid, nil)
		} else {
			date = d
		}
	}

	var cal calendarRef
	shared := false
	if company.ID != "" {
		if lk.flows[company.ID] == nil {
			ri.fail(colCompany, entryIssueNoFlow, nil)
		}
		var ok bool
		cal, shared, ok = resolveTarget(row, company, date, lk, ri)
		if !ok {
			cal = calendarRef{}
		}
		if !date.IsZero() && !date.After(lk.begun[company.ID]) {
			ri.fail(colDate, entryIssueDateBegun, nil)
		}
	}

	item, ok := buildEntryItem(row, date, lk, ri)
	if ri.failed || !ok || cal.ID == "" {
		return nil
	}
	return &entryCandidate{Row: row, Company: company, Calendar: cal, Item: item, Shared: shared, Scopes: scopeOf(item.EmployeeTypes), date: date}
}

// buildEntryItem resolves the codes and runs the one item check that the manual submit uses (BR43).
func buildEntryItem(row entryImportRow, date time.Time, lk *importLookups, ri *rowIssues) (changeItem, bool) {
	dayTypeID := ""
	if row.DayType != "" {
		id, ok := lk.dayTypes[row.DayType]
		if !ok {
			ri.fail(colDayType, entryIssueDayTypeInvalid, nil)
		}
		dayTypeID = id
	}
	var typeIDs []string
	for _, code := range splitCodes(row.EmployeeTypes) {
		id, ok := lk.empTypes[code]
		if !ok {
			ri.fail(colEmployeeTypes, entryIssueTypeInvalid, nil)
			break
		}
		typeIDs = append(typeIDs, id)
	}
	if ri.failed || date.IsZero() {
		return changeItem{}, false
	}
	effect := strings.ToUpper(row.Effect)
	in := ChangeItemInput{
		Action: ActionAdd, EntryDate: &date, Effect: &effect, DayTypeID: &dayTypeID, Name: &row.Name, EmployeeTypeIDs: typeIDs,
	}
	if row.WorkFrom != "" {
		in.WorkFrom = &row.WorkFrom
	}
	if row.WorkUntil != "" {
		in.WorkUntil = &row.WorkUntil
	}
	item, fault := checkItem(in)
	if fault != nil {
		column, code := entryIssueOfFault(fault)
		ri.fail(column, code, nil)
		return changeItem{}, false
	}
	return item, true
}

// entryIssueOfFault names the column and the code of a row issue for a fault of the shared item check.
func entryIssueOfFault(f *itemFault) (column, code string) {
	switch f.Kind {
	case faultName:
		return colName, entryIssueNameInvalid
	case faultEffect:
		return colEffect, entryIssueEffectInvalid
	case faultTimeRequired:
		return colWorkFrom, entryIssueTimeRequired
	case faultTimeNotAllowed:
		return colWorkFrom, entryIssueTimeNotAllowed
	case faultTimeInvalid:
		if f.Field == "work_until" {
			return colWorkUntil, entryIssueTimeInvalid
		}
		return colWorkFrom, entryIssueTimeInvalid
	case faultTimeOrder:
		return colWorkUntil, entryIssueTimeOrder
	case faultTypes:
		return colEmployeeTypes, entryIssueTypeInvalid
	default:
		return colName, entryIssueRequired
	}
}

// resolveTarget finds the target calendar of a row (BR41). It returns the calendar, whether the row gets the warning
// LOCATION_SHARED_CALENDAR, and false when it added an error. A date that did not parse leaves a location target
// unresolved, because the assignment depends on the date; the date issue is already on the row.
func resolveTarget(row entryImportRow, company companyRef, date time.Time, lk *importLookups, ri *rowIssues) (calendarRef, bool, bool) {
	var byName, byLocation calendarRef
	shared := false

	if row.Calendar != "" {
		cal, ok := lk.calendars[company.ID][strings.ToLower(row.Calendar)]
		if !ok {
			ri.fail(colCalendar, entryIssueCalendarMissing, nil)
			return calendarRef{}, false, false
		}
		byName = cal
	}
	if row.Location != "" {
		locID, ok := lk.locations[company.ID][strings.ToUpper(row.Location)]
		if !ok {
			ri.fail(colLocation, entryIssueLocationMissing, nil)
			return calendarRef{}, false, false
		}
		if date.IsZero() {
			return calendarRef{}, false, false
		}
		cal, viaDefault, ok := calendarOfLocation(lk, company.ID, locID, date)
		if !ok {
			ri.fail(colLocation, entryIssueNoCalendar, nil)
			return calendarRef{}, false, false
		}
		byLocation = cal
		shared = servesManyLocations(lk, company.ID, cal, viaDefault, date)
	}

	switch {
	case byName.ID != "" && byLocation.ID != "":
		if byName.ID != byLocation.ID {
			ri.fail(colLocation, entryIssueTargetMismatch, nil)
			return calendarRef{}, false, false
		}
		return byName, shared, true
	case byName.ID != "":
		return byName, false, true
	case byLocation.ID != "":
		return byLocation, shared, true
	}
	def, ok := lk.defaults[company.ID]
	if !ok {
		ri.fail(colCompany, entryIssueNoCalendar, nil)
		return calendarRef{}, false, false
	}
	return def, false, true
}

// calendarOfLocation is the calendar of the assignment that covers the date, else the default calendar (BR12).
func calendarOfLocation(lk *importLookups, companyID, locationID string, date time.Time) (calendarRef, bool, bool) {
	for _, a := range lk.assignments[locationID] {
		if !a.Start.After(date) && (a.End == nil || date.Before(*a.End)) {
			for _, cal := range lk.calendars[companyID] {
				if cal.ID == a.CalendarID {
					return cal, false, true
				}
			}
		}
	}
	def, ok := lk.defaults[companyID]
	return def, true, ok
}

// servesManyLocations reports whether the calendar applies to more than one location from the date: it has
// assignments for two or more locations that still apply, or it is the default calendar that the locations with no
// assignment use and the company has more than one location (BR41, Q-IMP6).
func servesManyLocations(lk *importLookups, companyID string, cal calendarRef, viaDefault bool, date time.Time) bool {
	served := map[string]bool{}
	for locID, list := range lk.assignments {
		for _, a := range list {
			if a.CalendarID == cal.ID && (a.End == nil || date.Before(*a.End)) {
				served[locID] = true
			}
		}
	}
	if len(served) > 1 {
		return true
	}
	return viaDefault && lk.locCount[companyID] > 1
}

// splitCodes splits the cell EMPLOYEE_TYPE_CODES. Blank parts are dropped and repeated codes are kept once.
func splitCodes(cell string) []string {
	if strings.TrimSpace(cell) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(cell, entryListSeparator) {
		if code := strings.TrimSpace(part); code != "" && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

// uniqueSet collects distinct strings.
type uniqueSet map[string]struct{}

func (u uniqueSet) add(v string) { u[v] = struct{}{} }

func (u uniqueSet) list() []string {
	out := make([]string, 0, len(u))
	for v := range u {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// liveByCalendarDate groups the rows of ListLiveEntryScopesOfCalendars by calendar and date.
func liveByCalendarDate(rows []store.ListLiveEntryScopesOfCalendarsRow) map[string][]liveEntry {
	out := map[string][]liveEntry{}
	index := map[string]int{}
	for _, r := range rows {
		key := calendarDateKey(r.CalendarID, dayOf(r.EntryDate))
		pos, ok := index[r.EntryID]
		if !ok {
			pos = len(out[key])
			index[r.EntryID] = pos
			out[key] = append(out[key], liveEntry{ID: r.EntryID, Date: dayOf(r.EntryDate)})
		}
		out[key][pos].Scopes = append(out[key][pos].Scopes, r.ScopeKey)
	}
	return out
}

func calendarDateKey(calendarID string, date time.Time) string {
	return calendarID + "|" + date.Format(time.DateOnly)
}

func intString(n int) string { return strconv.Itoa(n) }

func dateArgs(dates []time.Time) []pgtype.Date {
	out := make([]pgtype.Date, 0, len(dates))
	for _, d := range dates {
		out = append(out, dateArg(d))
	}
	return out
}
