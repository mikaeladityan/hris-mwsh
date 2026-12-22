-- +goose Up
-- Schedule module, part 1 (docs/modules/schedule/data.md; docs/plans/2026-12-22-schedule.md T6, N2).
-- Creates: the enum schedule_pattern_type and the tables schedule_patterns, schedule_pattern_versions,
-- schedule_pattern_days, schedule_shifts. It alters and drops no existing object and seeds no row (BR20).
-- "updated_at" keeps no database default, as in 00001 and 00003. Ids are TEXT with a UUID default.
-- Times are TIMESTAMPTZ(3). Work times are local times (TIME, no zone, BR1). The extension btree_gist
-- comes from 00003; IF NOT EXISTS keeps this file standalone. pg_trgm comes from 00001.
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- Same members as the spec enum SchedulePatternType (parity).
CREATE TYPE "schedule_pattern_type" AS ENUM ('FIXED', 'FLEXIBLE', 'SHIFT');

-- BR1: one work pattern of one company. Delete strategy: never; a pattern is deactivated (data.md).
CREATE TABLE "schedule_patterns" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "company_id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "pattern_type" "schedule_pattern_type" NOT NULL,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_patterns_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_patterns_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The composite FK of the versions points here: the type of a version cannot drift from its pattern.
    CONSTRAINT "schedule_patterns_id_pattern_type_key" UNIQUE ("id", "pattern_type"),
    -- The composite FK of the assignments points here: an assignment holds the company of its pattern.
    CONSTRAINT "schedule_patterns_id_company_id_key" UNIQUE ("id", "company_id"),
    CONSTRAINT "schedule_patterns_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 100)
);

-- BR1: the name is unique per company, case-insensitive (409 PATTERN_NAME_TAKEN). It also indexes company_id (D02).
CREATE UNIQUE INDEX "schedule_patterns_company_name_lower_key" ON "schedule_patterns" ("company_id", lower("name"));
-- List filters (pattern_type, active) inside a company, and the substring search on the name.
CREATE INDEX "schedule_patterns_company_type_active_idx" ON "schedule_patterns" ("company_id", "pattern_type", "active");
CREATE INDEX "schedule_patterns_name_trgm_idx" ON "schedule_patterns" USING gin ("name" gin_trgm_ops);

-- BR2: one version of a pattern with a half-open [from, to) period. The type is a snapshot held by the composite FK.
-- A version is never deleted. An unbegun version is edited in place by a full replace of its days or shifts in one
-- transaction; "begun" depends on location time zones, so the service refuses a begun version (VERSION_BEGUN).
CREATE TABLE "schedule_pattern_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "pattern_id" TEXT NOT NULL,
    "pattern_type" "schedule_pattern_type" NOT NULL,
    "version_no" INTEGER NOT NULL,
    "period" DATERANGE NOT NULL,
    -- BR9: optional hours of a substitute workday (FIXED and FLEXIBLE only): both set or both null.
    "substitute_start" TIME,
    "substitute_end" TIME,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancel_reason" VARCHAR(500),
    "cancelled_by_account_id" TEXT,
    -- D12: optimistic guard of the in-place edit.
    "row_version" INTEGER NOT NULL DEFAULT 1,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_pattern_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_pattern_versions_pattern_fkey" FOREIGN KEY ("pattern_id", "pattern_type") REFERENCES "schedule_patterns"("id", "pattern_type") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- Composite FK targets of the days, the shifts, and the rosters.
    CONSTRAINT "schedule_pattern_versions_id_pattern_type_key" UNIQUE ("id", "pattern_type"),
    CONSTRAINT "schedule_pattern_versions_pattern_id_version_no_key" UNIQUE ("pattern_id", "version_no"),
    CONSTRAINT "schedule_pattern_versions_version_no_check" CHECK ("version_no" >= 1),
    CONSTRAINT "schedule_pattern_versions_row_version_check" CHECK ("row_version" >= 1),
    -- The period is never empty and is always [from, to): a start date is required, the end may be open.
    CONSTRAINT "schedule_pattern_versions_period_check" CHECK (
        NOT isempty("period") AND NOT lower_inf("period") AND lower_inc("period") AND NOT upper_inc("period")
    ),
    CONSTRAINT "schedule_pattern_versions_substitute_pair_check" CHECK (("substitute_start" IS NULL) = ("substitute_end" IS NULL)),
    -- A SHIFT pattern holds no per-weekday hours, so it has no substitute hours (BR1, BR9).
    CONSTRAINT "schedule_pattern_versions_substitute_type_check" CHECK ("pattern_type" <> 'SHIFT' OR "substitute_start" IS NULL),
    CONSTRAINT "schedule_pattern_versions_cancel_pair_check" CHECK (("cancelled_at" IS NULL) = ("cancel_reason" IS NULL)),
    CONSTRAINT "schedule_pattern_versions_cancel_reason_length_check" CHECK ("cancel_reason" IS NULL OR char_length("cancel_reason") BETWEEN 1 AND 500),
    -- BR2: no two live versions of one pattern overlap. This is also the index of the reader lookup by date.
    CONSTRAINT "schedule_pattern_versions_no_overlap" EXCLUDE USING gist ("pattern_id" WITH =, "period" WITH &&) WHERE ("cancelled_at" IS NULL)
);

-- BR1: the weekday rows of a FIXED or FLEXIBLE version. The version type decides which columns are required.
-- Delete strategy: a per-item configuration row, so it cascades to its version (L514); a version is never deleted.
CREATE TABLE "schedule_pattern_days" (
    "version_id" TEXT NOT NULL,
    "pattern_type" "schedule_pattern_type" NOT NULL,
    -- 1 = Monday to 7 = Sunday (ISO).
    "weekday" SMALLINT NOT NULL,
    "is_day_off" BOOLEAN NOT NULL,
    -- FIXED working day: start and end.
    "start_time" TIME,
    "end_time" TIME,
    -- FLEXIBLE working day: start range, core hours, minimum work duration.
    "earliest_start" TIME,
    "latest_start" TIME,
    "core_start" TIME,
    "core_end" TIME,
    "min_work_minutes" INTEGER,
    "break_minutes" INTEGER NOT NULL DEFAULT 0,
    "break_paid" BOOLEAN NOT NULL DEFAULT false,

    CONSTRAINT "schedule_pattern_days_pkey" PRIMARY KEY ("version_id", "weekday"),
    CONSTRAINT "schedule_pattern_days_version_fkey" FOREIGN KEY ("version_id", "pattern_type") REFERENCES "schedule_pattern_versions"("id", "pattern_type") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "schedule_pattern_days_type_check" CHECK ("pattern_type" IN ('FIXED', 'FLEXIBLE')),
    CONSTRAINT "schedule_pattern_days_weekday_check" CHECK ("weekday" BETWEEN 1 AND 7),
    CONSTRAINT "schedule_pattern_days_break_check" CHECK ("break_minutes" BETWEEN 0 AND 1440),
    -- Day off XOR times: a day off holds no time, no minimum, and no break (BR1).
    CONSTRAINT "schedule_pattern_days_day_off_check" CHECK (
        NOT "is_day_off" OR (
            "start_time" IS NULL AND "end_time" IS NULL AND "earliest_start" IS NULL AND "latest_start" IS NULL
            AND "core_start" IS NULL AND "core_end" IS NULL AND "min_work_minutes" IS NULL
            AND "break_minutes" = 0 AND NOT "break_paid"
        )
    ),
    -- FIXED working day: start and end, end after start; no flexible column.
    CONSTRAINT "schedule_pattern_days_fixed_check" CHECK (
        "is_day_off" OR "pattern_type" <> 'FIXED' OR (
            "start_time" IS NOT NULL AND "end_time" IS NOT NULL AND "end_time" > "start_time"
            AND "earliest_start" IS NULL AND "latest_start" IS NULL AND "core_start" IS NULL
            AND "core_end" IS NULL AND "min_work_minutes" IS NULL
        )
    ),
    -- FLEXIBLE working day: the window columns; the latest start is not before the earliest (AC2); no fixed column.
    CONSTRAINT "schedule_pattern_days_flexible_check" CHECK (
        "is_day_off" OR "pattern_type" <> 'FLEXIBLE' OR (
            "earliest_start" IS NOT NULL AND "latest_start" IS NOT NULL AND "latest_start" >= "earliest_start"
            AND "core_start" IS NOT NULL AND "core_end" IS NOT NULL AND "core_end" > "core_start"
            AND "min_work_minutes" IS NOT NULL AND "min_work_minutes" BETWEEN 1 AND 1440
            AND "start_time" IS NULL AND "end_time" IS NULL
        )
    )
);

-- BR1: the shifts of a SHIFT version. Shift hours are not versioned (BR38): a used shift never changes.
CREATE TABLE "schedule_shifts" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "version_id" TEXT NOT NULL,
    "pattern_type" "schedule_pattern_type" NOT NULL DEFAULT 'SHIFT',
    "code" VARCHAR(20) NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "start_time" TIME NOT NULL,
    "end_time" TIME NOT NULL,
    "ends_next_day" BOOLEAN NOT NULL DEFAULT false,
    "break_minutes" INTEGER NOT NULL DEFAULT 0,
    "break_paid" BOOLEAN NOT NULL DEFAULT false,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "schedule_shifts_pkey" PRIMARY KEY ("id"),
    -- Cascade: a per-item configuration row of its version (L514). The entries FK (RESTRICT, 00022) still protects a used shift.
    CONSTRAINT "schedule_shifts_version_fkey" FOREIGN KEY ("version_id", "pattern_type") REFERENCES "schedule_pattern_versions"("id", "pattern_type") ON DELETE CASCADE ON UPDATE CASCADE,
    -- Composite FK target of the roster entries: the shift belongs to the version of the roster.
    CONSTRAINT "schedule_shifts_id_version_id_key" UNIQUE ("id", "version_id"),
    CONSTRAINT "schedule_shifts_version_id_code_key" UNIQUE ("version_id", "code"),
    CONSTRAINT "schedule_shifts_type_check" CHECK ("pattern_type" = 'SHIFT'),
    CONSTRAINT "schedule_shifts_code_length_check" CHECK (char_length("code") BETWEEN 1 AND 20),
    CONSTRAINT "schedule_shifts_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 100),
    -- BR1, AC3: a shift ends after it starts, or it ends the next day and then ends before it starts.
    CONSTRAINT "schedule_shifts_times_check" CHECK (
        ("ends_next_day" AND "end_time" < "start_time") OR (NOT "ends_next_day" AND "end_time" > "start_time")
    ),
    CONSTRAINT "schedule_shifts_break_check" CHECK ("break_minutes" BETWEEN 0 AND 1440)
);

-- +goose Down
DROP TABLE IF EXISTS "schedule_shifts";
DROP TABLE IF EXISTS "schedule_pattern_days";
DROP TABLE IF EXISTS "schedule_pattern_versions";
DROP TABLE IF EXISTS "schedule_patterns";
DROP TYPE IF EXISTS "schedule_pattern_type";
-- btree_gist and pg_trgm stay: 00003 and 00001 own them.
