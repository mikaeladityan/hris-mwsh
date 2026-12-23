package attendance_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// redisSlot is the Redis slot of this package (dbtest.go lists slot 24 for modules/attendance, plan reserved
// resources). The challenge tests of T12 use dbtest.Redis(t, redisSlot).
const redisSlot = 24

var _ = redisSlot

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "attendance"))
}
