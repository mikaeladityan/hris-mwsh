package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// ImportArgs is the payload of the import job. It holds ids and the actor only (J04): the valid rows stay in
// import_runs.payload. The job is unique by its args, and the import id inside them is unique (J03).
type ImportArgs struct {
	ImportID   string `json:"import_id"`
	List       string `json:"list"`
	ActorID    string `json:"actor_id"`
	ActorEmail string `json:"actor_email"`
}

// Kind is the job kind name (platform/jobs).
func (ImportArgs) Kind() string { return jobs.KindSettingsMasterDataImport }

// InsertOpts makes one job for each import id.
func (ImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// ImportWorker runs the Data Master import job in cmd/worker.
type ImportWorker struct {
	river.WorkerDefaults[ImportArgs]
	svc *Service
}

// NewImportWorker builds the worker from the process dependencies.
func NewImportWorker(d deps.Deps) *ImportWorker {
	return &ImportWorker{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone, nil)}
}

// Work writes the valid rows of a run in chunks (BR51). HandleWorkError decides cancel, retry, or the final failure
// of the run (J05, BR14). On a final failure the partial counters go, so a failed run has an empty result (AC87).
func (w *ImportWorker) Work(ctx context.Context, job *river.Job[ImportArgs]) error {
	err := w.svc.runImport(ctx, job.Args)
	out := importrun.HandleWorkError(ctx, importrun.NewStore(w.svc.pool).WithClock(w.svc.now), job.Args.ImportID, job.Attempt, job.MaxAttempts, err)
	if err != nil {
		w.svc.clearPartialResult(ctx, job.Args.ImportID)
	}
	return out
}

func (s *Service) clearPartialResult(ctx context.Context, importID string) {
	id, err := uuid.Parse(importID)
	if err != nil {
		return
	}
	// The run may have failed in the same call, with the context already done: use one that outlives it.
	if err := store.New(s.pool).ImportClearPartialResult(context.WithoutCancel(ctx), pgtype.UUID{Bytes: id, Valid: true}); err != nil {
		s.log.WarnContext(ctx, "import: clear partial result", "error", err)
	}
}

// runImport reads the run, writes the chunks from the first one that is not written, and completes the run. A run that
// is gone or already final cancels the job and writes nothing (BR51).
func (s *Service) runImport(ctx context.Context, args ImportArgs) error {
	def, ok := importListFor(args.List)
	if args.ImportID == "" || args.ActorID == "" || !ok {
		return fmt.Errorf("%w: import args are not valid", importrun.ErrInvalidPayload)
	}
	st := importrun.NewStore(s.pool).WithClock(s.now)
	run, err := st.Get(ctx, s.pool, importrun.Scope{Module: importPayloadModule, ImportType: def.Name, OwnerAccountID: args.ActorID}, args.ImportID)
	if errors.Is(err, importrun.ErrNotFound) {
		return river.JobCancel(fmt.Errorf("import run %s is gone", args.ImportID))
	}
	if err != nil {
		return err
	}
	if run.State != importrun.StateQueued && run.State != importrun.StateActive {
		return river.JobCancel(fmt.Errorf("import run %s is %s", run.ID, run.State))
	}
	var rows []importRow
	if err := json.Unmarshal(run.Payload, &rows); err != nil || len(rows) == 0 {
		return fmt.Errorf("%w: payload does not decode", importrun.ErrInvalidPayload)
	}
	if err := st.Start(ctx, run.ID); err != nil {
		return river.JobCancel(err)
	}

	res, err := resumeResult(run)
	if err != nil {
		return err
	}
	spans := importrun.FixedSpans(len(rows), importChunkSize)
	err = importrun.RunChunks(ctx, s.pool, st, run, spans, func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		if err := writeImportChunk(ctx, store.New(tx), def, rows[span.From:span.To], run.Mode, args.ActorEmail, &res); err != nil {
			return err
		}
		return savePartialResult(ctx, tx, run.ID, res)
	})
	if err != nil {
		return err
	}

	body, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("marshal import result: %w", err)
	}
	if err := st.Complete(ctx, run.ID, body); err != nil {
		return err
	}
	actor := auth.WithUser(ctx, auth.User{ID: args.ActorID, Email: args.ActorEmail})
	s.activity.Log(actor, activity.Create, fmt.Sprintf("Impor %s selesai: dibuat %d, diperbarui %d, dilewati %d, gagal %d, ditolak %d",
		def.Name, res.Created, res.Updated, res.Skipped, res.Failed, res.Rejected))
	return nil
}

// resumeResult is the running result of a run: the counters of the chunks that an earlier attempt wrote, or a new
// result with the rejected count of the review (BR51).
func resumeResult(run importrun.Run) (importResult, error) {
	if len(run.Result) > 0 {
		var res importResult
		if err := json.Unmarshal(run.Result, &res); err != nil {
			return importResult{}, fmt.Errorf("%w: partial result does not decode", importrun.ErrInvalidPayload)
		}
		if res.Issues == nil {
			res.Issues = []contract.ImportRowIssue{}
		}
		return res, nil
	}
	var preview struct {
		ErrorRows int `json:"error_rows"`
	}
	if err := json.Unmarshal(run.Preview, &preview); err != nil {
		return importResult{}, fmt.Errorf("%w: preview does not decode", importrun.ErrInvalidPayload)
	}
	return importResult{Issues: []contract.ImportRowIssue{}, Rejected: preview.ErrorRows}, nil
}

// savePartialResult stores the counters in the chunk transaction, so a retry goes on from the chunks done.
func savePartialResult(ctx context.Context, tx pgx.Tx, runID string, res importResult) error {
	id, err := uuid.Parse(runID)
	if err != nil {
		return err
	}
	body, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return store.New(tx).ImportSavePartialResult(ctx, store.ImportSavePartialResultParams{Result: body, ID: pgtype.UUID{Bytes: id, Valid: true}})
}
