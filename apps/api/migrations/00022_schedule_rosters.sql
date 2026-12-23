-- +goose Up
-- Schedule module, part 3 (docs/modules/schedule/data.md; docs/plans/2026-12-22-schedule.md T6, N2).
-- Creates: the enums schedule_roster_status, schedule_revision_kind, schedule_rule_code and the tables
-- schedule_rosters, schedule_roster_entries, schedule_roster_warn_reasons. It alters and drops no existing
-- object and seeds no row. Ids are TEXT with a UUID default; "updated_at" has no default.
-- Delete strategy: never. No roster, revision, entry, or reason row is deleted once it is used (data.md).
-- The service replaces the entries of a DRAFT roster with one statement per set inside db.InTx.

-- Same members as the spec enums ScheduleRosterStatus, ScheduleRevisionKind, ScheduleRuleCode (parity).
CREATE TYPE "schedule_roster_status" AS ENUM ('DRAFT', 'SUBMITTED', 'APPROVED', 'LOCKED');
CREATE TYPE "schedule_revision_kind" AS ENUM ('NORMAL', 'CORRECTION');
CREATE TYPE "schedule_rule_code" AS ENUM (
    'EMPTY_SHIFT', 'DOUBLE_ASSIGNMENT', 'OVERLAP', 'INACTIVE_EMPLOYEE',
    'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH'
);

-- BR11, BR13, BR16, BR33: one roster revision of a location and a period. A chain is (location_id, period_start).
-- The company of a roster is the company of its location (read by join, not stored).
-- Actor columns hold the account id with no FK, as in 00007: the account may be deleted later.
CREATE TABLE "schedule_rosters" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "location_id" TEXT NOT NULL,
    "period_start" DATE NOT NULL,
    -- The period length is a Settings value (BR11), so the end is stored: an older roster keeps its length (AC31).
    "period_end" DATE NOT NULL,
    "revision_no" INTEGER NOT NULL DEFAULT 1,
    "revision_kind" "schedule_revision_kind" NOT NULL DEFAULT 'NORMAL',
    "status" "schedule_roster_status" NOT NULL DEFAULT 'DRAFT',
    -- The revision this one copies (BR16, BR18). Null only for revision 1.
    "previous_revision_id" TEXT,
    -- True only for the LOCKED revision that readers use (BR33).
    "is_current" BOOLEAN NOT NULL DEFAULT false,
    -- The SHIFT version that holds the shift list of this roster. The constant column makes the FK check the type.
    "pattern_version_id" TEXT NOT NULL,
    "pattern_type" "schedule_pattern_type" NOT NULL DEFAULT 'SHIFT',
    -- BR18: the reason of a CORRECTION revision. Null for a NORMAL revision.
    "correction_reason" VARCHAR(500),
    -- The last reason of a return (SUBMITTED to DRAFT). Shown on the board; the activity log holds the history.
    "return_reason" VARCHAR(500),
    -- BR15: the Settings version ids read at submit, kept for later audit.
    "settings_used" JSONB,
    -- D12: optimistic guard of the entry save and the transitions.
    "row_version" INTEGER NOT NULL DEFAULT 1,
    "created_by_account_id" TEXT NOT NULL,
    "updated_by_account_id" TEXT NOT NULL,
    "submitted_at" TIMESTAMPTZ(3),
    "submitted_by_account_id" TEXT,
    "approved_at" TIMESTAMPTZ(3),
    "approved_by_account_id" TEXT,
    "locked_at" TIMESTAMPTZ(3),
    "locked_by_account_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_rosters_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_rosters_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_rosters_previous_revision_id_fkey" FOREIGN KEY ("previous_revision_id") REFERENCES "schedule_rosters"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The shift list comes from a SHIFT version (data.md).
    CONSTRAINT "schedule_rosters_pattern_version_fkey" FOREIGN KEY ("pattern_version_id", "pattern_type") REFERENCES "schedule_pattern_versions"("id", "pattern_type") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_rosters_pattern_type_check" CHECK ("pattern_type" = 'SHIFT'),
    -- BR33: a revision of the chain has its own number.
    CONSTRAINT "schedule_rosters_location_id_period_start_revision_no_key" UNIQUE ("location_id", "period_start", "revision_no"),
    -- Composite FK target of the entries: an entry holds the version of its roster, so its shift is in that version.
    CONSTRAINT "schedule_rosters_id_pattern_version_id_key" UNIQUE ("id", "pattern_version_id"),
    CONSTRAINT "schedule_rosters_period_check" CHECK ("period_end" >= "period_start"),
    CONSTRAINT "schedule_rosters_revision_no_check" CHECK ("revision_no" >= 1),
    CONSTRAINT "schedule_rosters_row_version_check" CHECK ("row_version" >= 1),
    -- Revision 1 has no source; every later revision has one.
    CONSTRAINT "schedule_rosters_previous_revision_check" CHECK (("revision_no" = 1) = ("previous_revision_id" IS NULL)),
    -- BR18: a CORRECTION is a later revision, is LOCKED at once, and holds a reason; a NORMAL revision holds none.
    CONSTRAINT "schedule_rosters_correction_check" CHECK (
        ("revision_kind" = 'CORRECTION' AND "revision_no" >= 2 AND "status" = 'LOCKED' AND "correction_reason" IS NOT NULL)
        OR ("revision_kind" = 'NORMAL' AND "correction_reason" IS NULL)
    ),
    CONSTRAINT "schedule_rosters_correction_reason_length_check" CHECK ("correction_reason" IS NULL OR char_length("correction_reason") BETWEEN 1 AND 500),
    CONSTRAINT "schedule_rosters_return_reason_length_check" CHECK ("return_reason" IS NULL OR char_length("return_reason") BETWEEN 1 AND 500),
    -- BR33: only a LOCKED revision is current.
    CONSTRAINT "schedule_rosters_current_locked_check" CHECK (NOT "is_current" OR "status" = 'LOCKED'),
    CONSTRAINT "schedule_rosters_settings_used_check" CHECK ("settings_used" IS NULL OR jsonb_typeof("settings_used") = 'object')
);

-- BR11, BR33: one open revision (DRAFT, SUBMITTED, or APPROVED) per chain.
CREATE UNIQUE INDEX "schedule_rosters_one_open_revision_key" ON "schedule_rosters" ("location_id", "period_start")
    WHERE "status" IN ('DRAFT', 'SUBMITTED', 'APPROVED');
-- BR33: one current LOCKED revision per chain. The service flips the old row first, then the new row.
CREATE UNIQUE INDEX "schedule_rosters_one_current_key" ON "schedule_rosters" ("location_id", "period_start")
    WHERE "is_current";
-- The list: filters by location, status, and period, newest period first. The unique key above covers location_id.
CREATE INDEX "schedule_rosters_period_start_idx" ON "schedule_rosters" ("period_start" DESC, "location_id");
CREATE INDEX "schedule_rosters_status_idx" ON "schedule_rosters" ("status", "period_start" DESC);
CREATE INDEX "schedule_rosters_pattern_version_id_idx" ON "schedule_rosters" ("pattern_version_id");
CREATE INDEX "schedule_rosters_previous_revision_id_idx" ON "schedule_rosters" ("previous_revision_id") WHERE "previous_revision_id" IS NOT NULL;

-- BR12, BR37: one employee on one date: a shift or an explicit day off. A cell "Ikut pola" has no row.
CREATE TABLE "schedule_roster_entries" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "roster_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    -- Null for a day off. Times are read through the shift, never copied here.
    "shift_id" TEXT,
    -- The version of the roster; the two composite FKs below tie the roster and the shift to it.
    "pattern_version_id" TEXT NOT NULL,
    "is_day_off" BOOLEAN NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_roster_entries_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_roster_entries_roster_fkey" FOREIGN KEY ("roster_id", "pattern_version_id") REFERENCES "schedule_rosters"("id", "pattern_version_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_roster_entries_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- BR38: a used shift is never removed. A null shift_id skips this check (MATCH SIMPLE).
    CONSTRAINT "schedule_roster_entries_shift_fkey" FOREIGN KEY ("shift_id", "pattern_version_id") REFERENCES "schedule_shifts"("id", "version_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- BR12, AC63: two rows of one employee and date in one roster are refused (23505).
    CONSTRAINT "schedule_roster_entries_roster_id_employee_id_work_date_key" UNIQUE ("roster_id", "employee_id", "work_date"),
    CONSTRAINT "schedule_roster_entries_day_off_check" CHECK ("is_day_off" = ("shift_id" IS NULL))
);

-- The reader and the cross-roster checks read one employee on one date (BR5, BR12).
CREATE INDEX "schedule_roster_entries_employee_date_idx" ON "schedule_roster_entries" ("employee_id", "work_date");
-- The "shift is used" check and the RESTRICT check of a shift delete (BR38).
CREATE INDEX "schedule_roster_entries_shift_id_idx" ON "schedule_roster_entries" ("shift_id") WHERE "shift_id" IS NOT NULL;
CREATE INDEX "schedule_roster_entries_pattern_version_id_idx" ON "schedule_roster_entries" ("pattern_version_id");

-- BR15: the reason text of each fired WARN rule at submit. Only the five WARN rules can hold a reason (BR14).
CREATE TABLE "schedule_roster_warn_reasons" (
    "roster_id" TEXT NOT NULL,
    "rule_code" "schedule_rule_code" NOT NULL,
    "reason" VARCHAR(500) NOT NULL,
    "created_by_account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "schedule_roster_warn_reasons_pkey" PRIMARY KEY ("roster_id", "rule_code"),
    CONSTRAINT "schedule_roster_warn_reasons_roster_id_fkey" FOREIGN KEY ("roster_id") REFERENCES "schedule_rosters"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_roster_warn_reasons_rule_code_check" CHECK (
        "rule_code" IN ('EMPTY_SHIFT', 'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH')
    ),
    CONSTRAINT "schedule_roster_warn_reasons_reason_length_check" CHECK (char_length("reason") BETWEEN 1 AND 500)
);

-- +goose Down
DROP TABLE IF EXISTS "schedule_roster_warn_reasons";
DROP TABLE IF EXISTS "schedule_roster_entries";
DROP TABLE IF EXISTS "schedule_rosters";
DROP TYPE IF EXISTS "schedule_rule_code";
DROP TYPE IF EXISTS "schedule_revision_kind";
DROP TYPE IF EXISTS "schedule_roster_status";
