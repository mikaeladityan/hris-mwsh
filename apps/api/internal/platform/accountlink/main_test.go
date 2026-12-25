package accountlink_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// redisSlot is the slot of this package in the list of dbtest.go. Only the limiter test uses Redis.
const redisSlot = 25

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "accountlink"))
}
