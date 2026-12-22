-- +goose Up
-- Employee import and the password deadline (docs/modules/employee/data.md → Import and password deadline;
-- docs/plans/2026-12-22-employee-import.md T6, N1).
-- Creates: enums employee_import_status and employee_import_row_state, tables employee_import_batches and
-- employee_import_rows. Adds two nullable columns, two CHECKs, and one partial index to accounts.
-- It drops nothing and seeds no row (the Settings parameters come from the catalog sync, plan T8).
-- "updated_at" keeps no database default, as in 00001, 00003, and 00006: a query sets it.
-- Ids are TEXT with a UUID default, as in 00003 and 00006. Times are TIMESTAMPTZ(3).

-- Values equal the spec enums EmployeeImportStatus and EmployeeImportRowState
-- (packages/contract/openapi/components/employee.yaml, data.md "Enums").
CREATE TYPE "employee_import_status" AS ENUM ('STAGED', 'SUBMITTED', 'APPROVED', 'PUBLISHING', 'PUBLISHED', 'REJECTED', 'CANCELLED', 'FAILED', 'EXPIRED');
CREATE TYPE "employee_import_row_state" AS ENUM ('READY', 'DUPLICATE', 'ERROR');

-- One uploaded file and its life (BR24, BR29-BR36, BR40). The batch is never hard deleted (BR36, S17):
-- the header is the audit record. Account ids have no FK and the names are stored, because an account
-- may be deleted later (as employee_status_history in 00006).
CREATE TABLE "employee_import_batches" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "status" "employee_import_status" NOT NULL DEFAULT 'STAGED',
    "uploader_account_id" TEXT NOT NULL,
    "uploader_name" VARCHAR(200) NOT NULL,
    "template_version" INTEGER NOT NULL,
    -- SHA-256 of the canonical JSON of the staged rows (api.md); computed at staging.
    "content_hash" TEXT NOT NULL,
    -- Counters derived from the rows and stored on purpose (data.md normalization row).
    "total_rows" INTEGER NOT NULL DEFAULT 0,
    "ready_rows" INTEGER NOT NULL DEFAULT 0,
    "duplicate_rows" INTEGER NOT NULL DEFAULT 0,
    "warning_rows" INTEGER NOT NULL DEFAULT 0,
    "error_rows" INTEGER NOT NULL DEFAULT 0,
    "created_count" INTEGER NOT NULL DEFAULT 0,
    "warnings_ack_at" TIMESTAMPTZ(3),
    "warnings_ack_by" TEXT,
    "submitted_at" TIMESTAMPTZ(3),
    "submitted_by" TEXT,
    "decided_by_account_id" TEXT,
    "decided_by_name" VARCHAR(200),
    "decided_at" TIMESTAMPTZ(3),
    "decision_reason" TEXT,
    "approved_content_hash" TEXT,
    "publish_started_at" TIMESTAMPTZ(3),
    "publish_finished_at" TIMESTAMPTZ(3),
    "failed_row_number" INTEGER,
    "failed_code" TEXT,
    "rows_purged_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "employee_import_batches_pkey" PRIMARY KEY ("id"),
    -- A row is in exactly one of three states; a warning row is a READY row (data.md).
    CONSTRAINT "employee_import_batches_counts_check" CHECK ("total_rows" >= 0 AND "ready_rows" + "duplicate_rows" + "error_rows" = "total_rows"),
    CONSTRAINT "employee_import_batches_warning_rows_check" CHECK ("warning_rows" <= "ready_rows"),
    -- BR31: a batch with an error row cannot go on.
    CONSTRAINT "employee_import_batches_error_rows_check" CHECK ("status" NOT IN ('SUBMITTED', 'APPROVED', 'PUBLISHING', 'PUBLISHED') OR "error_rows" = 0),
    CONSTRAINT "employee_import_batches_rejected_reason_check" CHECK ("status" <> 'REJECTED' OR "decision_reason" IS NOT NULL),
    CONSTRAINT "employee_import_batches_failed_code_required_check" CHECK ("status" <> 'FAILED' OR "failed_code" IS NOT NULL),
    -- The list is the spec enum EmployeeImportFailure: the codes of BR32 and BR33 and the system codes
    -- TIMEOUT, LOCK_TIMEOUT, and INTERNAL of flow.md rule 7 (user decision through the orchestrator, 2026-12-23).
    CONSTRAINT "employee_import_batches_failed_code_check" CHECK ("failed_code" IS NULL OR "failed_code" IN (
        'ROW_INVALID', 'EMAIL_TAKEN', 'LOCATION_INVALID', 'JABATAN_NOT_ASSIGNABLE', 'UPLOADER_UNAVAILABLE',
        'SCOPE_LOST', 'CONTENT_CHANGED', 'ROW_LIMIT', 'TIMEOUT', 'LOCK_TIMEOUT', 'INTERNAL')),
    CONSTRAINT "employee_import_batches_created_count_check" CHECK ("created_count" = 0 OR "status" = 'PUBLISHED'),
    CONSTRAINT "employee_import_batches_decision_reason_length_check" CHECK (char_length("decision_reason") <= 500)
);

-- Batch list by uploader and by status, newest first, with an id tie-break (D10).
CREATE INDEX "employee_import_batches_uploader_idx" ON "employee_import_batches" ("uploader_account_id", "created_at" DESC, "id" DESC);
CREATE INDEX "employee_import_batches_status_idx" ON "employee_import_batches" ("status", "created_at" DESC, "id" DESC);
-- The expiry job reads STAGED and SUBMITTED batches by age (BR36).
CREATE INDEX "employee_import_batches_expiry_idx" ON "employee_import_batches" ("updated_at") WHERE "status" IN ('STAGED', 'SUBMITTED');
-- The purge reads final batches whose rows are still there (BR36).
CREATE INDEX "employee_import_batches_purge_idx" ON "employee_import_batches" ("updated_at")
    WHERE "rows_purged_at" IS NULL AND "status" IN ('PUBLISHED', 'REJECTED', 'CANCELLED', 'FAILED', 'EXPIRED');

-- The staged rows (BR26, BR28, BR34). They hold personal data of people who may never become employees:
-- Postgres only, deleted by the cleanup job (BR36). A raw cell is trimmed text and null when the cell is
-- empty (the content hash reads strings or null, api.md). The resolved ids have no FK: a master data row
-- may change after staging, and the publish re-checks every id (BR33).
CREATE TABLE "employee_import_rows" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "batch_id" TEXT NOT NULL,
    "row_number" INTEGER NOT NULL,
    "state" "employee_import_row_state" NOT NULL,
    "has_warning" BOOLEAN NOT NULL DEFAULT false,
    -- Array of {severity, column, code}; bounded, never filtered or joined (data.md).
    "issues" JSONB NOT NULL DEFAULT '[]'::jsonb,
    "company_code" TEXT,
    "full_name" TEXT,
    "preferred_name" TEXT,
    -- Stored lower case, as the account email is.
    "email" TEXT,
    -- Dates stay text: a bad date is a row error, not a database error.
    "join_date" TEXT,
    "birth_date" TEXT,
    "gender" TEXT,
    "phone" TEXT,
    "personal_email" TEXT,
    "division_name" TEXT,
    "position_name" TEXT,
    "location_code" TEXT,
    "employee_type" TEXT,
    "work_arrangement" TEXT,
    "manager_number" TEXT,
    "company_id" TEXT,
    "division_id" TEXT,
    "position_id" TEXT,
    "location_id" TEXT,
    "employee_type_id" TEXT,
    "work_arrangement_id" TEXT,
    "manager_id" TEXT,
    "employee_id" TEXT,

    CONSTRAINT "employee_import_rows_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "employee_import_rows_batch_id_row_number_key" UNIQUE ("batch_id", "row_number"),
    CONSTRAINT "employee_import_rows_batch_id_fkey" FOREIGN KEY ("batch_id") REFERENCES "employee_import_batches"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_import_rows_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- A READY row has every id that the create function needs (the manager is optional).
    CONSTRAINT "employee_import_rows_ready_ids_check" CHECK ("state" <> 'READY' OR (
        "company_id" IS NOT NULL AND "division_id" IS NOT NULL AND "position_id" IS NOT NULL AND
        "location_id" IS NOT NULL AND "employee_type_id" IS NOT NULL AND "work_arrangement_id" IS NOT NULL)),
    CONSTRAINT "employee_import_rows_issues_check" CHECK (jsonb_typeof("issues") = 'array' AND jsonb_array_length("issues") <= 20),
    CONSTRAINT "employee_import_rows_error_issue_check" CHECK ("state" <> 'ERROR' OR jsonb_array_length("issues") >= 1),
    CONSTRAINT "employee_import_rows_employee_id_state_check" CHECK ("employee_id" IS NULL OR "state" = 'READY'),
    -- Each text column is at most 320 characters (the longest allowed email is 254).
    CONSTRAINT "employee_import_rows_company_code_length_check" CHECK (char_length("company_code") <= 320),
    CONSTRAINT "employee_import_rows_full_name_length_check" CHECK (char_length("full_name") <= 320),
    CONSTRAINT "employee_import_rows_preferred_name_length_check" CHECK (char_length("preferred_name") <= 320),
    CONSTRAINT "employee_import_rows_email_length_check" CHECK (char_length("email") <= 320),
    CONSTRAINT "employee_import_rows_join_date_length_check" CHECK (char_length("join_date") <= 320),
    CONSTRAINT "employee_import_rows_birth_date_length_check" CHECK (char_length("birth_date") <= 320),
    CONSTRAINT "employee_import_rows_gender_length_check" CHECK (char_length("gender") <= 320),
    CONSTRAINT "employee_import_rows_phone_length_check" CHECK (char_length("phone") <= 320),
    CONSTRAINT "employee_import_rows_personal_email_length_check" CHECK (char_length("personal_email") <= 320),
    CONSTRAINT "employee_import_rows_division_name_length_check" CHECK (char_length("division_name") <= 320),
    CONSTRAINT "employee_import_rows_position_name_length_check" CHECK (char_length("position_name") <= 320),
    CONSTRAINT "employee_import_rows_location_code_length_check" CHECK (char_length("location_code") <= 320),
    CONSTRAINT "employee_import_rows_employee_type_length_check" CHECK (char_length("employee_type") <= 320),
    CONSTRAINT "employee_import_rows_work_arrangement_length_check" CHECK (char_length("work_arrangement") <= 320),
    CONSTRAINT "employee_import_rows_manager_number_length_check" CHECK (char_length("manager_number") <= 320)
);

-- The status tabs and the page query of a batch. (batch_id, row_number) is the unique key above; the
-- email is not indexed because the duplicate check reads accounts.email.
CREATE INDEX "employee_import_rows_batch_state_idx" ON "employee_import_rows" ("batch_id", "state", "row_number");
-- BR35: a staged row creates at most one employee. This also indexes the employee_id FK.
CREATE UNIQUE INDEX "employee_import_rows_employee_id_key" ON "employee_import_rows" ("employee_id") WHERE "employee_id" IS NOT NULL;

-- BR37-BR39: the password deadline. Both columns are nullable with no default, so every existing insert
-- (seed, tests, the User menu, accountadmin) still works and every existing row keeps null.
ALTER TABLE "accounts" ADD COLUMN "default_password_since" TIMESTAMPTZ(3);
ALTER TABLE "accounts" ADD COLUMN "locked_for_default_password_at" TIMESTAMPTZ(3);
-- A running period needs the flag and an ACTIVE account.
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_default_password_since_check"
    CHECK ("default_password_since" IS NULL OR ("must_change_password" AND "status" = 'ACTIVE'));
-- A locked account is suspended, still flagged, and has no running period.
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_locked_for_default_password_check"
    CHECK ("locked_for_default_password_at" IS NULL OR ("must_change_password" AND "status" = 'SUSPENDED' AND "default_password_since" IS NULL));
-- The deadline job selects the accounts with a running period.
CREATE INDEX "accounts_default_password_since_idx" ON "accounts" ("default_password_since") WHERE "default_password_since" IS NOT NULL;

-- +goose Down
-- Removes only what the Up part added.
DROP INDEX IF EXISTS "accounts_default_password_since_idx";
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_locked_for_default_password_check";
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_default_password_since_check";
ALTER TABLE "accounts" DROP COLUMN IF EXISTS "locked_for_default_password_at";
ALTER TABLE "accounts" DROP COLUMN IF EXISTS "default_password_since";
DROP TABLE IF EXISTS "employee_import_rows";
DROP TABLE IF EXISTS "employee_import_batches";
DROP TYPE IF EXISTS "employee_import_row_state";
DROP TYPE IF EXISTS "employee_import_status";
