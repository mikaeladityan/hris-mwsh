package importrun_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

// AC26
func TestFixedSpans(t *testing.T) {
	cases := []struct {
		total, size int
		want        []importrun.Span
	}{
		{25, 10, []importrun.Span{{From: 0, To: 10}, {From: 10, To: 20}, {From: 20, To: 25}}},
		{20, 10, []importrun.Span{{From: 0, To: 10}, {From: 10, To: 20}}},
		{5, 10, []importrun.Span{{From: 0, To: 5}}},
		{1, 1, []importrun.Span{{From: 0, To: 1}}},
		{5, 0, []importrun.Span{{From: 0, To: 5}}},
		{5, -3, []importrun.Span{{From: 0, To: 5}}},
		{0, 10, nil},
		{-1, 10, nil},
	}
	for _, tc := range cases {
		if got := importrun.FixedSpans(tc.total, tc.size); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("FixedSpans(%d, %d) = %v, want %v", tc.total, tc.size, got, tc.want)
		}
	}
}

// writes is a scratch table that the chunk writers fill. It lives in the clone of this package.
func setupWrites(t *testing.T) {
	t.Helper()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(context.Background(), `CREATE TABLE IF NOT EXISTS import_run_test_writes (span_from INT NOT NULL, span_to INT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `TRUNCATE import_run_test_writes`); err != nil {
		t.Fatal(err)
	}
}

func written(t *testing.T) [][2]int {
	t.Helper()
	rows, err := dbtest.Pool(t).Query(context.Background(), `SELECT span_from, span_to FROM import_run_test_writes ORDER BY span_from`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][2]int
	for rows.Next() {
		var r [2]int
		if err := rows.Scan(&r[0], &r[1]); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func insertSpan(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
	_, err := tx.Exec(ctx, `INSERT INTO import_run_test_writes (span_from, span_to) VALUES ($1, $2)`, span.From, span.To)
	return err
}

var errBoom = errors.New("boom")

// AC12, AC25: a failure after span 2 of 3. The retry writes span 3 only, and progress reads 33, 67, then 100.
func TestRunChunksResumesAtTheFirstUnwrittenSpan(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	spans := []importrun.Span{{From: 0, To: 10}, {From: 10, To: 14}, {From: 14, To: 20}}
	run := activeRun(t, s, 20, len(spans))

	var seen []int // progress that the writer sees before each span
	fail := true
	write := func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		st, err := s.GetStatus(ctx, pool, scopeA, run.ID)
		if err != nil {
			return err
		}
		seen = append(seen, st.Progress)
		if span.From == 14 && fail {
			// The write happens, then the chunk fails: the rows must roll back with it.
			if err := insertSpan(ctx, tx, span); err != nil {
				return err
			}
			return errBoom
		}
		return insertSpan(ctx, tx, span)
	}

	if err := importrun.RunChunks(ctx, pool, s, run, spans, write); !errors.Is(err, errBoom) {
		t.Fatalf("first run err = %v, want errBoom", err)
	}
	if got := written(t); !reflect.DeepEqual(got, [][2]int{{0, 10}, {10, 14}}) {
		t.Fatalf("after the failure: written = %v (span 3 must roll back)", got)
	}
	mid, _ := s.Get(ctx, pool, scopeA, run.ID)
	if mid.State != importrun.StateActive || mid.ChunksDone != 2 || mid.Progress != 67 {
		t.Fatalf("after the failure: %+v", mid)
	}

	// AC25: the writer saw 0, 33, then 67 before the three spans of 10, 4, and 6 rows.
	if !reflect.DeepEqual(seen, []int{0, 33, 67}) {
		t.Fatalf("first run: progress seen = %v, want 0, 33, 67", seen)
	}

	// River retries: the worker gets the run again and runs the same spans.
	fail = false
	seen = nil
	if err := importrun.RunChunks(ctx, pool, s, mid, spans, write); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := written(t); !reflect.DeepEqual(got, [][2]int{{0, 10}, {10, 14}, {14, 20}}) {
		t.Fatalf("after the retry: written = %v, each span exactly once", got)
	}
	if !reflect.DeepEqual(seen, []int{67}) {
		t.Fatalf("the retry wrote %d spans, progress seen = %v", len(seen), seen)
	}
	end, _ := s.GetStatus(ctx, pool, scopeA, run.ID)
	if end.ChunksDone != 3 || end.Progress != 100 {
		t.Fatalf("end: %+v", end)
	}
}

func TestRunChunksProgressSteps(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	spans := importrun.FixedSpans(20, 7) // 3 spans
	run := activeRun(t, s, 20, len(spans))

	var seen []int
	write := func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		st, err := s.GetStatus(ctx, pool, scopeA, run.ID)
		if err != nil {
			return err
		}
		seen = append(seen, st.Progress)
		return insertSpan(ctx, tx, span)
	}
	if err := importrun.RunChunks(ctx, pool, s, run, spans, write); err != nil {
		t.Fatal(err)
	}
	// Before each span the run shows the progress of the span before it: 0, 33, 67. Then 100.
	if !reflect.DeepEqual(seen, []int{0, 33, 67}) {
		t.Fatalf("progress seen = %v", seen)
	}
	if end, _ := s.GetStatus(ctx, pool, scopeA, run.ID); end.Progress != 100 {
		t.Fatalf("end progress = %d", end.Progress)
	}
}

func TestRunChunksOfAFinishedRunWritesNothing(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	ctx := context.Background()
	spans := importrun.FixedSpans(10, 5)
	run := activeRun(t, s, 10, len(spans))
	if err := importrun.RunChunks(ctx, dbtest.Pool(t), s, run, spans, insertSpan); err != nil {
		t.Fatal(err)
	}
	done, _ := s.Get(ctx, dbtest.Pool(t), scopeA, run.ID)
	calls := 0
	err := importrun.RunChunks(ctx, dbtest.Pool(t), s, done, spans, func(context.Context, pgx.Tx, importrun.Span) error {
		calls++
		return nil
	})
	if err != nil || calls != 0 {
		t.Fatalf("err = %v, calls = %d", err, calls)
	}
}

func TestRunChunksSpanCountMustMatchTheRun(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	run := activeRun(t, s, 10, 3)
	err := importrun.RunChunks(context.Background(), dbtest.Pool(t), s, run, importrun.FixedSpans(10, 5), insertSpan)
	if !errors.Is(err, importrun.ErrInvalidPayload) {
		t.Fatalf("err = %v, want ErrInvalidPayload", err)
	}
	if got := written(t); len(got) != 0 {
		t.Fatalf("written = %v", got)
	}
}

// s5-F1 (BR13): a gap, an overlap, an empty span, or a start above 0 would skip or repeat rows while the count
// still matches. RunChunks refuses them before the first write.
func TestRunChunksRejectsGapSpans(t *testing.T) {
	cases := map[string][]importrun.Span{
		"gap":        {{From: 0, To: 2}, {From: 3, To: 4}},
		"overlap":    {{From: 0, To: 3}, {From: 2, To: 4}},
		"empty span": {{From: 0, To: 2}, {From: 2, To: 2}},
		"late start": {{From: 1, To: 2}, {From: 2, To: 4}},
	}
	for name, spans := range cases {
		t.Run(name, func(t *testing.T) {
			seedOwners(t)
			setupWrites(t)
			s, _ := newStore(t)
			run := activeRun(t, s, 4, len(spans))
			err := importrun.RunChunks(context.Background(), dbtest.Pool(t), s, run, spans, insertSpan)
			if !errors.Is(err, importrun.ErrInvalidPayload) {
				t.Fatalf("err = %v, want ErrInvalidPayload", err)
			}
			if got := written(t); len(got) != 0 {
				t.Fatalf("written = %v, want nothing", got)
			}
			st, err := s.GetStatus(context.Background(), dbtest.Pool(t), scopeA, run.ID)
			if err != nil {
				t.Fatalf("GetStatus: %v", err)
			}
			if st.ChunksDone != 0 {
				t.Fatalf("chunks_done = %d", st.ChunksDone)
			}
		})
	}
}

// The spans of a module that builds one span per group are valid: [i, i+1) for each group, whatever TotalRows is.
func TestRunChunksAcceptsPerGroupSpans(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	spans := []importrun.Span{{From: 0, To: 1}, {From: 1, To: 2}, {From: 2, To: 3}}
	run := activeRun(t, s, 20, len(spans)) // 20 rows in 3 groups
	if err := importrun.RunChunks(context.Background(), dbtest.Pool(t), s, run, spans, insertSpan); err != nil {
		t.Fatal(err)
	}
}

// s6-F2, AC12: the third of five spans fails once. One retry writes spans 3 to 5 and not spans 1 and 2 again.
func TestRetryWritesSpansThreeToFive(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	spans := importrun.FixedSpans(50, 10)
	run := activeRun(t, s, 50, len(spans))

	attempts := map[int]int{}
	write := func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		attempts[span.From]++
		if span.From == 20 && attempts[span.From] == 1 {
			return errBoom
		}
		return insertSpan(ctx, tx, span)
	}
	if err := importrun.RunChunks(ctx, pool, s, run, spans, write); !errors.Is(err, errBoom) {
		t.Fatalf("first run err = %v, want errBoom", err)
	}
	mid, err := s.Get(ctx, pool, scopeA, run.ID)
	if err != nil || mid.ChunksDone != 2 {
		t.Fatalf("after the failure: %+v, err = %v", mid, err)
	}
	if err := importrun.RunChunks(ctx, pool, s, mid, spans, write); err != nil {
		t.Fatalf("retry: %v", err)
	}
	want := map[int]int{0: 1, 10: 1, 20: 2, 30: 1, 40: 1}
	if !reflect.DeepEqual(attempts, want) {
		t.Fatalf("write calls per span = %v, want %v (spans 1 and 2 never again)", attempts, want)
	}
	if got := written(t); len(got) != 5 {
		t.Fatalf("written = %v, want five spans once", got)
	}
	if end, _ := s.GetStatus(ctx, pool, scopeA, run.ID); end.ChunksDone != 5 || end.Progress != 100 {
		t.Fatalf("end: %+v", end)
	}
}

func TestRunChunksStopsWithTheContextAndLeavesTheRunActive(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	pool := dbtest.Pool(t)
	spans := importrun.FixedSpans(30, 10)
	run := activeRun(t, s, 30, len(spans))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	write := func(ctx context.Context, tx pgx.Tx, span importrun.Span) error {
		if err := insertSpan(ctx, tx, span); err != nil {
			return err
		}
		if span.From == 0 {
			cancel() // the worker stops after span 1 commits
		}
		return nil
	}
	err := importrun.RunChunks(ctx, pool, s, run, spans, write)
	// The first span may fail to commit on a cancelled context, or commit and stop before span 2.
	if err == nil {
		t.Fatal("a cancelled run must return an error")
	}
	got, _ := s.GetStatus(context.Background(), pool, scopeA, run.ID)
	if got.State != importrun.StateActive || got.ChunksDone > 1 {
		t.Fatalf("run = %+v, want active with at most one chunk", got)
	}
	if rows := written(t); len(rows) != got.ChunksDone {
		t.Fatalf("written %v does not match chunks_done %d", rows, got.ChunksDone)
	}
}

// BR13: a chunk whose progress update conflicts rolls back its rows.
func TestRunChunksRollsBackWhenTheRunIsNotActive(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	run := createRun(t, s, scopeA, 2, 1) // previewed, never started
	err := importrun.RunChunks(context.Background(), dbtest.Pool(t), s, run, importrun.FixedSpans(2, 2), insertSpan)
	if !errors.Is(err, importrun.ErrChunkConflict) {
		t.Fatalf("err = %v, want ErrChunkConflict", err)
	}
	if got := written(t); len(got) != 0 {
		t.Fatalf("written = %v, the chunk must roll back", got)
	}
}

// AB3: two workers on one run. The chunk guard lets each span write once.
func TestRunChunksTwoWorkersWriteEachSpanOnce(t *testing.T) {
	seedOwners(t)
	setupWrites(t)
	s, _ := newStore(t)
	pool := dbtest.Pool(t)
	spans := importrun.FixedSpans(40, 10)
	run := activeRun(t, s, 40, len(spans))

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = importrun.RunChunks(context.Background(), pool, s, run, spans, insertSpan)
		}()
	}
	wg.Wait()
	// A worker that loses the race gets ErrChunkConflict; any other error is a failure. At least one worker finishes.
	finished := 0
	for _, err := range errs {
		switch {
		case err == nil:
			finished++
		case !errors.Is(err, importrun.ErrChunkConflict):
			t.Fatalf("worker error = %v, want nil or ErrChunkConflict", err)
		}
	}
	if finished == 0 {
		t.Fatalf("no worker finished: %v", errs)
	}
	got := written(t)
	seen := map[[2]int]int{}
	for _, r := range got {
		seen[r]++
	}
	for r, n := range seen {
		if n != 1 {
			t.Fatalf("span %v written %d times", r, n)
		}
	}
	end, _ := s.GetStatus(context.Background(), pool, scopeA, run.ID)
	if end.ChunksDone != len(got) || len(got) != len(spans) {
		t.Fatalf("chunks_done %d, rows written %d, want %d spans written once", end.ChunksDone, len(got), len(spans))
	}
}
