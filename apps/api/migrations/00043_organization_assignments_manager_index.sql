-- +goose NO TRANSACTION
-- +goose Up
-- Organization delta of time off (docs/modules/settings/delta-time-off.md §5 "Index"; docs/plans/2026-12-24-time-off.md T90).
-- The reader ManagerOf and the subordinate-tree read ask "who reports to this manager" over live rows only.
-- The index (manager_id) of 00007 stays. This file holds only the index, so no Settings DDL runs outside a transaction.
-- CONCURRENTLY does not lock writes; it cannot run in a transaction, hence NO TRANSACTION above.
-- A failed build leaves an INVALID index; IF NOT EXISTS would then skip it. Drop the invalid index by hand and run again.
CREATE INDEX CONCURRENTLY "employee_assignments_manager_employee_live_idx" ON "employee_assignments" ("manager_id", "employee_id") WHERE "cancelled_at" IS NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS "employee_assignments_manager_employee_live_idx";
