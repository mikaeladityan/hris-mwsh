package calendar_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The service tests of T10 touch only Postgres. The handler tests of T11 take Redis slot 15
// (`const redisSlot = 15` in the package that needs it; plan N14 and the launch note).
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "calendar"))
}
