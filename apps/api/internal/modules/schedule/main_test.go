package schedule_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// redisSlot is the Redis slot that the plan assigns to this package (N7). The pattern and assignment
// services read Postgres only, so no test calls dbtest.Redis yet. The slot list of dbtest.go gets its row
// in the same commit as the first call (TestRedisSlotsAreNotShared).
const redisSlot = 16

var _ = redisSlot

// TestMain gives this package its own clone of the test template (one database per package).
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "schedule"))
}
