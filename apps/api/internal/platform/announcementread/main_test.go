package announcementread_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// This package needs no Redis slot: it touches only Postgres.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "announcementread"))
}
