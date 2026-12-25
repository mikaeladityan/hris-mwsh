package importrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

func TestCreateAndGet(t *testing.T) {
	seedOwners(t)
	s, c := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)

	run := createRun(t, s, scopeA, 2, 3)
	if run.State != importrun.StatePreviewed || run.Progress != 0 || run.ChunkTotal != 3 || run.ChunksDone != 0 || run.TotalRows != 2 {
		t.Fatalf("run = %+v", run)
	}
	if !run.ExpiresAt.Equal(c.now.Add(importrun.PreviewTTL)) {
		t.Fatalf("expires_at = %v, want now + 30 minutes", run.ExpiresAt)
	}
	if len(run.PayloadHash) != 64 {
		t.Fatalf("payload hash = %q", run.PayloadHash)
	}

	got, err := s.Get(ctx, pool, scopeA, run.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != run.ID || string(got.Payload) != `[{"n": 1}, {"n": 2}]` || got.OwnerAccountID != "acc-a" {
		t.Fatalf("got = %+v (payload %s)", got, got.Payload)
	}
	status, err := s.GetStatus(ctx, pool, scopeA, run.ID)
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if status.Payload != nil || status.Preview != nil || status.State != importrun.StatePreviewed {
		t.Fatalf("GetStatus must not load the payload or the preview: %+v", status)
	}
}

func TestCreateKeepsAGivenIDAndRaisesChunkTotalToOne(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	id := importrun.NewID()
	run, err := s.Create(context.Background(), dbtest.Pool(t), importrun.CreateParams{
		ID: id, Scope: scopeA, TotalRows: 0, ChunkTotal: 0, Preview: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if run.ID != id || run.ChunkTotal != 1 || run.Payload != nil {
		t.Fatalf("run = %+v", run)
	}
	if _, err := s.Create(context.Background(), dbtest.Pool(t), importrun.CreateParams{ID: "nope", Scope: scopeA, Preview: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("a malformed id must fail")
	}
}

// AC10, AB2: a run of another owner, module, or type is 404, the same as an unknown id.
func TestGetScope(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	cases := map[string]importrun.Scope{
		"other owner":  {Module: "calendar", ImportType: "entries", OwnerAccountID: "acc-b"},
		"other module": {Module: "schedule", ImportType: "entries", OwnerAccountID: "acc-a"},
		"other type":   {Module: "calendar", ImportType: "holidays", OwnerAccountID: "acc-a"},
	}
	for name, scope := range cases {
		if _, err := s.Get(ctx, pool, scope, run.ID); !errors.Is(err, importrun.ErrNotFound) {
			t.Errorf("%s: Get err = %v, want ErrNotFound", name, err)
		}
		if _, err := s.GetStatus(ctx, pool, scope, run.ID); !errors.Is(err, importrun.ErrNotFound) {
			t.Errorf("%s: GetStatus err = %v, want ErrNotFound", name, err)
		}
		if _, err := s.Enqueue(ctx, pool, scope, run.ID, ""); !errors.Is(err, importrun.ErrNotFound) {
			t.Errorf("%s: Enqueue err = %v, want ErrNotFound", name, err)
		}
	}
	for _, id := range []string{importrun.NewID(), "not-a-uuid", ""} {
		if _, err := s.Get(ctx, pool, scopeA, id); !errors.Is(err, importrun.ErrNotFound) {
			t.Errorf("id %q: err = %v, want ErrNotFound", id, err)
		}
	}
	// The foreign Enqueue changed nothing.
	if got, _ := s.Get(ctx, pool, scopeA, run.ID); got.State != importrun.StatePreviewed {
		t.Fatalf("state = %s", got.State)
	}
}

// AC10: the owner is the account id. An account that takes the old email of the owner gets ErrNotFound.
func TestOwnerIsTheAccountIDNotTheEmail(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	// acc-a changes its email; acc-b takes the old one. Their ids stay.
	if _, err := pool.Exec(ctx, `UPDATE accounts SET email = 'moved@example.test' WHERE id = 'acc-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE accounts SET email = 'acc-a@example.test' WHERE id = 'acc-b'`); err != nil {
		t.Fatal(err)
	}
	scopeB := importrun.Scope{Module: "calendar", ImportType: "entries", OwnerAccountID: "acc-b"}
	if _, err := s.Get(ctx, pool, scopeB, run.ID); !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("account with the old email: err = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, pool, scopeA, run.ID); err != nil {
		t.Fatalf("the real owner: %v", err)
	}
}

func TestCreateRefusesAnUnknownOwner(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	_, err := s.Create(context.Background(), dbtest.Pool(t), importrun.CreateParams{
		Scope: importrun.Scope{Module: "calendar", ImportType: "entries", OwnerAccountID: "ghost"}, TotalRows: 1, ChunkTotal: 1, Preview: json.RawMessage(`{}`),
	})
	if err == nil {
		t.Fatal("the owner foreign key must refuse an unknown account")
	}
}

func TestEnqueue(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 2)

	got, err := s.Enqueue(ctx, pool, scopeA, run.ID, "update")
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if got.State != importrun.StateQueued || got.Mode != "update" {
		t.Fatalf("got = %+v", got)
	}
	stored, _ := s.GetStatus(ctx, pool, scopeA, run.ID)
	if stored.State != importrun.StateQueued || stored.Mode != "update" {
		t.Fatalf("stored = %+v", stored)
	}
	// A second execute.
	if _, err := s.Enqueue(ctx, pool, scopeA, run.ID, "skip"); !errors.Is(err, importrun.ErrNotPreviewed) {
		t.Fatalf("second Enqueue err = %v, want ErrNotPreviewed", err)
	}
	if stored, _ = s.GetStatus(ctx, pool, scopeA, run.ID); stored.Mode != "update" {
		t.Fatalf("a second execute changed the mode to %q", stored.Mode)
	}
}

func TestEnqueueEmptyModeStoresNull(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := createRun(t, s, scopeA, 2, 1)
	if _, err := s.Enqueue(context.Background(), dbtest.Pool(t), scopeA, run.ID, ""); err != nil {
		t.Fatal(err)
	}
	var isNull bool
	if err := dbtest.Pool(t).QueryRow(context.Background(), `SELECT mode IS NULL FROM import_runs WHERE id = $1::uuid`, run.ID).Scan(&isNull); err != nil || !isNull {
		t.Fatalf("mode must be NULL: %v %v", isNull, err)
	}
}

// AC19: Enqueue refuses 0 valid rows.
func TestEnqueueRefusesZeroValidRows(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	run := createRun(t, s, scopeA, 0, 0)
	if _, err := s.Enqueue(ctx, dbtest.Pool(t), scopeA, run.ID, ""); !errors.Is(err, importrun.ErrNoValidRows) {
		t.Fatalf("err = %v, want ErrNoValidRows", err)
	}
	if got, _ := s.Get(ctx, dbtest.Pool(t), scopeA, run.ID); got.State != importrun.StatePreviewed {
		t.Fatalf("the run must stay previewed, got %s", got.State)
	}
}

func TestEnqueueRefusesAnExpiredPreview(t *testing.T) {
	seedOwners(t)
	s, c := newStore(t)
	run := createRun(t, s, scopeA, 2, 1)

	c.now = c.now.Add(importrun.PreviewTTL - time.Second)
	if _, err := s.Enqueue(context.Background(), dbtest.Pool(t), scopeA, run.ID, ""); err != nil {
		t.Fatalf("just before the expiry: %v", err)
	}

	run2 := createRun(t, s, scopeA, 2, 1)
	c.now = c.now.Add(importrun.PreviewTTL)
	if _, err := s.Enqueue(context.Background(), dbtest.Pool(t), scopeA, run2.ID, ""); !errors.Is(err, importrun.ErrExpired) {
		t.Fatalf("at the expiry: err = %v, want ErrExpired", err)
	}
}

// AC11, AB3: two parallel Enqueue calls of one import_id give one winner.
func TestEnqueueParallelHasOneWinner(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := createRun(t, s, scopeA, 2, 1)

	// Take the pool before the goroutines start: t.Fatal inside Pool(t) must not run in a goroutine.
	pool := dbtest.Pool(t)
	const callers = 8
	var wg sync.WaitGroup
	results := make(chan error, callers)
	start := make(chan struct{})
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := s.Enqueue(context.Background(), pool, scopeA, run.ID, "update")
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	if len(results) != callers {
		t.Fatalf("got %d results, want %d", len(results), callers)
	}

	wins, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, importrun.ErrNotPreviewed):
			conflicts++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 || conflicts != callers-1 {
		t.Fatalf("wins = %d, conflicts = %d", wins, conflicts)
	}
}

func TestEnqueueRollsBackWithTheTransaction(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enqueue(ctx, tx, scopeA, run.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, pool, scopeA, run.ID); got.State != importrun.StatePreviewed {
		t.Fatalf("state = %s, want previewed after a rollback", got.State)
	}
}

func TestStart(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	if err := s.Start(ctx, run.ID); !errors.Is(err, importrun.ErrNotQueued) {
		t.Fatalf("Start on a previewed run: err = %v, want ErrNotQueued", err)
	}
	if _, err := s.Enqueue(ctx, pool, scopeA, run.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx, run.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := s.Start(ctx, run.ID); err != nil {
		t.Fatalf("a retry that finds active keeps it: %v", err)
	}
	if got, _ := s.GetStatus(ctx, pool, scopeA, run.ID); got.State != importrun.StateActive {
		t.Fatalf("state = %s", got.State)
	}
	if err := s.Start(ctx, "not-a-uuid"); !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("bad id: err = %v", err)
	}
}

func activeRun(t *testing.T, s *importrun.Store, rows, chunks int) importrun.Run {
	t.Helper()
	run := createRun(t, s, scopeA, rows, chunks)
	if _, err := s.Enqueue(context.Background(), dbtest.Pool(t), scopeA, run.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	return run
}

// doneRun is an active run whose chunks are all written: the state in which a job calls Complete (BR12, BR13).
func doneRun(t *testing.T, s *importrun.Store, rows, chunks int) importrun.Run {
	t.Helper()
	run := activeRun(t, s, rows, chunks)
	for done := 1; done <= chunks; done++ {
		if err := s.AdvanceTx(context.Background(), dbtest.Pool(t), run.ID, done, chunks); err != nil {
			t.Fatalf("AdvanceTx %d: %v", done, err)
		}
	}
	return run
}

// s8-F2, s10-F1 (BR12, BR13): Complete before the last chunk is a conflict. The run stays active, the progress stays,
// and the payload stays for the job.
func TestCompleteBeforeAllChunksConflicts(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)

	noChunk := activeRun(t, s, 2, 1)
	oneOfThree := activeRun(t, s, 2, 3)
	if err := s.AdvanceTx(ctx, pool, oneOfThree.ID, 1, 3); err != nil {
		t.Fatal(err)
	}
	// wantProgress is what the run stores before Complete: 0 and 33. A rejected Complete must leave it unchanged.
	for name, tc := range map[string]struct {
		run          importrun.Run
		wantProgress int
	}{"no chunk": {noChunk, 0}, "one of three": {oneOfThree, 33}} {
		before, gerr := s.Get(ctx, pool, scopeA, tc.run.ID)
		if gerr != nil || before.Progress != tc.wantProgress {
			t.Fatalf("%s: before = %+v, err = %v, want progress %d", name, before, gerr, tc.wantProgress)
		}
		err := s.Complete(ctx, tc.run.ID, json.RawMessage(`{"created":2}`))
		if !errors.Is(err, importrun.ErrNotActive) {
			t.Fatalf("%s: err = %v, want ErrNotActive", name, err)
		}
		after, gerr := s.Get(ctx, pool, scopeA, tc.run.ID)
		if gerr != nil || after.State != importrun.StateActive || after.Payload == nil ||
			after.Progress != before.Progress || after.ChunksDone != before.ChunksDone || after.Progress == 100 {
			t.Fatalf("%s: after = %+v (before %+v), err = %v; a rejected Complete must change nothing", name, after, before, gerr)
		}
	}
}

func TestAdvanceTx(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := activeRun(t, s, 2, 3)

	for done, want := range []int{33, 67, 100} {
		if err := s.AdvanceTx(ctx, pool, run.ID, done+1, 3); err != nil {
			t.Fatalf("AdvanceTx %d: %v", done+1, err)
		}
		got, _ := s.GetStatus(ctx, pool, scopeA, run.ID)
		if got.ChunksDone != done+1 || got.Progress != want {
			t.Fatalf("after chunk %d: done %d progress %d, want %d", done+1, got.ChunksDone, got.Progress, want)
		}
	}
}

func TestAdvanceTxRefusesAReplayAndASkip(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := activeRun(t, s, 2, 3)

	if err := s.AdvanceTx(ctx, pool, run.ID, 2, 3); !errors.Is(err, importrun.ErrChunkConflict) {
		t.Fatalf("a skipped chunk: err = %v, want ErrChunkConflict", err)
	}
	if err := s.AdvanceTx(ctx, pool, run.ID, 1, 3); err != nil {
		t.Fatal(err)
	}
	if err := s.AdvanceTx(ctx, pool, run.ID, 1, 3); !errors.Is(err, importrun.ErrChunkConflict) {
		t.Fatalf("a replayed chunk: err = %v, want ErrChunkConflict", err)
	}
	// The chunk count never passes chunk_total: the table CHECK stops it.
	_ = s.AdvanceTx(ctx, pool, run.ID, 2, 3)
	_ = s.AdvanceTx(ctx, pool, run.ID, 3, 3)
	if err := s.AdvanceTx(ctx, pool, run.ID, 4, 3); err == nil {
		t.Fatal("a chunk past chunk_total must fail")
	}
}

func TestAdvanceTxRequiresAnActiveRun(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	run := createRun(t, s, scopeA, 2, 2)
	if err := s.AdvanceTx(context.Background(), dbtest.Pool(t), run.ID, 1, 2); !errors.Is(err, importrun.ErrChunkConflict) {
		t.Fatalf("a previewed run: err = %v, want ErrChunkConflict", err)
	}
}

func TestComplete(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := doneRun(t, s, 2, 1)

	if err := s.Complete(ctx, run.ID, json.RawMessage(`{"created":2}`)); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	full, _ := s.Get(ctx, pool, scopeA, run.ID)
	if full.State != importrun.StateCompleted || full.Progress != 100 || full.Payload != nil || string(full.Result) != `{"created": 2}` {
		t.Fatalf("run = %+v (result %s)", full, full.Result)
	}
	if err := s.Complete(ctx, run.ID, nil); !errors.Is(err, importrun.ErrNotActive) {
		t.Fatalf("a second Complete: err = %v, want ErrNotActive", err)
	}
	queued := createRun(t, s, scopeA, 2, 1)
	if _, err := s.Enqueue(ctx, pool, scopeA, queued.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Complete(ctx, queued.ID, nil); !errors.Is(err, importrun.ErrNotActive) {
		t.Fatalf("Complete of a queued run: err = %v, want ErrNotActive", err)
	}
}

// SavePartialTx keeps the counters of the chunks done in the chunk transaction. A retry reads them with Get and goes
// on from them. Fail clears them, so a failed run has an empty result; a non-active run keeps what it has.
func TestSavePartialTxKeepsCountersForARetryAndFailClearsThem(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := activeRun(t, s, 2, 2)

	if err := s.SavePartialTx(ctx, pool, run.ID, json.RawMessage(`{"created":5}`)); err != nil {
		t.Fatalf("SavePartialTx: %v", err)
	}
	got, err := s.Get(ctx, pool, scopeA, run.ID)
	if err != nil || string(got.Result) != `{"created": 5}` {
		t.Fatalf("result = %s (%v), want the partial counters", got.Result, err)
	}

	if err := s.Fail(ctx, run.ID, importrun.FailedInternal); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(ctx, pool, scopeA, run.ID)
	if err != nil || len(got.Result) != 0 {
		t.Fatalf("result after Fail = %s (%v), want empty", got.Result, err)
	}
	if err := s.SavePartialTx(ctx, pool, run.ID, json.RawMessage(`{"created":9}`)); !errors.Is(err, importrun.ErrNotActive) {
		t.Fatalf("SavePartialTx on a failed run = %v, want ErrNotActive", err)
	}
}

func TestFail(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)

	run := activeRun(t, s, 2, 2)
	if err := s.Fail(ctx, run.ID, importrun.FailedInternal); err != nil {
		t.Fatalf("Fail: %v", err)
	}
	full, _ := s.Get(ctx, pool, scopeA, run.ID)
	if full.State != importrun.StateFailed || full.FailedCode != importrun.FailedInternal || full.Payload != nil || full.Result != nil {
		t.Fatalf("run = %+v", full)
	}
	// A final run stays as it is.
	if err := s.Fail(ctx, run.ID, importrun.FailedInvalidPayload); err != nil {
		t.Fatalf("Fail of a failed run: %v", err)
	}
	if again, _ := s.Get(ctx, pool, scopeA, run.ID); again.FailedCode != importrun.FailedInternal {
		t.Fatalf("failed_code = %q", again.FailedCode)
	}

	// A queued run can fail too (a cancelled job that never started).
	queued := createRun(t, s, scopeA, 2, 1)
	if _, err := s.Enqueue(ctx, pool, scopeA, queued.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Fail(ctx, queued.ID, importrun.FailedInvalidPayload); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetStatus(ctx, pool, scopeA, queued.ID); got.State != importrun.StateFailed || got.FailedCode != importrun.FailedInvalidPayload {
		t.Fatalf("queued run after Fail: %+v", got)
	}

	// A completed run never becomes failed.
	done := doneRun(t, s, 2, 1)
	if err := s.Complete(ctx, done.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Fail(ctx, done.ID, importrun.FailedInternal); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetStatus(ctx, pool, scopeA, done.ID); got.State != importrun.StateCompleted {
		t.Fatalf("state = %s", got.State)
	}
}

// E04: the failed code reaches the client, so Fail stores a fixed code only.
func TestFailStoresOnlyAFixedCode(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	for _, in := range []string{"", "pq: duplicate key value violates unique constraint", "invalid_payload"} {
		run := activeRun(t, s, 2, 1)
		if err := s.Fail(ctx, run.ID, in); err != nil {
			t.Fatal(err)
		}
		if got := stateOf(t, s, run.ID); got.FailedCode != importrun.FailedInternal {
			t.Fatalf("Fail(%q) stored %q, want INTERNAL", in, got.FailedCode)
		}
	}
}

// BR15: the table CHECK keeps the payload out of a final state, even for a direct write.
func TestTableChecks(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)

	cases := map[string]string{
		"payload kept after completed":  `UPDATE import_runs SET state = 'completed' WHERE id = $1::uuid`,
		"failed without a code":         `UPDATE import_runs SET state = 'failed', payload = NULL WHERE id = $1::uuid`,
		"code without a failed state":   `UPDATE import_runs SET failed_code = 'INTERNAL' WHERE id = $1::uuid`,
		"progress above 100":            `UPDATE import_runs SET progress = 101 WHERE id = $1::uuid`,
		"chunks_done above chunk_total": `UPDATE import_runs SET chunks_done = 2 WHERE id = $1::uuid`,
		"unknown state":                 `UPDATE import_runs SET state = 'paused' WHERE id = $1::uuid`,
		"empty module":                  `UPDATE import_runs SET module = '' WHERE id = $1::uuid`,
	}
	for name, sql := range cases {
		_, err := pool.Exec(ctx, sql, run.ID)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("%s: err = %v, want a CHECK violation", name, err)
		}
	}
}

func TestDeletingTheOwnerDeletesItsRuns(t *testing.T) {
	seedOwners(t)
	s, _ := newStore(t)
	ctx := context.Background()
	pool := dbtest.Pool(t)
	run := createRun(t, s, scopeA, 2, 1)
	if _, err := pool.Exec(ctx, `DELETE FROM accounts WHERE id = 'acc-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, pool, scopeA, run.ID); !errors.Is(err, importrun.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound after the cascade", err)
	}
}
