package calendar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Source day kinds (the enum calendar_source_day_kind) and the day type codes that they map to (BR23).
const (
	SourceKindNational   = "NATIONAL_HOLIDAY"
	SourceKindCollective = "COLLECTIVE_LEAVE"

	dayTypeNational   = "HOLIDAY_NATIONAL"
	dayTypeCollective = "COLLECTIVE_LEAVE"
)

const (
	// maxSourceDaysPerYear is the cap of BR30. The adapter checks it; the service checks it again before the insert.
	maxSourceDaysPerYear = 100
	// maxSyncItems is the item cap of one request (calendar_change_items.seq is 1 to 100).
	maxSyncItems = 100
	// itemNameRunes is the length of an entry name. A source name over it is cut, and the diff compares the cut name.
	itemNameRunes   = 100
	sourceNameRunes = 200
	syncReason      = "Sinkronisasi hari libur dari sumber"

	constraintOneActiveRun = "calendar_source_runs_one_active_key"
	codeSyncRunning        = "SYNC_RUNNING"
)

// Short error codes that a failed run stores (BR33). The worker reads them with SyncErrorCode.
const (
	SyncCodeInvalidSnapshot = "INVALID_SNAPSHOT"
	SyncCodeDayTypeMissing  = "DAY_TYPE_MISSING"
	SyncCodeNoApprovalFlow  = "NO_APPROVAL_FLOW"
	SyncCodeTooManyItems    = "TOO_MANY_ITEMS"
	SyncCodeRunNotActive    = "RUN_NOT_ACTIVE"
	SyncCodeInternal        = "INTERNAL"
)

// SyncError is a failure of a promotion that has a short code for the run row.
type SyncError struct {
	Code string
	Err  error
}

func (e *SyncError) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *SyncError) Unwrap() error { return e.Err }

func syncFail(code, format string, args ...any) error {
	return &SyncError{Code: code, Err: fmt.Errorf(format, args...)}
}

// SyncErrorCode is the short code of the error for the run row. An error with no code is INTERNAL.
func SyncErrorCode(err error) string {
	var se *SyncError
	if errors.As(err, &se) {
		return se.Code
	}
	return SyncCodeInternal
}

// SourceDay is one day of the snapshot. Kind is SourceKindNational or SourceKindCollective.
type SourceDay struct {
	Date time.Time
	Kind string
	Name string
}

// PromoteInput is a snapshot that passed the checks of BR30. RunID names the RUNNING run of the worker. An empty
// RunID is a CSV upload: the promotion creates its run (kind CSV, trigger UPLOAD, started by the request user) inside
// its own transaction, so a failure leaves no run row (BR37, C-AC67).
type PromoteInput struct {
	RunID string
	Years []int
	Days  []SourceDay
}

// PromoteResult holds the counts that the run row stores (BR33).
type PromoteResult struct {
	RunID            string
	DaysRead         int
	RequestsCreated  int
	SkippedOverrides int
	SkippedPast      int
}

// PromoteSnapshot makes the snapshot current and reconciles the calendars that follow the source, in one transaction
// (BR34, BR37): the days and the covered years are stored, the run is set SUCCEEDED, and for each calendar the pending
// SYNC request is superseded and one new request is created when the diff has an item. Any failure rolls back all of
// it: the old snapshot, the old pending request, and the run row of an upload stay as they were (C-AC61, C-AC67).
//
// The worker (T20) sets the run FAILED with SyncErrorCode in its own transaction after an error. A running run makes an
// upload answer 409 SYNC_RUNNING. No outbound call happens here (BR24).
func (s *Service) PromoteSnapshot(ctx context.Context, in PromoteInput) (PromoteResult, error) {
	days, years, err := normalizeSnapshot(in)
	if err != nil {
		return PromoteResult{}, err
	}
	var starter pgtype.Text
	if user, ok := auth.UserFrom(ctx); ok {
		starter = pgtype.Text{String: user.ID, Valid: true}
	}

	res := PromoteResult{RunID: in.RunID, DaysRead: len(days)}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		now := s.now()
		if res.RunID == "" {
			id, err := q.InsertRunningSourceRun(ctx, store.InsertRunningSourceRunParams{
				Trigger: store.CalendarSourceTriggerUPLOAD, Kind: store.CalendarSourceKindCSV, StartedBy: starter,
				StartedAt: pgtype.Timestamptz{Time: now, Valid: true},
			})
			if pgConstraint(err) == constraintOneActiveRun {
				return httpx.Conflict("Sinkronisasi sedang berjalan", codeSyncRunning, nil)
			}
			if err != nil {
				return fmt.Errorf("insert upload run: %w", err)
			}
			res.RunID = id
		}
		dayTypes, err := s.syncDayTypes(ctx, q)
		if err != nil {
			return err
		}
		if err := storeSnapshot(ctx, q, res.RunID, days, years, now); err != nil {
			return err
		}

		snap := snapshot{days: days, years: years, dayTypes: dayTypes}
		calendars, err := q.ListFollowingCalendars(ctx)
		if err != nil {
			return fmt.Errorf("list following calendars: %w", err)
		}
		for _, cal := range calendars { // in id order: the order of the calendar locks
			out, err := s.reconcileCalendar(ctx, tx, q, res.RunID, cal, snap)
			if err != nil {
				return err
			}
			res.RequestsCreated += out.requests
			res.SkippedOverrides += out.skippedOverrides
			res.SkippedPast += out.skippedPast
		}

		n, err := q.FinishSourceRun(ctx, store.FinishSourceRunParams{
			FinishedAt: pgtype.Timestamptz{Time: s.now(), Valid: true}, RowsFetched: int32(res.DaysRead), RequestsCreated: int32(res.RequestsCreated),
			SkippedOverrides: int32(res.SkippedOverrides), SkippedPast: int32(res.SkippedPast), ID: res.RunID,
		})
		if err != nil {
			return fmt.Errorf("finish run %s: %w", res.RunID, err)
		}
		if n == 0 {
			return syncFail(SyncCodeRunNotActive, "run %s is not RUNNING", res.RunID)
		}
		return s.logActivity(ctx, tx, fmt.Sprintf("Calendar source run %s succeeded (%d days, %d requests created, %d dates kept for an override, %d dates already begun)",
			res.RunID, res.DaysRead, res.RequestsCreated, res.SkippedOverrides, res.SkippedPast))
	})
	if err != nil {
		return PromoteResult{}, err
	}
	return res, nil
}

// snapshot is the checked snapshot with the day type ids that the items use.
type snapshot struct {
	days     []SourceDay
	years    []int32
	dayTypes map[string]string // source kind -> day type id
}

// normalizeSnapshot checks the snapshot again (the adapter checked it once, BR30) and returns the days in date order
// with one day for each date. A date that the source lists as both a national holiday and a collective leave keeps the
// national holiday, because the snapshot has one row for each date (primary key run and date).
func normalizeSnapshot(in PromoteInput) ([]SourceDay, []int32, error) {
	if len(in.Years) == 0 {
		return nil, nil, syncFail(SyncCodeInvalidSnapshot, "no year")
	}
	wanted := map[int]bool{}
	var years []int32
	for _, y := range in.Years {
		if y < 2000 || y > 2100 {
			return nil, nil, syncFail(SyncCodeInvalidSnapshot, "year %d is out of range", y)
		}
		if !wanted[y] {
			wanted[y] = true
			years = append(years, int32(y))
		}
	}
	slices.Sort(years)

	byDate := map[string]SourceDay{}
	for _, d := range in.Days {
		name := strings.TrimSpace(d.Name)
		if d.Kind != SourceKindNational && d.Kind != SourceKindCollective {
			return nil, nil, syncFail(SyncCodeInvalidSnapshot, "kind %q is not a source kind", d.Kind)
		}
		if n := utf8.RuneCountInString(name); n < 1 || n > sourceNameRunes {
			return nil, nil, syncFail(SyncCodeInvalidSnapshot, "a day name has %d characters", n)
		}
		if !wanted[d.Date.Year()] {
			return nil, nil, syncFail(SyncCodeInvalidSnapshot, "date %s is outside the requested years", d.Date.Format(time.DateOnly))
		}
		d.Date, d.Name = civilDate(d.Date), name
		key := d.Date.Format(time.DateOnly)
		if old, ok := byDate[key]; ok && !(old.Kind == SourceKindCollective && d.Kind == SourceKindNational) {
			continue
		}
		byDate[key] = d
	}
	days := make([]SourceDay, 0, len(byDate))
	perYear := map[int]int{}
	for _, d := range byDate {
		if perYear[d.Date.Year()]++; perYear[d.Date.Year()] > maxSourceDaysPerYear {
			return nil, nil, syncFail(SyncCodeInvalidSnapshot, "more than %d days in %d", maxSourceDaysPerYear, d.Date.Year())
		}
		days = append(days, d)
	}
	slices.SortFunc(days, func(a, b SourceDay) int { return a.Date.Compare(b.Date) })
	return days, years, nil
}

// syncDayTypes reads the ids of the two day types that the kinds map to. A missing or inactive day type fails the run.
func (s *Service) syncDayTypes(ctx context.Context, q *store.Queries) (map[string]string, error) {
	rows, err := q.ListDayTypeIDsByCode(ctx, []string{dayTypeNational, dayTypeCollective})
	if err != nil {
		return nil, fmt.Errorf("list day types: %w", err)
	}
	byCode := map[string]string{}
	for _, r := range rows {
		byCode[r.Code] = r.ID
	}
	out := map[string]string{SourceKindNational: byCode[dayTypeNational], SourceKindCollective: byCode[dayTypeCollective]}
	for kind, id := range out {
		if id == "" {
			return nil, syncFail(SyncCodeDayTypeMissing, "no active day type for %s", kind)
		}
	}
	return out, nil
}

// storeSnapshot writes the days and the covered years of the run in two statements (D09).
func storeSnapshot(ctx context.Context, q *store.Queries, runID string, days []SourceDay, years []int32, fetchedAt time.Time) error {
	p := store.InsertSourceDaysParams{RunID: runID, FetchedAt: pgtype.Timestamptz{Time: fetchedAt, Valid: true}}
	for _, d := range days {
		p.Dates, p.Kinds, p.Names = append(p.Dates, dateArg(d.Date)), append(p.Kinds, d.Kind), append(p.Names, d.Name)
	}
	if len(days) > 0 {
		if err := q.InsertSourceDays(ctx, p); err != nil {
			return fmt.Errorf("insert source days: %w", err)
		}
	}
	if err := q.InsertSourceRunYears(ctx, store.InsertSourceRunYearsParams{RunID: runID, Years: years}); err != nil {
		return fmt.Errorf("insert source run years: %w", err)
	}
	return nil
}
