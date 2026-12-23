package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	platformstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// KindAssignmentImport is the job kind of the assignment import (J07: the name is stored, never rename it).
const KindAssignmentImport = jobs.KindScheduleAssignmentImport

const assignmentImportMaxAttempts = 3

// importLiveStates are the states in which a unique job blocks a second insert (J03).
var importLiveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// AssignmentImportArgs is the payload of the import job. Ids only (J04); the rows are in the run (BR43).
type AssignmentImportArgs struct {
	ImportID       string `json:"import_id"`
	OwnerAccountID string `json:"owner_account_id"`
}

// Kind is the job kind name.
func (AssignmentImportArgs) Kind() string { return KindAssignmentImport }

// InsertOpts makes one job for each import id (J03). The execute also refuses a second run, so the unique options are
// the second guard.
func (AssignmentImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: assignmentImportMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: importLiveStates},
	}
}

// AssignmentImportWorker runs the import job in cmd/worker.
type AssignmentImportWorker struct {
	river.WorkerDefaults[AssignmentImportArgs]
	svc *Service
}

// NewAssignmentImportWorker builds the worker from the process dependencies.
func NewAssignmentImportWorker(d deps.Deps) *AssignmentImportWorker {
	return &AssignmentImportWorker{svc: NewService(d.Pool, d.Logger, d.Now, d.Config.BusinessTimeZone)}
}

// Work writes the rows of the run. Empty args are cancelled (J06). Any other error goes through the platform handler:
// a payload no retry can fix fails the run, and the last failed attempt fails it with a fixed code (BR14).
func (w *AssignmentImportWorker) Work(ctx context.Context, job *river.Job[AssignmentImportArgs]) error {
	args := job.Args
	if args.ImportID == "" || args.OwnerAccountID == "" {
		return river.JobCancel(fmt.Errorf("schedule: assignment import payload is not valid: %+v", args))
	}
	err := w.svc.runAssignmentImport(ctx, args.ImportID, args.OwnerAccountID)
	return importrun.HandleWorkError(ctx, w.svc.runs(), args.ImportID, job.Attempt, job.MaxAttempts, err)
}

// RegisterJobs registers the worker of the module (ADR 0034). The module has no periodic job.
func RegisterJobs(workers *river.Workers, d deps.Deps) error {
	if err := river.AddWorkerSafely(workers, NewAssignmentImportWorker(d)); err != nil {
		return fmt.Errorf("schedule: register assignment import worker: %w", err)
	}
	return nil
}

// WithJobs sets the River client that execute inserts the job with. internal/app passes the insert-only client.
func (s *Service) WithJobs(c *river.Client[pgx.Tx]) *Service {
	s.jobs = c
	return s
}

// WithImportChunkRows sets the rows of one chunk transaction. A value of 0 or less keeps the default.
func (s *Service) WithImportChunkRows(n int) *Service {
	s.importChunkRows = n
	return s
}

// runAssignmentImport reads the run, writes the valid rows in chunks, and completes the run with the result (BR43).
// Each chunk is one transaction that also records the progress offset and the partial result, so a retry resumes at the
// first chunk that is not committed and no row is written twice. A run that an earlier attempt finished stays as it is.
func (s *Service) runAssignmentImport(ctx context.Context, importID, ownerID string) error {
	runs := s.runs()
	run, err := runs.Get(ctx, s.pool, assignmentRunScope(ownerID), importID)
	if errors.Is(err, importrun.ErrNotFound) {
		return river.JobCancel(fmt.Errorf("schedule: import run %s does not exist", importID))
	}
	if err != nil {
		return err
	}
	if run.State == importrun.StateCompleted || run.State == importrun.StateFailed {
		return nil
	}
	if err := runs.Start(ctx, importID); err != nil {
		return err
	}

	var payload assignmentImportPayload
	if err := json.Unmarshal(run.Payload, &payload); err != nil || len(payload.Items) == 0 || payload.ChunkRows <= 0 {
		return fmt.Errorf("%w: the payload of %s cannot be read", importrun.ErrInvalidPayload, importID)
	}
	email, err := store.New(s.pool).ImportActorEmail(ctx, ownerID)
	if isNoRows(err) {
		return fmt.Errorf("%w: the account of %s does not exist", importrun.ErrInvalidPayload, importID)
	}
	if err != nil {
		return err
	}

	// The partial result of the chunks that an earlier attempt committed (importrun SavePartialTx).
	acc := contract.ScheduleAssignmentImportResult{Issues: []contract.ImportRowIssue{}}
	if len(run.Result) > 0 {
		if err := json.Unmarshal(run.Result, &acc); err != nil {
			return fmt.Errorf("%w: the partial result of %s cannot be read", importrun.ErrInvalidPayload, importID)
		}
	}
	spans := importrun.FixedSpans(len(payload.Items), payload.ChunkRows)
	err = importrun.RunChunks(ctx, s.pool, runs, run, spans, func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		out, err := s.writeScopedChunk(ctx, tx, email, ownerID, payload.Items[span.From:span.To])
		if err != nil {
			return err
		}
		next := acc
		next.Issues = slices.Clone(acc.Issues)
		next.Created += out.created
		next.Closed += out.closed
		for _, sk := range out.skipped {
			next.Skipped++
			next.IssuesTotal++
			if len(next.Issues) < csvimport.DefaultKeepIssues {
				col := colValidFrom
				next.Issues = append(next.Issues, contract.ImportRowIssue{
					RowNumber: sk.row, Column: &col, Code: sk.code, Severity: contract.ImportIssueSeverity(csvimport.SeverityError),
				})
			}
		}
		if span.To == len(payload.Items) {
			summary := fmt.Sprintf("Impor penetapan pola %s: %d dibuat, %d ditutup, %d dilewati", importID, next.Created, next.Closed, next.Skipped)
			if err := s.activity.LogAsTx(ctx, tx, email, "", activity.Create, summary); err != nil {
				return err
			}
		}
		partial, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err := runs.SavePartialTx(ctx, tx, importID, partial); err != nil {
			return err
		}
		acc = next
		return nil
	})
	if err != nil {
		return err
	}
	final, err := json.Marshal(acc)
	if err != nil {
		return err
	}
	if err := runs.Complete(ctx, importID, final); err != nil && !errors.Is(err, importrun.ErrNotActive) {
		return err
	}
	return nil
}

// skippedAssignmentRow is a row that the re-check or the database refused at execute (BR43).
type skippedAssignmentRow struct {
	row  int
	code string
}

type assignmentChunkOutcome struct {
	created, closed int
	skipped         []skippedAssignmentRow
}

// chunkRow is a row of the chunk that passed the re-check, with the live row that it closes (nil for none).
type chunkRow struct {
	item   assignmentImportItem
	from   time.Time
	until  *time.Time
	closes bool
}

// writeScopedChunk reads the company access list of the owner again, in the transaction of the chunk, and skips the rows
// of a company out of scope with the issue that the preview gives for it (S05). Execute checked the list at its call,
// but a retry can run much later. An owner who is gone or inactive reaches no company.
func (s *Service) writeScopedChunk(ctx context.Context, tx pgx.Tx, actor, ownerID string, items []assignmentImportItem) (assignmentChunkOutcome, error) {
	owner, err := rbac.ReadActAsActor(ctx, platformstore.New(tx), ownerID)
	if err != nil {
		return assignmentChunkOutcome{}, err
	}
	scope := rbac.Scope{}
	if owner != nil {
		scope = rbac.Scope{All: owner.ScopeAll, IDs: owner.CompanyIDs}
	}
	allowed := make([]assignmentImportItem, 0, len(items))
	var denied []skippedAssignmentRow
	for _, it := range items {
		if scope.Allows(it.CompanyID) {
			allowed = append(allowed, it)
		} else {
			denied = append(denied, skippedAssignmentRow{row: it.Row, code: issueCompanyNotFound})
		}
	}
	out, err := s.writeAssignmentChunk(ctx, tx, actor, allowed)
	if err != nil {
		return out, err
	}
	if len(denied) > 0 {
		out.skipped = append(out.skipped, denied...)
		slices.SortFunc(out.skipped, func(a, b skippedAssignmentRow) int { return a.row - b.row })
	}
	return out, nil
}

// writeAssignmentChunk checks the rows of one chunk again and writes them (BR43). The state may have changed since
// the preview: a date has begun, or a manual assignment was added. A row that fails the check is skipped. The rows that
// pass go in with one close statement and one insert statement (D09). When the database refuses the bulk insert
// (an overlap that appeared after the read, or a target that is gone), the chunk replays row by row, each row in a
// savepoint, and lists the refused rows (D03). Each change writes one activity line under the uploader.
func (s *Service) writeAssignmentChunk(ctx context.Context, tx pgx.Tx, actor string, items []assignmentImportItem) (assignmentChunkOutcome, error) {
	var out assignmentChunkOutcome
	q := store.New(tx)
	var companyIDs, targetKeys []string
	for _, it := range items {
		companyIDs = appendKey(companyIDs, it.CompanyID)
		targetKeys = appendKey(targetKeys, it.targetKey())
	}
	today := make(map[string]time.Time, len(companyIDs))
	for _, id := range companyIDs {
		day, err := s.latestToday(ctx, q, id)
		if err != nil {
			return out, err
		}
		today[id] = day
	}
	liveRows, err := q.ImportLiveAssignments(ctx, store.ImportLiveAssignmentsParams{CompanyIds: companyIDs, TargetKeys: targetKeys})
	if err != nil {
		return out, fmt.Errorf("read live assignments: %w", err)
	}
	live := map[[2]string][]livePeriod{}
	for _, l := range liveRows {
		p := livePeriod{From: l.ValidFrom.Time}
		if l.ValidUntil.Valid {
			u := l.ValidUntil.Time
			p.Until = &u
		}
		key := [2]string{l.CompanyID, l.TargetKey.String}
		live[key] = append(live[key], p)
	}

	placed := map[[2]string][]livePeriod{}
	var rows []chunkRow
	for _, it := range items {
		from, ok := parseImportDay(it.From)
		if !ok {
			return out, fmt.Errorf("%w: row %d has a bad date", importrun.ErrInvalidPayload, it.Row)
		}
		var until *time.Time
		if it.Until != "" {
			u, ok := parseImportDay(it.Until)
			if !ok {
				return out, fmt.Errorf("%w: row %d has a bad date", importrun.ErrInvalidPayload, it.Row)
			}
			until = &u
		}
		key := [2]string{it.CompanyID, it.targetKey()}
		skip := func(code string) { out.skipped = append(out.skipped, skippedAssignmentRow{row: it.Row, code: code}) }
		if !untilAfterFrom(from, until) {
			skip(issuePeriodInvalid)
			continue
		}
		if hasBegun(from, today[it.CompanyID]) {
			skip(issueDateBegun)
			continue
		}
		if slices.ContainsFunc(placed[key], func(p livePeriod) bool { return p.overlaps(from, until) }) {
			skip(issueOverlapInFile)
			continue
		}
		verdict, at := clashWithLive(live[key], from, until)
		if verdict == liveOverlaps {
			skip(issueOverlapLive)
			continue
		}
		row := chunkRow{item: it, from: from, until: until}
		if verdict == liveCloses {
			closedAt := from
			live[key][at].Until = &closedAt
			row.closes = true
		}
		placed[key] = append(placed[key], livePeriod{From: from, Until: until})
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return out, nil
	}

	closed, err := s.writeChunkRows(ctx, tx, actor, rows, &out)
	if err != nil {
		return out, err
	}
	out.closed = len(closed)
	for _, c := range closed {
		desc := fmt.Sprintf("Impor penetapan pola: penetapan sebelumnya mulai %s berakhir %s", c.from, c.until)
		if err := s.activity.LogAsTx(ctx, tx, actor, "", activity.Update, desc); err != nil {
			return out, err
		}
	}
	return out, nil
}

type closedAssignment struct{ from, until string }

// writeChunkRows runs the bulk statements in a savepoint and falls back to the row-by-row replay. It answers the rows
// that it closed and adds the created count and the refused rows to out. It writes the activity line of each created row.
func (s *Service) writeChunkRows(ctx context.Context, tx pgx.Tx, actor string, rows []chunkRow, out *assignmentChunkOutcome) ([]closedAssignment, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin savepoint: %w", err)
	}
	closed, inserted, err := applyChunkRows(ctx, sp, rows)
	switch code := db.ErrorCode(err); {
	case err == nil && inserted == len(rows):
		if err := sp.Commit(ctx); err != nil {
			return nil, fmt.Errorf("release savepoint: %w", err)
		}
		out.created = len(rows)
		return closed, s.logCreated(ctx, tx, actor, rows)
	case err == nil:
		_ = sp.Rollback(ctx)
		return nil, fmt.Errorf("insert assignments: %d of %d rows written", inserted, len(rows))
	case code != pgExclusionViolation && code != pgForeignKeyViolation:
		_ = sp.Rollback(ctx)
		return nil, fmt.Errorf("write assignments: %w", err)
	}
	if err := sp.Rollback(ctx); err != nil {
		return nil, fmt.Errorf("roll back savepoint: %w", err)
	}

	// The replay is the exception path (D09): one savepoint for each row.
	var allClosed []closedAssignment
	var written []chunkRow
	for _, r := range rows {
		one, err := tx.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("begin savepoint: %w", err)
		}
		closed, inserted, err := applyChunkRows(ctx, one, []chunkRow{r})
		switch code := db.ErrorCode(err); {
		case err == nil && inserted == 1:
			if err := one.Commit(ctx); err != nil {
				return nil, fmt.Errorf("release savepoint: %w", err)
			}
			allClosed = append(allClosed, closed...)
			written = append(written, r)
		case code == pgExclusionViolation:
			_ = one.Rollback(ctx)
			out.skipped = append(out.skipped, skippedAssignmentRow{row: r.item.Row, code: issueOverlapLive})
		case code == pgForeignKeyViolation:
			_ = one.Rollback(ctx)
			out.skipped = append(out.skipped, skippedAssignmentRow{row: r.item.Row, code: issueTargetNotFound})
		default:
			_ = one.Rollback(ctx)
			return nil, fmt.Errorf("write assignment of row %d: %w", r.item.Row, err)
		}
	}
	out.created = len(written)
	slices.SortFunc(out.skipped, func(a, b skippedAssignmentRow) int { return a.row - b.row })
	return allClosed, s.logCreated(ctx, tx, actor, written)
}

// applyChunkRows closes the live rows and inserts the rows with two statements.
func applyChunkRows(ctx context.Context, tx pgx.Tx, rows []chunkRow) ([]closedAssignment, int, error) {
	q := store.New(tx)
	var closeCompanies, closeKeys []string
	var closeUntils []pgtype.Date
	ins := store.InsertAssignmentsBulkParams{}
	for _, r := range rows {
		if r.closes {
			closeCompanies = append(closeCompanies, r.item.CompanyID)
			closeKeys = append(closeKeys, r.item.targetKey())
			closeUntils = append(closeUntils, pgDate(r.from))
		}
		ins.CompanyIds = append(ins.CompanyIds, r.item.CompanyID)
		ins.PatternIds = append(ins.PatternIds, r.item.PatternID)
		ins.TargetLevels = append(ins.TargetLevels, r.item.Level)
		ins.TargetIds = append(ins.TargetIds, r.item.TargetID)
		ins.ValidFroms = append(ins.ValidFroms, pgDate(r.from))
		until := pgtype.Date{}
		if r.until != nil {
			until = pgDate(*r.until)
		}
		ins.ValidUntils = append(ins.ValidUntils, until)
	}
	var closed []closedAssignment
	if len(closeKeys) > 0 {
		got, err := q.CloseOpenAssignmentsBulk(ctx, store.CloseOpenAssignmentsBulkParams{
			CompanyIds: closeCompanies, TargetKeys: closeKeys, ValidUntils: closeUntils,
		})
		if err != nil {
			return nil, 0, err
		}
		for _, g := range got {
			closed = append(closed, closedAssignment{from: g.ValidFrom.Time.Format(time.DateOnly), until: g.ValidUntil.Time.Format(time.DateOnly)})
		}
	}
	n, err := q.InsertAssignmentsBulk(ctx, ins)
	return closed, int(n), err
}

// logCreated writes the activity line of each assignment written, as the manual create does (S02, BR45).
func (s *Service) logCreated(ctx context.Context, tx pgx.Tx, actor string, rows []chunkRow) error {
	for _, r := range rows {
		desc := fmt.Sprintf("Impor penetapan pola: %s mulai %s (baris %d)", r.item.Level, r.item.From, r.item.Row)
		if err := s.activity.LogAsTx(ctx, tx, actor, "", activity.Create, desc); err != nil {
			return err
		}
	}
	return nil
}
