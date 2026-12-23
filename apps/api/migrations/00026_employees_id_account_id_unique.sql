-- +goose Up
-- Announcement module, step 2 of 2 (docs/modules/announcement/data.md; docs/plans/2026-12-22-announcement.md T6, N1).
-- Turns the unique index of 00025 into the constraint that a composite foreign key can target.
-- USING INDEX takes a brief ACCESS EXCLUSIVE lock on "employees" and builds nothing: the index exists.
-- The constraint takes the name of the index. It drops nothing.
ALTER TABLE "employees" ADD CONSTRAINT "employees_id_account_id_key" UNIQUE USING INDEX "employees_id_account_id_key";

-- +goose Down
-- PostgreSQL drops the backing index together with the constraint that owns it.
-- To run this Down and then this Up again, run the Down of 00025 and its Up first: the index must exist.
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_id_account_id_key";
