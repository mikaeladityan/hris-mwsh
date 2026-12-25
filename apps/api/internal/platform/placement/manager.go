package placement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement/store"
)

// ManagerOf returns the manager of the effective assignment of the employee on the business date. The rule is the
// one of EffectivePlacement: the highest priority wins, the latest start breaks a tie, and a cancelled row never
// applies. found is false when no row applies on the date, or when the effective row has no manager.
func ManagerOf(ctx context.Context, d DBTX, employeeID string, businessDate time.Time) (managerID string, found bool, err error) {
	row, err := store.New(d).GetManagerOfOnDate(ctx, store.GetManagerOfOnDateParams{
		EmployeeID: employeeID, BusinessDate: pgDate(dateOf(businessDate)),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("placement: read manager: %w", err)
	}
	if !row.Valid {
		return "", false, nil
	}
	return row.String, true, nil
}

// IsDirectReport is true when ManagerOf(employee, date) is the manager. Only the creation of an overtime order uses
// it. A decision checks the stored approver of its step instead, so an Atasan change after submit strands no step.
func IsDirectReport(ctx context.Context, d DBTX, managerID, employeeID string, businessDate time.Time) (bool, error) {
	got, found, err := ManagerOf(ctx, d, employeeID, businessDate)
	if err != nil {
		return false, err
	}
	return found && got == managerID, nil
}

// Subordinate is one employee of a subordinate tree. Depth 1 is a direct report.
type Subordinate struct {
	EmployeeID string
	Depth      int
}

// SubordinateTree returns every direct and indirect report of the manager on the business date, to the leaf, in
// order of depth and then employee id. It has no depth cap: a cycle in old data ends by the path check.
func SubordinateTree(ctx context.Context, d DBTX, managerID string, businessDate time.Time) ([]Subordinate, error) {
	rows, err := store.New(d).SubordinateTree(ctx, store.SubordinateTreeParams{
		ManagerID: managerID, BusinessDate: pgDate(dateOf(businessDate)),
	})
	if err != nil {
		return nil, fmt.Errorf("placement: read subordinate tree: %w", err)
	}
	out := make([]Subordinate, 0, len(rows))
	cycles := 0
	for _, r := range rows {
		if r.IsCycle {
			cycles++
			continue
		}
		out = append(out, Subordinate{EmployeeID: r.EmployeeID, Depth: int(r.Depth)})
	}
	if cycles > 0 {
		// P-BR20: a cycle is bad data that ManagerChainCycle should have refused. One error per read.
		slog.ErrorContext(ctx, "placement: manager cycle found in the subordinate tree",
			"manager_id", managerID, "business_date", businessDate.Format("2006-01-02"), "closing_edges", cycles)
	}
	return out, nil
}
