package organization_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// T22 needs no Redis slot: the service touches only Postgres. The handler tests of T23 take a slot.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "organization"))
}
