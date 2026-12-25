package plannedwork

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork/store"
)

// outsideEmployment reports whether the date lies outside the employment period of the employee (BR39).
//
// The start is `employees.join_date`. The end is the local date on which the latest INACTIVE status row was
// written, in the zone of the work location. That date still counts: the schedule stops the next day. This is the
// temporary fallback of BR39 while `employees.resign_date` does not exist on this base (N9, task T22). An employee
// in any other status has no end, and an INACTIVE employee with no INACTIVE row has none either.
func outsideEmployment(ctx context.Context, q *store.Queries, employeeID string, day time.Time, zone *time.Location) (bool, error) {
	period, err := q.GetEmploymentPeriod(ctx, employeeID)
	if err != nil {
		return false, fmt.Errorf("plannedwork: read employment period: %w", err)
	}
	return outsidePeriod(period, day, zone), nil
}

// outsidePeriod is outsideEmployment on a period that the caller already read. The range reads read it once.
func outsidePeriod(period store.GetEmploymentPeriodRow, day time.Time, zone *time.Location) bool {
	if period.JoinDate.Valid && day.Before(dateOf(period.JoinDate.Time)) {
		return true
	}
	if period.Status == "INACTIVE" && period.InactiveAt.Valid {
		end := dateOf(period.InactiveAt.Time.In(zone))
		if day.After(end) {
			return true
		}
	}
	return false
}
