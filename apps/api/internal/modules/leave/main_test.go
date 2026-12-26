package leave_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// This package needs no Redis slot yet: the store layer touches only Postgres. The slot list of dbtest.go gets
// its row in the commit of the first dbtest.Redis call (TestRedisSlotsAreNotShared).
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "leave"))
}
