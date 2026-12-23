package announcement_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// redisSlot is the Redis slot of this package (dbtest.go lists slot 17 for modules/announcement). The DB rule tests of T10
// need no Redis; the service and job tests of later tasks use dbtest.Redis(t, redisSlot).
const redisSlot = 17

var _ = redisSlot

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "announcement"))
}
