package plannedwork

import (
	"context"
	"fmt"
	"slices"
)

// employeeLockNamespace is the first key of the employee advisory lock. The registry row is in
// .agents/skills/backend-database/references/queries.md → Lock namespace registry (7_311_001).
const employeeLockNamespace = 7_311_001

// LockEmployeeShared takes the shared transaction lock of one employee (change request S3). A clock-in takes it, so
// several clock-ins of one employee run together and wait for a schedule write of that employee.
func LockEmployeeShared(ctx context.Context, tx DBTX, employeeID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared($1::int, hashtext($2::text))`, employeeLockNamespace, employeeID); err != nil {
		return fmt.Errorf("plannedwork: shared employee lock: %w", err)
	}
	return nil
}

// LockEmployeeExclusive takes the exclusive transaction lock of one employee. It waits for every shared and exclusive
// holder of the same employee and blocks no other employee.
func LockEmployeeExclusive(ctx context.Context, tx DBTX, employeeID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`, employeeLockNamespace, employeeID); err != nil {
		return fmt.Errorf("plannedwork: exclusive employee lock: %w", err)
	}
	return nil
}

// LockEmployeesExclusive takes the exclusive lock of every employee of ids in one statement. It sorts the ids
// ascending and removes duplicates first, so two writers that lock the same employees in any order never deadlock
// (D14). An empty list takes no lock.
func LockEmployeesExclusive(ctx context.Context, tx DBTX, ids []string) error {
	ordered := slices.Clone(ids)
	slices.Sort(ordered)
	ordered = slices.Compact(ordered)
	if len(ordered) == 0 {
		return nil
	}
	// The statement locks in the order of the array: unnest keeps it, and ORDER BY in the subquery fixes it.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext(id)) FROM (SELECT id FROM unnest($2::text[]) WITH ORDINALITY AS t(id, n) ORDER BY n) AS ordered`,
		employeeLockNamespace, ordered); err != nil {
		return fmt.Errorf("plannedwork: exclusive employee locks: %w", err)
	}
	return nil
}
