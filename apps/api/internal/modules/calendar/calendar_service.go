// Package calendar is the Calendar feature module: named calendars per company, the link of a location to a
// calendar for a period, and the day entries of a calendar (docs/modules/calendar/). No code in this module writes
// an entry directly: a later task adds the change requests that do (BR4). This file holds the service shell, the
// calendar writes and reads, and the entry read. assignment_service.go holds the location links.
package calendar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// calendarLockNamespace is the first key of the calendar entries lock (data.md → Locks). The registry in
// backend-database → queries.md → Lock namespace registry owns the number. The second key is the calendar id.
// Every path that takes this lock takes it first (lock step 1).
const calendarLockNamespace int32 = 7_308_001

// Error codes of api.md → Error cases that this file raises.
const (
	codeNameTaken      = "NAME_TAKEN"
	codeDefaultExists  = "DEFAULT_EXISTS"
	codeCalendarInUse  = "CALENDAR_IN_USE"
	codeAssignOverlap  = "ASSIGNMENT_OVERLAP"
	pgExclusionViolate = "23P01"
	pgUniqueViolation  = "23505"
)

// Constraint names of 00015_calendar.sql that a write can hit.
const (
	constraintCalendarName    = "calendars_company_id_name_lower_key"
	constraintCalendarDefault = "calendars_company_default_key"
	constraintAssignOverlap   = "calendar_location_assignments_no_overlap"
)

const (
	maxNameLength     = 100
	defaultTake       = 25
	maxTake           = 500
	maxEntryRangeDays = 366
	// defaultBusinessZone is the zone of platform/config when the variable is not set.
	defaultBusinessZone = "Asia/Jakarta"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two or more
// writes runs in one transaction (D03); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	// now is the clock; a test fixes it.
	now func() time.Time
	// zone is the zone of the business date (BUSINESS_TIME_ZONE).
	zone *time.Location
	// notifier queues the notification of a new request in the transaction of the submit (J02). Nil means none.
	notifier ChangeNotifier
	// decisions queues the notification of a decision in the transaction of the decision (J02). Nil means none.
	decisions DecisionNotifier
	// source holds what the source runs need: the Settings reader, the job client, and the fetcher. Nil means none.
	source *sourceSync
	// limits reads the Settings values of the entry import (BR45). It has its own cache and needs no job client.
	limits *settings.Reader
}

// NewService returns the Service on the pool. now is the clock (nil means time.Now). zoneName is the IANA zone of
// the business date (empty means Asia/Jakarta).
func NewService(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName string) *Service {
	if now == nil {
		now = time.Now
	}
	if zoneName == "" {
		zoneName = defaultBusinessZone
	}
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}
	return &Service{pool: pool, log: log, activity: activity.New(pool, log), now: now, zone: zone, limits: settings.NewReader()}
}

// Calendar is one calendar with its company and the number of locations linked today.
type Calendar struct {
	ID            string
	CompanyID     string
	CompanyName   string
	Name          string
	IsDefault     bool
	FollowsSource bool
	Active        bool
	LocationCount int
}

// FlowWarning is a defect of the approval flow that the screen shows (api.md endpoint 3).
type FlowWarning struct {
	Code      string
	StepOrder int
}

// ApprovalFlow is the workflow version that a request of the calendar follows today, and its warnings.
type ApprovalFlow struct {
	WorkflowVersionID string
	Steps             []approval.Step
	Warnings          []FlowWarning
}

// CalendarDetail is a calendar with the facts that only the detail shows.
type CalendarDetail struct {
	Calendar
	LastSyncAt *time.Time
	// ApprovalFlow is nil when no workflow version applies to the company today.
	ApprovalFlow *ApprovalFlow
}

// CreateCalendarInput is the body of a create (api.md endpoint 2).
type CreateCalendarInput struct {
	CompanyID     string
	Name          string
	IsDefault     bool
	FollowsSource bool
}

// UpdateCalendarInput is a patch (api.md endpoint 4). A nil field stays as it is. The company never changes.
type UpdateCalendarInput struct {
	Name          *string
	IsDefault     *bool
	FollowsSource *bool
	Active        *bool
}

func (in UpdateCalendarInput) empty() bool {
	return in.Name == nil && in.IsDefault == nil && in.FollowsSource == nil && in.Active == nil
}

// ListCalendarsInput is the query of a list (api.md endpoint 1). Page and Take default to 1 and 25.
type ListCalendarsInput struct {
	Search    string
	CompanyID *string
	Active    *bool
	Page      int
	Take      int
}

// CalendarList is one page of calendars.
type CalendarList struct {
	Items []Calendar
	Total int
	Page  int
	Take  int
}

// TypeRef is an employee type of an entry: the id of the list item and its name.
type TypeRef struct {
	ID   string
	Name string
}

// Entry is one day entry of a calendar (api.md endpoint 5). It holds no source value, proposer, or decider: the
// request detail does (BR26).
type Entry struct {
	ID                  string
	EntryDate           time.Time
	Effect              string
	WorkFrom            *string
	WorkUntil           *string
	DayTypeID           string
	DayTypeCode         string
	DayTypeName         string
	Name                string
	EmployeeTypes       []TypeRef
	Status              string
	Origin              string
	MovedFromEntryID    *string
	ReplacesEntryID     *string
	CreatedByChangeID   string
	CancelledByChangeID *string
}

// CreateCalendar adds a calendar to a company of the actor's access list (BR1). A taken name answers 409
// NAME_TAKEN and a second default answers 409 DEFAULT_EXISTS; both come from the unique indexes, so two parallel
// creates have one winner (D03).
func (s *Service) CreateCalendar(ctx context.Context, in CreateCalendarInput) (Calendar, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Calendar{}, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Calendar{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Calendar{}, err
	}
	if !scope.Allows(in.CompanyID) {
		return Calendar{}, notFoundCompany()
	}

	var out Calendar
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.GetCompanyID(ctx, in.CompanyID); err != nil {
			if isNoRows(err) {
				return notFoundCompany()
			}
			return err
		}
		row, err := q.InsertCalendar(ctx, store.InsertCalendarParams{
			CompanyID: in.CompanyID, Name: name, IsDefault: in.IsDefault, FollowsSource: in.FollowsSource,
		})
		if err != nil {
			return mapCalendarWriteError(err)
		}
		if out, err = s.readCalendar(ctx, q, row.ID); err != nil {
			return err
		}
		desc := fmt.Sprintf("Calendar %q created (default: %t, follows source: %t)", name, in.IsDefault, in.FollowsSource)
		return s.activity.LogTx(ctx, tx, activity.Create, desc)
	})
	return out, err
}

// UpdateCalendar changes the name, the default flag, the source flag, or the active flag (api.md endpoint 4).
// A default calendar, and a calendar that a live or future assignment uses, cannot be deactivated (BR19). The
// check runs under the calendar lock and the row lock, so it cannot pass while an assignment insert is open: the
// insert holds the row `FOR SHARE` and the deactivation waits for it.
func (s *Service) UpdateCalendar(ctx context.Context, id string, in UpdateCalendarInput) (Calendar, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Calendar{}, err
	}
	var name *string
	if in.Name != nil {
		cleaned, err := cleanName(*in.Name)
		if err != nil {
			return Calendar{}, err
		}
		name = &cleaned
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Calendar{}, err
	}
	current, err := store.New(s.pool).GetCalendarRow(ctx, id)
	if isNoRows(err) || (err == nil && !scope.Allows(current.CompanyID)) {
		return Calendar{}, notFoundCalendar()
	}
	if err != nil {
		return Calendar{}, err
	}
	if in.empty() {
		return s.readCalendar(ctx, store.New(s.pool), id)
	}

	var out Calendar
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if in.Active != nil && !*in.Active {
			if err := q.TakeCalendarLock(ctx, store.TakeCalendarLockParams{Namespace: calendarLockNamespace, CalendarID: id}); err != nil {
				return fmt.Errorf("take calendar lock: %w", err)
			}
		}
		row, err := q.LockCalendarForUpdate(ctx, id)
		if err != nil {
			if isNoRows(err) {
				return notFoundCalendar()
			}
			return err
		}

		next := store.UpdateCalendarParams{
			ID: id, Name: row.Name, IsDefault: row.IsDefault, FollowsSource: row.FollowsSource, Active: row.Active,
		}
		if name != nil {
			next.Name = *name
		}
		if in.IsDefault != nil {
			next.IsDefault = *in.IsDefault
		}
		if in.FollowsSource != nil {
			next.FollowsSource = *in.FollowsSource
		}
		if in.Active != nil {
			next.Active = *in.Active
		}
		if !next.Active && next.IsDefault {
			return calendarInUse("Kalender bawaan tidak dapat dinonaktifkan")
		}
		if row.Active && !next.Active {
			open, err := q.CountOpenAssignmentsOfCalendar(ctx, store.CountOpenAssignmentsOfCalendarParams{CalendarID: id, Today: dateArg(s.businessToday())})
			if err != nil {
				return err
			}
			if open > 0 {
				return calendarInUse("Kalender masih dipakai oleh lokasi")
			}
		}
		if _, err := q.UpdateCalendar(ctx, next); err != nil {
			return mapCalendarWriteError(err)
		}
		if out, err = s.readCalendar(ctx, q, id); err != nil {
			return err
		}
		desc := fmt.Sprintf("Calendar %q updated (%s)", next.Name, changedFields(in))
		return s.activity.LogTx(ctx, tx, activity.Update, desc)
	})
	return out, err
}

// GetCalendar returns a calendar with its last sync time and the approval flow of its company (api.md endpoint 3).
// The flow comes from platform/approval (ADR 0038); a step with no active holder in the company is a warning.
func (s *Service) GetCalendar(ctx context.Context, id string) (CalendarDetail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return CalendarDetail{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return CalendarDetail{}, err
	}
	today := s.businessToday()
	row, err := store.New(s.pool).GetCalendarDetailRow(ctx, store.GetCalendarDetailRowParams{Today: dateArg(today), ID: id})
	if isNoRows(err) || (err == nil && !scope.Allows(row.CompanyID)) {
		return CalendarDetail{}, notFoundCalendar()
	}
	if err != nil {
		return CalendarDetail{}, err
	}

	detail := CalendarDetail{Calendar: Calendar{
		ID: row.ID, CompanyID: row.CompanyID, CompanyName: row.CompanyName, Name: row.Name,
		IsDefault: row.IsDefault, FollowsSource: row.FollowsSource, Active: row.Active, LocationCount: int(row.LocationCount),
	}}
	if row.LastSyncAt.Valid {
		t := row.LastSyncAt.Time.UTC()
		detail.LastSyncAt = &t
	}
	flow, err := s.approvalFlow(ctx, row.CompanyID, today)
	if err != nil {
		return CalendarDetail{}, err
	}
	detail.ApprovalFlow = flow
	return detail, nil
}

// approvalFlow reads the effective workflow of the company. It returns nil when none applies: the code holds no
// default flow (D01). A workflow has at most ten steps, so one holder query per step is bounded.
func (s *Service) approvalFlow(ctx context.Context, companyID string, today time.Time) (*ApprovalFlow, error) {
	wf, err := approval.EffectiveWorkflow(ctx, s.pool, hrsettings.ProcessCalendarChangeApproval, &companyID, today)
	if errors.Is(err, approval.ErrNoWorkflow) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	flow := &ApprovalFlow{WorkflowVersionID: wf.VersionID, Steps: wf.Steps, Warnings: []FlowWarning{}}
	for _, step := range wf.Steps {
		holders, err := approval.Holders(ctx, s.pool, step.ApproverPermission, []string{companyID}, "")
		if err != nil {
			return nil, err
		}
		if len(holders) == 0 {
			flow.Warnings = append(flow.Warnings, FlowWarning{Code: "NO_ACTIVE_HOLDER", StepOrder: step.Order})
		}
	}
	return flow, nil
}

// ListCalendars returns one page of the calendars in the actor's company scope (api.md endpoint 1). A company
// outside the scope is left out of the list, also when a filter names it (BR16).
func (s *Service) ListCalendars(ctx context.Context, in ListCalendarsInput) (CalendarList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return CalendarList{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return CalendarList{}, err
	}
	page, take := in.Page, in.Take
	if page < 1 {
		page = 1
	}
	if take < 1 {
		take = defaultTake
	}
	if take > maxTake {
		take = maxTake
	}
	scopeIDs := scope.IDs
	if scopeIDs == nil {
		scopeIDs = []string{}
	}
	search := db.SubstringSearchText(strings.TrimSpace(in.Search))
	var active pgtype.Bool
	if in.Active != nil {
		active = pgtype.Bool{Bool: *in.Active, Valid: true}
	}
	q := store.New(s.pool)

	total, err := q.CountCalendars(ctx, store.CountCalendarsParams{
		ScopeAll: scope.All, ScopeCompanyIds: scopeIDs, CompanyID: db.TextFromPtr(in.CompanyID), Active: active, Search: search,
	})
	if err != nil {
		return CalendarList{}, err
	}
	rows, err := q.ListCalendars(ctx, store.ListCalendarsParams{
		Today: dateArg(s.businessToday()), ScopeAll: scope.All, ScopeCompanyIds: scopeIDs, CompanyID: db.TextFromPtr(in.CompanyID),
		Active: active, Search: search, PageOffset: int32((page - 1) * take), PageSize: int32(take), //nolint:gosec // the list window is capped by httpx.MaxListWindow
	})
	if err != nil {
		return CalendarList{}, err
	}
	items := make([]Calendar, len(rows))
	for i, r := range rows {
		items[i] = Calendar{
			ID: r.ID, CompanyID: r.CompanyID, CompanyName: r.CompanyName, Name: r.Name, IsDefault: r.IsDefault,
			FollowsSource: r.FollowsSource, Active: r.Active, LocationCount: int(r.LocationCount),
		}
	}
	return CalendarList{Items: items, Total: int(total), Page: page, Take: take}, nil
}

// ListEntries returns the entries of a calendar between two dates, both included (api.md endpoint 5). The range is
// at most 366 days. A cancelled entry shows only when includeCancelled is true. The read touches the database only
// (BR24).
func (s *Service) ListEntries(ctx context.Context, calendarID string, from, to time.Time, includeCancelled bool) ([]Entry, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	cal, err := q.GetCalendarRow(ctx, calendarID)
	if isNoRows(err) || (err == nil && !scope.Allows(cal.CompanyID)) {
		return nil, notFoundCalendar()
	}
	if err != nil {
		return nil, err
	}
	from, to = civilDate(from), civilDate(to)
	if to.Before(from) {
		return nil, httpx.Validation("Tanggal akhir harus sama dengan atau setelah tanggal awal", nil)
	}
	if int(to.Sub(from).Hours()/24)+1 > maxEntryRangeDays {
		return nil, httpx.Validation("Rentang tanggal paling banyak 366 hari", nil)
	}

	rows, err := q.ListEntriesOfCalendar(ctx, store.ListEntriesOfCalendarParams{
		CalendarID: calendarID, FromDate: dateArg(from), ToDate: dateArg(to), IncludeCancelled: includeCancelled,
	})
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	scopeRows, err := q.ListScopeKeysOfEntries(ctx, ids)
	if err != nil {
		return nil, err
	}
	types := map[string][]TypeRef{}
	for _, sr := range scopeRows {
		if sr.ScopeKey != "*" { // "*" means every employee type: the list stays empty
			types[sr.EntryID] = append(types[sr.EntryID], TypeRef{ID: sr.ScopeKey, Name: sr.TypeName})
		}
	}

	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = Entry{
			ID: r.ID, EntryDate: dayOf(r.EntryDate), Effect: string(r.Effect), WorkFrom: clockText(r.WorkFrom), WorkUntil: clockText(r.WorkUntil),
			DayTypeID: r.DayTypeID, DayTypeCode: r.DayTypeCode, DayTypeName: r.DayTypeName, Name: r.Name,
			EmployeeTypes: types[r.ID], Status: string(r.Status), Origin: string(r.Origin),
			MovedFromEntryID: db.PtrFromText(r.MovedFromEntryID), ReplacesEntryID: db.PtrFromText(r.ReplacesEntryID),
			CreatedByChangeID: r.CreatedByChangeID, CancelledByChangeID: db.PtrFromText(r.CancelledByChangeID),
		}
	}
	return out, nil
}

// readCalendar reads one calendar with its company name and location count, on the pool or a transaction.
func (s *Service) readCalendar(ctx context.Context, q *store.Queries, id string) (Calendar, error) {
	row, err := q.GetCalendarDetailRow(ctx, store.GetCalendarDetailRowParams{Today: dateArg(s.businessToday()), ID: id})
	if isNoRows(err) {
		return Calendar{}, notFoundCalendar()
	}
	if err != nil {
		return Calendar{}, err
	}
	return Calendar{
		ID: row.ID, CompanyID: row.CompanyID, CompanyName: row.CompanyName, Name: row.Name, IsDefault: row.IsDefault,
		FollowsSource: row.FollowsSource, Active: row.Active, LocationCount: int(row.LocationCount),
	}, nil
}

// businessToday is the business date in BUSINESS_TIME_ZONE, as a UTC midnight.
func (s *Service) businessToday() time.Time { return civilDate(s.now().In(s.zone)) }

// cleanName trims the name and checks its length (calendars_name_length_check, BR1).
func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameLength {
		return "", httpx.Validation("Nama kalender harus 1 sampai 100 karakter", nil)
	}
	return name, nil
}

// changedFields lists the fields of a patch for the activity line. It names no value that may hold personal data.
func changedFields(in UpdateCalendarInput) string {
	var fields []string
	if in.Name != nil {
		fields = append(fields, "name")
	}
	if in.IsDefault != nil {
		fields = append(fields, "is_default")
	}
	if in.FollowsSource != nil {
		fields = append(fields, "follows_source")
	}
	if in.Active != nil {
		fields = append(fields, "active")
	}
	return "fields: " + strings.Join(fields, ", ")
}

// mapCalendarWriteError turns the unique violations of a calendar write into their 409 (D03, E03).
func mapCalendarWriteError(err error) error {
	if db.ErrorCode(err) != pgUniqueViolation {
		return err
	}
	switch pgConstraint(err) {
	case constraintCalendarName:
		return httpx.Conflict("Nama kalender sudah dipakai di perusahaan ini", codeNameTaken, nil)
	case constraintCalendarDefault:
		return httpx.Conflict("Perusahaan ini sudah punya kalender bawaan", codeDefaultExists, nil)
	}
	return err
}

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

func notFoundCalendar() *httpx.AppError { return httpx.NotFound("Kalender tidak ditemukan", "") }

func notFoundCompany() *httpx.AppError { return httpx.NotFound("Perusahaan tidak ditemukan", "") }

func notFoundLocation() *httpx.AppError { return httpx.NotFound("Lokasi tidak ditemukan", "") }

func calendarInUse(message string) *httpx.AppError {
	return httpx.Conflict(message, codeCalendarInUse, nil)
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// pgConstraint returns the constraint name of a Postgres error, or "" when err is not one.
func pgConstraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// civilDate keeps the year, month, and day of t and drops the clock and the zone.
func civilDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func dateArg(t time.Time) pgtype.Date { return pgtype.Date{Time: civilDate(t), Valid: true} }

func dayOf(d pgtype.Date) time.Time { return civilDate(d.Time) }

// clockText formats a TIME column as HH:MM, or nil when it is null.
func clockText(t pgtype.Time) *string {
	if !t.Valid {
		return nil
	}
	minutes := t.Microseconds / int64(time.Minute/time.Microsecond)
	text := fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
	return &text
}
