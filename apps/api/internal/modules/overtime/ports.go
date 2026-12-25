package overtime

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
)

// The overtime side of the attendance ports (plan T60, BR10, BR14, AB10). internal/app binds it in T67. No route exposes it.

// windowReader is the production attendanceports.OvertimeWindowReader. Only an ACTIVE order opens a window. A cancel
// changes the status in its own transaction, so the next read after the commit no longer lists the window.
type windowReader struct{}

// NewWindowReader returns the OvertimeWindowReader that reads the overtime orders.
func NewWindowReader() attendanceports.OvertimeWindowReader { return windowReader{} }

// ActiveOrderWindows lists the windows of the ACTIVE orders of the employee on the local date, ordered by start. An empty
// list means that no order is active. The caller owns the transaction and passes it as d.
func (windowReader) ActiveOrderWindows(ctx context.Context, d attendanceports.DBTX, employeeID string, day time.Time) ([]attendanceports.OvertimeOrder, error) {
	rows, err := store.New(d).ActiveOrderWindows(ctx, store.ActiveOrderWindowsParams{EmployeeID: employeeID, WorkDate: pgDate(day)})
	if err != nil {
		return nil, fmt.Errorf("overtime: list active order windows: %w", err)
	}
	windows := make([]attendanceports.OvertimeOrder, 0, len(rows))
	for _, r := range rows {
		windows = append(windows, attendanceports.OvertimeOrder{OrderID: r.ID, StartsAt: r.WindowStart.Time, EndsAt: r.WindowEnd.Time})
	}
	return windows, nil
}
