// Package employeestatus reads the status of an employee on a past or future date from the append-only table
// employee_status_history (plan T18, N7). It is a platform reader: a module that needs "was this employee active on
// that date" calls it, so no module imports the employee module (A08). The caller passes the DBTX.
package employeestatus

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/employeestatus/store"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

// IsActiveOn answers, for each date of the list, whether the employee had the status ACTIVE on that date. The
// answer has one value per date, in the order of dates (duplicates allowed).
//
// Only the calendar date of each element counts. The end of that local date is computed in loc, the time zone of
// the employee workplace: the status is the to_status of the last transition before the next local midnight. A
// transition during the date counts for that date. When no transition exists before the end of the date but a later
// one exists, the from_status of the first transition answers. An employee with no history has the current status.
// An unknown employee is not active. One query reads all dates.
func IsActiveOn(ctx context.Context, d DBTX, employeeID string, dates []time.Time, loc *time.Location) ([]bool, error) {
	if len(dates) == 0 {
		return []bool{}, nil
	}
	dayEnds := make([]pgtype.Timestamptz, len(dates))
	for i, date := range dates {
		y, m, day := date.Date()
		dayEnds[i] = pgtype.Timestamptz{Time: time.Date(y, m, day+1, 0, 0, 0, 0, loc), Valid: true}
	}
	rows, err := store.New(d).ActiveOnDates(ctx, store.ActiveOnDatesParams{EmployeeID: employeeID, DayEnds: dayEnds})
	if err != nil {
		return nil, fmt.Errorf("employeestatus: read status history: %w", err)
	}
	if len(rows) != len(dates) {
		return nil, fmt.Errorf("employeestatus: read %d answers for %d dates", len(rows), len(dates))
	}
	out := make([]bool, len(dates))
	for _, r := range rows {
		out[r.Ord-1] = r.Active
	}
	return out, nil
}
