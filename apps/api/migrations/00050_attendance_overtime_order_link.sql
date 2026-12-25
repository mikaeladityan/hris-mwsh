-- +goose Up
-- Attendance delta of time off, amendment A7 (docs/plans/2026-12-24-time-off.md; docs/modules/attendance/data.md).
-- An occurrence record of a day off is linked to the overtime order that opened its Clock In window. Matching by
-- date, start, and end alone picks a cancelled order when an identical replacement order exists (overtime BR7).
-- No foreign key on purpose: the overtime module owns "overtime_orders", and a module never imports another (A04).
-- The column is a plain reference that attendance writes at the first punch and reads for the match; it is NULL for a
-- planned (schedule) occurrence and for every row that exists before this file.
ALTER TABLE "attendance_records" ADD COLUMN "overtime_order_id" TEXT;

-- Lookup of the occurrence of one order: (employee_id, work_date, overtime_order_id).
CREATE INDEX "attendance_records_overtime_order_idx"
    ON "attendance_records" ("employee_id", "work_date", "overtime_order_id")
    WHERE "overtime_order_id" IS NOT NULL;

-- +goose Down
DROP INDEX "attendance_records_overtime_order_idx";
ALTER TABLE "attendance_records" DROP COLUMN "overtime_order_id";
