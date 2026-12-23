-- +goose Up
-- Schedule module, part 2 (docs/modules/schedule/data.md; docs/plans/2026-12-22-schedule.md T6, N2).
-- Creates: the enum schedule_target_level and the table schedule_assignments. It alters and drops no
-- existing object and seeds no row. Ids are TEXT with a UUID default; "updated_at" has no default.
-- The extension btree_gist comes from 00003; IF NOT EXISTS keeps this file standalone.
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- Same members as the spec enum ScheduleTargetLevel (parity).
CREATE TYPE "schedule_target_level" AS ENUM ('COMPANY', 'LOCATION', 'DIVISION', 'POSITION', 'EMPLOYEE_TYPE', 'EMPLOYEE');

-- BR3, BR4: a pattern assigned to one target for a half-open [from, to) period. A live row is changed only by the
-- end (period) and the cancel. Delete strategy: never; a row is cancelled with a reason while it has not begun.
CREATE TABLE "schedule_assignments" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    -- The company of the pattern. A COMPANY target is this company.
    "company_id" TEXT NOT NULL,
    "pattern_id" TEXT NOT NULL,
    "target_level" "schedule_target_level" NOT NULL,
    -- Exactly one target column is set, the one that matches target_level; a COMPANY target sets none.
    "location_id" TEXT,
    "division_id" TEXT,
    "position_id" TEXT,
    -- Constant column that makes the composite FK check the list kind, as in 00007.
    "employee_type_kind" VARCHAR(50) NOT NULL DEFAULT 'employee_type',
    "employee_type_id" TEXT,
    "employee_id" TEXT,
    -- One key for the exclusion constraint. The target ids are UUIDs of different tables, so levels never collide.
    "target_key" TEXT GENERATED ALWAYS AS (
        COALESCE("location_id", "division_id", "position_id", "employee_type_id", "employee_id", "company_id")
    ) STORED,
    "period" DATERANGE NOT NULL,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancel_reason" VARCHAR(500),
    "cancelled_by_account_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_assignments_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_assignments_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The pattern belongs to the company of the assignment (BR3).
    CONSTRAINT "schedule_assignments_pattern_fkey" FOREIGN KEY ("pattern_id", "company_id") REFERENCES "schedule_patterns"("id", "company_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_assignments_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_assignments_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_assignments_position_id_fkey" FOREIGN KEY ("position_id") REFERENCES "positions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_assignments_employee_type_fkey" FOREIGN KEY ("employee_type_kind", "employee_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_assignments_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_assignments_employee_type_kind_check" CHECK ("employee_type_kind" = 'employee_type'),
    -- BR3: exactly one target column matches target_level.
    CONSTRAINT "schedule_assignments_target_check" CHECK (
        ("target_level" = 'COMPANY' AND num_nonnulls("location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 0)
        OR ("target_level" = 'LOCATION' AND "location_id" IS NOT NULL AND num_nonnulls("division_id", "position_id", "employee_type_id", "employee_id") = 0)
        OR ("target_level" = 'DIVISION' AND "division_id" IS NOT NULL AND num_nonnulls("location_id", "position_id", "employee_type_id", "employee_id") = 0)
        OR ("target_level" = 'POSITION' AND "position_id" IS NOT NULL AND num_nonnulls("location_id", "division_id", "employee_type_id", "employee_id") = 0)
        OR ("target_level" = 'EMPLOYEE_TYPE' AND "employee_type_id" IS NOT NULL AND num_nonnulls("location_id", "division_id", "position_id", "employee_id") = 0)
        OR ("target_level" = 'EMPLOYEE' AND "employee_id" IS NOT NULL AND num_nonnulls("location_id", "division_id", "position_id", "employee_type_id") = 0)
    ),
    CONSTRAINT "schedule_assignments_period_check" CHECK (
        NOT isempty("period") AND NOT lower_inf("period") AND lower_inc("period") AND NOT upper_inc("period")
    ),
    CONSTRAINT "schedule_assignments_cancel_pair_check" CHECK (("cancelled_at" IS NULL) = ("cancel_reason" IS NULL)),
    CONSTRAINT "schedule_assignments_cancel_reason_length_check" CHECK ("cancel_reason" IS NULL OR char_length("cancel_reason") BETWEEN 1 AND 500),
    -- BR3, BR6: one target has at most one live assignment on a date. This is also the index of the reader lookup.
    CONSTRAINT "schedule_assignments_no_overlap" EXCLUDE USING gist ("company_id" WITH =, "target_key" WITH =, "period" WITH &&) WHERE ("cancelled_at" IS NULL)
);

-- An index on every FK column (D02). The target columns are partial: most rows hold one of them.
CREATE INDEX "schedule_assignments_pattern_id_idx" ON "schedule_assignments" ("pattern_id");
CREATE INDEX "schedule_assignments_location_id_idx" ON "schedule_assignments" ("location_id") WHERE "location_id" IS NOT NULL;
CREATE INDEX "schedule_assignments_division_id_idx" ON "schedule_assignments" ("division_id") WHERE "division_id" IS NOT NULL;
CREATE INDEX "schedule_assignments_position_id_idx" ON "schedule_assignments" ("position_id") WHERE "position_id" IS NOT NULL;
CREATE INDEX "schedule_assignments_employee_type_idx" ON "schedule_assignments" ("employee_type_kind", "employee_type_id") WHERE "employee_type_id" IS NOT NULL;
CREATE INDEX "schedule_assignments_employee_id_idx" ON "schedule_assignments" ("employee_id") WHERE "employee_id" IS NOT NULL;
-- The list inside a company with the target_level filter.
CREATE INDEX "schedule_assignments_company_level_idx" ON "schedule_assignments" ("company_id", "target_level");

-- +goose Down
DROP TABLE IF EXISTS "schedule_assignments";
DROP TYPE IF EXISTS "schedule_target_level";
-- btree_gist stays: 00003 owns it.
