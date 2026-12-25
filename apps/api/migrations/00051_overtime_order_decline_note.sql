-- +goose Up
-- Overtime delta of time off, amendment A8 (docs/plans/2026-12-24-time-off.md; docs/modules/overtime/data.md).
-- The employee may add a note when they decline an approved order (overtime ui.md, "Tolak"; RequestOvertimeDecline.note).
-- The note lives on the order: it belongs to the status DECLINED and has no other place in the schema.
-- It is NULL for every order that exists before this file and for every order that is not DECLINED.
ALTER TABLE "overtime_orders" ADD COLUMN "decline_note" VARCHAR(500);

-- A note exists only on a DECLINED order and has 1 to 500 characters (api.md: "" gives 422, so an empty note is never stored).
ALTER TABLE "overtime_orders" ADD CONSTRAINT "overtime_orders_decline_note_check" CHECK (
    "decline_note" IS NULL
    OR ("status" = 'DECLINED' AND char_length("decline_note") BETWEEN 1 AND 500)
);

-- +goose Down
ALTER TABLE "overtime_orders" DROP CONSTRAINT "overtime_orders_decline_note_check";
ALTER TABLE "overtime_orders" DROP COLUMN "decline_note";
