-- +goose NO TRANSACTION
-- +goose Up
-- Announcement module, step 1 of 2 (docs/modules/announcement/data.md; docs/plans/2026-12-22-announcement.md T6, N1).
-- The composite FK (employee_id, account_id) of announcement_acknowledgements (00027) needs UNIQUE (id, account_id) on employees.
-- This file builds the unique index without a write lock. CONCURRENTLY cannot run in a transaction,
-- so the file has NO TRANSACTION. The next file (00026) turns the index into a constraint.
-- The change is additive: "id" is already the primary key, so no existing row can break it.
-- It drops nothing.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS "employees_id_account_id_key" ON "employees" ("id", "account_id");

-- +goose Down
-- IF EXISTS: this Down also runs after the Down of 00026, which already dropped the index with its constraint.
DROP INDEX CONCURRENTLY IF EXISTS "employees_id_account_id_key";
