package organization

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

const importJobMaxAttempts = 3

// importLiveStates are the states in which a unique job blocks a second insert (J03).
var importLiveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// ContractTypeImportArgs is the payload of the import job. It holds ids and the actor only (J04): the valid rows stay
// in import_runs.payload.
type ContractTypeImportArgs struct {
	// ImportID alone makes the unique key (J03, BR52): the actor fields differ between two inserts of one run.
	ImportID   string `json:"import_id" river:"unique"`
	ActorID    string `json:"actor_id"`
	ActorEmail string `json:"actor_email"`
	// TargetEmail is the account that an act-as session acts as; empty outside act-as (importrun.ActorUser).
	TargetEmail string `json:"target_email,omitempty"`
}

// Kind is the job kind name (platform/jobs).
func (ContractTypeImportArgs) Kind() string { return jobs.KindOrganizationContractTypeImport }

// InsertOpts makes one job for each import id.
func (ContractTypeImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: importJobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: importLiveStates},
	}
}

// ContractTypeImportWorker runs the contract type import job in cmd/worker.
type ContractTypeImportWorker struct {
	river.WorkerDefaults[ContractTypeImportArgs]
	svc *Service
}

// NewContractTypeImportWorker builds the worker from the process dependencies. It needs no Settings policy.
func NewContractTypeImportWorker(d deps.Deps) *ContractTypeImportWorker {
	return &ContractTypeImportWorker{svc: NewService(d.Pool, d.Logger, nil, d.Now, d.Config.BusinessTimeZone)}
}

// Work writes the valid rows in chunks (settings BR51). HandleWorkError decides cancel, retry, or the final failure
// of the run (J05); a final failure clears the partial counters, so a failed run has an empty result.
func (w *ContractTypeImportWorker) Work(ctx context.Context, job *river.Job[ContractTypeImportArgs]) error {
	err := w.svc.runContractTypeImport(ctx, job.Args)
	return importrun.HandleWorkError(ctx, importrun.NewStore(w.svc.pool).WithClock(w.svc.now), job.Args.ImportID, job.Attempt, job.MaxAttempts, err)
}

// runContractTypeImport gives the shared job flow of platform/importrun the chunk write and the result of this module.
// A run that is gone or already final cancels the job and writes nothing.
func (s *Service) runContractTypeImport(ctx context.Context, args ContractTypeImportArgs) error {
	return importrun.RunJob(ctx, s.pool, importrun.NewStore(s.pool).WithClock(s.now), importrun.JobSpec[importRow, importResult]{
		Scope:     importrun.Scope{Module: importModule, ImportType: importType, OwnerAccountID: args.ActorID},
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
			return writeImportChunk(ctx, store.New(tx), rows, run.Mode, args.ActorEmail, res)
		},
		Finish: func(ctx context.Context, res importResult) {
			actor := auth.WithUser(ctx, importrun.ActorUser(args.ActorID, args.ActorEmail, args.TargetEmail))
			s.activity.Log(actor, activity.Create, fmt.Sprintf("Impor jenis kontrak selesai: dibuat %d, diperbarui %d, dilewati %d, gagal %d, ditolak %d",
				res.Created, res.Updated, res.Skipped, res.Failed, res.Rejected))
		},
	})
}

// failRow counts a row that the job could not write and keeps its issue, the first 200 (settings BR51). It holds the
// source line and the column, never a cell value.
func failRow(res *importResult, row int, column, code string) {
	res.Failed++
	res.IssuesTotal++
	if len(res.Issues) < csvimport.DefaultKeepIssues {
		col := column
		res.Issues = append(res.Issues, contract.ImportRowIssue{
			Code: code, Column: &col, RowNumber: row, Severity: contract.ImportIssueSeverity(csvimport.SeverityError),
		})
	}
}

// writeImportChunk writes the rows of one chunk with one statement per kind of write (D09), in the chunk transaction.
// It locks the existing types first (BR29). A name that another writer made in the meantime counts as `skipped`. In
// mode `update`, a category change of a type that a contract uses is `failed` with the code of the manual 409.
func writeImportChunk(ctx context.Context, q *store.Queries, rows []importRow, mode, actor string, res *importResult) error {
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, lower(r.Cells["name"]))
	}
	found, err := q.ImportContractTypesByNameForUpdate(ctx, names)
	if err != nil {
		return fmt.Errorf("read contract types: %w", err)
	}
	// A separate statement, after the row locks are held: it takes a fresh snapshot, so a contract that committed while
	// the lock wait ran counts as used.
	ids := make([]string, 0, len(found))
	for _, f := range found {
		ids = append(ids, f.ID)
	}
	usedIDs, err := q.ImportUsedContractTypeIDs(ctx, ids)
	if err != nil {
		return fmt.Errorf("read used contract types: %w", err)
	}
	usedSet := make(map[string]bool, len(usedIDs))
	for _, id := range usedIDs {
		usedSet[id] = true
	}
	existing := make(map[string]typeFacts, len(found))
	for _, f := range found {
		existing[f.Key] = typeFacts{category: f.Category, used: usedSet[f.ID]}
	}

	var ins, upd store.ImportInsertContractTypesParams
	ins.UpdatedBy, upd.UpdatedBy = actor, actor
	for _, r := range rows {
		name, category, months := r.Cells["name"], r.Cells["category"], r.Cells["default_months"]
		facts, exists := existing[lower(name)]
		// A name that was new at the preview is only inserted, so a name made since then is `skipped` by the insert.
		exists = exists && !r.plannedNew()
		switch {
		case !exists:
			ins.Names, ins.Categories, ins.DefaultMonths = append(ins.Names, name), append(ins.Categories, category), append(ins.DefaultMonths, months)
		case mode != importModeUpdate:
			res.Skipped++
		case facts.used && facts.category != category:
			failRow(res, r.Row, "category", importCodeInUse)
		default:
			upd.Names, upd.Categories, upd.DefaultMonths = append(upd.Names, name), append(upd.Categories, category), append(upd.DefaultMonths, months)
		}
	}
	if len(ins.Names) > 0 {
		got, err := q.ImportInsertContractTypes(ctx, ins)
		if err != nil {
			return fmt.Errorf("insert contract types: %w", err)
		}
		res.Created += len(got)
		res.Skipped += len(ins.Names) - len(got)
	}
	if len(upd.Names) > 0 {
		got, err := q.ImportUpdateContractTypes(ctx, store.ImportUpdateContractTypesParams(upd))
		if err != nil {
			return fmt.Errorf("update contract types: %w", err)
		}
		res.Updated += len(got)
		res.Skipped += len(upd.Names) - len(got)
	}
	return nil
}
