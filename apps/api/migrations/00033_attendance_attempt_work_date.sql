-- +goose Up
-- Attendance module, QA Q3 (docs/modules/attendance/data.md → attendance_attempts).
-- A refused punch keeps the work date of the occurrence that it targeted, so the refused-attempt count of a record
-- follows the work date and not the local calendar date of the attempt (an early shift of 00:30 has the next day as work date).
-- The column is null for a row written before this migration. The count then falls back to the local date of the attempt.
-- It alters one table, drops nothing, and seeds no row.
ALTER TABLE "attendance_attempts" ADD COLUMN "work_date" DATE;

-- +goose Down
ALTER TABLE "attendance_attempts" DROP COLUMN IF EXISTS "work_date";
