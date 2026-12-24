package importrun

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// failTimeout bounds the write of the final failure. It uses a context that outlives a
// cancelled job, so the run never stays queued or active after its last attempt.
const failTimeout = 10 * time.Second

// HandleWorkError maps the error of a worker (BR14). The worker returns it for any error:
//
//   - nil stays nil.
//   - A river.JobCancel error, or an error that wraps ErrInvalidPayload: the run fails now with
//     INVALID_PAYLOAD and the job is cancelled, so River never retries it.
//   - A stopped worker (the context is cancelled): the error returns as it is and the run
//     stays active for the retry. A context that passed its deadline on the last attempt
//     counts as a failure: the run fails with INTERNAL, because River discards the job.
//   - Another error before the last attempt: it returns as it is, and River retries.
//   - Another error on the last attempt: the run fails with INTERNAL and the error returns.
//
// attempt is river.Job.Attempt and maxAttempts is river.Job.MaxAttempts, passed as plain ints
// so a test needs no River client (plan N5). The run keeps only the fixed code. The raw error
// never reaches the API (E04).
func HandleWorkError(ctx context.Context, s *Store, runID string, attempt, maxAttempts int, err error) error {
	if err == nil {
		return nil
	}

	var cancelErr *rivertype.JobCancelError
	if errors.As(err, &cancelErr) || errors.Is(err, ErrInvalidPayload) {
		failErr := failFinal(ctx, s, runID, FailedInvalidPayload)
		if failErr != nil && attempt < maxAttempts {
			// The failure is not recorded. A cancel would end the job and leave the run queued or
			// active for ever (J05), also when the job context is done: River reschedules a plain
			// error. Return a plain error, so River retries and the next attempt cancels and
			// records again. The text of the cause stays; its cancel type does not.
			return fmt.Errorf("importrun: record failure: %w (cause: %s)", failErr, err.Error())
		}
		if !errors.As(err, &cancelErr) {
			err = river.JobCancel(err)
		}
		return errors.Join(err, failErr)
	}

	// A stopped worker (the context is cancelled) keeps the run active: River reschedules a soft-stopped job without
	// a failure. A deadline is a failure. On the last attempt River discards the job, so the run must fail now.
	if ctx.Err() != nil && !(attempt >= maxAttempts && errors.Is(ctx.Err(), context.DeadlineExceeded)) {
		return err
	}
	if attempt < maxAttempts {
		return err
	}
	return errors.Join(err, failFinal(ctx, s, runID, FailedInternal))
}

func failFinal(ctx context.Context, s *Store, runID, code string) error {
	failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failTimeout)
	defer cancel()
	return s.Fail(failCtx, runID, code)
}
