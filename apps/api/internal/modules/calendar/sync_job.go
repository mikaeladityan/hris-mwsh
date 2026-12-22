package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/robfig/cron/v3"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/holidaysource"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// KindSourceSync is the job kind of a source run. The name is stored in river_job: never rename it (J07).
const KindSourceSync = "calendar_source_sync"

const (
	// sourceSyncJobID names the one periodic job, so a worker restart keeps one schedule (J09).
	sourceSyncJobID = "calendar-source-sync-cron"
	// sourceSyncCron is Monday 03:00. The zone is added to it from BUSINESS_TIME_ZONE (BR29).
	sourceSyncCron = "0 3 * * 1"
	// sourceSyncUniquePeriod makes a second trigger of the periodic job in the same minute insert nothing (C-AC46).
	sourceSyncUniquePeriod = time.Minute

	// codeSyncDisabled is the answer of a manual start while the kill switch is off (BR29).
	codeSyncDisabled = "SYNC_DISABLED"

	// RunCodeFetchFailed and RunCodeParseFailed are the error codes of a run that failed before the promotion. The
	// codes of the promotion are the SyncCode constants.
	RunCodeFetchFailed = "SOURCE_FETCH_FAILED"
	RunCodeParseFailed = "SOURCE_PARSE_FAILED"

	runListLimit = 20
)

// SourceFetcher is the one outbound call of the module: it reads the holiday file. platform/holidaysource implements
// it, and a test passes a fake (BR24, S21). Only the worker calls Fetch.
type SourceFetcher interface {
	Fetch(ctx context.Context) ([]byte, error)
	Host() string
}

// sourceSync is what the source runs need besides the pool.
type sourceSync struct {
	reader  *settings.Reader
	jobs    *river.Client[pgx.Tx]
	fetcher SourceFetcher // nil: the source is not configured
}

// WithSourceSync sets the Settings reader, the job client of the manual start, and the fetcher of the worker. A nil
// fetcher means the source is not configured, so a run ends SKIPPED.
func (s *Service) WithSourceSync(reader *settings.Reader, jobs *river.Client[pgx.Tx], fetcher SourceFetcher) *Service {
	s.source = &sourceSync{reader: reader, jobs: jobs, fetcher: fetcher}
	return s
}

// sourceFetcherOf builds the fetcher of the process configuration. A missing or unsafe URL gives nil: the source is
// not configured, and a run ends SKIPPED.
func sourceFetcherOf(d deps.Deps) SourceFetcher {
	client, err := holidaysource.New(holidaysource.Config{
		URL: d.Config.HolidaySourceURL, Timeout: d.Config.HolidaySourceTimeout, MaxBytes: d.Config.HolidaySourceMaxBytes,
	})
	if err != nil {
		return nil
	}
	return client
}

// SourceSyncArgs is the payload of the source job. An empty RunID is the periodic trigger: the worker makes the run.
// A manual start carries the id of the QUEUED run that the handler inserted (ids only, J04).
type SourceSyncArgs struct {
	RunID string `json:"run_id,omitempty"`
}

// Kind is the job kind name.
func (SourceSyncArgs) Kind() string { return KindSourceSync }

// InsertOpts allows one live job for the same payload, and for the periodic payload one job each minute (J09).
func (SourceSyncArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts: river.UniqueOpts{
			ByArgs: true, ByPeriod: sourceSyncUniquePeriod,
			ByState: append([]rivertype.JobState{rivertype.JobStateCompleted}, liveStates...),
		},
	}
}

// SourceSyncSchedule is the schedule of the periodic job: Monday 03:00 in the business zone (BR29).
func SourceSyncSchedule(zoneName string) river.PeriodicSchedule {
	if zoneName == "" {
		zoneName = defaultBusinessZone
	}
	spec := "CRON_TZ=" + zoneName + " " + sourceSyncCron
	schedule, err := cron.ParseStandard(spec)
	if err != nil {
		panic(fmt.Sprintf("calendar: source sync schedule %q: %v", spec, err)) // a bad zone name is a configuration bug
	}
	return schedule
}

// SourceSyncWorker runs the source job in cmd/worker.
type SourceSyncWorker struct {
	river.WorkerDefaults[SourceSyncArgs]
	svc *Service
}

// NewSourceSyncWorker builds the worker from the process dependencies.
func NewSourceSyncWorker(d deps.Deps) *SourceSyncWorker { return &SourceSyncWorker{svc: jobService(d)} }

// Work runs one source run. A failure of the run is stored on the run row and ends the job without a retry, because
// the next weekly run or a manual start repeats the work. Only a stop of the worker (a cancelled context) returns an
// error, so River runs the job again and the claim takes the RUNNING run back (D12).
func (w *SourceSyncWorker) Work(ctx context.Context, job *river.Job[SourceSyncArgs]) error {
	return w.svc.RunSourceSync(ctx, job.Args.RunID)
}

// SourceRun is one source run as the screen shows it.
type SourceRun struct {
	ID               string
	Trigger          string
	Kind             string
	Status           string
	StartedAt        time.Time
	FinishedAt       *time.Time
	ErrorCode        *string
	RowsFetched      int
	RequestsCreated  int
	SkippedOverrides int
	SkippedPast      int
}

// SourceFailure is the last failed run.
type SourceFailure struct {
	At        time.Time
	ErrorCode string
}

// SourceStatus is the answer of the status endpoint.
type SourceStatus struct {
	Enabled       bool
	Configured    bool
	Host          string
	LastSuccessAt *time.Time
	LastFailure   *SourceFailure
	NextRunAt     *time.Time
}

// SourceDayRow is one day of the snapshot of a year.
type SourceDayRow struct {
	Date          time.Time
	Kind          string
	Name          string
	RunFinishedAt time.Time
}

func (s *Service) requireSource() (*sourceSync, error) {
	if s.source == nil || s.source.reader == nil {
		return nil, errors.New("calendar: the source sync is not wired")
	}
	return s.source, nil
}

// syncEnabled reads the kill switch (BR29).
func (s *Service) syncEnabled(ctx context.Context) (bool, error) {
	src, err := s.requireSource()
	if err != nil {
		return false, err
	}
	got, err := src.reader.Resolve(ctx, s.pool, hrsettings.KeyCalendarSyncEnabled, settings.Subject{}, s.businessToday())
	if err != nil {
		return false, fmt.Errorf("read %s: %w", hrsettings.KeyCalendarSyncEnabled, err)
	}
	var enabled bool
	if err := json.Unmarshal(got.Value, &enabled); err != nil {
		return false, fmt.Errorf("read %s: %w", hrsettings.KeyCalendarSyncEnabled, err)
	}
	return enabled, nil
}

// syncYears is the current year and the years ahead of the Settings parameter (BR29).
func (s *Service) syncYears(ctx context.Context) ([]int, error) {
	src, err := s.requireSource()
	if err != nil {
		return nil, err
	}
	today := s.businessToday()
	got, err := src.reader.Resolve(ctx, s.pool, hrsettings.KeyCalendarSyncYearsAhead, settings.Subject{}, today)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", hrsettings.KeyCalendarSyncYearsAhead, err)
	}
	var ahead int
	if err := json.Unmarshal(got.Value, &ahead); err != nil || ahead < 0 || ahead > 2 {
		return nil, fmt.Errorf("read %s: value %s is not 0 to 2", hrsettings.KeyCalendarSyncYearsAhead, got.Value)
	}
	years := make([]int, 0, ahead+1)
	for i := 0; i <= ahead; i++ {
		years = append(years, today.Year()+i)
	}
	return years, nil
}

// StartSourceRun inserts a QUEUED run and its job in one transaction and answers at once (BR24, C-AC51). The handler
// makes no outbound call. A kill switch that is off answers 409 SYNC_DISABLED. A second press while a run is QUEUED
// or RUNNING answers 409 SYNC_RUNNING: the partial unique index is the guard (BR33, D12).
func (s *Service) StartSourceRun(ctx context.Context) (SourceRun, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return SourceRun{}, err
	}
	src, err := s.requireSource()
	if err != nil {
		return SourceRun{}, err
	}
	if src.jobs == nil {
		return SourceRun{}, errors.New("calendar: the source sync has no job client")
	}
	enabled, err := s.syncEnabled(ctx)
	if err != nil {
		return SourceRun{}, err
	}
	if !enabled {
		return SourceRun{}, httpx.Conflict("Sinkronisasi hari libur dinonaktifkan", codeSyncDisabled, nil)
	}

	var run store.GetSourceRunRow
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		id, err := q.InsertSourceRun(ctx, store.InsertSourceRunParams{
			Trigger: store.CalendarSourceTriggerMANUAL, Status: store.CalendarRunStatusQUEUED,
			StartedBy: pgtype.Text{String: user.ID, Valid: true}, StartedAt: pgtype.Timestamptz{Time: s.now(), Valid: true},
		})
		if pgConstraint(err) == constraintOneActiveRun {
			return httpx.Conflict("Sinkronisasi sedang berjalan", codeSyncRunning, nil)
		}
		if err != nil {
			return fmt.Errorf("insert source run: %w", err)
		}
		if _, err := src.jobs.InsertTx(ctx, tx, SourceSyncArgs{RunID: id}, nil); err != nil {
			return fmt.Errorf("insert source job: %w", err)
		}
		if run, err = q.GetSourceRun(ctx, id); err != nil {
			return fmt.Errorf("get source run %s: %w", id, err)
		}
		return s.logActivity(ctx, tx, fmt.Sprintf("Started calendar source run %s", id))
	})
	if err != nil {
		return SourceRun{}, err
	}
	return sourceRunOf(run.ID, run.Trigger, run.Kind, run.Status, run.StartedAt, run.FinishedAt, run.ErrorCode,
		run.RowsFetched, run.RequestsCreated, run.SkippedOverrides, run.SkippedPast), nil
}

func sourceRunOf(id string, trigger store.CalendarSourceTrigger, kind store.CalendarSourceKind, status store.CalendarRunStatus,
	started, finished pgtype.Timestamptz, errorCode pgtype.Text, rows, requests, overrides, past int32) SourceRun {
	run := SourceRun{
		ID: id, Trigger: string(trigger), Kind: string(kind), Status: string(status), StartedAt: started.Time,
		RowsFetched: int(rows), RequestsCreated: int(requests), SkippedOverrides: int(overrides), SkippedPast: int(past),
	}
	if finished.Valid {
		t := finished.Time
		run.FinishedAt = &t
	}
	if errorCode.Valid {
		code := errorCode.String
		run.ErrorCode = &code
	}
	return run
}

// ListSourceRuns returns the last 20 runs, newest first.
func (s *Service) ListSourceRuns(ctx context.Context) ([]SourceRun, error) {
	rows, err := store.New(s.pool).ListSourceRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("list source runs: %w", err)
	}
	runs := make([]SourceRun, 0, min(len(rows), runListLimit))
	for _, r := range rows {
		runs = append(runs, sourceRunOf(r.ID, r.Trigger, r.Kind, r.Status, r.StartedAt, r.FinishedAt, r.ErrorCode,
			r.RowsFetched, r.RequestsCreated, r.SkippedOverrides, r.SkippedPast))
	}
	return runs, nil
}

// ListSourceDays returns the days of the latest SUCCEEDED run that covers the year. A year that no run covers has no
// day.
func (s *Service) ListSourceDays(ctx context.Context, year int) ([]SourceDayRow, error) {
	rows, err := store.New(s.pool).ListSourceDaysOfYear(ctx, int16(year)) //nolint:gosec // a year is 2000 to 2100 (BR30)
	if err != nil {
		return nil, fmt.Errorf("list source days of %d: %w", year, err)
	}
	days := make([]SourceDayRow, 0, len(rows))
	for _, r := range rows {
		days = append(days, SourceDayRow{Date: dayOf(r.SourceDate), Kind: string(r.DayKind), Name: r.Name, RunFinishedAt: r.RunFinishedAt.Time})
	}
	return days, nil
}

// SourceStatus reads the kill switch, the configuration, the last success and failure, and the next weekly run.
func (s *Service) SourceStatus(ctx context.Context) (SourceStatus, error) {
	src, err := s.requireSource()
	if err != nil {
		return SourceStatus{}, err
	}
	enabled, err := s.syncEnabled(ctx)
	if err != nil {
		return SourceStatus{}, err
	}
	out := SourceStatus{Enabled: enabled, Configured: src.fetcher != nil}
	if src.fetcher != nil {
		out.Host = src.fetcher.Host()
	}
	q := store.New(s.pool)
	if t, err := q.GetLastSourceSuccess(ctx); err == nil && t.Valid {
		at := t.Time
		out.LastSuccessAt = &at
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SourceStatus{}, fmt.Errorf("get last source success: %w", err)
	}
	if f, err := q.GetLastSourceFailure(ctx); err == nil {
		out.LastFailure = &SourceFailure{At: f.FinishedAt.Time, ErrorCode: f.ErrorCode.String}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return SourceStatus{}, fmt.Errorf("get last source failure: %w", err)
	}
	if enabled {
		next := SourceSyncSchedule(s.zone.String()).Next(s.now())
		out.NextRunAt = &next
	}
	return out, nil
}

// RunSourceSync is the body of the source job. An empty runID is the periodic trigger: it makes the run, or the
// SKIPPED run when the kill switch is off or the source is not configured, and makes no call then (BR24, BR29,
// C-AC45). A run id is the manual run that the handler queued.
//
// The fetch runs outside every transaction (J02). Then PromoteSnapshot stores the snapshot and the requests in one
// transaction. A failed run is set FAILED in its own transaction with a short code.
func (s *Service) RunSourceSync(ctx context.Context, runID string) error {
	src, err := s.requireSource()
	if err != nil {
		return err
	}
	enabled, err := s.syncEnabled(ctx)
	if err != nil {
		return err
	}
	skip := !enabled || src.fetcher == nil

	if runID == "" {
		// A skipped scheduled run is inserted already finished, so nothing else is left to do.
		if runID, err = s.insertScheduledRun(ctx, skip); err != nil || runID == "" || skip {
			return err
		}
	}
	if skip {
		return s.stopRun(ctx, runID, store.CalendarRunStatusSKIPPED, "", skipReason(enabled))
	}

	n, err := store.New(s.pool).ClaimSourceRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("claim source run %s: %w", runID, err)
	}
	if n == 0 {
		return nil // the run ended already: a rerun of a finished job changes nothing
	}
	return s.fetchAndPromote(ctx, src, runID)
}

func skipReason(enabled bool) string {
	if !enabled {
		return "the kill switch is off"
	}
	return "the source is not configured"
}

// insertScheduledRun makes the run of the periodic trigger. It returns "" when another run is active: the unique
// index refuses a second one, and the weekly job then has nothing to do (BR33).
func (s *Service) insertScheduledRun(ctx context.Context, skipped bool) (string, error) {
	var id string
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		now := pgtype.Timestamptz{Time: s.now(), Valid: true}
		params := store.InsertSourceRunParams{Trigger: store.CalendarSourceTriggerSCHEDULE, Status: store.CalendarRunStatusQUEUED, StartedAt: now}
		if skipped {
			params.Status, params.FinishedAt = store.CalendarRunStatusSKIPPED, now
		}
		var err error
		if id, err = q.InsertSourceRun(ctx, params); err != nil {
			return err
		}
		return s.logActivity(ctx, tx, fmt.Sprintf("Scheduled calendar source run %s", id))
	})
	if pgConstraint(err) == constraintOneActiveRun {
		s.log.InfoContext(ctx, "calendar source run skipped: another run is active")
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("insert scheduled source run: %w", err)
	}
	return id, nil
}

// fetchAndPromote fetches the file, reads it, and promotes the snapshot. A failure sets the run FAILED.
func (s *Service) fetchAndPromote(ctx context.Context, src *sourceSync, runID string) error {
	years, err := s.syncYears(ctx)
	if err != nil {
		return s.failRun(ctx, runID, SyncCodeInternal, err)
	}
	raw, err := src.fetcher.Fetch(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // the worker stops: River runs the job again
		}
		return s.failRun(ctx, runID, RunCodeFetchFailed, err)
	}
	parsed, err := holidaysource.Parse(raw, years)
	if err != nil {
		return s.failRun(ctx, runID, RunCodeParseFailed, err)
	}
	days := make([]SourceDay, 0, len(parsed))
	for _, d := range parsed {
		days = append(days, SourceDay{Date: d.Date, Kind: string(d.Kind), Name: d.Name})
	}
	if _, err := s.PromoteSnapshot(ctx, PromoteInput{RunID: runID, Years: years, Days: days}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.failRun(ctx, runID, SyncErrorCode(err), err)
	}
	return nil
}

// failRun sets the run FAILED with the code and logs the cause. It returns nil: the failure is recorded, and a retry
// of the job would only repeat the call.
func (s *Service) failRun(ctx context.Context, runID, code string, cause error) error {
	s.log.WarnContext(ctx, "calendar source run failed", "run_id", runID, "error_code", code, "error", cause.Error())
	return s.stopRun(ctx, runID, store.CalendarRunStatusFAILED, code, code)
}

// stopRun ends a run that did not succeed, in one transaction with its activity line (S02). A run that ended already
// changes nothing.
func (s *Service) stopRun(ctx context.Context, runID string, status store.CalendarRunStatus, code, why string) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		params := store.StopSourceRunParams{
			Status: status, FinishedAt: pgtype.Timestamptz{Time: s.now(), Valid: true}, ID: runID,
			ErrorCode: pgtype.Text{String: code, Valid: code != ""},
		}
		n, err := store.New(tx).StopSourceRun(ctx, params)
		if err != nil {
			return fmt.Errorf("stop source run %s: %w", runID, err)
		}
		if n == 0 {
			return nil
		}
		return s.logActivity(ctx, tx, fmt.Sprintf("Calendar source run %s ended %s (%s)", runID, status, why))
	})
}
