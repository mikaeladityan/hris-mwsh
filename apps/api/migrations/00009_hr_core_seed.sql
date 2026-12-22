-- +goose Up
-- Seed of hr-core (docs/plans/2026-12-22-hr-core.md T12 phase A, N8). Data only: no table, column, constraint, or
-- index changes here (L072). Three reference list kinds and their seed items:
--   assignment_type      Utama (PRIMARY), Sementara (TEMPORARY), Perjalanan dinas (BUSINESS_TRAVEL)
--                        (organization BR2, ASSUMPTION A3; plan T12)
--   work_arrangement     Full WFO, Hybrid (the names the user wrote)   (organization BR15, AC21)
--   status_change_reason START_DATE, the technical item of the daily start job (employee data.md)
-- The names are UI text, so they are Indonesian (AGENTS.md). The code PRIMARY is a system invariant: the account
-- Jabatan follows the primary assignment (platform/placement reads it from one named constant).
-- The kind employee_type exists since 00003 and gets no item: the deployment adds its own types.
-- Contract types get no seed (plan T12, organization BR16).
-- The Settings parameter values (priorities, number width, required fields, windows) are not here: the
-- catalog registers them with FirstValue (N8).
-- Both statements are idempotent: a second run inserts nothing, and an item that HR renamed or deactivated stays.

INSERT INTO "reference_list_kinds" ("kind")
VALUES ('assignment_type'), ('work_arrangement'), ('status_change_reason')
ON CONFLICT ("kind") DO NOTHING;

INSERT INTO "reference_list_items" ("kind", "code", "name", "sort_order", "active", "updated_at")
VALUES
    ('assignment_type', 'PRIMARY', 'Utama', 10, true, now()),
    ('assignment_type', 'TEMPORARY', 'Sementara', 20, true, now()),
    ('assignment_type', 'BUSINESS_TRAVEL', 'Perjalanan dinas', 30, true, now()),
    ('work_arrangement', 'FULL_WFO', 'Full WFO', 10, true, now()),
    ('work_arrangement', 'HYBRID', 'Hybrid', 20, true, now()),
    ('status_change_reason', 'START_DATE', 'Tanggal bergabung tiba', 10, true, now())
ON CONFLICT ("kind", "code") DO NOTHING;

-- +goose Down
-- Remove only the seeded items that no row uses (the foreign keys are RESTRICT), then a kind that has no item left.
-- An item that an assignment or a status history row references stays, and so does its kind.
DELETE FROM "reference_list_items" i
WHERE (i."kind", i."code") IN (
        ('assignment_type', 'PRIMARY'),
        ('assignment_type', 'TEMPORARY'),
        ('assignment_type', 'BUSINESS_TRAVEL'),
        ('work_arrangement', 'FULL_WFO'),
        ('work_arrangement', 'HYBRID'),
        ('status_change_reason', 'START_DATE')
    )
  AND NOT EXISTS (SELECT 1 FROM "employee_assignments" a WHERE a."assignment_type_id" = i."id" OR a."work_arrangement_id" = i."id")
  AND NOT EXISTS (SELECT 1 FROM "employee_status_history" h WHERE h."reason_id" = i."id");

DELETE FROM "reference_list_kinds" k
WHERE k."kind" IN ('assignment_type', 'work_arrangement', 'status_change_reason')
  AND NOT EXISTS (SELECT 1 FROM "reference_list_items" i WHERE i."kind" = k."kind");
