-- +goose Up
-- Settings module (docs/modules/settings/data.md; ADR 0035 company access; ADR 0036 platform placement).
-- Creates: companies, account_companies, reference lists, locations, the parameter catalog and its
-- versions, workflows, templates, pending changes, change history, request idempotency, and the
-- one-row settings_revision counter. It also replaces the role key "system:settings:manage" (Q27).
-- It drops nothing from 00001 or 00002.
-- "updated_at" keeps no database default, as in 00001: a query sets it.
-- Ids are TEXT with a UUID default, as in the existing tables. Times are TIMESTAMPTZ(3).
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- Enums (values equal the spec enums in packages/contract/openapi/components/settings.yaml).
CREATE TYPE "settings_scope_level" AS ENUM ('global', 'company', 'location', 'division', 'position', 'employee_type', 'employee');
CREATE TYPE "settings_value_type" AS ENUM ('integer', 'decimal', 'boolean', 'text', 'enum', 'object');
CREATE TYPE "settings_target_type" AS ENUM ('parameter', 'workflow', 'template');
CREATE TYPE "settings_change_action" AS ENUM ('create', 'correct', 'cancel');
CREATE TYPE "settings_change_status" AS ENUM ('pending', 'approved', 'rejected', 'expired');
CREATE TYPE "settings_step_status" AS ENUM ('waiting', 'approved', 'rejected', 'skipped');
CREATE TYPE "template_kind" AS ENUM ('notification');

-- Master data: companies (ADR 0035), account access list, reference lists, locations.
CREATE TABLE "companies" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "code" VARCHAR(20) NOT NULL,
    "legal_name" VARCHAR(200) NOT NULL,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" VARCHAR(100),

    CONSTRAINT "companies_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "companies_code_key" UNIQUE ("code"),
    CONSTRAINT "companies_code_format_check" CHECK ("code" ~ '^[A-Z0-9_-]{1,20}$'),
    CONSTRAINT "companies_legal_name_length_check" CHECK (char_length("legal_name") BETWEEN 1 AND 200)
);

CREATE INDEX "companies_legal_name_trgm_idx" ON "companies" USING GIN ("legal_name" gin_trgm_ops);

CREATE TABLE "account_companies" (
    "account_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "account_companies_pkey" PRIMARY KEY ("account_id", "company_id"),
    CONSTRAINT "account_companies_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "account_companies_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "account_companies_company_id_idx" ON "account_companies" ("company_id");

CREATE TABLE "reference_list_kinds" (
    "kind" VARCHAR(50) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "reference_list_kinds_pkey" PRIMARY KEY ("kind"),
    CONSTRAINT "reference_list_kinds_kind_format_check" CHECK ("kind" ~ '^[a-z][a-z0-9_]{1,49}$')
);

CREATE TABLE "reference_list_items" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "kind" VARCHAR(50) NOT NULL,
    "code" VARCHAR(20) NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "sort_order" INTEGER NOT NULL DEFAULT 0,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" VARCHAR(100),

    CONSTRAINT "reference_list_items_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "reference_list_items_kind_fkey" FOREIGN KEY ("kind") REFERENCES "reference_list_kinds"("kind") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "reference_list_items_kind_code_key" UNIQUE ("kind", "code"),
    -- The composite FKs of locations and settings_parameter_versions point here.
    CONSTRAINT "reference_list_items_kind_id_key" UNIQUE ("kind", "id"),
    CONSTRAINT "reference_list_items_code_format_check" CHECK ("code" ~ '^[A-Z0-9_-]{1,20}$'),
    CONSTRAINT "reference_list_items_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 200),
    CONSTRAINT "reference_list_items_sort_order_check" CHECK ("sort_order" BETWEEN 0 AND 9999)
);

CREATE INDEX "reference_list_items_kind_active_sort_order_idx" ON "reference_list_items" ("kind", "active", "sort_order");

CREATE TABLE "locations" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "company_id" TEXT NOT NULL,
    "code" VARCHAR(20) NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    -- Constant column that makes the composite FK check the list kind (BR29).
    "location_type_kind" VARCHAR(50) NOT NULL DEFAULT 'location_type',
    "location_type_id" TEXT NOT NULL,
    "time_zone" VARCHAR(64) NOT NULL,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" VARCHAR(100),

    CONSTRAINT "locations_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "locations_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "locations_location_type_fkey" FOREIGN KEY ("location_type_kind", "location_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "locations_company_id_code_key" UNIQUE ("company_id", "code"),
    CONSTRAINT "locations_code_format_check" CHECK ("code" ~ '^[A-Z0-9_-]{1,20}$'),
    CONSTRAINT "locations_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 200),
    CONSTRAINT "locations_location_type_kind_check" CHECK ("location_type_kind" = 'location_type'),
    CONSTRAINT "locations_time_zone_format_check" CHECK ("time_zone" ~ '^[A-Za-z_]+(/[A-Za-z0-9_+-]+)+$')
);

CREATE INDEX "locations_company_id_active_idx" ON "locations" ("company_id", "active");
CREATE INDEX "locations_location_type_idx" ON "locations" ("location_type_kind", "location_type_id");

-- Parameter catalog. Written only by the catalog sync (ADR 0036, BR2).
CREATE TABLE "settings_parameters" (
    "key" VARCHAR(100) NOT NULL,
    "owner_module" VARCHAR(50) NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "description" TEXT,
    "value_type" "settings_value_type" NOT NULL,
    "unit" VARCHAR(50),
    "value_schema" JSONB NOT NULL,
    "limits" JSONB NOT NULL DEFAULT '{}'::jsonb,
    "sensitive" BOOLEAN NOT NULL DEFAULT false,
    "scope_levels" "settings_scope_level"[] NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "settings_parameters_pkey" PRIMARY KEY ("key"),
    CONSTRAINT "settings_parameters_key_format_check" CHECK ("key" ~ '^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$'),
    CONSTRAINT "settings_parameters_scope_levels_check" CHECK (cardinality("scope_levels") >= 1)
);

-- Versions of a value at one scope (BR8, BR10-BR12). "employee_id" arrives with the Employee record
-- module; until then the scope CHECK refuses scope_level = 'employee'.
CREATE TABLE "settings_parameter_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "parameter_key" VARCHAR(100) NOT NULL,
    "scope_level" "settings_scope_level" NOT NULL,
    "company_id" TEXT,
    "location_id" TEXT,
    "division_id" TEXT,
    "position_id" TEXT,
    -- Constant column that makes the composite FK check the list kind. MATCH SIMPLE skips the FK
    -- while "employee_type_id" is null.
    "employee_type_kind" VARCHAR(50) NOT NULL DEFAULT 'employee_type',
    "employee_type_id" TEXT,
    "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            ELSE 'global'
        END
    ) STORED,
    "value" JSONB NOT NULL,
    "effective_from" DATE NOT NULL,
    "effective_to" DATE,
    "cancelled_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "settings_parameter_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "settings_parameter_versions_parameter_key_fkey" FOREIGN KEY ("parameter_key") REFERENCES "settings_parameters"("key") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_parameter_versions_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_parameter_versions_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_parameter_versions_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_parameter_versions_position_id_fkey" FOREIGN KEY ("position_id") REFERENCES "positions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_parameter_versions_employee_type_fkey" FOREIGN KEY ("employee_type_kind", "employee_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_parameter_versions_employee_type_kind_check" CHECK ("employee_type_kind" = 'employee_type'),
    -- Exactly the column of the level is set; a global version sets none. 'employee' is refused.
    CONSTRAINT "settings_parameter_versions_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
    ),
    CONSTRAINT "settings_parameter_versions_dates_check" CHECK ("effective_to" IS NULL OR "effective_to" > "effective_from"),
    -- BR8: no two live versions of one key overlap at one scope. A cancelled version never applies.
    CONSTRAINT "settings_parameter_versions_no_overlap" EXCLUDE USING gist (
        "parameter_key" WITH =,
        "scope_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

CREATE INDEX "settings_parameter_versions_key_scope_from_idx" ON "settings_parameter_versions" ("parameter_key", "scope_key", "effective_from");
CREATE INDEX "settings_parameter_versions_company_id_idx" ON "settings_parameter_versions" ("company_id") WHERE "company_id" IS NOT NULL;
CREATE INDEX "settings_parameter_versions_location_id_idx" ON "settings_parameter_versions" ("location_id") WHERE "location_id" IS NOT NULL;
CREATE INDEX "settings_parameter_versions_division_id_idx" ON "settings_parameter_versions" ("division_id") WHERE "division_id" IS NOT NULL;
CREATE INDEX "settings_parameter_versions_position_id_idx" ON "settings_parameter_versions" ("position_id") WHERE "position_id" IS NOT NULL;
CREATE INDEX "settings_parameter_versions_employee_type_id_idx" ON "settings_parameter_versions" ("employee_type_id") WHERE "employee_type_id" IS NOT NULL;

-- Workflows (BR21, BR22). The catalog sync seeds the processes and their first version.
CREATE TABLE "workflow_processes" (
    "key" VARCHAR(100) NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "approver_permissions" TEXT[] NOT NULL,
    "conditions" TEXT[] NOT NULL DEFAULT '{}',
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "workflow_processes_pkey" PRIMARY KEY ("key"),
    CONSTRAINT "workflow_processes_key_format_check" CHECK ("key" ~ '^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$')
);

-- A version applies to one company, or to all companies when "company_id" is null (D8).
CREATE TABLE "workflow_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "process_key" VARCHAR(100) NOT NULL,
    "company_id" TEXT,
    "company_key" TEXT GENERATED ALWAYS AS (coalesce("company_id", '*')) STORED,
    "effective_from" DATE NOT NULL,
    "effective_to" DATE,
    "cancelled_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "workflow_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "workflow_versions_process_key_fkey" FOREIGN KEY ("process_key") REFERENCES "workflow_processes"("key") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "workflow_versions_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "workflow_versions_dates_check" CHECK ("effective_to" IS NULL OR "effective_to" > "effective_from"),
    CONSTRAINT "workflow_versions_no_overlap" EXCLUDE USING gist (
        "process_key" WITH =,
        "company_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

CREATE INDEX "workflow_versions_process_company_from_idx" ON "workflow_versions" ("process_key", "company_key", "effective_from");
CREATE INDEX "workflow_versions_company_id_idx" ON "workflow_versions" ("company_id") WHERE "company_id" IS NOT NULL;

-- A step row belongs to its version only: it goes with the version (L514).
CREATE TABLE "workflow_steps" (
    "version_id" TEXT NOT NULL,
    "step_order" INTEGER NOT NULL,
    "approver_permission" VARCHAR(100) NOT NULL,
    "escalation_permission" VARCHAR(100) NOT NULL,
    "condition" VARCHAR(100),
    "time_limit_hours" INTEGER NOT NULL,

    CONSTRAINT "workflow_steps_pkey" PRIMARY KEY ("version_id", "step_order"),
    CONSTRAINT "workflow_steps_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "workflow_versions"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "workflow_steps_step_order_check" CHECK ("step_order" BETWEEN 1 AND 10),
    CONSTRAINT "workflow_steps_time_limit_hours_check" CHECK ("time_limit_hours" BETWEEN 1 AND 720)
);

-- Templates (BR24). The catalog sync seeds the keys and their first version.
CREATE TABLE "templates" (
    "key" VARCHAR(100) NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "kind" "template_kind" NOT NULL,
    "allowed_placeholders" TEXT[] NOT NULL DEFAULT '{}',
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "templates_pkey" PRIMARY KEY ("key"),
    CONSTRAINT "templates_key_format_check" CHECK ("key" ~ '^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$')
);

CREATE TABLE "template_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "template_key" VARCHAR(100) NOT NULL,
    "title" VARCHAR(200) NOT NULL,
    "body" TEXT NOT NULL,
    "effective_from" DATE NOT NULL,
    "effective_to" DATE,
    "cancelled_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "template_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "template_versions_template_key_fkey" FOREIGN KEY ("template_key") REFERENCES "templates"("key") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "template_versions_title_length_check" CHECK (char_length("title") BETWEEN 1 AND 200),
    CONSTRAINT "template_versions_body_length_check" CHECK (char_length("body") BETWEEN 1 AND 2000),
    CONSTRAINT "template_versions_dates_check" CHECK ("effective_to" IS NULL OR "effective_to" > "effective_from"),
    CONSTRAINT "template_versions_no_overlap" EXCLUDE USING gist (
        "template_key" WITH =,
        daterange("effective_from", "effective_to", '[)') WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

CREATE INDEX "template_versions_template_key_from_idx" ON "template_versions" ("template_key", "effective_from");

-- Pending changes and their outcome (BR14-BR18). A change never goes away (BR19).
-- The scope columns follow settings_parameter_versions. A workflow change sets "company_id" for one
-- company, or no column (scope_level 'global') for all companies. A template change is 'global'.
-- "target_version_id" names the version that a correct or cancel changes (no FK: the table depends on
-- "target_type").
CREATE TABLE "settings_changes" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "target_type" "settings_target_type" NOT NULL,
    "target_key" VARCHAR(100) NOT NULL,
    "target_version_id" TEXT,
    "action" "settings_change_action" NOT NULL,
    "status" "settings_change_status" NOT NULL DEFAULT 'pending',
    "scope_level" "settings_scope_level" NOT NULL,
    "company_id" TEXT,
    "location_id" TEXT,
    "division_id" TEXT,
    "position_id" TEXT,
    "employee_type_kind" VARCHAR(50) NOT NULL DEFAULT 'employee_type',
    "employee_type_id" TEXT,
    "scope_key" TEXT GENERATED ALWAYS AS (
        CASE
            WHEN "company_id" IS NOT NULL THEN 'company:' || "company_id"
            WHEN "location_id" IS NOT NULL THEN 'location:' || "location_id"
            WHEN "division_id" IS NOT NULL THEN 'division:' || "division_id"
            WHEN "position_id" IS NOT NULL THEN 'position:' || "position_id"
            WHEN "employee_type_id" IS NOT NULL THEN 'employee_type:' || "employee_type_id"
            ELSE 'global'
        END
    ) STORED,
    "effective_from" DATE NOT NULL,
    "workflow_version_id" TEXT NOT NULL,
    "current_step" INTEGER NOT NULL DEFAULT 1,
    "payload" JSONB NOT NULL,
    "impact" JSONB NOT NULL,
    "reason" VARCHAR(500) NOT NULL,
    "maker_id" TEXT NOT NULL,
    "submitted_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "decided_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "settings_changes_pkey" PRIMARY KEY ("id"),
    -- The composite FK of settings_change_steps points here (BR15 on the step row).
    CONSTRAINT "settings_changes_id_maker_id_key" UNIQUE ("id", "maker_id"),
    CONSTRAINT "settings_changes_workflow_version_id_fkey" FOREIGN KEY ("workflow_version_id") REFERENCES "workflow_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_maker_id_fkey" FOREIGN KEY ("maker_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_position_id_fkey" FOREIGN KEY ("position_id") REFERENCES "positions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_employee_type_fkey" FOREIGN KEY ("employee_type_kind", "employee_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_changes_employee_type_kind_check" CHECK ("employee_type_kind" = 'employee_type'),
    CONSTRAINT "settings_changes_scope_check" CHECK (
        ("scope_level" = 'global' AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 0)
        OR ("scope_level" = 'company' AND "company_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'location' AND "location_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'division' AND "division_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'position' AND "position_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
        OR ("scope_level" = 'employee_type' AND "employee_type_id" IS NOT NULL AND num_nonnulls("company_id", "location_id", "division_id", "position_id", "employee_type_id") = 1)
    ),
    CONSTRAINT "settings_changes_decided_check" CHECK (("status" = 'pending') = ("decided_at" IS NULL)),
    CONSTRAINT "settings_changes_reason_length_check" CHECK (char_length("reason") BETWEEN 1 AND 500),
    CONSTRAINT "settings_changes_current_step_check" CHECK ("current_step" BETWEEN 1 AND 10)
);

-- One pending change per target and scope (a second submit gets 409).
CREATE UNIQUE INDEX "settings_changes_one_pending_per_scope" ON "settings_changes" ("target_type", "target_key", "scope_key") WHERE ("status" = 'pending');
CREATE INDEX "settings_changes_status_submitted_at_idx" ON "settings_changes" ("status", "submitted_at");
CREATE INDEX "settings_changes_maker_id_submitted_at_idx" ON "settings_changes" ("maker_id", "submitted_at");
CREATE INDEX "settings_changes_workflow_version_id_idx" ON "settings_changes" ("workflow_version_id");
CREATE INDEX "settings_changes_company_id_idx" ON "settings_changes" ("company_id") WHERE "company_id" IS NOT NULL;
CREATE INDEX "settings_changes_location_id_idx" ON "settings_changes" ("location_id") WHERE "location_id" IS NOT NULL;
CREATE INDEX "settings_changes_division_id_idx" ON "settings_changes" ("division_id") WHERE "division_id" IS NOT NULL;
CREATE INDEX "settings_changes_position_id_idx" ON "settings_changes" ("position_id") WHERE "position_id" IS NOT NULL;
CREATE INDEX "settings_changes_employee_type_id_idx" ON "settings_changes" ("employee_type_id") WHERE "employee_type_id" IS NOT NULL;

-- Steps copied from the workflow version at submit (BR22). "maker_id" is copied from the change; the
-- composite FK keeps it equal to the change's maker, so the CHECK enforces BR15 on the row.
CREATE TABLE "settings_change_steps" (
    "change_id" TEXT NOT NULL,
    "step_order" INTEGER NOT NULL,
    "approver_permission" VARCHAR(100) NOT NULL,
    "escalation_permission" VARCHAR(100) NOT NULL,
    "condition" VARCHAR(100),
    "time_limit_hours" INTEGER NOT NULL,
    "status" "settings_step_status" NOT NULL DEFAULT 'waiting',
    "maker_id" TEXT NOT NULL,
    "decided_by" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "note" VARCHAR(500),
    "due_at" TIMESTAMPTZ(3),
    "escalated_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "settings_change_steps_pkey" PRIMARY KEY ("change_id", "step_order"),
    CONSTRAINT "settings_change_steps_change_maker_fkey" FOREIGN KEY ("change_id", "maker_id") REFERENCES "settings_changes"("id", "maker_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_change_steps_decided_by_fkey" FOREIGN KEY ("decided_by") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_change_steps_step_order_check" CHECK ("step_order" BETWEEN 1 AND 10),
    CONSTRAINT "settings_change_steps_time_limit_hours_check" CHECK ("time_limit_hours" BETWEEN 1 AND 720),
    CONSTRAINT "settings_change_steps_not_maker_check" CHECK ("decided_by" IS NULL OR "decided_by" <> "maker_id")
);

CREATE INDEX "settings_change_steps_waiting_due_at_idx" ON "settings_change_steps" ("status", "due_at") WHERE ("status" = 'waiting');
CREATE INDEX "settings_change_steps_maker_id_idx" ON "settings_change_steps" ("maker_id");
CREATE INDEX "settings_change_steps_decided_by_idx" ON "settings_change_steps" ("decided_by") WHERE "decided_by" IS NOT NULL;

-- Append-only change history (BR19, BR20, BR37). It holds snapshots, so it has no FK to accounts or
-- scope rows: a row must not change when its sources change. "change_id" is null for a direct write
-- of a value that is not sensitive. "actor_email" is null except during act-as, where it holds the
-- real actor.
CREATE TABLE "settings_history" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "change_id" TEXT,
    "target_type" "settings_target_type" NOT NULL,
    "target_key" VARCHAR(100) NOT NULL,
    "version_id" TEXT,
    "action" "settings_change_action" NOT NULL,
    "scope_level" "settings_scope_level" NOT NULL,
    "scope_key" TEXT NOT NULL,
    "scope_label" VARCHAR(300) NOT NULL,
    "old_value" JSONB,
    "new_value" JSONB,
    "effective_from" DATE,
    "effective_to" DATE,
    "reason" VARCHAR(500) NOT NULL,
    "maker_id" TEXT NOT NULL,
    "maker_email" VARCHAR(100) NOT NULL,
    "checker_id" TEXT,
    "checker_email" VARCHAR(100),
    "actor_email" VARCHAR(100),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "settings_history_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "settings_history_change_id_fkey" FOREIGN KEY ("change_id") REFERENCES "settings_changes"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "settings_history_reason_length_check" CHECK (char_length("reason") BETWEEN 1 AND 500),
    CONSTRAINT "settings_history_checker_not_maker_check" CHECK ("checker_id" IS NULL OR "checker_id" <> "maker_id")
);

CREATE INDEX "settings_history_target_created_at_idx" ON "settings_history" ("target_type", "target_key", "created_at" DESC, "id" DESC);
CREATE INDEX "settings_history_change_id_idx" ON "settings_history" ("change_id") WHERE "change_id" IS NOT NULL;

-- Idempotency of Settings writes (S11, AB7): written in the same transaction as the effect.
CREATE TABLE "settings_requests" (
    "account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "result_type" VARCHAR(50) NOT NULL,
    "result_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "settings_requests_pkey" PRIMARY KEY ("account_id", "idempotency_key"),
    CONSTRAINT "settings_requests_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE
);

-- One row: a counter that every version write and every division tree change raises (BR34, D10).
CREATE TABLE "settings_revision" (
    "id" SMALLINT NOT NULL,
    "revision" BIGINT NOT NULL,
    "updated_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "settings_revision_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "settings_revision_single_row_check" CHECK ("id" = 1)
);

INSERT INTO "settings_revision" ("id", "revision") VALUES (1, 0);

-- Reference list kinds of this job. The catalog sync (ADR 0036) upserts the same kinds later.
INSERT INTO "reference_list_kinds" ("kind") VALUES ('location_type'), ('employee_type');

-- BR20, NIST AU-9: a history row never changes and never goes away.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "settings_history_append_only"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'settings_history is append-only (% refused)', TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "settings_history_append_only"
BEFORE UPDATE OR DELETE ON "settings_history"
FOR EACH ROW EXECUTE FUNCTION "settings_history_append_only"();

-- BR34, D10: raise the counter that the reader cache checks before each read. The statement-level
-- trigger on the version table raises it once per statement, in the writer's transaction.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "settings_revision_bump"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  UPDATE "settings_revision" SET "revision" = "revision" + 1, "updated_at" = now() WHERE "id" = 1;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "settings_parameter_versions_revision_bump"
AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON "settings_parameter_versions"
FOR EACH STATEMENT EXECUTE FUNCTION "settings_revision_bump"();

-- The cached division parent map holds "id", "parent_id", and "deleted_at" only (BR34, AC51).
CREATE TRIGGER "divisions_revision_bump_change"
AFTER INSERT OR DELETE OR TRUNCATE ON "divisions"
FOR EACH STATEMENT EXECUTE FUNCTION "settings_revision_bump"();

CREATE TRIGGER "divisions_revision_bump_update"
AFTER UPDATE OF "parent_id", "deleted_at" ON "divisions"
FOR EACH STATEMENT EXECUTE FUNCTION "settings_revision_bump"();

-- Q27: the key "system:settings:manage" becomes "settings:read" and "settings:manage". A role that
-- holds neither new key gets both; the position in the array and any other key stay as they are.
UPDATE "roles"
SET "permissions" = array_remove("permissions", 'system:settings:manage') || ARRAY(
        SELECT k FROM unnest(ARRAY['settings:read', 'settings:manage']) AS k
        WHERE k <> ALL (array_remove("permissions", 'system:settings:manage'))
    ),
    "updated_at" = now() AT TIME ZONE 'UTC'
WHERE 'system:settings:manage' = ANY ("permissions");

-- +goose Down
-- Reverse of the key replacement (Q27): a role that holds "settings:manage" gets the old key back.
-- Both new keys leave every role, because the catalog no longer lists them.
UPDATE "roles"
SET "permissions" = ARRAY(
        SELECT k FROM unnest("permissions") AS k WHERE k NOT IN ('settings:read', 'settings:manage')
    ) || CASE
        WHEN 'system:settings:manage' = ANY ("permissions") THEN ARRAY[]::text[]
        ELSE ARRAY['system:settings:manage']
    END,
    "updated_at" = now() AT TIME ZONE 'UTC'
WHERE 'settings:manage' = ANY ("permissions");

UPDATE "roles"
SET "permissions" = ARRAY(
        SELECT k FROM unnest("permissions") AS k WHERE k <> 'settings:read'
    ),
    "updated_at" = now() AT TIME ZONE 'UTC'
WHERE 'settings:read' = ANY ("permissions");

DROP TRIGGER IF EXISTS "divisions_revision_bump_update" ON "divisions";
DROP TRIGGER IF EXISTS "divisions_revision_bump_change" ON "divisions";
DROP TRIGGER IF EXISTS "settings_parameter_versions_revision_bump" ON "settings_parameter_versions";
DROP FUNCTION IF EXISTS "settings_revision_bump"();

DROP TRIGGER IF EXISTS "settings_history_append_only" ON "settings_history";
DROP FUNCTION IF EXISTS "settings_history_append_only"();

DROP TABLE IF EXISTS "settings_revision";
DROP TABLE IF EXISTS "settings_requests";
DROP TABLE IF EXISTS "settings_history";
DROP TABLE IF EXISTS "settings_change_steps";
DROP TABLE IF EXISTS "settings_changes";
DROP TABLE IF EXISTS "template_versions";
DROP TABLE IF EXISTS "templates";
DROP TABLE IF EXISTS "workflow_steps";
DROP TABLE IF EXISTS "workflow_versions";
DROP TABLE IF EXISTS "workflow_processes";
DROP TABLE IF EXISTS "settings_parameter_versions";
DROP TABLE IF EXISTS "settings_parameters";
DROP TABLE IF EXISTS "locations";
DROP TABLE IF EXISTS "reference_list_items";
DROP TABLE IF EXISTS "reference_list_kinds";
DROP TABLE IF EXISTS "account_companies";
DROP TABLE IF EXISTS "companies";

DROP TYPE IF EXISTS "template_kind";
DROP TYPE IF EXISTS "settings_step_status";
DROP TYPE IF EXISTS "settings_change_status";
DROP TYPE IF EXISTS "settings_change_action";
DROP TYPE IF EXISTS "settings_target_type";
DROP TYPE IF EXISTS "settings_value_type";
DROP TYPE IF EXISTS "settings_scope_level";

DROP EXTENSION IF EXISTS btree_gist;
