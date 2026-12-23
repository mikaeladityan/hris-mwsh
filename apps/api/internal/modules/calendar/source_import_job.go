package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// KindSourceImport is the job kind of the source CSV import (J07: the name is stored, never rename it).
const KindSourceImport = jobs.KindCalendarSourceCSVImport

// SourceImportArgs is the payload of the source import job. Ids only (J04); the days are in the run.
type SourceImportArgs struct {
	ImportID       string `json:"import_id"`
	OwnerAccountID string `json:"owner_account_id"`
}

// Kind is the job kind name.
func (SourceImportArgs) Kind() string { return KindSourceImport }

// InsertOpts makes one job for each import id (J03).
func (SourceImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// SourceImportWorker runs the source import job in cmd/worker.
type SourceImportWorker struct {
	river.WorkerDefaults[SourceImportArgs]
	svc *Service
}

// NewSourceImportWorker builds the worker from the process dependencies. The snapshot makes SYNC requests, so it needs
// the notifier and the job client of the escalation job, as the source sync worker does.
func NewSourceImportWorker(d deps.Deps) *SourceImportWorker {
	return &SourceImportWorker{svc: jobService(d)}
}

// Work stores the snapshot. Empty args are cancelled (J06). Any other error goes through the platform handler (BR14).
func (w *SourceImportWorker) Work(ctx context.Context, job *river.Job[SourceImportArgs]) error {
	args := job.Args
	if args.ImportID == "" || args.OwnerAccountID == "" {
		return river.JobCancel(fmt.Errorf("calendar: source import payload is not valid: %+v", args))
	}
	err := w.svc.runSourceImport(ctx, args.ImportID, args.OwnerAccountID)
	return importrun.HandleWorkError(ctx, w.svc.runs(), args.ImportID, job.Attempt, job.MaxAttempts, err)
}

// runSourceImport promotes the snapshot of a previewed file in one chunk (api.md → The job calendar_source_csv_import).
// The write function runs the one transaction of BR37 through promoteInTx, and the platform records the progress in the
// same transaction. A retry that finds `chunks_done` 1 completes the run record only (AC89). A worker run that is
// active makes the insert of the upload run fail with 409; the job returns the error and River retries it (AC88).
func (s *Service) runSourceImport(ctx context.Context, importID, ownerID string) error {
	runs := s.runs()
	scope := sourceImportScope(ownerID)
	run, err := runs.Get(ctx, s.pool, scope, importID)
	if errors.Is(err, importrun.ErrNotFound) {
		return river.JobCancel(fmt.Errorf("calendar: import run %s does not exist", importID))
	}
	if err != nil {
		return err
	}
	if run.State == importrun.StateCompleted || run.State == importrun.StateFailed {
		return nil // an earlier attempt finished the run
	}
	if err := runs.Start(ctx, importID); err != nil {
		return err
	}

	var result contract.SourceImportResult
	if run.ChunksDone >= run.ChunkTotal {
		if result, err = s.committedSourceResult(ctx, run.Result); err != nil {
			return err
		}
	} else {
		in, err := sourcePromoteInput(run.Payload, importID, ownerID)
		if err != nil {
			return err
		}
		err = importrun.RunChunks(ctx, s.pool, runs, run, importrun.FixedSpans(len(in.Days), 0), func(ctx context.Context, tx pgx.Tx, _ importrun.Span) error {
			res, err := s.promoteInTx(ctx, tx, in)
			if err != nil {
				switch SyncErrorCode(err) {
				case SyncCodeNoApprovalFlow, SyncCodeInvalidSnapshot, SyncCodeDayTypeMissing:
					// No retry can fix these: the flow or the day types are not set (BR23, BR6).
					return fmt.Errorf("%w: %s", importrun.ErrInvalidPayload, SyncErrorCode(err))
				}
				return err
			}
			partial, err := json.Marshal(sourceImportPartial{SourceRunID: res.RunID})
			if err != nil {
				return err
			}
			// The id of the source run commits with the chunk, so a retry after the commit reads its own run (BR37).
			if err := runs.SavePartialTx(ctx, tx, importID, partial); err != nil {
				return err
			}
			result = sourceResultOf(res)
			return nil
		})
		if err != nil {
			return err
		}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if err := runs.Complete(ctx, importID, raw); err != nil && !errors.Is(err, importrun.ErrNotActive) {
		return err
	}
	return nil
}

// sourcePromoteInput decodes the payload of a source run into the snapshot input. A payload that cannot decode, or that
// has no day, wraps ErrInvalidPayload.
func sourcePromoteInput(payload json.RawMessage, importID, ownerID string) (PromoteInput, error) {
	var p sourceImportPayload
	if err := json.Unmarshal(payload, &p); err != nil || len(p.Days) == 0 {
		return PromoteInput{}, fmt.Errorf("%w: the payload of %s cannot be read", importrun.ErrInvalidPayload, importID)
	}
	in := PromoteInput{StartedBy: ownerID}
	for _, d := range p.Days {
		date, err := time.Parse(time.DateOnly, d.Date)
		if err != nil {
			return PromoteInput{}, fmt.Errorf("%w: a date of %s cannot be read", importrun.ErrInvalidPayload, importID)
		}
		in.Days = append(in.Days, SourceDay{Date: date, Kind: d.Kind, Name: d.Name})
		if !slices.Contains(in.Years, date.Year()) {
			in.Years = append(in.Years, date.Year())
		}
	}
	return in, nil
}

func sourceResultOf(res PromoteResult) contract.SourceImportResult {
	return contract.SourceImportResult{
		Created: res.DaysRead, RunId: res.RunID, RequestsCreated: res.RequestsCreated,
		SkippedOverrides: res.SkippedOverrides, SkippedPast: res.SkippedPast, Issues: []contract.ImportRowIssue{},
	}
}

// sourceImportPartial is the partial result of a source run: the chunk transaction stores the id of the source run that
// it made. The status route shows `result` only for a completed run.
type sourceImportPartial struct {
	SourceRunID string `json:"source_run_id"`
}

// committedSourceResult reads the counts of the source run that an earlier attempt committed. The partial result of
// the import run holds its id, so two imports of one actor never read each other's run (BR37, AC89).
func (s *Service) committedSourceResult(ctx context.Context, partial json.RawMessage) (contract.SourceImportResult, error) {
	var p sourceImportPartial
	if err := json.Unmarshal(partial, &p); err != nil || p.SourceRunID == "" {
		return contract.SourceImportResult{}, fmt.Errorf("%w: the partial result holds no source run", importrun.ErrInvalidPayload)
	}
	row, err := store.New(s.pool).GetSourceRun(ctx, p.SourceRunID)
	if err != nil {
		return contract.SourceImportResult{}, fmt.Errorf("read the committed upload run: %w", err)
	}
	return sourceResultOf(PromoteResult{
		RunID: row.ID, DaysRead: int(row.RowsFetched), RequestsCreated: int(row.RequestsCreated),
		SkippedOverrides: int(row.SkippedOverrides), SkippedPast: int(row.SkippedPast),
	}), nil
}
