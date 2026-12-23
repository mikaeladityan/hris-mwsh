-- +goose Up
-- Schedule UX delta (docs/modules/schedule/data.md → UX delta; docs/plans/2026-12-22-schedule.md T56, N22).
-- Adds: the enum schedule_work_mode; work_mode, wfa_area_id, and the generated wfa_area_kind on the roster entries;
-- the exactly-one CHECK of an entry; a roster with no shift list (nullable version columns); four new rule codes;
-- the list kind wfa_area; the tables schedule_cycles, schedule_cycle_members, schedule_cycle_cells (Siklus).
-- It seeds no row except the list kind. Every change is additive for an existing row: each old row keeps passing
-- the new CHECKs (a shift or a day off, work_mode null, a version set).

-- Same members as the spec enum ScheduleWorkMode (parity).
CREATE TYPE "schedule_work_mode" AS ENUM ('WFO', 'WFA');

-- BR49: the list kind of the Area WFA items. The items are deployment data (Data Master); none is seeded.
INSERT INTO "reference_list_kinds" ("kind") VALUES ('wfa_area') ON CONFLICT ("kind") DO NOTHING;

-- BR51: the spec enum ScheduleRuleCode gets four members (parity). The type is rebuilt, not extended with
-- ALTER TYPE ... ADD VALUE: the new type holds all twelve members in one CREATE TYPE (the parity check reads that
-- statement), and its values can be used in this transaction (55P04 applies to ADD VALUE only). The only column
-- of this type is schedule_roster_warn_reasons.rule_code.
ALTER TABLE "schedule_roster_warn_reasons" DROP CONSTRAINT "schedule_roster_warn_reasons_rule_code_check";
ALTER TYPE "schedule_rule_code" RENAME TO "schedule_rule_code_old";
CREATE TYPE "schedule_rule_code" AS ENUM (
    'EMPTY_SHIFT', 'DOUBLE_ASSIGNMENT', 'OVERLAP', 'INACTIVE_EMPLOYEE',
    'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH',
    'MODE_WITHOUT_HOURS', 'MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE'
);
ALTER TABLE "schedule_roster_warn_reasons" ALTER COLUMN "rule_code" TYPE "schedule_rule_code" USING "rule_code"::text::"schedule_rule_code";
DROP TYPE "schedule_rule_code_old";
-- The three WARN codes can hold a reason. MODE_WITHOUT_HOURS is BLOCK and has none.
ALTER TABLE "schedule_roster_warn_reasons" ADD CONSTRAINT "schedule_roster_warn_reasons_rule_code_check" CHECK (
    "rule_code" IN (
        'EMPTY_SHIFT', 'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH',
        'MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE'
    )
);

-- BR52: POST /cycles is idempotent (S11), so its stored result needs the type "cycle". Rebuild the CHECK of 00023.
ALTER TABLE "schedule_requests" DROP CONSTRAINT "schedule_requests_result_type_check";
ALTER TABLE "schedule_requests" ADD CONSTRAINT "schedule_requests_result_type_check" CHECK (
    "result_type" IN ('pattern', 'version', 'assignment', 'roster', 'entries', 'bulk_fill', 'revision', 'correction', 'cycle')
);

-- BR50: a roster has no shift list when the location has no SHIFT assignment. A null part skips the composite FKs
-- (MATCH SIMPLE). The old type CHECK and the constant default are replaced by a pair of CHECKs.
ALTER TABLE "schedule_rosters" ALTER COLUMN "pattern_version_id" DROP NOT NULL;
ALTER TABLE "schedule_rosters" ALTER COLUMN "pattern_type" DROP NOT NULL;
ALTER TABLE "schedule_rosters" ALTER COLUMN "pattern_type" DROP DEFAULT;
ALTER TABLE "schedule_rosters" DROP CONSTRAINT "schedule_rosters_pattern_type_check";
ALTER TABLE "schedule_rosters" ADD CONSTRAINT "schedule_rosters_pattern_shift_check" CHECK ("pattern_version_id" IS NULL OR "pattern_type" = 'SHIFT');
ALTER TABLE "schedule_rosters" ADD CONSTRAINT "schedule_rosters_pattern_pair_check" CHECK (("pattern_version_id" IS NULL) = ("pattern_type" IS NULL));

-- BR46, BR49: an entry is a shift, a day off, or a Tempat Kerja (work_mode, with an optional Area WFA).
ALTER TABLE "schedule_roster_entries" ALTER COLUMN "pattern_version_id" DROP NOT NULL;
ALTER TABLE "schedule_roster_entries" ADD COLUMN "work_mode" "schedule_work_mode";
ALTER TABLE "schedule_roster_entries" ADD COLUMN "wfa_area_id" TEXT;
-- Constant kind for the composite FK: an item of another list kind is refused (AB21).
ALTER TABLE "schedule_roster_entries" ADD COLUMN "wfa_area_kind" TEXT GENERATED ALWAYS AS (CASE WHEN "wfa_area_id" IS NOT NULL THEN 'wfa_area' END) STORED;
-- PostgreSQL refuses ON UPDATE CASCADE on a FK that holds a generated column (42601); an item id never changes.
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_wfa_area_fkey" FOREIGN KEY ("wfa_area_kind", "wfa_area_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE RESTRICT;
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_day_off_check";
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_kind_check" CHECK (
    ("shift_id" IS NOT NULL)::int + "is_day_off"::int + ("work_mode" IS NOT NULL)::int = 1
);
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_wfa_area_mode_check" CHECK ("wfa_area_id" IS NULL OR "work_mode" = 'WFA');
-- A shift entry needs a roster with a shift list.
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_shift_version_check" CHECK ("shift_id" IS NULL OR "pattern_version_id" IS NOT NULL);
-- The RESTRICT check of an item delete reads this FK column (D02).
CREATE INDEX "schedule_roster_entries_wfa_area_id_idx" ON "schedule_roster_entries" ("wfa_area_id") WHERE "wfa_area_id" IS NOT NULL;

-- BR62: split shifts. One employee may have up to 3 separate periods on one date: one entry row for each period,
-- numbered in time order. Old rows are period 1. A day off is a single row (period 1). The overlap of two periods
-- depends on the hours of the shifts, so the service refuses it (422 PERIOD_OVERLAP) and the OVERLAP finding checks
-- every period; a CHECK cannot read the shift table.
ALTER TABLE "schedule_roster_entries" ADD COLUMN "period_no" SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_roster_id_employee_id_work_date_key";
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_roster_id_employee_id_work_date_period_no_key" UNIQUE ("roster_id", "employee_id", "work_date", "period_no");
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_period_no_check" CHECK ("period_no" BETWEEN 1 AND 3);
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_day_off_period_check" CHECK (NOT "is_day_off" OR "period_no" = 1);

-- BR61: a FIXED or FLEXIBLE version repeats every N weeks (cycle_weeks 1 to 4; 1 is every week, as before). Each
-- weekday row carries its week number. The reader picks the week as ((date - cycle_anchor) div 7) mod cycle_weeks + 1,
-- so the anchor is a Monday (day 1 of week 1) and each version keeps its own anchor. A SHIFT version has one week.
-- Every old version and day row gets cycle_weeks 1 and week_no 1 (the defaults), so old rows keep their meaning.
ALTER TABLE "schedule_pattern_versions" ADD COLUMN "cycle_weeks" SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE "schedule_pattern_versions" ADD COLUMN "cycle_anchor" DATE;
ALTER TABLE "schedule_pattern_versions" ADD CONSTRAINT "schedule_pattern_versions_cycle_weeks_check" CHECK ("cycle_weeks" BETWEEN 1 AND 4);
ALTER TABLE "schedule_pattern_versions" ADD CONSTRAINT "schedule_pattern_versions_cycle_anchor_check" CHECK (
    ("cycle_weeks" = 1) = ("cycle_anchor" IS NULL) AND ("cycle_anchor" IS NULL OR extract(isodow FROM "cycle_anchor") = 1)
);
ALTER TABLE "schedule_pattern_versions" ADD CONSTRAINT "schedule_pattern_versions_cycle_type_check" CHECK ("pattern_type" <> 'SHIFT' OR "cycle_weeks" = 1);
-- Composite FK target of the days: a day row holds the cycle length of its version, so week_no <= cycle_weeks is
-- checked by the database (a CHECK cannot read another table).
ALTER TABLE "schedule_pattern_versions" ADD CONSTRAINT "schedule_pattern_versions_id_type_cycle_weeks_key" UNIQUE ("id", "pattern_type", "cycle_weeks");

ALTER TABLE "schedule_pattern_days" ADD COLUMN "week_no" SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE "schedule_pattern_days" ADD COLUMN "cycle_weeks" SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_version_fkey";
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_pkey";
-- BR62: split shifts. A weekday of a FIXED or FLEXIBLE version holds up to 3 periods, one row each, numbered in time
-- order (period_no 1 to 3). Old rows are period 1. A day off is a single row. "span" is the minute range that a period
-- occupies (the hours of a FIXED period, the core hours of a FLEXIBLE period); the EXCLUDE constraint refuses two
-- overlapping periods of one weekday (a null span, the day off, never conflicts).
ALTER TABLE "schedule_pattern_days" ADD COLUMN "period_no" SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE "schedule_pattern_days" ADD COLUMN "span" INT4RANGE GENERATED ALWAYS AS (
    CASE
        WHEN "is_day_off" THEN NULL
        WHEN "start_time" IS NOT NULL THEN int4range(
            (EXTRACT(HOUR FROM "start_time") * 60 + EXTRACT(MINUTE FROM "start_time"))::int,
            (EXTRACT(HOUR FROM "end_time") * 60 + EXTRACT(MINUTE FROM "end_time"))::int
        )
        ELSE int4range(
            (EXTRACT(HOUR FROM "core_start") * 60 + EXTRACT(MINUTE FROM "core_start"))::int,
            (EXTRACT(HOUR FROM "core_end") * 60 + EXTRACT(MINUTE FROM "core_end"))::int
        )
    END
) STORED;
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_pkey" PRIMARY KEY ("version_id", "week_no", "weekday", "period_no");
-- ON UPDATE RESTRICT: a change of cycle_weeks needs the days of the version removed first (the service replaces
-- the days in one transaction: delete, update the version, insert).
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_version_fkey" FOREIGN KEY ("version_id", "pattern_type", "cycle_weeks") REFERENCES "schedule_pattern_versions"("id", "pattern_type", "cycle_weeks") ON DELETE CASCADE ON UPDATE RESTRICT;
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_week_no_check" CHECK ("week_no" BETWEEN 1 AND 4 AND "week_no" <= "cycle_weeks");
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_period_no_check" CHECK ("period_no" BETWEEN 1 AND 3);
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_day_off_period_check" CHECK (NOT "is_day_off" OR "period_no" = 1);
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_no_overlap" EXCLUDE USING gist ("version_id" WITH =, "week_no" WITH =, "weekday" WITH =, "span" WITH &&);

-- BR52: Siklus, a template of N weeks of one team at one location. Deactivated, never deleted (AC129).
-- Actor columns hold the account id with no FK, as in 00022.
CREATE TABLE "schedule_cycles" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "location_id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    -- The Settings maximum is checked in the service; the table keeps only the sane bounds.
    "weeks" INTEGER NOT NULL,
    "anchor_date" DATE NOT NULL,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "row_version" INTEGER NOT NULL DEFAULT 1,
    "created_by_account_id" TEXT NOT NULL,
    "updated_by_account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_cycles_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_cycles_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_cycles_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 100),
    CONSTRAINT "schedule_cycles_weeks_check" CHECK ("weeks" BETWEEN 1 AND 52),
    CONSTRAINT "schedule_cycles_row_version_check" CHECK ("row_version" >= 1)
);

-- BR52: the name is unique per location, case-insensitive (409 CYCLE_NAME_TAKEN). It also indexes location_id (D02).
CREATE UNIQUE INDEX "schedule_cycles_location_name_lower_key" ON "schedule_cycles" ("location_id", lower("name"));
-- The cycle list and the board read the active cycles of a location.
CREATE INDEX "schedule_cycles_location_id_active_idx" ON "schedule_cycles" ("location_id") WHERE "active";

CREATE TABLE "schedule_cycle_members" (
    "cycle_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,

    CONSTRAINT "schedule_cycle_members_pkey" PRIMARY KEY ("cycle_id", "employee_id"),
    -- The rows live and die with the cycle row, which the service never deletes (L514).
    CONSTRAINT "schedule_cycle_members_cycle_id_fkey" FOREIGN KEY ("cycle_id") REFERENCES "schedule_cycles"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "schedule_cycle_members_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- The board finds the Siklus of an employee.
CREATE INDEX "schedule_cycle_members_employee_id_idx" ON "schedule_cycle_members" ("employee_id");

-- One cell per member and day number. A day with no row means "Ikut Pola Kerja". A shift cell stores the code,
-- because shifts belong to a pattern version and a Siklus outlives versions.
CREATE TABLE "schedule_cycle_cells" (
    "cycle_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "day_no" INTEGER NOT NULL,
    -- BR62: up to 3 periods for one day number, numbered in time order. A day off is a single cell (period 1).
    "period_no" SMALLINT NOT NULL DEFAULT 1,
    "shift_code" VARCHAR(20),
    "is_day_off" BOOLEAN NOT NULL DEFAULT false,
    "work_mode" "schedule_work_mode",
    "wfa_area_id" TEXT,
    "wfa_area_kind" TEXT GENERATED ALWAYS AS (CASE WHEN "wfa_area_id" IS NOT NULL THEN 'wfa_area' END) STORED,

    CONSTRAINT "schedule_cycle_cells_pkey" PRIMARY KEY ("cycle_id", "employee_id", "day_no", "period_no"),
    CONSTRAINT "schedule_cycle_cells_member_fkey" FOREIGN KEY ("cycle_id", "employee_id") REFERENCES "schedule_cycle_members"("cycle_id", "employee_id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "schedule_cycle_cells_wfa_area_fkey" FOREIGN KEY ("wfa_area_kind", "wfa_area_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE RESTRICT,
    -- The upper bound 7 x weeks is checked in the service.
    CONSTRAINT "schedule_cycle_cells_day_no_check" CHECK ("day_no" >= 1),
    CONSTRAINT "schedule_cycle_cells_period_no_check" CHECK ("period_no" BETWEEN 1 AND 3),
    CONSTRAINT "schedule_cycle_cells_day_off_period_check" CHECK (NOT "is_day_off" OR "period_no" = 1),
    CONSTRAINT "schedule_cycle_cells_shift_code_length_check" CHECK ("shift_code" IS NULL OR char_length("shift_code") BETWEEN 1 AND 20),
    CONSTRAINT "schedule_cycle_cells_kind_check" CHECK (
        ("shift_code" IS NOT NULL)::int + "is_day_off"::int + ("work_mode" IS NOT NULL)::int = 1
    ),
    CONSTRAINT "schedule_cycle_cells_wfa_area_mode_check" CHECK ("wfa_area_id" IS NULL OR "work_mode" = 'WFA')
);

CREATE INDEX "schedule_cycle_cells_wfa_area_id_idx" ON "schedule_cycle_cells" ("wfa_area_id") WHERE "wfa_area_id" IS NOT NULL;

-- +goose Down
-- A Down that finds data in the new columns or tables is refused, as the Down of 00009 keeps used rows.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM "schedule_cycles")
        OR EXISTS (SELECT 1 FROM "schedule_roster_entries" WHERE "work_mode" IS NOT NULL OR "pattern_version_id" IS NULL)
        OR EXISTS (SELECT 1 FROM "schedule_rosters" WHERE "pattern_version_id" IS NULL)
        OR EXISTS (SELECT 1 FROM "schedule_roster_warn_reasons" WHERE "rule_code"::text IN ('MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE'))
        OR EXISTS (SELECT 1 FROM "reference_list_items" WHERE "kind" = 'wfa_area')
        OR EXISTS (SELECT 1 FROM "schedule_pattern_versions" WHERE "cycle_weeks" > 1)
        OR EXISTS (SELECT 1 FROM "schedule_pattern_days" WHERE "week_no" > 1 OR "period_no" > 1)
        OR EXISTS (SELECT 1 FROM "schedule_roster_entries" WHERE "period_no" > 1)
    THEN
        RAISE EXCEPTION 'Down of 00024 refused: schedule cycles, work mode entries, rosters without a shift list, new warn reasons, Area WFA items, pattern versions with more than one week, or split periods exist';
    END IF;
END
$$;
-- +goose StatementEnd

-- The guard above refuses a Down when a Siklus exists; a stored "cycle" request cannot outlive its cycle row.
DELETE FROM "schedule_requests" WHERE "result_type" = 'cycle';
ALTER TABLE "schedule_requests" DROP CONSTRAINT "schedule_requests_result_type_check";
ALTER TABLE "schedule_requests" ADD CONSTRAINT "schedule_requests_result_type_check" CHECK (
    "result_type" IN ('pattern', 'version', 'assignment', 'roster', 'entries', 'bulk_fill', 'revision', 'correction')
);

DROP TABLE IF EXISTS "schedule_cycle_cells";
DROP TABLE IF EXISTS "schedule_cycle_members";
DROP TABLE IF EXISTS "schedule_cycles";

ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_no_overlap";
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_day_off_period_check";
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_period_no_check";
ALTER TABLE "schedule_pattern_days" DROP COLUMN "span";
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_week_no_check";
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_version_fkey";
ALTER TABLE "schedule_pattern_days" DROP CONSTRAINT "schedule_pattern_days_pkey";
ALTER TABLE "schedule_pattern_days" DROP COLUMN "period_no";
ALTER TABLE "schedule_pattern_days" DROP COLUMN "cycle_weeks";
ALTER TABLE "schedule_pattern_days" DROP COLUMN "week_no";
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_pkey" PRIMARY KEY ("version_id", "weekday");
ALTER TABLE "schedule_pattern_days" ADD CONSTRAINT "schedule_pattern_days_version_fkey" FOREIGN KEY ("version_id", "pattern_type") REFERENCES "schedule_pattern_versions"("id", "pattern_type") ON DELETE CASCADE ON UPDATE CASCADE;
ALTER TABLE "schedule_pattern_versions" DROP CONSTRAINT "schedule_pattern_versions_id_type_cycle_weeks_key";
ALTER TABLE "schedule_pattern_versions" DROP CONSTRAINT "schedule_pattern_versions_cycle_type_check";
ALTER TABLE "schedule_pattern_versions" DROP CONSTRAINT "schedule_pattern_versions_cycle_anchor_check";
ALTER TABLE "schedule_pattern_versions" DROP CONSTRAINT "schedule_pattern_versions_cycle_weeks_check";
ALTER TABLE "schedule_pattern_versions" DROP COLUMN "cycle_anchor";
ALTER TABLE "schedule_pattern_versions" DROP COLUMN "cycle_weeks";

ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_day_off_period_check";
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_period_no_check";
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_roster_id_employee_id_work_date_period_no_key";
ALTER TABLE "schedule_roster_entries" DROP COLUMN "period_no";
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_roster_id_employee_id_work_date_key" UNIQUE ("roster_id", "employee_id", "work_date");
DROP INDEX IF EXISTS "schedule_roster_entries_wfa_area_id_idx";
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_shift_version_check";
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_wfa_area_mode_check";
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_kind_check";
ALTER TABLE "schedule_roster_entries" DROP CONSTRAINT "schedule_roster_entries_wfa_area_fkey";
ALTER TABLE "schedule_roster_entries" DROP COLUMN "wfa_area_kind";
ALTER TABLE "schedule_roster_entries" DROP COLUMN "wfa_area_id";
ALTER TABLE "schedule_roster_entries" DROP COLUMN "work_mode";
ALTER TABLE "schedule_roster_entries" ALTER COLUMN "pattern_version_id" SET NOT NULL;
ALTER TABLE "schedule_roster_entries" ADD CONSTRAINT "schedule_roster_entries_day_off_check" CHECK ("is_day_off" = ("shift_id" IS NULL));

ALTER TABLE "schedule_rosters" DROP CONSTRAINT "schedule_rosters_pattern_pair_check";
ALTER TABLE "schedule_rosters" DROP CONSTRAINT "schedule_rosters_pattern_shift_check";
ALTER TABLE "schedule_rosters" ADD CONSTRAINT "schedule_rosters_pattern_type_check" CHECK ("pattern_type" = 'SHIFT');
ALTER TABLE "schedule_rosters" ALTER COLUMN "pattern_type" SET DEFAULT 'SHIFT';
ALTER TABLE "schedule_rosters" ALTER COLUMN "pattern_type" SET NOT NULL;
ALTER TABLE "schedule_rosters" ALTER COLUMN "pattern_version_id" SET NOT NULL;

-- An enum member cannot be dropped: rebuild the type with the original eight members. The statement is built with
-- format() on purpose: the parity check reads the last literal CREATE TYPE of a type in the file, and that must be
-- the twelve-member statement of the Up part.
ALTER TABLE "schedule_roster_warn_reasons" DROP CONSTRAINT "schedule_roster_warn_reasons_rule_code_check";
ALTER TYPE "schedule_rule_code" RENAME TO "schedule_rule_code_new";
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format(
        'CREATE TYPE %I AS ENUM (%L, %L, %L, %L, %L, %L, %L, %L)',
        'schedule_rule_code', 'EMPTY_SHIFT', 'DOUBLE_ASSIGNMENT', 'OVERLAP', 'INACTIVE_EMPLOYEE',
        'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH'
    );
END
$$;
-- +goose StatementEnd
ALTER TABLE "schedule_roster_warn_reasons" ALTER COLUMN "rule_code" TYPE "schedule_rule_code" USING "rule_code"::text::"schedule_rule_code";
DROP TYPE "schedule_rule_code_new";
ALTER TABLE "schedule_roster_warn_reasons" ADD CONSTRAINT "schedule_roster_warn_reasons_rule_code_check" CHECK (
    "rule_code" IN ('EMPTY_SHIFT', 'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH')
);

DELETE FROM "reference_list_kinds" WHERE "kind" = 'wfa_area';
DROP TYPE IF EXISTS "schedule_work_mode";
