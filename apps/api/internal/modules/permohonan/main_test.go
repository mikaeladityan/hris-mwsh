package permohonan

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// TestMain gives this package its own clone of the test template (one database per package). The store tests
// read Postgres only, so no test calls dbtest.Redis and the package needs no Redis slot yet.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "permohonan"))
}
