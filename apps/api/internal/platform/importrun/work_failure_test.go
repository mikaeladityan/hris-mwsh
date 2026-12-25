package importrun_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

var errDown = errors.New("database down")

// downDB is a store.DBTX whose every call fails, so Store.Fail cannot write.
type downDB struct{}

func (downDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errDown
}

func (downDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return nil, errDown
}

func (downDB) QueryRow(context.Context, string, ...interface{}) pgx.Row { return downRow{} }

type downRow struct{}

func (downRow) Scan(...any) error { return errDown }

// J05: when the failure cannot be written, a cancel must not end the job. River must retry,
// or the run stays queued or active for ever.
func TestHandleWorkErrorRetriesWhenTheCancelCannotBeRecorded(t *testing.T) {
	s := importrun.NewStore(downDB{})
	id := importrun.NewID()
	cause := river.JobCancel(errors.New("empty import id"))

	out := importrun.HandleWorkError(context.Background(), s, id, 1, 3, cause)
	if out == nil || isCancel(out) {
		t.Fatalf("out = %v, want a plain error so River retries", out)
	}
	if !errors.Is(out, errDown) {
		t.Fatalf("out = %v, want it to wrap the write error", out)
	}

	// On the last attempt there is no retry left: the cancel stays, with the write error joined.
	last := importrun.HandleWorkError(context.Background(), s, id, 3, 3, cause)
	if !isCancel(last) || !errors.Is(last, errDown) {
		t.Fatalf("last = %v, want a cancel that wraps the write error", last)
	}
}

// s11-F1: the same, with a job context that is already done (a worker that stops while the database is down).
// A cancel would end the job; River reschedules a plain error.
func TestHandleWorkErrorRecordFailureKeepsRetryOnDoneContext(t *testing.T) {
	s := importrun.NewStore(downDB{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, cause := range []error{river.JobCancel(errors.New("empty import id")), importrun.ErrInvalidPayload} {
		out := importrun.HandleWorkError(ctx, s, importrun.NewID(), 1, 3, cause)
		if out == nil || isCancel(out) || !errors.Is(out, errDown) {
			t.Fatalf("cause %v: out = %v, want a plain error that wraps the write error", cause, out)
		}
	}
}

func TestHandleWorkErrorKeepsBothErrorsOnTheLastAttempt(t *testing.T) {
	s := importrun.NewStore(downDB{})
	out := importrun.HandleWorkError(context.Background(), s, importrun.NewID(), 3, 3, errBoom)
	if !errors.Is(out, errBoom) || !errors.Is(out, errDown) {
		t.Fatalf("out = %v, want both errors", out)
	}
}
