package settings_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// Plan T15 (flow rule 9): a 1,000-row location import finishes the whole job in at most 10 s, and one chunk
// transaction, which holds its row and index locks until it commits, lasts at most 2 s. Run it with
// `go test -race -count=1 -run ImportLoad ./internal/modules/settings/` from apps/api. The numbers are logged (-v).
const (
	loadRows          = 1000
	loadJobLimit      = 10 * time.Second
	loadChunkLimit    = 2 * time.Second
	loadPollInterval  = 2 * time.Millisecond
	loadExpectedSpans = 2
)

func TestImportLoadOneThousandLocationRows(t *testing.T) {
	f := newImportFixture(t)
	f.company("TX", "Company X", true)
	f.item("location_type", "HQ", "Head office", true)
	var csv strings.Builder
	csv.WriteString("company_code,code,name,location_type_code,time_zone\r\n")
	for i := 1; i <= loadRows; i++ {
		fmt.Fprintf(&csv, "TX,L%04d,Location %d,HQ,Asia/Jakarta\r\n", i, i)
	}
	pv := f.mustPreview("locations", csv.String())
	if pv.ValidRows != loadRows {
		t.Fatalf("valid = %d, want %d", pv.ValidRows, loadRows)
	}
	if _, err := f.svc.ExecuteImport(f.ctx, "locations", pv.ImportId, "skip"); err != nil {
		t.Fatal(err)
	}

	// A poller records the moment that each chunk commits (chunks_done moves). The chunk transaction writes the rows
	// and the progress together, so the change is visible only at the commit.
	var mu sync.Mutex
	marks := map[int]time.Time{}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			var done int
			if err := f.pool.QueryRow(context.Background(), `SELECT chunks_done FROM import_runs WHERE id = $1::uuid`, pv.ImportId).Scan(&done); err == nil {
				mu.Lock()
				if _, seen := marks[done]; !seen {
					marks[done] = time.Now()
				}
				mu.Unlock()
			}
			time.Sleep(loadPollInterval)
		}
	}()

	start := time.Now()
	err := f.runJob(pv.ImportId, "locations", 1, 3)
	total := time.Since(start)
	close(stop)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}

	run := f.runOf(pv.ImportId)
	wantCounts(t, run, loadRows, 0, 0, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM locations`); n != loadRows {
		t.Fatalf("locations = %d, want %d", n, loadRows)
	}

	// The first mark of a chunk number is the poll after its commit, so a span is an upper bound of the chunk time
	// plus one poll interval.
	mu.Lock()
	defer mu.Unlock()
	prev := start
	for chunk := 1; chunk <= loadExpectedSpans; chunk++ {
		at, ok := marks[chunk]
		if !ok {
			// The poll missed the short gap between the last commit and Complete: the end of the job is the upper bound.
			at = start.Add(total)
		}
		span := at.Sub(prev)
		t.Logf("chunk %d committed after %v", chunk, span)
		if span > loadChunkLimit {
			t.Errorf("chunk %d took %v, limit %v: lower the seed of master_data.import.max_rows in T7", chunk, span, loadChunkLimit)
		}
		prev = at
	}
	t.Logf("job of %d rows: %v in total (limit %v)", loadRows, total, loadJobLimit)
	if total > loadJobLimit {
		t.Errorf("the job took %v, limit %v: lower the seed of master_data.import.max_rows in T7", total, loadJobLimit)
	}
}
