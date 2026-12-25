package importrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// JobSpec describes the job of one import: the run, and what the module does with its rows. The module keeps its
// row type, its chunk write, and its result body; RunJob keeps the flow that every import shares (BR13, BR14).
type JobSpec[Row, Res any] struct {
	// Scope names the run: the module, the import type, and the owner account (BR10).
	Scope Scope
	// ImportID is the id of the run.
	ImportID string
	// ChunkSize is the most rows of one chunk transaction.
	ChunkSize int
	// NewResult builds the first result of a run, for example with the `rejected` count of the review.
	NewResult func(run Run) (Res, error)
	// Normalize fixes a partial result that a retry decoded (optional): a nil slice becomes an empty one.
	Normalize func(res *Res)
	// Write writes the rows of one chunk with the chunk transaction and updates res. RunJob saves res in the same
	// transaction, so a retry goes on from the chunks done.
	Write func(ctx context.Context, tx pgx.Tx, run Run, rows []Row, res *Res) error
	// Finish runs after the run is completed, for the activity line (optional). It cannot fail the job.
	Finish func(ctx context.Context, res Res)
	// FinishTx runs in the transaction that completes the run (optional): its writes commit with the state
	// `completed`. An error rolls the completion back and the job retries; the run stays active with every chunk done.
	// It runs before Finish. A spec without FinishTx completes the run as before.
	FinishTx func(ctx context.Context, tx pgx.Tx, res Res) error
}

// RunJob is the whole body of an import worker. It reads the run with the owner scope, cancels the job when the run is
// gone or already final (writes nothing), decodes the payload, starts the run, goes on from the partial result of an
// earlier attempt, writes the chunks from the first one that is not written, and completes the run with the result.
// The worker passes the returned error to HandleWorkError (BR14).
func RunJob[Row, Res any](ctx context.Context, pool *pgxpool.Pool, s *Store, spec JobSpec[Row, Res]) error {
	if spec.ImportID == "" || spec.Scope.OwnerAccountID == "" || spec.NewResult == nil || spec.Write == nil {
		return fmt.Errorf("%w: import job is not valid", ErrInvalidPayload)
	}
	run, err := s.Get(ctx, pool, spec.Scope, spec.ImportID)
	if errors.Is(err, ErrNotFound) {
		return river.JobCancel(fmt.Errorf("import run %s is gone", spec.ImportID))
	}
	if err != nil {
		return err
	}
	if run.State != StateQueued && run.State != StateActive {
		return river.JobCancel(fmt.Errorf("import run %s is %s", run.ID, run.State))
	}
	var rows []Row
	if err := json.Unmarshal(run.Payload, &rows); err != nil || len(rows) == 0 {
		return fmt.Errorf("%w: payload does not decode", ErrInvalidPayload)
	}
	if err := s.Start(ctx, run.ID); err != nil {
		return river.JobCancel(err)
	}

	res, err := resumeResult(run, spec)
	if err != nil {
		return err
	}
	spans := FixedSpans(len(rows), spec.ChunkSize)
	err = RunChunks(ctx, pool, s, run, spans, func(ctx context.Context, tx pgx.Tx, span Span) error {
		if err := spec.Write(ctx, tx, run, rows[span.From:span.To], &res); err != nil {
			return err
		}
		body, err := json.Marshal(res)
		if err != nil {
			return fmt.Errorf("marshal partial import result: %w", err)
		}
		return s.SavePartialTx(ctx, tx, run.ID, body)
	})
	if err != nil {
		return err
	}
	body, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("marshal import result: %w", err)
	}
	if spec.FinishTx != nil {
		err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
			if err := s.CompleteTx(ctx, tx, run.ID, body); err != nil {
				return err
			}
			return spec.FinishTx(ctx, tx, res)
		})
		if err != nil {
			return err
		}
	} else if err := s.Complete(ctx, run.ID, body); err != nil {
		return err
	}
	if spec.Finish != nil {
		spec.Finish(ctx, res)
	}
	return nil
}

// resumeResult is the result that the job goes on from: the partial counters of an earlier attempt, or a new result.
func resumeResult[Row, Res any](run Run, spec JobSpec[Row, Res]) (Res, error) {
	var res Res
	if len(run.Result) == 0 {
		return spec.NewResult(run)
	}
	if err := json.Unmarshal(run.Result, &res); err != nil {
		return res, fmt.Errorf("%w: partial result does not decode", ErrInvalidPayload)
	}
	if spec.Normalize != nil {
		spec.Normalize(&res)
	}
	return res, nil
}

// PreviewErrorRows reads `error_rows` of the stored preview of a run: the rows that the review rejected (settings BR51).
func PreviewErrorRows(run Run) (int, error) {
	var preview struct {
		ErrorRows int `json:"error_rows"`
	}
	if err := json.Unmarshal(run.Preview, &preview); err != nil {
		return 0, fmt.Errorf("%w: preview does not decode", ErrInvalidPayload)
	}
	return preview.ErrorRows, nil
}
