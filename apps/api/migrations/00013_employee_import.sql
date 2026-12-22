-- +goose Up
-- Employee import, login identifiers, personal columns, and the password deadline.
-- Design head 4d2fb86 (docs/modules/employee/data.md, revisions r2, r2b, r3, r5 to r10, d11b);
-- plan docs/plans/2026-12-22-employee-import.md T6, N1, N12. This file replaces the first lock (42959d6)
-- and is edited in place because it never merged.
-- Creates: enums employee_import_status, employee_import_row_state, employee_import_source, religion,
-- marital_status, blood_type, login_identifier_kind; tables employee_import_batches, employee_import_rows,
-- employee_import_credentials, login_identifiers.
-- Alters: employees (personal columns, resign_date, a wider number format CHECK) and accounts (three nullable
-- columns, the canonical email CHECK and unique index, the placeholder CHECK).
-- Backfill (SQL only, BR57): the email canonical form, one EMAIL identifier per real email, one
-- EMPLOYEE_NUMBER identifier per employee with an account. The USERNAME backfill is the Go migration
-- 00014_username_backfill.go (plan task T37): it calls UsernameBase and the allocator that do not exist yet.
-- Seeds no row (the Settings parameters come from the catalog sync). "updated_at" keeps no database
-- default, as in 00001, 00003, and 00006: a query sets it. Ids are TEXT with a UUID default.
-- Times are TIMESTAMPTZ(3).

-- Values equal the spec enums (packages/contract/openapi/components/employee.yaml, data.md "Enums").
CREATE TYPE "employee_import_status" AS ENUM ('STAGED', 'SUBMITTED', 'APPROVED', 'PUBLISHING', 'PUBLISHED', 'REJECTED', 'CANCELLED', 'FAILED', 'EXPIRED');
CREATE TYPE "employee_import_row_state" AS ENUM ('READY', 'DUPLICATE', 'ERROR');
CREATE TYPE "employee_import_source" AS ENUM ('HRIS_TEMPLATE', 'TALENTA');
CREATE TYPE "religion" AS ENUM ('ISLAM', 'CHRISTIAN', 'CATHOLIC', 'HINDU', 'BUDDHIST', 'CONFUCIAN', 'OTHERS');
CREATE TYPE "marital_status" AS ENUM ('SINGLE', 'MARRIED', 'DIVORCED', 'WIDOWED');
CREATE TYPE "blood_type" AS ENUM ('A', 'B', 'AB', 'O');
-- Internal: the spec has no enum for it (data.md).
CREATE TYPE "login_identifier_kind" AS ENUM ('EMAIL', 'EMPLOYEE_NUMBER', 'USERNAME');

-- BR44, BR46, BR49: the personal columns and the resign date. All are nullable with no default, so every
-- existing insert still works. The NIK and the two addresses are the sensitive set (BR44); they are plain text
-- (answer Q3 = A) and never selected into a list.
ALTER TABLE "employees" ADD COLUMN "birth_place" VARCHAR(100);
ALTER TABLE "employees" ADD COLUMN "religion" "religion";
ALTER TABLE "employees" ADD COLUMN "marital_status" "marital_status";
ALTER TABLE "employees" ADD COLUMN "blood_type" "blood_type";
ALTER TABLE "employees" ADD COLUMN "nik" CHAR(16);
ALTER TABLE "employees" ADD COLUMN "address_id_card" VARCHAR(500);
ALTER TABLE "employees" ADD COLUMN "address_residential" VARCHAR(500);
ALTER TABLE "employees" ADD COLUMN "grade" VARCHAR(50);
ALTER TABLE "employees" ADD COLUMN "employee_class" VARCHAR(50);
ALTER TABLE "employees" ADD COLUMN "job_level" VARCHAR(50);
ALTER TABLE "employees" ADD COLUMN "resign_date" DATE;
ALTER TABLE "employees" ADD CONSTRAINT "employees_birth_place_length_check" CHECK ("birth_place" IS NULL OR char_length("birth_place") BETWEEN 1 AND 100);
ALTER TABLE "employees" ADD CONSTRAINT "employees_nik_format_check" CHECK ("nik" IS NULL OR "nik" ~ '^[0-9]{16}$');
ALTER TABLE "employees" ADD CONSTRAINT "employees_address_id_card_length_check" CHECK ("address_id_card" IS NULL OR char_length("address_id_card") BETWEEN 1 AND 500);
ALTER TABLE "employees" ADD CONSTRAINT "employees_address_residential_length_check" CHECK ("address_residential" IS NULL OR char_length("address_residential") BETWEEN 1 AND 500);
ALTER TABLE "employees" ADD CONSTRAINT "employees_grade_length_check" CHECK ("grade" IS NULL OR char_length("grade") BETWEEN 1 AND 50);
ALTER TABLE "employees" ADD CONSTRAINT "employees_employee_class_length_check" CHECK ("employee_class" IS NULL OR char_length("employee_class") BETWEEN 1 AND 50);
ALTER TABLE "employees" ADD CONSTRAINT "employees_job_level_length_check" CHECK ("job_level" IS NULL OR char_length("job_level") BETWEEN 1 AND 50);
-- BR46: a resign date belongs to a leaving or left employee and is not before the join date.
ALTER TABLE "employees" ADD CONSTRAINT "employees_resign_date_check" CHECK ("resign_date" IS NULL OR ("status" IN ('OFFBOARDING', 'INACTIVE') AND "resign_date" >= "join_date"));
-- BR42: the column holds a generated number or the number of the old system (the Talenta NIP). The old
-- generated shape (00006) is a subset of the new format, so every stored number passes.
ALTER TABLE "employees" DROP CONSTRAINT "employees_employee_number_format_check";
ALTER TABLE "employees" ADD CONSTRAINT "employees_employee_number_format_check" CHECK ("employee_number" ~ '^[A-Z0-9][A-Z0-9._/-]{0,39}$');

-- BR37-BR39: the password deadline. BR59: the time of the last self-service username change.
-- Nullable with no default, so every existing insert (seed, tests, the User menu, accountadmin) still works.
ALTER TABLE "accounts" ADD COLUMN "default_password_since" TIMESTAMPTZ(3);
ALTER TABLE "accounts" ADD COLUMN "locked_for_default_password_at" TIMESTAMPTZ(3);
ALTER TABLE "accounts" ADD COLUMN "username_changed_at" TIMESTAMPTZ(3);
-- A running period needs the flag and an ACTIVE account.
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_default_password_since_check"
    CHECK ("default_password_since" IS NULL OR ("must_change_password" AND "status" = 'ACTIVE'));
-- A locked account is suspended, still flagged, and has no running period.
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_locked_for_default_password_check"
    CHECK ("locked_for_default_password_at" IS NULL OR ("must_change_password" AND "status" = 'SUSPENDED' AND "default_password_since" IS NULL));
-- The deadline job selects the accounts with a running period.
CREATE INDEX "accounts_default_password_since_idx" ON "accounts" ("default_password_since") WHERE "default_password_since" IS NOT NULL;

-- BR57 step 1, the preflight. It raises with counts only, never an email value (S03). Two accounts whose emails
-- differ only by case or edge spaces would collide on the canonical form; an email with no "@" cannot become an
-- EMAIL identifier (CHECK below). The operator merges or renames those accounts by hand, then runs the file again.
-- +goose StatementBegin
DO $$
DECLARE
    collisions integer;
    no_at integer;
    non_canonical integer;
BEGIN
    SELECT count(*) INTO collisions FROM (
        SELECT 1 FROM "accounts" GROUP BY lower(btrim("email")) HAVING count(*) > 1
    ) AS groups;
    SELECT count(*) INTO no_at FROM "accounts" WHERE position('@' in "email") = 0;
    SELECT count(*) INTO non_canonical FROM "accounts" WHERE "email" <> lower(btrim("email"));
    IF collisions > 0 OR no_at > 0 THEN
        RAISE EXCEPTION 'employee import migration: % account email group(s) collide after lower-case and trim, % account email(s) have no @; fix them by hand and run again', collisions, no_at;
    END IF;
    RAISE NOTICE 'employee import migration: % account email(s) are rewritten to the canonical form', non_canonical;
END
$$;
-- +goose StatementEnd

-- BR57 steps 2 and 3: every stored email gets the canonical form, then the CHECK and the unique index guard it.
-- The login already trims and lower-cases the typed value, so a non-canonical stored email could not match it.
UPDATE "accounts" SET "email" = lower(btrim("email")) WHERE "email" <> lower(btrim("email"));
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_email_canonical_check" CHECK ("email" = lower(btrim("email")));
CREATE UNIQUE INDEX "accounts_email_lower_key" ON "accounts" (lower(btrim("email")));
-- BR43: the placeholder domain is allowed only in the placeholder form (employee number in lower case).
ALTER TABLE "accounts" ADD CONSTRAINT "accounts_placeholder_email_check"
    CHECK ("email" !~ '@no-email\.invalid$' OR "email" ~ '^[a-z0-9._/-]+@no-email\.invalid$');

-- BR43, BR57, BR58: one row per login identifier. The primary key is shared by the three kinds, so an
-- identifier resolves to exactly one account and a number can never equal an email or a username.
CREATE TABLE "login_identifiers" (
    "identifier" VARCHAR(100) NOT NULL,
    "kind" "login_identifier_kind" NOT NULL,
    "account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    -- Null means active. Set only for a replaced USERNAME; the row stays so the name is never reused (BR59).
    "retired_at" TIMESTAMPTZ(3),

    CONSTRAINT "login_identifiers_pkey" PRIMARY KEY ("identifier"),
    CONSTRAINT "login_identifiers_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "login_identifiers_canonical_check" CHECK ("identifier" = lower(btrim("identifier"))),
    -- Only an email holds "@" (an employee number and a username never do).
    CONSTRAINT "login_identifiers_email_shape_check" CHECK (("kind" = 'EMAIL') = (position('@' in "identifier") > 0)),
    CONSTRAINT "login_identifiers_retired_check" CHECK ("retired_at" IS NULL OR "kind" = 'USERNAME'),
    -- BR58: 3 to 30 characters, a letter first, then letters and digits. The refusal of the generated-number
    -- shape (BR42 item 3) is service code, because the shape depends on the company codes in master data.
    CONSTRAINT "login_identifiers_username_format_check" CHECK ("kind" <> 'USERNAME' OR "identifier" ~ '^[a-z][a-z0-9]{2,29}$')
);
-- The FK column (D02) and the cascade of an account delete.
CREATE INDEX "login_identifiers_account_id_idx" ON "login_identifiers" ("account_id");
-- BR58: one active username per account.
CREATE UNIQUE INDEX "login_identifiers_one_username" ON "login_identifiers" ("account_id") WHERE "kind" = 'USERNAME' AND "retired_at" IS NULL;
-- d11b-F2: the allocator reads every kind by a text prefix (the key is shared). The primary key index does not
-- serve LIKE in a non-C collation, so this index uses text_pattern_ops.
CREATE INDEX "login_identifiers_identifier_prefix" ON "login_identifiers" ("identifier" text_pattern_ops);

-- BR57 steps 4 and 5: one EMAIL row per real email (equal to accounts.email), one EMPLOYEE_NUMBER row per
-- employee that has an account (the number in lower case). A placeholder has no row; none exists yet.
INSERT INTO "login_identifiers" ("identifier", "kind", "account_id")
SELECT "email", 'EMAIL', "id" FROM "accounts" WHERE "email" !~ '@no-email\.invalid$';
INSERT INTO "login_identifiers" ("identifier", "kind", "account_id")
SELECT lower("employee_number"), 'EMPLOYEE_NUMBER', "account_id" FROM "employees" WHERE "account_id" IS NOT NULL;

-- One uploaded file and its life (BR24, BR29-BR36, BR40). The batch is never hard deleted (BR36, S17):
-- the header is the audit record. Account ids have no FK and the names are stored, because an account
-- may be deleted later (as employee_status_history in 00006).
CREATE TABLE "employee_import_batches" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    -- The label the screens and the credential file name show, for example IMP-3F9A12BC. The service makes it
    -- (IMP- and 8 random upper-case hex digits) and retries on a unique violation (D03).
    "reference" VARCHAR(12) NOT NULL,
    "status" "employee_import_status" NOT NULL DEFAULT 'STAGED',
    "uploader_account_id" TEXT NOT NULL,
    "uploader_name" VARCHAR(200) NOT NULL,
    "template_version" INTEGER NOT NULL,
    -- BR45: the detected format. A Talenta file has no company or work arrangement column, so the upload
    -- takes both as parameters and the batch stores them (the HRIS template leaves both null).
    "source_format" "employee_import_source" NOT NULL,
    "batch_company_id" TEXT,
    "default_work_arrangement_id" TEXT,
    -- SHA-256 of the canonical JSON of the staged rows (api.md); computed at staging.
    "content_hash" TEXT NOT NULL,
    -- Counters derived from the rows and stored on purpose (data.md normalization row).
    "total_rows" INTEGER NOT NULL DEFAULT 0,
    "ready_rows" INTEGER NOT NULL DEFAULT 0,
    "duplicate_rows" INTEGER NOT NULL DEFAULT 0,
    "warning_rows" INTEGER NOT NULL DEFAULT 0,
    "error_rows" INTEGER NOT NULL DEFAULT 0,
    "created_count" INTEGER NOT NULL DEFAULT 0,
    -- BR50: derived from the rows and stored for the list and the dialog.
    "new_position_count" INTEGER NOT NULL DEFAULT 0,
    "new_jabatan_count" INTEGER NOT NULL DEFAULT 0,
    -- BR46, BR42: counts of the creatable rows for steps 2 and 3 of the wizard.
    "resign_count" INTEGER NOT NULL DEFAULT 0,
    "file_number_count" INTEGER NOT NULL DEFAULT 0,
    "auto_number_count" INTEGER NOT NULL DEFAULT 0,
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
    -- BR36: set in the transaction that deletes the rows.
    "rows_purged_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "employee_import_batches_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "employee_import_batches_batch_company_id_fkey" FOREIGN KEY ("batch_company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_import_batches_default_work_arrangement_id_fkey" FOREIGN KEY ("default_work_arrangement_id") REFERENCES "reference_list_items"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- BR45: the two parameters exist for a Talenta batch and for no other.
    CONSTRAINT "employee_import_batches_source_params_check" CHECK (
        ("source_format" = 'TALENTA' AND "batch_company_id" IS NOT NULL AND "default_work_arrangement_id" IS NOT NULL)
        OR ("source_format" = 'HRIS_TEMPLATE' AND "batch_company_id" IS NULL AND "default_work_arrangement_id" IS NULL)),
    -- A row is in exactly one of three states; a warning row is a READY row (data.md).
    CONSTRAINT "employee_import_batches_counts_check" CHECK ("total_rows" >= 0 AND "ready_rows" + "duplicate_rows" + "error_rows" = "total_rows"),
    CONSTRAINT "employee_import_batches_warning_rows_check" CHECK ("warning_rows" <= "ready_rows"),
    -- A Jabatan can be new for an old position, so the only check on the two counts is that they are not negative.
    CONSTRAINT "employee_import_batches_new_counts_check" CHECK ("new_position_count" >= 0 AND "new_jabatan_count" >= 0),
    CONSTRAINT "employee_import_batches_reference_check" CHECK ("reference" ~ '^IMP-[0-9A-F]{8}$'),
    -- The three counts describe creatable rows (not DUPLICATE, not ERROR), so none passes `ready_rows`, and a row has one number kind.
    CONSTRAINT "employee_import_batches_row_kind_counts_check" CHECK (
        "resign_count" >= 0 AND "file_number_count" >= 0 AND "auto_number_count" >= 0
        AND "resign_count" <= "ready_rows"
        AND "file_number_count" + "auto_number_count" <= "ready_rows"
    ),
    -- BR31: a batch with an error row cannot go on.
    CONSTRAINT "employee_import_batches_error_rows_check" CHECK ("status" NOT IN ('SUBMITTED', 'APPROVED', 'PUBLISHING', 'PUBLISHED') OR "error_rows" = 0),
    CONSTRAINT "employee_import_batches_rejected_reason_check" CHECK ("status" <> 'REJECTED' OR "decision_reason" IS NOT NULL),
    CONSTRAINT "employee_import_batches_failed_code_required_check" CHECK ("status" <> 'FAILED' OR "failed_code" IS NOT NULL),
    -- The list is the spec enum EmployeeImportFailure: 13 values (the 11 of BR32, BR33, and flow.md rule 7,
    -- plus NUMBER_TAKEN and JABATAN_CREATE_FORBIDDEN of r2).
    CONSTRAINT "employee_import_batches_failed_code_check" CHECK ("failed_code" IS NULL OR "failed_code" IN (
        'ROW_INVALID', 'EMAIL_TAKEN', 'LOCATION_INVALID', 'JABATAN_NOT_ASSIGNABLE', 'UPLOADER_UNAVAILABLE',
        'SCOPE_LOST', 'CONTENT_CHANGED', 'ROW_LIMIT', 'TIMEOUT', 'LOCK_TIMEOUT', 'INTERNAL',
        'NUMBER_TAKEN', 'JABATAN_CREATE_FORBIDDEN')),
    CONSTRAINT "employee_import_batches_created_count_check" CHECK ("created_count" = 0 OR "status" = 'PUBLISHED'),
    CONSTRAINT "employee_import_batches_decision_reason_length_check" CHECK (char_length("decision_reason") <= 500)
);

-- Batch list by uploader and by status, newest first, with an id tie-break (D10).
CREATE UNIQUE INDEX "employee_import_batches_reference_key" ON "employee_import_batches" ("reference");
CREATE INDEX "employee_import_batches_uploader_idx" ON "employee_import_batches" ("uploader_account_id", "created_at" DESC, "id" DESC);
CREATE INDEX "employee_import_batches_status_idx" ON "employee_import_batches" ("status", "created_at" DESC, "id" DESC);
-- The expiry job reads STAGED and SUBMITTED batches by age (BR36). There is no purge index: the rows go in the
-- transaction of the final state (r2).
CREATE INDEX "employee_import_batches_expiry_idx" ON "employee_import_batches" ("updated_at") WHERE "status" IN ('STAGED', 'SUBMITTED');
-- The FK columns (D02).
CREATE INDEX "employee_import_batches_batch_company_id_idx" ON "employee_import_batches" ("batch_company_id") WHERE "batch_company_id" IS NOT NULL;
CREATE INDEX "employee_import_batches_default_work_arrangement_id_idx" ON "employee_import_batches" ("default_work_arrangement_id") WHERE "default_work_arrangement_id" IS NOT NULL;

-- The staged rows (BR26, BR28, BR34, BR45, BR47). They hold personal data of people who may never become
-- employees: Postgres only, deleted at the final state of the batch (BR36). A raw cell is trimmed text and null
-- when the cell is empty (the content hash reads strings or null, api.md). The raw cell is the evidence and the
-- input of the hash; the tidied and mapped values are what the preview showed and the publish writes (BR47).
-- The resolved ids have no FK: a master data row may change after staging, and the publish re-checks every id (BR33).
CREATE TABLE "employee_import_rows" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "batch_id" TEXT NOT NULL,
    "row_number" INTEGER NOT NULL,
    "state" "employee_import_row_state" NOT NULL,
    "has_warning" BOOLEAN NOT NULL DEFAULT false,
    -- Array of {severity, column, code}; bounded, never filtered or joined (data.md).
    "issues" JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- Raw cells.
    "company_code" TEXT,
    "employee_number" TEXT,
    "full_name" TEXT,
    "preferred_name" TEXT,
    -- Stored in the canonical form lower(btrim(email)), as the account email is.
    "email" TEXT,
    -- Dates stay text: a bad date is a row error, not a database error.
    "join_date" TEXT,
    "resign_date" TEXT,
    "birth_date" TEXT,
    "birth_place" TEXT,
    "gender" TEXT,
    "religion" TEXT,
    "marital_status" TEXT,
    "blood_type" TEXT,
    "nik" TEXT,
    "phone" TEXT,
    "personal_email" TEXT,
    "address_id_card" TEXT,
    "address_residential" TEXT,
    "division_name" TEXT,
    "position_name" TEXT,
    "location_code" TEXT,
    "employee_type" TEXT,
    "work_arrangement" TEXT,
    "manager_number" TEXT,
    "grade" TEXT,
    "employee_class" TEXT,
    "job_level" TEXT,
    -- Derived (BR47, BR45): tidied text and the values mapped to the fixed lists (null when the text did not match).
    "full_name_tidy" TEXT,
    "preferred_name_tidy" TEXT,
    "birth_place_tidy" TEXT,
    "position_tidy" TEXT,
    "gender_value" "gender",
    "religion_value" "religion",
    "marital_status_value" "marital_status",
    "blood_type_value" "blood_type",
    -- Upper case, null for an empty cell: a number is generated at publish (BR42).
    "employee_number_value" TEXT,
    -- BR50: the publish creates the object before the first row that needs it. BR46: the row has a resign date.
    "creates_position" BOOLEAN NOT NULL DEFAULT false,
    "creates_jabatan" BOOLEAN NOT NULL DEFAULT false,
    "is_resigned" BOOLEAN NOT NULL DEFAULT false,
    -- Resolved ids (null when the cell did not resolve).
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
    -- A READY row has every id that the create function needs (the manager is optional). A row that creates a
    -- position has no position id yet, and then it must also create a Jabatan (BR50).
    CONSTRAINT "employee_import_rows_ready_ids_check" CHECK ("state" <> 'READY' OR (
        "company_id" IS NOT NULL AND "division_id" IS NOT NULL AND ("position_id" IS NOT NULL OR "creates_position") AND
        "location_id" IS NOT NULL AND "employee_type_id" IS NOT NULL AND "work_arrangement_id" IS NOT NULL)),
    CONSTRAINT "employee_import_rows_creates_position_check" CHECK (NOT "creates_position" OR ("creates_jabatan" AND "position_id" IS NULL)),
    CONSTRAINT "employee_import_rows_issues_check" CHECK (jsonb_typeof("issues") = 'array' AND jsonb_array_length("issues") <= 30),
    CONSTRAINT "employee_import_rows_error_issue_check" CHECK ("state" <> 'ERROR' OR jsonb_array_length("issues") >= 1),
    CONSTRAINT "employee_import_rows_employee_id_state_check" CHECK ("employee_id" IS NULL OR "state" = 'READY'),
    -- Each short text column is at most 320 characters (the longest allowed email is 254); an address is at most 500.
    CONSTRAINT "employee_import_rows_company_code_length_check" CHECK (char_length("company_code") <= 320),
    CONSTRAINT "employee_import_rows_employee_number_length_check" CHECK (char_length("employee_number") <= 320),
    CONSTRAINT "employee_import_rows_full_name_length_check" CHECK (char_length("full_name") <= 320),
    CONSTRAINT "employee_import_rows_preferred_name_length_check" CHECK (char_length("preferred_name") <= 320),
    CONSTRAINT "employee_import_rows_email_length_check" CHECK (char_length("email") <= 320),
    CONSTRAINT "employee_import_rows_join_date_length_check" CHECK (char_length("join_date") <= 320),
    CONSTRAINT "employee_import_rows_resign_date_length_check" CHECK (char_length("resign_date") <= 320),
    CONSTRAINT "employee_import_rows_birth_date_length_check" CHECK (char_length("birth_date") <= 320),
    CONSTRAINT "employee_import_rows_birth_place_length_check" CHECK (char_length("birth_place") <= 320),
    CONSTRAINT "employee_import_rows_gender_length_check" CHECK (char_length("gender") <= 320),
    CONSTRAINT "employee_import_rows_religion_length_check" CHECK (char_length("religion") <= 320),
    CONSTRAINT "employee_import_rows_marital_status_length_check" CHECK (char_length("marital_status") <= 320),
    CONSTRAINT "employee_import_rows_blood_type_length_check" CHECK (char_length("blood_type") <= 320),
    CONSTRAINT "employee_import_rows_nik_length_check" CHECK (char_length("nik") <= 320),
    CONSTRAINT "employee_import_rows_phone_length_check" CHECK (char_length("phone") <= 320),
    CONSTRAINT "employee_import_rows_personal_email_length_check" CHECK (char_length("personal_email") <= 320),
    CONSTRAINT "employee_import_rows_address_id_card_length_check" CHECK (char_length("address_id_card") <= 500),
    CONSTRAINT "employee_import_rows_address_residential_length_check" CHECK (char_length("address_residential") <= 500),
    CONSTRAINT "employee_import_rows_division_name_length_check" CHECK (char_length("division_name") <= 320),
    CONSTRAINT "employee_import_rows_position_name_length_check" CHECK (char_length("position_name") <= 320),
    CONSTRAINT "employee_import_rows_location_code_length_check" CHECK (char_length("location_code") <= 320),
    CONSTRAINT "employee_import_rows_employee_type_length_check" CHECK (char_length("employee_type") <= 320),
    CONSTRAINT "employee_import_rows_work_arrangement_length_check" CHECK (char_length("work_arrangement") <= 320),
    CONSTRAINT "employee_import_rows_manager_number_length_check" CHECK (char_length("manager_number") <= 320),
    CONSTRAINT "employee_import_rows_grade_length_check" CHECK (char_length("grade") <= 320),
    CONSTRAINT "employee_import_rows_employee_class_length_check" CHECK (char_length("employee_class") <= 320),
    CONSTRAINT "employee_import_rows_job_level_length_check" CHECK (char_length("job_level") <= 320),
    CONSTRAINT "employee_import_rows_full_name_tidy_length_check" CHECK (char_length("full_name_tidy") <= 320),
    CONSTRAINT "employee_import_rows_preferred_name_tidy_length_check" CHECK (char_length("preferred_name_tidy") <= 320),
    CONSTRAINT "employee_import_rows_birth_place_tidy_length_check" CHECK (char_length("birth_place_tidy") <= 320),
    CONSTRAINT "employee_import_rows_position_tidy_length_check" CHECK (char_length("position_tidy") <= 320),
    CONSTRAINT "employee_import_rows_employee_number_value_length_check" CHECK (char_length("employee_number_value") <= 40)
);

-- The status tabs and the page query of a batch. (batch_id, row_number) is the unique key above; the
-- email is not indexed because the duplicate checks read accounts and login_identifiers.
CREATE INDEX "employee_import_rows_batch_state_idx" ON "employee_import_rows" ("batch_id", "state", "row_number");
-- BR35: a staged row creates at most one employee, inside the publish transaction. This also indexes the
-- employee_id FK. After the commit the rows are gone and the batch state is the guard (flow.md rule 12).
CREATE UNIQUE INDEX "employee_import_rows_employee_id_key" ON "employee_import_rows" ("employee_id") WHERE "employee_id" IS NOT NULL;

-- BR25, BR36: the company set of a batch. The staged rows are deleted at the final state, so the rows cannot
-- scope a purged batch. The upload writes one row per company that a row resolved to, in the same transaction
-- as the rows. The set stays for audit with the batch header and feeds the batch scope check and the batch
-- response `companies`. RESTRICT: a company with an import history is never deleted (D11 pattern).
CREATE TABLE "employee_import_batch_companies" (
    "batch_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,

    CONSTRAINT "employee_import_batch_companies_pkey" PRIMARY KEY ("batch_id", "company_id"),
    CONSTRAINT "employee_import_batch_companies_batch_id_fkey" FOREIGN KEY ("batch_id") REFERENCES "employee_import_batches"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_import_batch_companies_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
-- The FK column (D02). The batch_id side is the leading column of the primary key.
CREATE INDEX "employee_import_batch_companies_company_id_idx" ON "employee_import_batch_companies" ("company_id");

-- BR53, BR55: the encrypted credential file of a published batch, one row per batch. The plain passwords are
-- never a column. The key is process configuration (IMPORT_CREDENTIAL_KEY), not in the database; the batch id
-- is the additional data of the AES-GCM encryption. The row goes by the one download or by the cleanup job.
CREATE TABLE "employee_import_credentials" (
    "batch_id" TEXT NOT NULL,
    -- AES-256-GCM output: nonce (12 bytes) + ciphertext + tag (16 bytes).
    "ciphertext" BYTEA NOT NULL,
    "account_count" INTEGER NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "employee_import_credentials_pkey" PRIMARY KEY ("batch_id"),
    CONSTRAINT "employee_import_credentials_batch_id_fkey" FOREIGN KEY ("batch_id") REFERENCES "employee_import_batches"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_import_credentials_ciphertext_check" CHECK (octet_length("ciphertext") BETWEEN 29 AND 1048576),
    CONSTRAINT "employee_import_credentials_account_count_check" CHECK ("account_count" > 0)
);
-- The cleanup job reads the rows older than credential_ttl_hours.
CREATE INDEX "employee_import_credentials_created_at_idx" ON "employee_import_credentials" ("created_at");

-- +goose Down
-- Removes what the Up part added. Irreversible parts: the rewrite of non-canonical account emails to the
-- canonical form stays; the old number format CHECK is restored, so this Down fails when an employee holds a
-- number from a file that the old shape refuses (delete or renumber those rows first).
DROP TABLE IF EXISTS "employee_import_credentials";
DROP TABLE IF EXISTS "employee_import_batch_companies";
DROP TABLE IF EXISTS "employee_import_rows";
DROP TABLE IF EXISTS "employee_import_batches";
DROP TABLE IF EXISTS "login_identifiers";
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_placeholder_email_check";
DROP INDEX IF EXISTS "accounts_email_lower_key";
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_email_canonical_check";
DROP INDEX IF EXISTS "accounts_default_password_since_idx";
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_locked_for_default_password_check";
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_default_password_since_check";
ALTER TABLE "accounts" DROP COLUMN IF EXISTS "username_changed_at";
ALTER TABLE "accounts" DROP COLUMN IF EXISTS "locked_for_default_password_at";
ALTER TABLE "accounts" DROP COLUMN IF EXISTS "default_password_since";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_employee_number_format_check";
ALTER TABLE "employees" ADD CONSTRAINT "employees_employee_number_format_check" CHECK ("employee_number" ~ '^[A-Z0-9_-]{1,20}[0-9]{9,17}$');
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_resign_date_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_job_level_length_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_employee_class_length_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_grade_length_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_address_residential_length_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_address_id_card_length_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_nik_format_check";
ALTER TABLE "employees" DROP CONSTRAINT IF EXISTS "employees_birth_place_length_check";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "resign_date";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "job_level";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "employee_class";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "grade";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "address_residential";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "address_id_card";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "nik";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "blood_type";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "marital_status";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "religion";
ALTER TABLE "employees" DROP COLUMN IF EXISTS "birth_place";
DROP TYPE IF EXISTS "login_identifier_kind";
DROP TYPE IF EXISTS "blood_type";
DROP TYPE IF EXISTS "marital_status";
DROP TYPE IF EXISTS "religion";
DROP TYPE IF EXISTS "employee_import_source";
DROP TYPE IF EXISTS "employee_import_row_state";
DROP TYPE IF EXISTS "employee_import_status";
