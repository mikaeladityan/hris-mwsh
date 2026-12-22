-- +goose Up
-- Calendar module (docs/modules/calendar/data.md; docs/plans/2026-12-22-calendar-privacy.md T5, N1).
-- Creates: 11 enum types and the tables calendars, calendar_source_runs, calendar_source_run_years,
-- calendar_source_days, calendar_changes, calendar_entries, calendar_entry_scopes,
-- calendar_location_assignments, calendar_change_items, calendar_change_steps, calendar_requests.
-- The only change to an existing object is one additive UNIQUE constraint on "locations" (data.md, table
-- calendar_location_assignments: the composite foreign key needs it). It drops nothing and seeds no row
-- (the list kind day_type and its items come in 00017, L072).
-- Conventions of 00003 and 00007: ids are TEXT with a UUID default, times are TIMESTAMPTZ(3), "updated_at"
-- has no database default on a table that an update changes, and every constraint and index is named (D13).
-- Actor account ids (maker, decider, creator) carry no FK: the record outlives the account (as 00007).
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- Enum values equal the spec enums of the contract task (D06, parity).
CREATE TYPE "calendar_effect" AS ENUM ('OFF', 'WORK', 'HALF');
CREATE TYPE "calendar_entry_status" AS ENUM ('LIVE', 'CANCELLED');
CREATE TYPE "calendar_entry_origin" AS ENUM ('SOURCE', 'MANUAL');
CREATE TYPE "calendar_change_status" AS ENUM ('PENDING', 'APPROVED', 'REJECTED', 'EXPIRED', 'CANCELLED', 'SUPERSEDED');
CREATE TYPE "calendar_change_origin" AS ENUM ('MANUAL', 'SYNC');
CREATE TYPE "calendar_change_action" AS ENUM ('ADD', 'MOVE', 'REMOVE', 'CHANGE');
CREATE TYPE "calendar_step_status" AS ENUM ('WAITING', 'APPROVED', 'REJECTED', 'SKIPPED', 'EXPIRED');
CREATE TYPE "calendar_source_trigger" AS ENUM ('SCHEDULE', 'MANUAL', 'UPLOAD');
CREATE TYPE "calendar_source_kind" AS ENUM ('API', 'CSV');
CREATE TYPE "calendar_run_status" AS ENUM ('QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'SKIPPED');
CREATE TYPE "calendar_source_day_kind" AS ENUM ('NATIONAL_HOLIDAY', 'COLLECTIVE_LEAVE');

-- The composite foreign key of calendar_location_assignments points here. "id" is already the primary key,
-- so the constraint adds no restriction on any row; it only gives the key (id, company_id) to reference.
ALTER TABLE "locations" ADD CONSTRAINT "locations_id_company_id_key" UNIQUE ("id", "company_id");

-- BR1, BR19, BR32. Delete strategy: none; "active" is the soft flag (D11).
CREATE TABLE "calendars" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "company_id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "is_default" BOOLEAN NOT NULL DEFAULT false,
    "follows_source" BOOLEAN NOT NULL DEFAULT false,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendars_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "calendars_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- Composite foreign keys of calendar_location_assignments (same company) point here.
    CONSTRAINT "calendars_id_company_id_key" UNIQUE ("id", "company_id"),
    CONSTRAINT "calendars_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 100),
    CONSTRAINT "calendars_name_not_blank_check" CHECK ("name" ~ '[^[:space:]]')
);

-- BR1: the name is unique per company, case-insensitive. The index starts with the FK column (D02).
CREATE UNIQUE INDEX "calendars_company_id_name_lower_key" ON "calendars" ("company_id", lower("name"));
-- BR19: one default calendar per company.
CREATE UNIQUE INDEX "calendars_company_default_key" ON "calendars" ("company_id") WHERE "is_default";
-- The list query filters by company and active.
CREATE INDEX "calendars_company_id_active_idx" ON "calendars" ("company_id", "active");

-- BR33: one row per sync run (worker or CSV upload). Delete strategy: none; the screen reads the last 20 rows.
CREATE TABLE "calendar_source_runs" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "trigger" "calendar_source_trigger" NOT NULL,
    "kind" "calendar_source_kind" NOT NULL,
    "status" "calendar_run_status" NOT NULL,
    -- Null for the schedule trigger. No FK: the actor may be deleted later.
    "started_by" TEXT,
    "started_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "finished_at" TIMESTAMPTZ(3),
    "error_code" VARCHAR(50),
    "rows_fetched" INTEGER NOT NULL DEFAULT 0,
    "requests_created" INTEGER NOT NULL DEFAULT 0,
    "skipped_overrides" INTEGER NOT NULL DEFAULT 0,
    "skipped_past" INTEGER NOT NULL DEFAULT 0,
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendar_source_runs_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "calendar_source_runs_counts_check" CHECK (
        "rows_fetched" >= 0 AND "requests_created" >= 0 AND "skipped_overrides" >= 0 AND "skipped_past" >= 0
    ),
    CONSTRAINT "calendar_source_runs_finished_check" CHECK (("status" IN ('SUCCEEDED', 'FAILED', 'SKIPPED')) = ("finished_at" IS NOT NULL)),
    CONSTRAINT "calendar_source_runs_error_code_check" CHECK (("status" = 'FAILED') = ("error_code" IS NOT NULL))
);

-- BR33: at most one run is QUEUED or RUNNING.
CREATE UNIQUE INDEX "calendar_source_runs_one_active_key" ON "calendar_source_runs" ((true)) WHERE "status" IN ('QUEUED', 'RUNNING');
-- The run list reads the newest rows.
CREATE INDEX "calendar_source_runs_started_at_idx" ON "calendar_source_runs" ("started_at" DESC);

-- BR37: the years that a SUCCEEDED run covers, also a year with no holiday. The service writes the rows in the
-- transaction that sets SUCCEEDED, so a run that is not SUCCEEDED has none.
CREATE TABLE "calendar_source_run_years" (
    "run_id" TEXT NOT NULL,
    "year" SMALLINT NOT NULL,

    CONSTRAINT "calendar_source_run_years_pkey" PRIMARY KEY ("run_id", "year"),
    CONSTRAINT "calendar_source_run_years_run_id_fkey" FOREIGN KEY ("run_id") REFERENCES "calendar_source_runs"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_source_run_years_year_check" CHECK ("year" BETWEEN 2000 AND 2100)
);

-- The reader asks "the latest SUCCEEDED run that covers this year".
CREATE INDEX "calendar_source_run_years_year_idx" ON "calendar_source_run_years" ("year", "run_id");

-- BR24, BR30: the snapshot rows. The service stores at most 100 rows per year and run (BR30) before the insert.
-- Delete strategy: none.
CREATE TABLE "calendar_source_days" (
    "run_id" TEXT NOT NULL,
    "source_date" DATE NOT NULL,
    "day_kind" "calendar_source_day_kind" NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "fetched_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendar_source_days_pkey" PRIMARY KEY ("run_id", "source_date"),
    CONSTRAINT "calendar_source_days_run_id_fkey" FOREIGN KEY ("run_id") REFERENCES "calendar_source_runs"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_source_days_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 200)
);

-- BR4, BR6, BR9, BR25, BR34, BR36, BR39: a change request. Delete strategy: none (D11).
CREATE TABLE "calendar_changes" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "calendar_id" TEXT NOT NULL,
    "status" "calendar_change_status" NOT NULL DEFAULT 'PENDING',
    "origin" "calendar_change_origin" NOT NULL,
    "source_run_id" TEXT,
    -- Null for the origin SYNC (BR36). No FK: the maker may be deleted later.
    "maker_account_id" TEXT,
    "reason" VARCHAR(500) NOT NULL,
    -- BR9: the workflow version is frozen at submit; a used version is never removed.
    "workflow_version_id" TEXT NOT NULL,
    "submitted_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "decided_at" TIMESTAMPTZ(3),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendar_changes_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "calendar_changes_calendar_id_fkey" FOREIGN KEY ("calendar_id") REFERENCES "calendars"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_changes_source_run_id_fkey" FOREIGN KEY ("source_run_id") REFERENCES "calendar_source_runs"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_changes_workflow_version_id_fkey" FOREIGN KEY ("workflow_version_id") REFERENCES "workflow_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_changes_reason_length_check" CHECK (char_length("reason") BETWEEN 1 AND 500),
    CONSTRAINT "calendar_changes_maker_origin_check" CHECK (("origin" = 'MANUAL') = ("maker_account_id" IS NOT NULL)),
    CONSTRAINT "calendar_changes_source_run_origin_check" CHECK (("origin" = 'SYNC') = ("source_run_id" IS NOT NULL)),
    -- SUPERSEDED and EXPIRED set decided_at with no decider on the request (BR34, BR39).
    CONSTRAINT "calendar_changes_decided_at_check" CHECK (("status" = 'PENDING') = ("decided_at" IS NULL))
);

-- BR34: at most one pending SYNC request per calendar.
CREATE UNIQUE INDEX "calendar_changes_one_pending_sync_key" ON "calendar_changes" ("calendar_id") WHERE "status" = 'PENDING' AND "origin" = 'SYNC';
CREATE INDEX "calendar_changes_status_calendar_id_idx" ON "calendar_changes" ("status", "calendar_id");
CREATE INDEX "calendar_changes_calendar_id_idx" ON "calendar_changes" ("calendar_id");
CREATE INDEX "calendar_changes_maker_account_id_idx" ON "calendar_changes" ("maker_account_id");
CREATE INDEX "calendar_changes_source_run_id_idx" ON "calendar_changes" ("source_run_id") WHERE "source_run_id" IS NOT NULL;
CREATE INDEX "calendar_changes_workflow_version_id_idx" ON "calendar_changes" ("workflow_version_id");

-- BR4, BR10, BR26, BR28, BR35: an entry. A removal sets CANCELLED; the row stays as history (D11).
CREATE TABLE "calendar_entries" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "calendar_id" TEXT NOT NULL,
    "entry_date" DATE NOT NULL,
    "effect" "calendar_effect" NOT NULL,
    "work_from" TIME,
    "work_until" TIME,
    -- Constant column that makes the composite FK check the list kind (as locations in 00003).
    "day_type_kind" VARCHAR(50) NOT NULL DEFAULT 'day_type',
    "day_type_id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "status" "calendar_entry_status" NOT NULL DEFAULT 'LIVE',
    "origin" "calendar_entry_origin" NOT NULL,
    -- BR26: copies of the source value, kept beside the effective value. Not a foreign key: the value must
    -- survive a later change of the source.
    "source_date" DATE,
    "source_name" VARCHAR(200),
    "source_day_kind" "calendar_source_day_kind",
    "moved_from_entry_id" TEXT,
    "replaces_entry_id" TEXT,
    "created_by_change_id" TEXT NOT NULL,
    "cancelled_by_change_id" TEXT,
    "cancelled_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendar_entries_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "calendar_entries_calendar_id_fkey" FOREIGN KEY ("calendar_id") REFERENCES "calendars"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_entries_day_type_fkey" FOREIGN KEY ("day_type_kind", "day_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_entries_moved_from_entry_id_fkey" FOREIGN KEY ("moved_from_entry_id") REFERENCES "calendar_entries"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_entries_replaces_entry_id_fkey" FOREIGN KEY ("replaces_entry_id") REFERENCES "calendar_entries"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_entries_created_by_change_id_fkey" FOREIGN KEY ("created_by_change_id") REFERENCES "calendar_changes"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_entries_cancelled_by_change_id_fkey" FOREIGN KEY ("cancelled_by_change_id") REFERENCES "calendar_changes"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The composite foreign key of calendar_entry_scopes keeps its copies of calendar and date equal.
    CONSTRAINT "calendar_entries_scope_key" UNIQUE ("id", "calendar_id", "entry_date"),
    CONSTRAINT "calendar_entries_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 100),
    CONSTRAINT "calendar_entries_day_type_kind_check" CHECK ("day_type_kind" = 'day_type'),
    -- BR28: HALF has work_from or work_until or both; OFF and WORK have none.
    CONSTRAINT "calendar_entries_half_times_check" CHECK (
        ("effect" = 'HALF' AND ("work_from" IS NOT NULL OR "work_until" IS NOT NULL))
        OR ("effect" <> 'HALF' AND "work_from" IS NULL AND "work_until" IS NULL)
    ),
    CONSTRAINT "calendar_entries_times_order_check" CHECK ("work_from" IS NULL OR "work_until" IS NULL OR "work_from" < "work_until"),
    CONSTRAINT "calendar_entries_cancelled_at_check" CHECK (("status" = 'CANCELLED') = ("cancelled_at" IS NOT NULL)),
    CONSTRAINT "calendar_entries_source_origin_check" CHECK ("origin" <> 'SOURCE' OR "source_date" IS NOT NULL)
);

-- The day list and the reader read one calendar by date range.
CREATE INDEX "calendar_entries_calendar_id_entry_date_idx" ON "calendar_entries" ("calendar_id", "entry_date");
CREATE INDEX "calendar_entries_day_type_idx" ON "calendar_entries" ("day_type_kind", "day_type_id");
CREATE INDEX "calendar_entries_created_by_change_id_idx" ON "calendar_entries" ("created_by_change_id");
CREATE INDEX "calendar_entries_cancelled_by_change_id_idx" ON "calendar_entries" ("cancelled_by_change_id") WHERE "cancelled_by_change_id" IS NOT NULL;
CREATE INDEX "calendar_entries_moved_from_entry_id_idx" ON "calendar_entries" ("moved_from_entry_id") WHERE "moved_from_entry_id" IS NOT NULL;
CREATE INDEX "calendar_entries_replaces_entry_id_idx" ON "calendar_entries" ("replaces_entry_id") WHERE "replaces_entry_id" IS NOT NULL;

-- BR10: one row per employee type of an entry; an entry with no type has one row with scope_key '*'.
-- "calendar_id", "entry_date", and "live" repeat the entry on purpose, so one partial unique index can express BR8
-- and BR10 (data.md, Normalization). A cancel updates the entry and these rows in one transaction.
-- scope_key holds an employee type id (a list item id, TEXT) or '*'. No FK: '*' has no item.
CREATE TABLE "calendar_entry_scopes" (
    "entry_id" TEXT NOT NULL,
    "calendar_id" TEXT NOT NULL,
    "entry_date" DATE NOT NULL,
    "scope_key" VARCHAR(64) NOT NULL,
    "live" BOOLEAN NOT NULL,

    CONSTRAINT "calendar_entry_scopes_pkey" PRIMARY KEY ("entry_id", "scope_key"),
    CONSTRAINT "calendar_entry_scopes_entry_fkey" FOREIGN KEY ("entry_id", "calendar_id", "entry_date") REFERENCES "calendar_entries"("id", "calendar_id", "entry_date") ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT "calendar_entry_scopes_scope_key_length_check" CHECK (char_length("scope_key") BETWEEN 1 AND 64)
);

-- BR10: the same scope twice on one date of one calendar is refused. The overlap of '*' with a specific type is
-- checked again by the service under the calendar lock (data.md).
CREATE UNIQUE INDEX "calendar_entry_scopes_live_key" ON "calendar_entry_scopes" ("calendar_id", "entry_date", "scope_key") WHERE "live";

-- BR11, BR19, BR20, BR21: the calendar of a location for a period. Delete strategy: none; closing sets the period end.
CREATE TABLE "calendar_location_assignments" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "location_id" TEXT NOT NULL,
    "calendar_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,
    -- Half-open [start, end): the end is the first day that the link no longer applies; it may be unbounded.
    "period" DATERANGE NOT NULL,
    -- No FK: the actor may be deleted later.
    "created_by" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendar_location_assignments_pkey" PRIMARY KEY ("id"),
    -- BR19: the location and the calendar belong to the same company.
    CONSTRAINT "calendar_location_assignments_location_fkey" FOREIGN KEY ("location_id", "company_id") REFERENCES "locations"("id", "company_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_location_assignments_calendar_fkey" FOREIGN KEY ("calendar_id", "company_id") REFERENCES "calendars"("id", "company_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_location_assignments_period_check" CHECK (NOT isempty("period") AND lower("period") IS NOT NULL),
    -- BR21: no two assignments of one location overlap.
    CONSTRAINT "calendar_location_assignments_no_overlap" EXCLUDE USING gist ("location_id" WITH =, "period" WITH &&)
);

CREATE INDEX "calendar_location_assignments_calendar_idx" ON "calendar_location_assignments" ("calendar_id", "company_id");

-- BR4, BR26, BR38: the items of a request. A removal of a request is never allowed while an item exists (RESTRICT).
CREATE TABLE "calendar_change_items" (
    "change_id" TEXT NOT NULL,
    "seq" SMALLINT NOT NULL,
    "action" "calendar_change_action" NOT NULL,
    "entry_id" TEXT,
    -- The date of an ADD, or the new date of a MOVE (api.md: item field entry_date).
    "entry_date" DATE,
    "effect" "calendar_effect",
    "work_from" TIME,
    "work_until" TIME,
    "day_type_kind" VARCHAR(50) NOT NULL DEFAULT 'day_type',
    "day_type_id" TEXT,
    "name" VARCHAR(100),
    -- Snapshot of what the maker asked: employee type ids (list item ids). No FK, as the item is a record of the request.
    "employee_type_ids" TEXT[] NOT NULL DEFAULT '{}',

    CONSTRAINT "calendar_change_items_pkey" PRIMARY KEY ("change_id", "seq"),
    CONSTRAINT "calendar_change_items_change_id_fkey" FOREIGN KEY ("change_id") REFERENCES "calendar_changes"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_change_items_entry_id_fkey" FOREIGN KEY ("entry_id") REFERENCES "calendar_entries"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- day_type_id may be null (MOVE, REMOVE, some CHANGE). MATCH SIMPLE skips the key then; the action check below
    -- decides when it must be set.
    CONSTRAINT "calendar_change_items_day_type_fkey" FOREIGN KEY ("day_type_kind", "day_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_change_items_seq_check" CHECK ("seq" BETWEEN 1 AND 100),
    CONSTRAINT "calendar_change_items_day_type_kind_check" CHECK ("day_type_kind" = 'day_type'),
    CONSTRAINT "calendar_change_items_name_length_check" CHECK ("name" IS NULL OR char_length("name") BETWEEN 1 AND 100),
    -- BR38: required and forbidden fields per action.
    CONSTRAINT "calendar_change_items_action_shape_check" CHECK (
        CASE "action"
            WHEN 'ADD' THEN "entry_id" IS NULL AND "entry_date" IS NOT NULL AND "effect" IS NOT NULL
                AND "day_type_id" IS NOT NULL AND "name" IS NOT NULL
            WHEN 'MOVE' THEN "entry_id" IS NOT NULL AND "entry_date" IS NOT NULL AND "effect" IS NULL
                AND "work_from" IS NULL AND "work_until" IS NULL AND "day_type_id" IS NULL AND "name" IS NULL
                AND cardinality("employee_type_ids") = 0
            WHEN 'CHANGE' THEN "entry_id" IS NOT NULL AND "entry_date" IS NULL
                AND ("effect" IS NOT NULL OR "day_type_id" IS NOT NULL OR "name" IS NOT NULL OR cardinality("employee_type_ids") > 0)
            WHEN 'REMOVE' THEN "entry_id" IS NOT NULL AND "entry_date" IS NULL AND "effect" IS NULL
                AND "work_from" IS NULL AND "work_until" IS NULL AND "day_type_id" IS NULL AND "name" IS NULL
                AND cardinality("employee_type_ids") = 0
        END
    ),
    -- BR28: the time checks of calendar_entries repeat here. A null effect (MOVE, REMOVE, a CHANGE without effect) has no time.
    CONSTRAINT "calendar_change_items_half_times_check" CHECK (
        ("effect" = 'HALF' AND ("work_from" IS NOT NULL OR "work_until" IS NOT NULL))
        OR (("effect" IS NULL OR "effect" <> 'HALF') AND "work_from" IS NULL AND "work_until" IS NULL)
    ),
    CONSTRAINT "calendar_change_items_times_order_check" CHECK ("work_from" IS NULL OR "work_until" IS NULL OR "work_from" < "work_until")
);

CREATE INDEX "calendar_change_items_entry_id_idx" ON "calendar_change_items" ("entry_id") WHERE "entry_id" IS NOT NULL;
CREATE INDEX "calendar_change_items_day_type_idx" ON "calendar_change_items" ("day_type_kind", "day_type_id") WHERE "day_type_id" IS NOT NULL;

-- BR6, BR7, BR11, BR18, BR39: the steps copied at submit. Delete strategy: none.
CREATE TABLE "calendar_change_steps" (
    "change_id" TEXT NOT NULL,
    "step_order" SMALLINT NOT NULL,
    "approver_permission" VARCHAR(100) NOT NULL,
    "escalation_permission" VARCHAR(100),
    "time_limit_hours" INTEGER,
    "status" "calendar_step_status" NOT NULL,
    "due_at" TIMESTAMPTZ(3),
    -- Copy of the request maker for the check below (BR7, data.md). Null for the origin SYNC.
    "maker_account_id" TEXT,
    "decided_by" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "reason" VARCHAR(500),
    "escalated_at" TIMESTAMPTZ(3),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "calendar_change_steps_pkey" PRIMARY KEY ("change_id", "step_order"),
    CONSTRAINT "calendar_change_steps_change_id_fkey" FOREIGN KEY ("change_id") REFERENCES "calendar_changes"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "calendar_change_steps_step_order_check" CHECK ("step_order" > 0),
    CONSTRAINT "calendar_change_steps_time_limit_check" CHECK ("time_limit_hours" IS NULL OR "time_limit_hours" > 0),
    CONSTRAINT "calendar_change_steps_reason_length_check" CHECK ("reason" IS NULL OR char_length("reason") <= 500),
    -- BR7: the maker never decides. The test skips a null decider (a waiting step) and a null maker (a SYNC request);
    -- "IS DISTINCT FROM" would refuse a waiting step of a SYNC request (null against null).
    CONSTRAINT "calendar_change_steps_maker_not_decider_check" CHECK ("decided_by" IS NULL OR "maker_account_id" IS NULL OR "decided_by" <> "maker_account_id"),
    -- EXPIRED and SKIPPED end a step with no decider (BR34, BR39).
    CONSTRAINT "calendar_change_steps_decided_by_check" CHECK (("status" IN ('APPROVED', 'REJECTED')) = ("decided_by" IS NOT NULL))
);

-- S11, BR19 of the design (idempotency of a submit): the pair (account, key) is the scope, as settings_requests.
CREATE TABLE "calendar_requests" (
    "account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "change_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "calendar_requests_pkey" PRIMARY KEY ("account_id", "idempotency_key"),
    CONSTRAINT "calendar_requests_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "calendar_requests_change_id_fkey" FOREIGN KEY ("change_id") REFERENCES "calendar_changes"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "calendar_requests_change_id_idx" ON "calendar_requests" ("change_id");

-- +goose Down
DROP TABLE IF EXISTS "calendar_requests";
DROP TABLE IF EXISTS "calendar_change_steps";
DROP TABLE IF EXISTS "calendar_change_items";
DROP TABLE IF EXISTS "calendar_location_assignments";
DROP TABLE IF EXISTS "calendar_entry_scopes";
DROP TABLE IF EXISTS "calendar_entries";
DROP TABLE IF EXISTS "calendar_changes";
DROP TABLE IF EXISTS "calendar_source_days";
DROP TABLE IF EXISTS "calendar_source_run_years";
DROP TABLE IF EXISTS "calendar_source_runs";
DROP TABLE IF EXISTS "calendars";
ALTER TABLE "locations" DROP CONSTRAINT IF EXISTS "locations_id_company_id_key";
DROP TYPE IF EXISTS "calendar_source_day_kind";
DROP TYPE IF EXISTS "calendar_run_status";
DROP TYPE IF EXISTS "calendar_source_kind";
DROP TYPE IF EXISTS "calendar_source_trigger";
DROP TYPE IF EXISTS "calendar_step_status";
DROP TYPE IF EXISTS "calendar_change_action";
DROP TYPE IF EXISTS "calendar_change_origin";
DROP TYPE IF EXISTS "calendar_change_status";
DROP TYPE IF EXISTS "calendar_entry_origin";
DROP TYPE IF EXISTS "calendar_entry_status";
DROP TYPE IF EXISTS "calendar_effect";
-- btree_gist stays: 00003 owns it.
