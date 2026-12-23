package importrun_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "importrun"))
}

// The run table needs accounts for its owner foreign key. Two accounts: "acc-a" and "acc-b".
func seedOwners(t *testing.T) {
	t.Helper()
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, "div", "")
	dbtest.SeedPosition(t, pool, "pos", &rank, false)
	dbtest.SeedRole(t, pool, "role", "div", "pos", nil)
	dbtest.SeedAccount(t, pool, "acc-a", "ACTIVE", "role")
	dbtest.SeedAccount(t, pool, "acc-b", "ACTIVE", "role")
}

var scopeA = importrun.Scope{Module: "calendar", ImportType: "entries", OwnerAccountID: "acc-a"}

// clock is a fake clock that a test moves.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newStore(t *testing.T) (*importrun.Store, *clock) {
	t.Helper()
	c := &clock{now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)}
	return importrun.NewStore(dbtest.Pool(t)).WithClock(c.Now), c
}

// createRun inserts a previewed run of scope with `rows` valid rows in `chunks` spans.
func createRun(t *testing.T, s *importrun.Store, scope importrun.Scope, rows, chunks int) importrun.Run {
	t.Helper()
	var payload json.RawMessage
	if rows > 0 {
		payload = json.RawMessage(`[{"n":1},{"n":2}]`)
	}
	run, err := s.Create(context.Background(), dbtest.Pool(t), importrun.CreateParams{
		Scope: scope, TotalRows: rows, ChunkTotal: chunks,
		Preview: json.RawMessage(`{"valid_rows":2}`), Payload: payload,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return run
}
