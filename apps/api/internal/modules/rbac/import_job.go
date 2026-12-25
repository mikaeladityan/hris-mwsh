package rbac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The run record of a structure import (platform import_runs). Divisions and positions share one job kind.
const (
	importModule    = "rbac"
	importDivisions = "divisions"
	importPositions = "positions"
)

// importMaxFileBytes is the fixed file size limit of the platform (settings BR43, S06). The row cap is the Settings
// parameter master_data.import.max_rows.
const importMaxFileBytes int64 = 5 << 20

const (
	importChunkSize      = 500
	importSampleRowCount = 10
	importJobMaxAttempts = 3
)

// Row issue codes of the structure import. The web maps each to a fixed Indonesian text (platform BR8).
const (
	importCodeRequired      = "REQUIRED"
	importCodeTooLong       = "TOO_LONG"
	importCodeNoLetter      = "NAME_NO_LETTER_OR_DIGIT"
	importCodeInvalidPath   = "INVALID_PARENT_PATH"
	importCodeParentMissing = "PARENT_NOT_FOUND"
	importCodeCycle         = "PARENT_CYCLE"
	importCodeInvalidFlag   = "INVALID_BOOLEAN"
	importCodeDuplicateKey  = "DUPLICATE_KEY"
	importCodeKeyExists     = "KEY_EXISTS"
)

// importList is one list of the import: its columns and its example row (BR44).
type importList struct {
	Name    string
	Spec    csvimport.Spec
	Example []string
}

func (l importList) headers() []string {
	return append(append([]string{}, l.Spec.Required...), l.Spec.Optional...)
}

func importListFor(name string) (importList, bool) {
	switch name {
	case importDivisions:
		return importList{Name: name, Spec: csvimport.Spec{Required: []string{"name"}, Optional: []string{"parent_path"}},
			Example: []string{"#CONTOH", "Operasi > Gudang"}}, true
	case importPositions:
		return importList{Name: name, Spec: csvimport.Spec{Required: []string{"name"}, Optional: []string{"is_cross_division"}},
			Example: []string{"#CONTOH", "tidak"}}, true
	}
	return importList{}, false
}

// importRow is one valid row as the run stores it: the source line and the cells by canonical header name.
type importRow struct {
	Row   int               `json:"row"`
	Cells map[string]string `json:"cells"`
}

// importResult is the running result of a job: the contract body of a finished run.
type importResult = contract.ResponseRbacImportRunResult

// WithJobs gives the service the River client that execute uses to insert the import job (J02).
func (s *Service) WithJobs(client *river.Client[pgx.Tx]) *Service {
	s.jobs = client
	return s
}

// ImportTemplateFile is the template of a list: the file name, the header row, and one `#CONTOH` row (BR44).
type ImportTemplateFile struct {
	Filename string
	Headers  []string
	Notes    [][]string
}

func importUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

// importContext resolves the list and the user. The route chain already holds the manage key of the list and
// `company:access:all` (rbac BR12).
func importContext(ctx context.Context, list string) (auth.User, importList, error) {
	user, err := importUser(ctx)
	if err != nil {
		return auth.User{}, importList{}, err
	}
	def, ok := importListFor(list)
	if !ok {
		return auth.User{}, importList{}, notFound("Daftar tidak ditemukan")
	}
	return user, def, nil
}

// ImportTemplate returns the template content. The handler sends it with csvimport.ServeTemplate. It writes no
// activity line.
func (s *Service) ImportTemplate(ctx context.Context, list string) (ImportTemplateFile, error) {
	_, def, err := importContext(ctx, list)
	if err != nil {
		return ImportTemplateFile{}, err
	}
	return ImportTemplateFile{Filename: "templat-" + def.Name + ".csv", Headers: def.headers(), Notes: [][]string{def.Example}}, nil
}

// ImportUploadRules returns what the handler needs to read the upload: the column spec and the limits (settings
// BR43). The handler calls csvimport.ReadUpload and maps a *csvimport.FileError with its AppError method, so the
// service stays free of net/http (routes → handler → service → store).
func (s *Service) ImportUploadRules(ctx context.Context, list string) (csvimport.Spec, csvimport.Limits, error) {
	_, def, err := importContext(ctx, list)
	if err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, err
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	got, err := platformsettings.NewReader().Resolve(ctx, s.pool, hrsettings.KeyMasterDataImportMaxRows, platformsettings.Subject{}, today)
	if err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, fmt.Errorf("read %s: %w", hrsettings.KeyMasterDataImportMaxRows, err)
	}
	var maxRows int
	if err := json.Unmarshal(got.Value, &maxRows); err != nil {
		return csvimport.Spec{}, csvimport.Limits{}, fmt.Errorf("read %s: %w", hrsettings.KeyMasterDataImportMaxRows, err)
	}
	return def.Spec, csvimport.Limits{MaxBytes: importMaxFileBytes, MaxRows: maxRows}, nil
}

// importReview is the outcome of the row checks of one list.
type importReview struct {
	issues  *csvimport.Issues
	valid   []importRow
	create  int
	skipped int
	// depth is the number of path segments of each valid division row, for the order of the payload.
	depth []int
}

// PreviewImport is the review step (BR9 to BR11). It checks every row of the table that the handler read, reads the
// existing tree or positions with one query (D09), and stores a run in the state `previewed` with the valid rows as
// payload. It writes no division, no position, and no activity line.
func (s *Service) PreviewImport(ctx context.Context, list string, t *csvimport.Table) (contract.ResponseRbacImportPreview, error) {
	user, def, err := importContext(ctx, list)
	if err != nil {
		return contract.ResponseRbacImportPreview{}, err
	}
	var rv importReview
	if def.Name == importDivisions {
		all, err := store.New(s.pool).ImportAllDivisions(ctx)
		if err != nil {
			return contract.ResponseRbacImportPreview{}, fmt.Errorf("read divisions: %w", err)
		}
		rv = reviewDivisions(t, all)
	} else {
		// One read of the rules per file; a missing value fails the preview before it stores a run (BR79).
		rules, err := s.nameTidyRules(ctx)
		if err != nil {
			return contract.ResponseRbacImportPreview{}, err
		}
		all, err := store.New(s.pool).ImportAllPositions(ctx)
		if err != nil {
			return contract.ResponseRbacImportPreview{}, fmt.Errorf("read positions: %w", err)
		}
		rv = reviewPositions(t, all, rules)
	}

	id := importrun.NewID()
	out := contract.ResponseRbacImportPreview{
		ErrorRows: rv.issues.ErrorRows(), Headers: t.Headers, ImportId: id, Issues: importrun.IssuesOf(rv.issues),
		IssuesTotal: rv.issues.Total(), SampleRows: sampleOf(rv.valid), TotalRows: len(t.Rows),
		ValidRows: len(rv.valid), WarningRows: rv.issues.WarningRows(),
	}
	out.Actions.Create, out.Actions.Skip = rv.create, rv.skipped

	var payload json.RawMessage
	if len(rv.valid) > 0 {
		if payload, err = json.Marshal(rv.valid); err != nil {
			return out, fmt.Errorf("marshal import payload: %w", err)
		}
	}
	preview, err := json.Marshal(out)
	if err != nil {
		return out, fmt.Errorf("marshal import preview: %w", err)
	}
	run, err := importrun.NewStore(s.pool).Create(ctx, s.pool, importrun.CreateParams{
		ID: id, Scope: importrun.Scope{Module: importModule, ImportType: def.Name, OwnerAccountID: user.ID},
		TotalRows: len(rv.valid), ChunkTotal: (len(rv.valid) + importChunkSize - 1) / importChunkSize,
		Preview: preview, Payload: payload,
	})
	if err != nil {
		return out, fmt.Errorf("create import run: %w", err)
	}
	out.ExpiresAt = jsontime.Time(run.ExpiresAt)
	return out, nil
}

func sampleOf(valid []importRow) []contract.ImportSampleRow {
	n := min(len(valid), importSampleRowCount)
	out := make([]contract.ImportSampleRow, 0, n)
	for _, r := range valid[:n] {
		out = append(out, contract.ImportSampleRow{Cells: r.Cells, RowNumber: r.Row})
	}
	return out
}

// ImportArgs is the payload of the import job. It holds ids and the actor only (J04): the valid rows stay in
// import_runs.payload.
type ImportArgs struct {
	// ImportID alone makes the unique key (J03, BR52): the actor fields differ between two inserts of one run.
	ImportID   string `json:"import_id" river:"unique"`
	List       string `json:"list"`
	ActorID    string `json:"actor_id"`
	ActorEmail string `json:"actor_email"`
	// TargetEmail is the email of the account that an act-as session acts as. It is empty outside act-as, and in a job
	// that an older version queued. ActorEmail is then the real actor and the end line gets the act-as prefix (S10).
	TargetEmail string `json:"target_email,omitempty"`
}

// Kind is the job kind name (platform/jobs).
func (ImportArgs) Kind() string { return jobs.KindRBACStructureImport }

// InsertOpts makes one job for each import id (J03).
func (ImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: importJobMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
}

// ExecuteImport starts the job of a reviewed import (settings BR59). `Enqueue`, the job insert, and the activity line
// commit in one transaction; a failed step rolls the whole back and leaves the run `previewed` (settings BR52). A
// division or position import has no mode: an existing name is skipped (BR10).
func (s *Service) ExecuteImport(ctx context.Context, list, importID string) (contract.ImportEnqueued, error) {
	user, def, err := importContext(ctx, list)
	if err != nil {
		return contract.ImportEnqueued{}, err
	}
	if s.jobs == nil {
		return contract.ImportEnqueued{}, errors.New("rbac: execute import: no job client")
	}
	scope := importrun.Scope{Module: importModule, ImportType: def.Name, OwnerAccountID: user.ID}
	var out contract.ImportEnqueued
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		run, err := importrun.NewStore(s.pool).Enqueue(ctx, tx, scope, importID, "")
		if err != nil {
			return importrun.EnqueueError(err)
		}
		actor, target := importrun.ActorEmails(user)
		args := ImportArgs{ImportID: run.ID, List: def.Name, ActorID: user.ID, ActorEmail: actor, TargetEmail: target}
		if _, err := s.jobs.InsertTx(ctx, tx, args, nil); err != nil {
			return fmt.Errorf("insert import job: %w", err)
		}
		out = contract.ImportEnqueued{ImportId: run.ID, State: contract.ImportRunState(run.State)}
		// The line names the list and the row count, never a cell value (settings BR55).
		return s.activity.LogTx(ctx, tx, activity.Create, fmt.Sprintf("Impor %s dimulai: %d baris valid", def.Name, run.TotalRows))
	})
	return out, err
}

// ImportStatus reads the progress and the result for the uploader (settings BR54). Another account, an unknown id,
// another list, and a run that is still `previewed` answer 404. The counters of an unfinished run are not a result.
func (s *Service) ImportStatus(ctx context.Context, list, importID string) (contract.ResponseRbacImportStatus, error) {
	user, def, err := importContext(ctx, list)
	if err != nil {
		return contract.ResponseRbacImportStatus{}, err
	}
	scope := importrun.Scope{Module: importModule, ImportType: def.Name, OwnerAccountID: user.ID}
	run, err := importrun.NewStore(s.pool).GetStatus(ctx, s.pool, scope, importID)
	if errors.Is(err, importrun.ErrNotFound) || (err == nil && run.State == importrun.StatePreviewed) {
		return contract.ResponseRbacImportStatus{}, importrun.EnqueueError(importrun.ErrNotFound)
	}
	if err != nil {
		return contract.ResponseRbacImportStatus{}, fmt.Errorf("read import status: %w", err)
	}
	out := contract.ResponseRbacImportStatus{ImportId: run.ID, Progress: run.Progress, State: contract.ImportRunState(run.State), TotalRows: run.TotalRows}
	if run.FailedCode != "" {
		code := run.FailedCode
		out.FailedCode = &code
	}
	if run.State == importrun.StateCompleted && len(run.Result) > 0 {
		var res importResult
		if err := json.Unmarshal(run.Result, &res); err != nil {
			return contract.ResponseRbacImportStatus{}, fmt.Errorf("decode import result: %w", err)
		}
		if res.Issues == nil {
			res.Issues = []contract.ImportRowIssue{}
		}
		out.Result = &res
	}
	return out, nil
}

// ImportWorker runs the structure import job in cmd/worker.
type ImportWorker struct {
	river.WorkerDefaults[ImportArgs]
	svc *Service
}

// NewImportWorker builds the worker from the process dependencies.
func NewImportWorker(d deps.Deps) *ImportWorker {
	return &ImportWorker{svc: NewService(d.Pool, d.Logger, hrsettings.NewPolicy(platformsettings.NewReader()), d.Now, businessZone(d))}
}

// businessZone loads Config.BusinessTimeZone. The config check already proved the name, so a failure falls back to UTC.
func businessZone(d deps.Deps) *time.Location {
	zone, err := time.LoadLocation(d.Config.BusinessTimeZone)
	if err != nil {
		return time.UTC
	}
	return zone
}

// RegisterJobs adds the worker of the module to workers (J01). The module has no periodic job.
func RegisterJobs(workers *river.Workers, d deps.Deps) error {
	if err := river.AddWorkerSafely(workers, NewImportWorker(d)); err != nil {
		return fmt.Errorf("rbac: register import worker: %w", err)
	}
	return nil
}

// Work writes the valid rows of a run in chunks. HandleWorkError decides cancel, retry, or the final failure of the
// run (J05); a final failure clears the partial counters, so a failed run has an empty result.
func (w *ImportWorker) Work(ctx context.Context, job *river.Job[ImportArgs]) error {
	err := w.svc.runImport(ctx, job.Args)
	return importrun.HandleWorkError(ctx, importrun.NewStore(w.svc.pool), job.Args.ImportID, job.Attempt, job.MaxAttempts, err)
}

// runImport gives the shared job flow of platform/importrun the chunk write and the result of this module. A run that
// is gone or already final cancels the job and writes nothing.
func (s *Service) runImport(ctx context.Context, args ImportArgs) error {
	def, ok := importListFor(args.List)
	if !ok {
		return fmt.Errorf("%w: unknown import list", importrun.ErrInvalidPayload)
	}
	// The position job reads the rules at its start and tidies the cached typed name with them (BR77, AC181). A
	// missing value fails the run before any write (BR79). The division job reads none (BR70).
	var rules nametidy.Rules
	if def.Name == importPositions {
		var err error
		if rules, err = s.nameTidyRules(ctx); err != nil {
			return err
		}
	}
	return importrun.RunJob(ctx, s.pool, importrun.NewStore(s.pool), importrun.JobSpec[importRow, importResult]{
		Scope:     importrun.Scope{Module: importModule, ImportType: def.Name, OwnerAccountID: args.ActorID},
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
		Write: func(ctx context.Context, tx pgx.Tx, _ importrun.Run, rows []importRow, res *importResult) error {
			q := store.New(tx)
			if def.Name == importDivisions {
				return writeDivisionChunk(ctx, q, rows, res)
			}
			return writePositionChunk(ctx, q, rows, rules, res)
		},
		Finish: func(ctx context.Context, res importResult) {
			actor := auth.WithUser(ctx, importrun.ActorUser(args.ActorID, args.ActorEmail, args.TargetEmail))
			s.activity.Log(actor, activity.Create, fmt.Sprintf("Impor %s selesai: dibuat %d, diperbarui %d, dilewati %d, gagal %d, ditolak %d",
				def.Name, res.Created, res.Updated, res.Skipped, res.Failed, res.Rejected))
		},
	})
}
