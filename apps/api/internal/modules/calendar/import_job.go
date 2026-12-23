package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// KindEntryImport is the job kind of the entry import (J07: the name is stored, never rename it).
const KindEntryImport = jobs.KindCalendarEntryImport

// EntryImportArgs is the payload of the import job. Ids only (J04); the rows are in the run (BR49).
type EntryImportArgs struct {
	ImportID       string `json:"import_id"`
	OwnerAccountID string `json:"owner_account_id"`
}

// Kind is the job kind name.
func (EntryImportArgs) Kind() string { return KindEntryImport }

// InsertOpts makes one job for each import id (J03). The execute also refuses a second run, so the unique options are
// the second guard.
func (EntryImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: jobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: liveStates},
	}
}

// EntryImportWorker runs the import job in cmd/worker.
type EntryImportWorker struct {
	river.WorkerDefaults[EntryImportArgs]
	svc *Service
}

// NewEntryImportWorker builds the worker from the process dependencies. It needs the notifier of the submit, because
// each request tells the holders of its first step (BR53).
func NewEntryImportWorker(d deps.Deps) *EntryImportWorker {
	return &EntryImportWorker{svc: jobService(d)}
}

// Work makes the requests of the run. Empty args are cancelled (J06). Any other error goes through the platform
// handler: a payload no retry can fix fails the run, and the last failed attempt fails it with a fixed code (BR14).
func (w *EntryImportWorker) Work(ctx context.Context, job *river.Job[EntryImportArgs]) error {
	args := job.Args
	if args.ImportID == "" || args.OwnerAccountID == "" {
		return river.JobCancel(fmt.Errorf("calendar: entry import payload is not valid: %+v", args))
	}
	err := w.svc.runEntryImport(ctx, args.ImportID, args.OwnerAccountID)
	return importrun.HandleWorkError(ctx, w.svc.runs(), args.ImportID, job.Attempt, job.MaxAttempts, err)
}

// runEntryImport reads the run, writes one request for each calendar group in ascending calendar id, and completes
// the run with the result (BR42, BR49). Each group is one chunk: its transaction makes the request and records the
// progress. A retry resumes at `chunks_done`, so no group runs twice.
func (s *Service) runEntryImport(ctx context.Context, importID, ownerID string) error {
	runs := s.runs()
	scope := importrun.Scope{Module: importModule, ImportType: entryImportType, OwnerAccountID: ownerID}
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

	var payload entryImportPayload
	if err := json.Unmarshal(run.Payload, &payload); err != nil || len(payload.Groups) == 0 {
		return fmt.Errorf("%w: the payload of %s cannot be read", importrun.ErrInvalidPayload, importID)
	}
	groups := payload.Groups
	sort.Slice(groups, func(i, j int) bool { return groups[i].CalendarID < groups[j].CalendarID })
	spans := make([]importrun.Span, len(groups))
	for i := range groups {
		spans[i] = importrun.Span{From: i, To: i + 1}
	}

	outcomes := make([]*groupOutcome, len(groups))
	err = importrun.RunChunks(ctx, s.pool, runs, run, spans, func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		out, err := s.writeEntryGroup(ctx, tx, ownerID, importID, payload.Reason, groups[span.From])
		if err != nil {
			return err
		}
		outcomes[span.From] = &out
		return nil
	})
	if err != nil {
		return err
	}

	// The groups of an earlier attempt are read back from their requests (BR48).
	q := store.New(s.pool)
	for i, g := range groups {
		if outcomes[i] != nil {
			continue
		}
		out, err := s.outcomeOfDoneGroup(ctx, q, ownerID, importID, g)
		if err != nil {
			return err
		}
		outcomes[i] = &out
	}
	result, err := json.Marshal(entryImportResultOf(outcomes))
	if err != nil {
		return err
	}
	if err := runs.Complete(ctx, importID, result); err != nil && !errors.Is(err, importrun.ErrNotActive) {
		return err
	}
	return nil
}

// outcomeOfDoneGroup is the outcome of a group that an earlier attempt committed. A group with no request had no row
// left or no approval flow at that time, so the rows that pass a new check have the code NO_APPROVAL_FLOW.
func (s *Service) outcomeOfDoneGroup(ctx context.Context, q *store.Queries, ownerID, importID string, g entryImportGroup) (groupOutcome, error) {
	out, found, err := s.recoverGroup(ctx, q, ownerID, importID, g)
	if err != nil || found {
		return out, err
	}
	_, kept, skipped, err := s.recheckGroup(ctx, q, g)
	if err != nil {
		return groupOutcome{}, err
	}
	return groupOutcome{Skipped: append(skipped, skipAll(entryImportGroup{Items: kept}, colCompany, entryIssueNoFlow)...)}, nil
}

// entryImportResultOf builds the result of the run: the counts, the requests in the order of the groups, and the
// skipped rows as issues, at most 200 with the exact total (BR47, api.md endpoint 24). `updated` is always 0, and
// `failed` is 0 because a failed group fails the run (BR49).
func entryImportResultOf(outcomes []*groupOutcome) contract.EntryImportResult {
	issues := csvimport.NewIssues(0)
	res := contract.EntryImportResult{Requests: []contract.EntryImportRequest{}}
	for _, o := range outcomes {
		res.Created += o.Created
		res.Skipped += len(o.Skipped)
		if o.Request != nil {
			res.Requests = append(res.Requests, *o.Request)
		}
		for _, sk := range o.Skipped {
			issues.Add(csvimport.Issue{Row: sk.Row, Column: sk.Column, Code: sk.Code, Severity: csvimport.SeverityError})
		}
	}
	res.Issues = importIssuesBody(issues)
	res.IssuesTotal = issues.Total()
	return res
}
