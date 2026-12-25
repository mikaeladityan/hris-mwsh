package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The rejudge job (delta-time-off.md §3, rule 2). An approval or a cancellation of time off calls RejudgeScheduler inside its
// own transaction. The job judges the named days again, so a retro leave or a cancelled leave never depends on the re-read
// window of the status job.

// KindRejudge is the job kind. It is stored in river_job and never renamed (J07). The constant sits here, not in
// platform/jobs, because plan track be-deltas does not own platform/ (see the T29 report).
const KindRejudge = "attendance_rejudge"

// ErrRejudgeArgs means that the payload of a rejudge job cannot be fixed by a retry (J06).
var ErrRejudgeArgs = errors.New("attendance: invalid rejudge job arguments")

// RejudgePair is one employee and one local work date, as an id and a YYYY-MM-DD text (J04: ids only).
type RejudgePair struct {
	EmployeeID string `json:"employee_id"`
	Date       string `json:"date"`
}

// RejudgeArgs is the payload of the rejudge job: the days to judge again.
type RejudgeArgs struct {
	Pairs []RejudgePair `json:"pairs"`
}

// Kind is the job kind name.
func (RejudgeArgs) Kind() string { return KindRejudge }

// InsertOpts: five attempts. The job is not unique: two approvals are two jobs, and a repeated judgment changes nothing (J03).
func (RejudgeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: rejudgeJobMaxAttempts}
}

// parse checks the payload before the first write (J06) and returns the pairs as civil dates.
func (a RejudgeArgs) parse() ([]timeoffports.EmployeeDate, error) {
	if len(a.Pairs) == 0 {
		return nil, fmt.Errorf("%w: no pair", ErrRejudgeArgs)
	}
	out := make([]timeoffports.EmployeeDate, len(a.Pairs))
	for i, p := range a.Pairs {
		if p.EmployeeID == "" {
			return nil, fmt.Errorf("%w: pair %d has no employee", ErrRejudgeArgs, i)
		}
		day, err := time.Parse(time.DateOnly, p.Date)
		if err != nil {
			return nil, fmt.Errorf("%w: pair %d date %q", ErrRejudgeArgs, i, p.Date)
		}
		out[i] = pairOf(p.EmployeeID, day)
	}
	return out, nil
}

// rejudge judges the records of the pairs again with the time off that holds now. A pair with no record has nothing to judge:
// the status job makes a record for a planned day by itself. A record that another writer holds is skipped by the rebuild and
// counted, and the next status run judges it with the same time off.
func (s *service) rejudge(ctx context.Context, args RejudgeArgs) (RebuildResult, error) {
	var res RebuildResult
	pairs, err := args.parse()
	if err != nil {
		return res, err
	}
	now := s.now()
	for start := 0; start < len(pairs); start += jobBatchSize {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		chunk := pairs[start:min(start+jobBatchSize, len(pairs))]
		ids := make([]string, len(chunk))
		dates := make([]pgtype.Date, len(chunk))
		for i, p := range chunk {
			ids[i] = p.EmployeeID
			dates[i] = pgtype.Date{Time: p.Date, Valid: true}
		}
		records, err := store.New(s.pool).ListRecordIDsOfPairs(ctx, store.ListRecordIDsOfPairsParams{EmployeeIds: ids, WorkDates: dates})
		if err != nil {
			return res, fmt.Errorf("attendance: list the records to judge again: %w", err)
		}
		claims, err := s.timeOffFor(ctx, s.pool, chunk) // one batch for the chunk
		if err != nil {
			return res, err
		}
		for _, id := range records {
			skipped, err := s.rebuildRecord(ctx, id, now, claims)
			switch {
			case err != nil:
				return res, fmt.Errorf("attendance: judge record %s again: %w", id, err)
			case skipped:
				res.Skipped++
			default:
				res.Rebuilt++
			}
		}
	}
	return res, nil
}

// RejudgeWorker runs the rejudge job.
type RejudgeWorker struct {
	river.WorkerDefaults[RejudgeArgs]
	svc *service
}

// Work judges the days again. A bad payload is cancelled, because a retry cannot fix it (J06).
func (w *RejudgeWorker) Work(ctx context.Context, job *river.Job[RejudgeArgs]) error {
	res, err := w.svc.rejudge(ctx, job.Args)
	if errors.Is(err, ErrRejudgeArgs) {
		return river.JobCancel(err)
	}
	if err != nil {
		return err
	}
	if recErr := river.RecordOutput(ctx, res); recErr != nil {
		w.svc.log.WarnContext(ctx, "attendance rejudge job: record output", "error", recErr.Error())
	}
	return nil
}

// RejudgeScheduler is the attendance implementation of attendanceports.RejudgeScheduler. It inserts the job with InsertTx, so
// the job exists exactly when the caller's transaction commits (J02, ADR 0034). internal/app binds it (plan T64).
type RejudgeScheduler struct {
	jobs *river.Client[pgx.Tx]
}

// NewRejudgeScheduler returns the scheduler over the insert-only River client.
func NewRejudgeScheduler(jobs *river.Client[pgx.Tx]) *RejudgeScheduler {
	return &RejudgeScheduler{jobs: jobs}
}

var _ attendanceports.RejudgeScheduler = (*RejudgeScheduler)(nil)

// Schedule inserts one job for each chunk of pairs. tx must be a transaction: a pool would commit the job apart from the
// approval, so the call fails and the approval rolls back. An empty batch inserts nothing.
func (r *RejudgeScheduler) Schedule(ctx context.Context, tx attendanceports.DBTX, pairs []attendanceports.EmployeeDate) error {
	if len(pairs) == 0 {
		return nil
	}
	pgxTx, ok := tx.(pgx.Tx)
	if !ok {
		return errors.New("attendance: the rejudge schedule needs the caller's transaction")
	}
	if r == nil || r.jobs == nil {
		return attendanceports.ErrNotWired
	}
	for start := 0; start < len(pairs); start += jobBatchSize {
		chunk := pairs[start:min(start+jobBatchSize, len(pairs))]
		args := RejudgeArgs{Pairs: make([]RejudgePair, len(chunk))}
		for i, p := range chunk {
			args.Pairs[i] = RejudgePair{EmployeeID: p.EmployeeID, Date: p.Date.Time().Format(time.DateOnly)}
		}
		if _, err := r.jobs.InsertTx(ctx, pgxTx, args, nil); err != nil {
			return fmt.Errorf("attendance: insert the rejudge job: %w", err)
		}
	}
	return nil
}
