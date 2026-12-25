package importrun

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// ErrInvalidPayload marks a payload that no retry can fix: it cannot decode, or its spans do
// not match the run. A worker returns it (wrapped), and HandleWorkError cancels the job (BR14).
var ErrInvalidPayload = errors.New("importrun: invalid payload")

// Span is a half-open range [From, To) of the payload rows. It is the unit of one chunk
// transaction (BR24).
type Span struct{ From, To int }

// FixedSpans cuts `total` rows into spans of `size` rows. The last span may be shorter. A size
// of 0 or less gives one span. No rows give no span. A module whose unit is a group (calendar:
// one request per calendar) builds its own spans from the payload sorted by group.
func FixedSpans(total, size int) []Span {
	if total <= 0 {
		return nil
	}
	if size <= 0 || size >= total {
		return []Span{{0, total}}
	}
	spans := make([]Span, 0, (total+size-1)/size)
	for from := 0; from < total; from += size {
		to := from + size
		if to > total {
			to = total
		}
		spans = append(spans, Span{from, to})
	}
	return spans
}

// ChunkWriter writes the rows of one span, with one statement per span (D09). It runs in the
// chunk transaction: an error rolls back the span and its progress.
type ChunkWriter func(ctx context.Context, tx pgx.Tx, span Span) error

// checkSpans requires spans that are not empty, start at 0, and touch: each From is the To before it. A gap would
// skip rows while the progress still reaches 100 (BR13). It does not compare the last To with TotalRows: a module
// that builds one span per group counts groups, not rows (BR24).
func checkSpans(spans []Span) error {
	next := 0
	for i, sp := range spans {
		if sp.From != next || sp.To <= sp.From {
			return fmt.Errorf("%w: span %d is [%d,%d), want a non-empty span that starts at %d", ErrInvalidPayload, i, sp.From, sp.To, next)
		}
		next = sp.To
	}
	return nil
}

// RunChunks writes the spans from run.ChunksDone to the last one. Per span it opens one
// transaction, calls write, and records the progress in the same transaction (BR13). A retried
// job gets the run again with Store.Get, so it starts at the first span that is not written and
// no span writes twice. The module builds `spans` from the stored payload in a fixed order, so a
// retry rebuilds the same spans.
//
// It stops with the context error before a span and leaves the run active for the retry. A
// span count that differs from run.ChunkTotal wraps ErrInvalidPayload: the payload and the run
// disagree, and a retry cannot fix that.
func RunChunks(ctx context.Context, pool *pgxpool.Pool, s *Store, run Run, spans []Span, write ChunkWriter) error {
	if len(spans) != run.ChunkTotal {
		return fmt.Errorf("%w: %d spans for %d chunks", ErrInvalidPayload, len(spans), run.ChunkTotal)
	}
	if err := checkSpans(spans); err != nil {
		return err
	}
	for i := run.ChunksDone; i < len(spans); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		span := spans[i]
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			if err := write(ctx, tx, span); err != nil {
				return err
			}
			return s.AdvanceTx(ctx, tx, run.ID, i+1, run.ChunkTotal)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
