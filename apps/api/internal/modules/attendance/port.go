package attendance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
)

// Port is the attendance port of the schedule module (BR24, schedule BR34). internal/app wires it. It reads the pairs
// of one batch in one query and takes no lock: the caller holds the exclusive employee locks of
// plannedwork.LockEmployeesExclusive first, so the answer reads committed data (README → Locks, AC33, AC85).
type Port struct{}

// NewPort returns the attendance port.
func NewPort() *Port { return &Port{} }

var _ plannedwork.AttendancePort = (*Port)(nil)

// WithAttendance answers which pairs of the batch have attendance. A pair has attendance when its record has a punch or a
// correction. An empty batch runs no query.
func (*Port) WithAttendance(ctx context.Context, d plannedwork.DBTX, pairs []plannedwork.EmployeeDate) (map[plannedwork.EmployeeDate]bool, error) {
	have := make(map[plannedwork.EmployeeDate]bool)
	if len(pairs) == 0 {
		return have, nil
	}
	ids := make([]string, len(pairs))
	dates := make([]pgtype.Date, len(pairs))
	for i, p := range pairs {
		ids[i] = p.EmployeeID
		dates[i] = pgtype.Date{Time: civilDate(p.Date), Valid: true}
	}
	rows, err := store.New(d).ListPairsWithAttendance(ctx, store.ListPairsWithAttendanceParams{EmployeeIds: ids, WorkDates: dates})
	if err != nil {
		return nil, fmt.Errorf("attendance: list pairs with attendance: %w", err)
	}
	found := make(map[string]bool, len(rows))
	for _, r := range rows {
		found[pairKey(r.EmployeeID, r.WorkDate.Time)] = true
	}
	for _, p := range pairs {
		if found[pairKey(p.EmployeeID, p.Date)] {
			have[p] = true
		}
	}
	return have, nil
}

// civilDate keeps the calendar date of t and drops the clock and the zone.
func civilDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func pairKey(employeeID string, date time.Time) string {
	return employeeID + "|" + civilDate(date).Format(time.DateOnly)
}
