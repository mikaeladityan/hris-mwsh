package employee_test

import (
	"os"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
)

// The route tests use Redis slot 14 (redisSlot in handler_test.go) for the act-as session.
func TestMain(m *testing.M) {
	// The race detector makes one full hash take about 0.6 s. The tests check who can log in, not the cost of the
	// hash, and the time limits of the T10 measurement are off under -race. Without -race the full cost stays, so
	// the measurement of the publish job includes the real hash phase.
	if raceEnabled {
		auth.UseCheapPasswordHashInTests()
	}
	os.Exit(dbtest.Run(m, "employee"))
}
