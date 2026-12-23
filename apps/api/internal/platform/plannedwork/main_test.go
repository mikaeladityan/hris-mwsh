package plannedwork_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// redisSlot is the Redis slot that the plan assigns to this package (N7). The reader and the catalog
// read Postgres only, so no test calls dbtest.Redis yet. A test that needs Redis uses this slot; the
// slot list of dbtest.go gets its row in the same commit as that first call (TestRedisSlotsAreNotShared).
const redisSlot = 19

var _ = redisSlot

// TestMain gives this package its own clone of the test template (one database per package).
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "plannedwork"))
}
