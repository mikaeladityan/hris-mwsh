package overtime

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The store tests of this package (TestOvertimeStore*) run in rolled-back transactions on the real migrated tables
// and need no Redis. The pure tests of service_store_map_test.go run in the same binary.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "overtime"))
}
