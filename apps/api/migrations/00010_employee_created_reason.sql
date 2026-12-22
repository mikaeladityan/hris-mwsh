-- +goose Up
-- Seed of hr-core (docs/modules/employee/data.md, status_change_reason). Data only: no table, column, constraint, or
-- index changes here (L072). One status change reason item for the first history row that the employee create
-- writes (DRAFT to the first state): EMPLOYEE_CREATED, "Karyawan dibuat". The START_DATE item of 00009 stays for the
-- daily start job. The name is UI text, so it is Indonesian (AGENTS.md).
-- The statement is idempotent: a second run inserts nothing, and an item that HR renamed or deactivated stays.

INSERT INTO "reference_list_items" ("kind", "code", "name", "sort_order", "active", "updated_at")
VALUES ('status_change_reason', 'EMPLOYEE_CREATED', 'Karyawan dibuat', 5, true, now())
ON CONFLICT ("kind", "code") DO NOTHING;

-- +goose Down
-- Remove only the seeded item, and only when no status history row uses it (the foreign key is RESTRICT).
DELETE FROM "reference_list_items" i
WHERE i."kind" = 'status_change_reason' AND i."code" = 'EMPLOYEE_CREATED'
  AND NOT EXISTS (SELECT 1 FROM "employee_status_history" h WHERE h."reason_id" = i."id");
