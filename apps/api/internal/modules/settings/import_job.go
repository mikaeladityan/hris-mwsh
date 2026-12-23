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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ImportArgs is the payload of the import job. It holds ids and the actor only (J04): the valid rows stay in
// import_runs.payload. The job is unique by its args, and the import id inside them is unique (J03).
type ImportArgs struct {
	ImportID   string `json:"import_id"`
	List       string `json:"list"`
	ActorID    string `json:"actor_id"`
	ActorEmail string `json:"actor_email"`
	// TargetEmail is the account that an act-as session acts as; empty outside act-as (importrun.ActorUser).
	TargetEmail string `json:"target_email,omitempty"`
	// ScopeAll is true when the actor held `company:access:all` at execute. Otherwise the job reads the access list.
	ScopeAll bool `json:"scope_all"`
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

// runImport gives the shared job flow of platform/importrun the chunk write and the result of this module. A run that
// is gone or already final cancels the job and writes nothing (BR51).
func (s *Service) runImport(ctx context.Context, args ImportArgs) error {
	def, ok := importListFor(args.List)
	if !ok {
		return fmt.Errorf("%w: unknown import list", importrun.ErrInvalidPayload)
	}
	// The company scope of the actor, read fresh at the start of the job: the all-companies flag of the execute, or the
	// access list as it is now (S05).
	actorUser := auth.User{ID: args.ActorID, Email: args.ActorEmail}
	if args.ScopeAll {
		actorUser.Perms = []string{rbac.CompanyAccessAll}
	}
	scope, err := s.scopeOf(ctx, actorUser)
	if err != nil {
		return err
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
			return writeImportChunk(ctx, store.New(tx), def, rows, run.Mode, args.ActorEmail, scope, res)
		},
		Finish: func(ctx context.Context, res importResult) {
			actor := auth.WithUser(ctx, importrun.ActorUser(args.ActorID, args.ActorEmail, args.TargetEmail))
			s.activity.Log(actor, activity.Create, fmt.Sprintf("Impor %s selesai: dibuat %d, diperbarui %d, dilewati %d, gagal %d, ditolak %d",
				def.Name, res.Created, res.Updated, res.Skipped, res.Failed, res.Rejected))
		},
	})
}
