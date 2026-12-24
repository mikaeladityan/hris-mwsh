package settings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	platformstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ImportArgs is the payload of the import job. It holds ids and the actor only (J04): the valid rows stay in
// import_runs.payload. The job is unique by its args, and the import id inside them is unique (J03).
type ImportArgs struct {
	// ImportID alone makes the unique key (J03, BR52): the actor fields differ between two inserts of one run.
	ImportID   string `json:"import_id" river:"unique"`
	List       string `json:"list"`
	ActorID    string `json:"actor_id"`
	ActorEmail string `json:"actor_email"`
	// TargetEmail is the account that an act-as session acts as; empty outside act-as (importrun.ActorUser).
	TargetEmail string `json:"target_email,omitempty"`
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
// of the run (J05, BR14); a final failure clears the partial counters, so a failed run has an empty result (AC87).
func (w *ImportWorker) Work(ctx context.Context, job *river.Job[ImportArgs]) error {
	err := w.svc.runImport(ctx, job.Args)
	return importrun.HandleWorkError(ctx, importrun.NewStore(w.svc.pool).WithClock(w.svc.now), job.Args.ImportID, job.Attempt, job.MaxAttempts, err)
}

// actorCompanyScope reads the current company scope of the account that owns the run, with the chunk transaction. A
// missing or inactive account is not active: the caller fails every row of the chunk before any writer runs, also for
// a list that needs no company access (S05, BR53). An active account with an empty company list is active.
func actorCompanyScope(ctx context.Context, tx pgx.Tx, accountID string) (scope companyScope, active bool, err error) {
	actor, err := rbac.ReadActAsActor(ctx, platformstore.New(tx), accountID)
	if err != nil {
		return companyScope{}, false, err
	}
	if actor == nil {
		return companyScope{ids: []string{}}, false, nil
	}
	all, ids := actor.CompanyParams()
	return companyScope{all: all, ids: ids}, true, nil
}

// runImport gives the shared job flow of platform/importrun the chunk write and the result of this module. A run that
// is gone or already final cancels the job and writes nothing (BR51).
func (s *Service) runImport(ctx context.Context, args ImportArgs) error {
	def, ok := importListFor(args.List)
	if !ok {
		return fmt.Errorf("%w: unknown import list", importrun.ErrInvalidPayload)
	}
	return importrun.RunJob(ctx, s.pool, importrun.NewStore(s.pool).WithClock(s.now), importrun.JobSpec[importRow, importResult]{
		Scope:     importrun.Scope{Module: importPayloadModule, ImportType: def.Name, OwnerAccountID: args.ActorID},
		ImportID:  args.ImportID,
		ChunkSize: importChunkSize,
		NewResult: func(run importrun.Run) (importResult, error) {
			rejected, err := importrun.PreviewErrorRows(run)
			return importResult{Issues: []contract.ImportRowIssue{}, Rejected: rejected}, err
		},
		Normalize: func(res *importResult) {
			if res.Issues == nil {
				res.Issues = []contract.ImportRowIssue{}
			}
		},
		Write: func(ctx context.Context, tx pgx.Tx, run importrun.Run, rows []importRow, res *importResult) error {
			// The scope is read again in the chunk transaction, so a key or a company that the actor lost after the
			// execute stops the next chunk (S05, BR26, BR53, L142).
			scope, active, err := actorCompanyScope(ctx, tx, args.ActorID)
			if err != nil {
				return err
			}
			if !active {
				for _, r := range rows {
					failRow(res, r.Row, def.Required[0], importCodeForbidden)
				}
				return nil
			}
			return writeImportChunk(ctx, store.New(tx), def, rows, run.Mode, args.ActorEmail, scope, res)
		},
		Finish: func(ctx context.Context, res importResult) {
			actor := auth.WithUser(ctx, importrun.ActorUser(args.ActorID, args.ActorEmail, args.TargetEmail))
			s.activity.Log(actor, activity.Create, fmt.Sprintf("Impor %s selesai: dibuat %d, diperbarui %d, dilewati %d, gagal %d, ditolak %d",
				def.Name, res.Created, res.Updated, res.Skipped, res.Failed, res.Rejected))
		},
	})
}
