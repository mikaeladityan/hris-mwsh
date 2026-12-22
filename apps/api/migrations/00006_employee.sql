-- +goose Up
-- Employee module (docs/modules/employee/data.md; docs/plans/2026-12-22-hr-core.md T6, N1).
-- Creates: employee_status and gender enums, employees, employee_number_counters,
-- employee_status_history (append-only), employee_create_requests. Adds accounts.must_change_password.
-- It drops nothing. It seeds no row: the reference list kinds and items come in the seed migration (T12).
-- "updated_at" keeps no database default, as in 00001 and 00003: a query sets it.
-- Ids are TEXT with a UUID default, as in 00003. Times are TIMESTAMPTZ(3).

-- Values equal the spec enums EmployeeStatus and Gender (packages/contract/openapi/components/employee.yaml).
CREATE TYPE "employee_status" AS ENUM ('DRAFT', 'PRE_ONBOARDING', 'ACTIVE', 'SUSPENDED', 'OFFBOARDING', 'INACTIVE', 'CANCELLED');
CREATE TYPE "gender" AS ENUM ('MALE', 'FEMALE');

-- BR10, BR23: an account that holds the default password must change it at the first login. The flag
-- is additive (default false), so every existing account and every User menu account keeps false.
ALTER TABLE "accounts" ADD COLUMN "must_change_password" BOOLEAN NOT NULL DEFAULT false;

-- The employee record (BR1-BR5, BR20). Company name and account email are read by join, not stored.
-- No column for national ID, bank, tax, health, or salary (BR20).
CREATE TABLE "employees" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    -- Company code (up to 20) + join date YYYYMMDD (8) + sequence (1 to 9 digits, BR3): at most 37 characters.
    "employee_number" VARCHAR(40) NOT NULL,
    "company_id" TEXT NOT NULL,
    -- Null only for a CANCELLED employee: its never-active account is deleted (BR1, BR12).
    "account_id" TEXT,
    "status" "employee_status" NOT NULL,
    "full_name" VARCHAR(200) NOT NULL,
    "preferred_name" VARCHAR(100),
    "birth_date" DATE,
    "gender" "gender",
    -- Personal phone, as users.phone (00001): VARCHAR(20).
    "phone" VARCHAR(20),
    -- Contact field, not the login (BR20); the login email is accounts.email (VARCHAR(100)).
    "personal_email" VARCHAR(100),
    "join_date" DATE NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "employees_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "employees_employee_number_key" UNIQUE ("employee_number"),
    CONSTRAINT "employees_account_id_key" UNIQUE ("account_id"),
    CONSTRAINT "employees_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employees_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- BR1: one account per employee, except a CANCELLED employee.
    CONSTRAINT "employees_account_required_check" CHECK ("status" = 'CANCELLED' OR "account_id" IS NOT NULL),
    -- BR3: company code, 8 date digits, 1 to 9 sequence digits, no separator.
    CONSTRAINT "employees_employee_number_format_check" CHECK ("employee_number" ~ '^[A-Z0-9_-]{1,20}[0-9]{9,17}$'),
    CONSTRAINT "employees_full_name_length_check" CHECK (char_length("full_name") BETWEEN 1 AND 200),
    CONSTRAINT "employees_preferred_name_length_check" CHECK ("preferred_name" IS NULL OR char_length("preferred_name") BETWEEN 1 AND 100),
    CONSTRAINT "employees_phone_length_check" CHECK ("phone" IS NULL OR char_length("phone") BETWEEN 1 AND 20),
    CONSTRAINT "employees_personal_email_length_check" CHECK ("personal_email" IS NULL OR char_length("personal_email") BETWEEN 1 AND 100)
);

-- List filters by company and state (BR22); the company_id FK uses the leading column.
CREATE INDEX "employees_company_id_status_idx" ON "employees" ("company_id", "status");
-- Substring search of name or number (BR22, D02).
CREATE INDEX "employees_full_name_trgm_idx" ON "employees" USING GIN ("full_name" gin_trgm_ops);
CREATE INDEX "employees_employee_number_trgm_idx" ON "employees" USING GIN ("employee_number" gin_trgm_ops);
-- The daily start job reads PRE_ONBOARDING rows by join date (BR5).
CREATE INDEX "employees_pre_onboarding_join_date_idx" ON "employees" ("join_date") WHERE "status" = 'PRE_ONBOARDING';

-- BR3: one counter per company. NextEmployeeNumber is one atomic upsert on this row (D03); the row
-- lock is lock step 6 of the create transaction (employee/flow.md).
CREATE TABLE "employee_number_counters" (
    "company_id" TEXT NOT NULL,
    "last_value" INTEGER NOT NULL,

    CONSTRAINT "employee_number_counters_pkey" PRIMARY KEY ("company_id"),
    CONSTRAINT "employee_number_counters_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_number_counters_last_value_check" CHECK ("last_value" >= 0)
);

-- BR6: append-only status history. "actor_account_id" has no FK: the actor may be deleted later, and
-- the actor name is stored (null actor and name 'system' for the start job).
CREATE TABLE "employee_status_history" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "from_status" "employee_status" NOT NULL,
    "to_status" "employee_status" NOT NULL,
    -- Constant column that makes the composite FK check the list kind.
    "reason_kind" VARCHAR(50) NOT NULL DEFAULT 'status_change_reason',
    "reason_id" TEXT NOT NULL,
    "note" VARCHAR(500),
    "actor_account_id" TEXT,
    "actor_name" VARCHAR(200) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "employee_status_history_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "employee_status_history_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_status_history_reason_fkey" FOREIGN KEY ("reason_kind", "reason_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_status_history_reason_kind_check" CHECK ("reason_kind" = 'status_change_reason'),
    CONSTRAINT "employee_status_history_transition_check" CHECK ("from_status" <> "to_status"),
    CONSTRAINT "employee_status_history_note_length_check" CHECK ("note" IS NULL OR char_length("note") BETWEEN 1 AND 500),
    CONSTRAINT "employee_status_history_actor_name_length_check" CHECK (char_length("actor_name") BETWEEN 1 AND 200)
);

CREATE INDEX "employee_status_history_employee_id_created_at_idx" ON "employee_status_history" ("employee_id", "created_at" DESC, "id" DESC);
CREATE INDEX "employee_status_history_reason_idx" ON "employee_status_history" ("reason_kind", "reason_id");

-- NIST AU-9, S17: a history row never changes and never goes away (as settings_history in 00003).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "employee_status_history_append_only"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'employee_status_history is append-only (% refused)', TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "employee_status_history_append_only"
BEFORE UPDATE OR DELETE ON "employee_status_history"
FOR EACH ROW EXECUTE FUNCTION "employee_status_history_append_only"();

-- S11, BR8: idempotency of the create. The row is inserted in the same transaction as every create
-- record, so a failed create leaves no row. The pair (actor, key) is the scope (as settings_requests).
CREATE TABLE "employee_create_requests" (
    "actor_account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "employee_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "employee_create_requests_pkey" PRIMARY KEY ("actor_account_id", "idempotency_key"),
    CONSTRAINT "employee_create_requests_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "employee_create_requests_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "employee_create_requests_employee_id_idx" ON "employee_create_requests" ("employee_id");
-- The 90-day retention delete reads by age (employee/data.md, delete strategy).
CREATE INDEX "employee_create_requests_created_at_idx" ON "employee_create_requests" ("created_at");

-- +goose Down
DROP TABLE IF EXISTS "employee_create_requests";

DROP TRIGGER IF EXISTS "employee_status_history_append_only" ON "employee_status_history";
DROP FUNCTION IF EXISTS "employee_status_history_append_only"();
DROP TABLE IF EXISTS "employee_status_history";

DROP TABLE IF EXISTS "employee_number_counters";
DROP TABLE IF EXISTS "employees";

ALTER TABLE "accounts" DROP COLUMN IF EXISTS "must_change_password";

DROP TYPE IF EXISTS "gender";
DROP TYPE IF EXISTS "employee_status";
