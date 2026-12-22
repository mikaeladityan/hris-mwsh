package employee_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// This package needs no Redis slot: the create function touches only Postgres. The route tests (T18) take one.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "employee"))
}
