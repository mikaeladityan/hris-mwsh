-- +goose Up
-- Settings delta of hr-core (docs/modules/settings/README.md -> Planned delta: employee scope;
-- docs/plans/2026-12-22-hr-core.md T6, N7). The scope level "employee" works from now on:
--   * "employee_id" (FK to employees, RESTRICT) joins settings_parameter_versions and settings_changes.
--   * The scope CHECK of both tables accepts 'employee' with "employee_id" and refuses it without.
--   * The generated column "scope_key" gains the branch 'employee:' || "employee_id". A generated
--     column cannot be altered, so the column, the EXCLUDE constraint, and the two indexes that use it
--     are dropped and created again with the same definitions (BR8, BR22 of settings). This is the
--     intended rebuild of N7; no other object of 00003 or 00004 is dropped.
-- Existing rows keep their "scope_key" value: the new branch matches only a row with "employee_id".
-- The settings_changes_target_scope_check of 00004 reads "scope_level" only and stays.
-- The statement triggers of settings_parameter_versions (settings_revision_bump) do not depend on the column.

ALTER TABLE "settings_parameter_versions"
    ADD COLUMN "employee_id" TEXT,
    ADD CONSTRAINT "settings_parameter_versions_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE;

ALTER TABLE "settings_changes"
    ADD COLUMN "employee_id" TEXT,
    ADD CONSTRAINT "settings_changes_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE;

-- settings_parameter_versions: drop the objects that use "scope_key" or the old scope CHECK.
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_no_overlap";
DROP INDEX "settings_parameter_versions_key_scope_from_idx";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_scope_check";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "scope_key";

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
    -- BR8: no two live versions of one key overlap at one scope. A cancelled version never applies.
    ADD CONSTRAINT "settings_parameter_versions_no_overlap" EXCLUDE USING gist (
        "parameter_key" WITH =,
        "scope_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL);

CREATE INDEX "settings_parameter_versions_key_scope_from_idx" ON "settings_parameter_versions" ("parameter_key", "scope_key", "effective_from");
CREATE INDEX "settings_parameter_versions_employee_id_idx" ON "settings_parameter_versions" ("employee_id") WHERE "employee_id" IS NOT NULL;

-- settings_changes: the same rebuild.
DROP INDEX "settings_changes_one_pending_per_scope";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_scope_check";
ALTER TABLE "settings_changes" DROP COLUMN "scope_key";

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
    );

-- One pending change per target and scope (a second submit gets 409).
CREATE UNIQUE INDEX "settings_changes_one_pending_per_scope" ON "settings_changes" ("target_type", "target_key", "scope_key") WHERE ("status" = 'pending');
CREATE INDEX "settings_changes_employee_id_idx" ON "settings_changes" ("employee_id") WHERE "employee_id" IS NOT NULL;

-- +goose Down
-- The old scope CHECK refuses 'employee'. A row at that level would make the Down fail halfway, so the
-- Down stops first and names the count. Remove those rows by hand when a rollback is intended.
-- +goose StatementBegin
DO $$
DECLARE
  v_versions integer;
  v_changes integer;
BEGIN
  SELECT count(*) INTO v_versions FROM "settings_parameter_versions" WHERE "scope_level" = 'employee';
  SELECT count(*) INTO v_changes FROM "settings_changes" WHERE "scope_level" = 'employee';
  IF v_versions > 0 OR v_changes > 0 THEN
    RAISE EXCEPTION 'cannot roll back: % version(s) and % change(s) use the employee scope', v_versions, v_changes;
  END IF;
END;
$$;
-- +goose StatementEnd

-- settings_changes back to the 00003 definition.
DROP INDEX "settings_changes_employee_id_idx";
DROP INDEX "settings_changes_one_pending_per_scope";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_scope_check";
ALTER TABLE "settings_changes" DROP COLUMN "scope_key";
ALTER TABLE "settings_changes" DROP CONSTRAINT "settings_changes_employee_id_fkey";
ALTER TABLE "settings_changes" DROP COLUMN "employee_id";

ALTER TABLE "settings_changes"
    ADD COLUMN "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            ELSE 'global'
        END
    ) STORED;

ALTER TABLE "settings_changes"
    ADD CONSTRAINT "settings_changes_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
    );

CREATE UNIQUE INDEX "settings_changes_one_pending_per_scope" ON "settings_changes" ("target_type", "target_key", "scope_key") WHERE ("status" = 'pending');

-- settings_parameter_versions back to the 00003 definition.
DROP INDEX "settings_parameter_versions_employee_id_idx";
DROP INDEX "settings_parameter_versions_key_scope_from_idx";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_no_overlap";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_scope_check";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "scope_key";
ALTER TABLE "settings_parameter_versions" DROP CONSTRAINT "settings_parameter_versions_employee_id_fkey";
ALTER TABLE "settings_parameter_versions" DROP COLUMN "employee_id";

ALTER TABLE "settings_parameter_versions"
    ADD COLUMN "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            ELSE 'global'
        END
    ) STORED;

ALTER TABLE "settings_parameter_versions"
    ADD CONSTRAINT "settings_parameter_versions_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
    ),
    ADD CONSTRAINT "settings_parameter_versions_no_overlap" EXCLUDE USING gist (
        "parameter_key" WITH =,
        "scope_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL);

CREATE INDEX "settings_parameter_versions_key_scope_from_idx" ON "settings_parameter_versions" ("parameter_key", "scope_key", "effective_from");
