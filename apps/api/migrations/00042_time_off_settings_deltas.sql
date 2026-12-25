-- +goose Up
-- Settings delta of time off (docs/modules/settings/delta-time-off.md §1-§3; docs/plans/2026-12-24-time-off.md T6, N3).
--   1. Scope level "leave_type": the enum member, "leave_type_kind" and "leave_type_id" on settings_parameter_versions and
--      settings_changes (FK to reference_list_items, RESTRICT, as employee_type), the scope CHECKs, and the generated
--      "scope_key" with a 'leave_type:' branch.
--   2. workflow_steps: "approver_kind" (default PERMISSION) and a nullable "approver_permission".
--   3. workflow_processes."allows_atasan" (default false).
--   4. reference_list_kinds."managed_by_module" (default false). The kind row 'leave_type' comes from the catalog sync.
-- Every default keeps an old row valid and keeps its meaning. No object is dropped for good: the objects that depend on
-- "scope_key" or on the old enum are dropped and created again with the same definitions (as 00008 did).
-- settings_changes gets the leave_type columns too: a change at the level leave_type follows the same lifecycle (delta §2).
-- The delta names only the versions table; the change table must follow, or a pending change at that level cannot be stored.

-- ---- 2, 3, 4: plain additive columns ----
ALTER TABLE "workflow_steps"
    ADD COLUMN "approver_kind" VARCHAR(20) NOT NULL DEFAULT 'PERMISSION',
    ALTER COLUMN "approver_permission" DROP NOT NULL,
    ADD CONSTRAINT "workflow_steps_approver_kind_check" CHECK ("approver_kind" IN ('PERMISSION', 'ATASAN')),
    ADD CONSTRAINT "workflow_steps_approver_kind_permission_check" CHECK (("approver_kind" = 'PERMISSION') = ("approver_permission" IS NOT NULL));

ALTER TABLE "workflow_processes" ADD COLUMN "allows_atasan" BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE "reference_list_kinds" ADD COLUMN "managed_by_module" BOOLEAN NOT NULL DEFAULT false;

-- ---- 1: scope level leave_type ----
-- Same new columns on both tables.
ALTER TABLE "settings_parameter_versions"
    ADD COLUMN "leave_type_kind" VARCHAR(50) NOT NULL DEFAULT 'leave_type',
    ADD COLUMN "leave_type_id" TEXT,
    ADD CONSTRAINT "settings_parameter_versions_leave_type_fkey" FOREIGN KEY ("leave_type_kind", "leave_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "settings_parameter_versions_leave_type_kind_check" CHECK ("leave_type_kind" = 'leave_type');

ALTER TABLE "settings_changes"
    ADD COLUMN "leave_type_kind" VARCHAR(50) NOT NULL DEFAULT 'leave_type',
    ADD COLUMN "leave_type_id" TEXT,
    ADD CONSTRAINT "settings_changes_leave_type_fkey" FOREIGN KEY ("leave_type_kind", "leave_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    ADD CONSTRAINT "settings_changes_leave_type_kind_check" CHECK ("leave_type_kind" = 'leave_type');

-- Drop every object that reads "scope_key" or compares "scope_level" with an old enum literal.
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_no_overlap";
DROP INDEX "settings_parameter_versions_key_scope_from_idx";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_scope_check";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "scope_key";

DROP INDEX "settings_changes_one_pending_per_scope";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_scope_check";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_target_scope_check";
ALTER TABLE "settings_changes" DROP COLUMN "scope_key";

-- The enum is rebuilt, not extended with ALTER TYPE ... ADD VALUE: scripts/parity/enum-parity.ts reads the CREATE TYPE
-- statements, so one CREATE TYPE must hold all members of the spec enum SettingsScopeLevel. The new member sits after
-- employee_type and before employee (delta §2). A rebuilt type can be used in this transaction (55P04 applies to ADD VALUE).
-- Columns of the type: settings_parameters.scope_levels (array), settings_parameter_versions.scope_level,
-- settings_changes.scope_level, settings_history.scope_level.
ALTER TYPE "settings_scope_level" RENAME TO "settings_scope_level_old";
CREATE TYPE "settings_scope_level" AS ENUM ('global', 'company', 'location', 'division', 'position', 'employee_type', 'leave_type', 'employee');
ALTER TABLE "settings_parameters" ALTER COLUMN "scope_levels" TYPE "settings_scope_level"[] USING "scope_levels"::text[]::"settings_scope_level"[];
ALTER TABLE "settings_parameter_versions" ALTER COLUMN "scope_level" TYPE "settings_scope_level" USING "scope_level"::text::"settings_scope_level";
ALTER TABLE "settings_changes" ALTER COLUMN "scope_level" TYPE "settings_scope_level" USING "scope_level"::text::"settings_scope_level";
ALTER TABLE "settings_history" ALTER COLUMN "scope_level" TYPE "settings_scope_level" USING "scope_level"::text::"settings_scope_level";
DROP TYPE "settings_scope_level_old";

-- scope_key: the branch order of 00008 plus 'leave_type:'. Old rows have no leave_type_id, so their value does not change.
ALTER TABLE "settings_parameter_versions"
    ADD COLUMN "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            WHEN "employee_id" IS NOT NULL THEN 'employee:' || "employee_id"
            WHEN "leave_type_id" IS NOT NULL THEN 'leave_type:' || "leave_type_id"
            ELSE 'global'
        END
    ) STORED;

ALTER TABLE "settings_parameter_versions"
    ADD CONSTRAINT "settings_parameter_versions_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'leave_type' AND "leave_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'employee' AND "employee_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
    ),
    -- BR8: no two live versions of one key overlap at one scope. A cancelled version never applies. Unchanged.
    ADD CONSTRAINT "settings_parameter_versions_no_overlap" EXCLUDE USING gist (
        "parameter_key" WITH =,
        "scope_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL);

CREATE INDEX "settings_parameter_versions_key_scope_from_idx" ON "settings_parameter_versions" ("parameter_key", "scope_key", "effective_from");
-- D02: the FK check reads this column.
CREATE INDEX "settings_parameter_versions_leave_type_id_idx" ON "settings_parameter_versions" ("leave_type_id") WHERE "leave_type_id" IS NOT NULL;

ALTER TABLE "settings_changes"
    ADD COLUMN "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            WHEN "employee_id" IS NOT NULL THEN 'employee:' || "employee_id"
            WHEN "leave_type_id" IS NOT NULL THEN 'leave_type:' || "leave_type_id"
            ELSE 'global'
        END
    ) STORED;

ALTER TABLE "settings_changes"
    ADD CONSTRAINT "settings_changes_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'leave_type' AND "leave_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
        OR ("scope_level" = 'employee' AND "employee_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id", "leave_type_id") = 1)
    ),
    -- 00004, same definition: a workflow change is global or company, a template change is global. leave_type is a parameter level only.
    ADD CONSTRAINT "settings_changes_target_scope_check" CHECK (
        "target_type" = 'parameter'
        OR ("target_type" = 'workflow' AND "scope_level" IN ('global', 'company'))
        OR ("target_type" = 'template' AND "scope_level" = 'global')
    );

CREATE UNIQUE INDEX "settings_changes_one_pending_per_scope" ON "settings_changes" ("target_type", "target_key", "scope_key") WHERE ("status" = 'pending');
CREATE INDEX "settings_changes_leave_type_id_idx" ON "settings_changes" ("leave_type_id") WHERE "leave_type_id" IS NOT NULL;

-- +goose Down
-- The old enum and the old scope CHECKs refuse leave_type, and the old step shape refuses ATASAN. A row that uses the
-- new shape would make the Down fail halfway, so the Down stops first and names the counts. Remove those rows by
-- hand when a rollback is intended. The catalog column settings_parameters.scope_levels is derived data: the Down
-- removes leave_type from it, and the next catalog sync writes it again.
-- +goose StatementBegin
DO $$
DECLARE
  v_versions integer;
  v_changes integer;
  v_history integer;
  v_steps integer;
BEGIN
  SELECT count(*) INTO v_versions FROM "settings_parameter_versions" WHERE "scope_level"::text = 'leave_type';
  SELECT count(*) INTO v_changes FROM "settings_changes" WHERE "scope_level"::text = 'leave_type';
  SELECT count(*) INTO v_history FROM "settings_history" WHERE "scope_level"::text = 'leave_type';
  SELECT count(*) INTO v_steps FROM "workflow_steps" WHERE "approver_kind" = 'ATASAN';
  IF v_versions > 0 OR v_changes > 0 OR v_history > 0 OR v_steps > 0 THEN
    RAISE EXCEPTION 'cannot roll back: % version(s), % change(s), % history row(s) use the leave_type scope and % workflow step(s) are ATASAN', v_versions, v_changes, v_history, v_steps;
  END IF;
END;
$$;
-- +goose StatementEnd

-- settings_changes back to the 00008 shape.
DROP INDEX "settings_changes_leave_type_id_idx";
DROP INDEX "settings_changes_one_pending_per_scope";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_target_scope_check";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_scope_check";
ALTER TABLE "settings_changes" DROP COLUMN "scope_key";

-- settings_parameter_versions back to the 00008 shape.
DROP INDEX "settings_parameter_versions_leave_type_id_idx";
DROP INDEX "settings_parameter_versions_key_scope_from_idx";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_no_overlap";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_scope_check";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "scope_key";

-- The old enum is built with format(): the parity script reads every CREATE TYPE ... AS ENUM of a file, the Down
-- section included, and the last one would win. The members equal 00003.
-- +goose StatementBegin
DO $$
BEGIN
  ALTER TYPE "settings_scope_level" RENAME TO "settings_scope_level_new";
  EXECUTE format('CREATE TYPE %I AS ENUM (%L, %L, %L, %L, %L, %L, %L)', 'settings_scope_level',
    'global', 'company', 'location', 'division', 'position', 'employee_type', 'employee');
  ALTER TABLE "settings_parameters" ALTER COLUMN "scope_levels" TYPE "settings_scope_level"[]
    USING array_remove("scope_levels"::text[], 'leave_type')::"settings_scope_level"[];
  ALTER TABLE "settings_parameter_versions" ALTER COLUMN "scope_level" TYPE "settings_scope_level" USING "scope_level"::text::"settings_scope_level";
  ALTER TABLE "settings_changes" ALTER COLUMN "scope_level" TYPE "settings_scope_level" USING "scope_level"::text::"settings_scope_level";
  ALTER TABLE "settings_history" ALTER COLUMN "scope_level" TYPE "settings_scope_level" USING "scope_level"::text::"settings_scope_level";
  DROP TYPE "settings_scope_level_new";
END;
$$;
-- +goose StatementEnd

ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_leave_type_kind_check";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_leave_type_fkey";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "leave_type_id";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "leave_type_kind";

ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_leave_type_kind_check";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_leave_type_fkey";
ALTER TABLE "settings_changes" DROP COLUMN "leave_type_id";
ALTER TABLE "settings_changes" DROP COLUMN "leave_type_kind";

ALTER TABLE "settings_parameter_versions"
    ADD COLUMN "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            WHEN "employee_id" IS NOT NULL THEN 'employee:' || "employee_id"
            ELSE 'global'
        END
    ) STORED;

ALTER TABLE "settings_parameter_versions"
    ADD CONSTRAINT "settings_parameter_versions_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'employee' AND "employee_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
    ),
    ADD CONSTRAINT "settings_parameter_versions_no_overlap" EXCLUDE USING gist (
        "parameter_key" WITH =,
        "scope_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL);

CREATE INDEX "settings_parameter_versions_key_scope_from_idx" ON "settings_parameter_versions" ("parameter_key", "scope_key", "effective_from");

ALTER TABLE "settings_changes"
    ADD COLUMN "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            WHEN "employee_id" IS NOT NULL THEN 'employee:' || "employee_id"
            ELSE 'global'
        END
    ) STORED;

ALTER TABLE "settings_changes"
    ADD CONSTRAINT "settings_changes_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
        OR ("scope_level" = 'employee' AND "employee_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id", "employee_id") = 1)
    ),
    ADD CONSTRAINT "settings_changes_target_scope_check" CHECK (
        "target_type" = 'parameter'
        OR ("target_type" = 'workflow' AND "scope_level" IN ('global', 'company'))
        OR ("target_type" = 'template' AND "scope_level" = 'global')
    );

CREATE UNIQUE INDEX "settings_changes_one_pending_per_scope" ON "settings_changes" ("target_type", "target_key", "scope_key") WHERE ("status" = 'pending');

-- workflow_steps, workflow_processes, reference_list_kinds back to the 00003 shape.
ALTER TABLE "reference_list_kinds" DROP COLUMN "managed_by_module";
ALTER TABLE "workflow_processes" DROP COLUMN "allows_atasan";
ALTER TABLE "workflow_steps" DROP CONSTRAINT "workflow_steps_approver_kind_permission_check";
ALTER TABLE "workflow_steps" DROP CONSTRAINT "workflow_steps_approver_kind_check";
ALTER TABLE "workflow_steps" ALTER COLUMN "approver_permission" SET NOT NULL;
ALTER TABLE "workflow_steps" DROP COLUMN "approver_kind";
