package employee_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The route tests use Redis slot 14 (redisSlot in handler_test.go) for the act-as session.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "employee"))
}
