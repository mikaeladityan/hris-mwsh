package privacynotice_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The service tests of T23 touch only Postgres. The handler tests of T26 take Redis slot 18
// (`const redisSlot = 18` in the package that needs it; the list in dbtest.go).
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "privacynotice"))
}
