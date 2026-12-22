-- +goose Up
-- Privacy notice module (docs/modules/privacy-notice/data.md; docs/plans/2026-12-22-calendar-privacy.md T5).
-- Creates: 3 enum types, 10 new tables, 3 trigger functions and their triggers. It changes no existing object
-- and seeds no row (the counter row and the list kind privacy_change_category come in 00017, L072).
-- Conventions of 00003 and 00006: TEXT ids with a UUID default, TIMESTAMPTZ(3), "updated_at" without a default,
-- named constraints and indexes (D13), and the append-only trigger of employee_status_history.
-- Actor account ids (author, decider, actor, acknowledging account) carry no FK: the record outlives the account.

CREATE TYPE "privacy_notice_status" AS ENUM ('DRAFT', 'IN_REVIEW', 'PUBLISHED');
CREATE TYPE "privacy_notice_step_status" AS ENUM ('WAITING', 'APPROVED', 'REJECTED', 'SKIPPED');
CREATE TYPE "privacy_notice_decision_kind" AS ENUM ('APPROVED', 'REJECTED');

-- BR1, BR2, BR3, BR7. Delete strategy (D11): a hard delete only for a draft with version_no IS NULL and no step row;
-- the RESTRICT foreign keys of the child tables enforce the "no step row" part.
CREATE TABLE "privacy_notice_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "version_no" INTEGER,
    "title" VARCHAR(200) NOT NULL,
    "body" TEXT NOT NULL,
    "status" "privacy_notice_status" NOT NULL DEFAULT 'DRAFT',
    "submit_round" INTEGER NOT NULL DEFAULT 0,
    "material" BOOLEAN,
    "content_hash" VARCHAR(64),
    "author_account_id" TEXT NOT NULL,
    "submitted_at" TIMESTAMPTZ(3),
    "published_at" TIMESTAMPTZ(3),
    -- BR3: the workflow version is frozen at the first submit; a used version is never removed.
    "workflow_version_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "privacy_notice_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "privacy_notice_versions_workflow_version_id_fkey" FOREIGN KEY ("workflow_version_id") REFERENCES "workflow_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_versions_version_no_check" CHECK ("version_no" IS NULL OR "version_no" > 0),
    CONSTRAINT "privacy_notice_versions_title_length_check" CHECK (char_length("title") BETWEEN 1 AND 200),
    CONSTRAINT "privacy_notice_versions_title_not_blank_check" CHECK ("title" ~ '[^[:space:]]'),
    -- BR20
    CONSTRAINT "privacy_notice_versions_body_length_check" CHECK (char_length("body") BETWEEN 1 AND 20000),
    CONSTRAINT "privacy_notice_versions_body_not_blank_check" CHECK ("body" ~ '[^[:space:]]'),
    CONSTRAINT "privacy_notice_versions_submit_round_check" CHECK ("submit_round" >= 0),
    CONSTRAINT "privacy_notice_versions_content_hash_check" CHECK ("content_hash" IS NULL OR "content_hash" ~ '^[0-9a-f]{64}$'),
    -- Only a DRAFT may lack the submit data.
    CONSTRAINT "privacy_notice_versions_submitted_check" CHECK (
        "status" = 'DRAFT'
        OR ("version_no" IS NOT NULL AND "material" IS NOT NULL AND "content_hash" IS NOT NULL AND "workflow_version_id" IS NOT NULL)
    ),
    CONSTRAINT "privacy_notice_versions_published_at_check" CHECK (("status" = 'PUBLISHED') = ("published_at" IS NOT NULL))
);

-- BR1: the number is unique. Postgres allows many NULLs in a unique index.
CREATE UNIQUE INDEX "privacy_notice_versions_version_no_key" ON "privacy_notice_versions" ("version_no");
CREATE INDEX "privacy_notice_versions_status_idx" ON "privacy_notice_versions" ("status");
CREATE INDEX "privacy_notice_versions_author_account_id_idx" ON "privacy_notice_versions" ("author_account_id");
CREATE INDEX "privacy_notice_versions_workflow_version_id_idx" ON "privacy_notice_versions" ("workflow_version_id") WHERE "workflow_version_id" IS NOT NULL;

-- BR2, BR7: the text and the hash of a published version never change.
-- +goose StatementBegin
CREATE FUNCTION "privacy_notice_versions_published_immutable"() RETURNS trigger AS $$
BEGIN
    IF OLD."status" = 'PUBLISHED'
       AND (NEW."title" IS DISTINCT FROM OLD."title"
            OR NEW."body" IS DISTINCT FROM OLD."body"
            OR NEW."content_hash" IS DISTINCT FROM OLD."content_hash") THEN
        RAISE EXCEPTION 'privacy_notice_versions: title, body, and content_hash of a published version are immutable'
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER "privacy_notice_versions_published_immutable"
    BEFORE UPDATE ON "privacy_notice_versions"
    FOR EACH ROW EXECUTE FUNCTION "privacy_notice_versions_published_immutable"();

-- BR1: one row. The primary key is the constant true, so a second row is impossible.
-- The submit locks this row, increments it, and assigns the number in one transaction. 00017 inserts the row.
CREATE TABLE "privacy_notice_counter" (
    "singleton" BOOLEAN NOT NULL DEFAULT true,
    "last_no" INTEGER NOT NULL DEFAULT 0,

    CONSTRAINT "privacy_notice_counter_pkey" PRIMARY KEY ("singleton"),
    CONSTRAINT "privacy_notice_counter_singleton_check" CHECK ("singleton"),
    CONSTRAINT "privacy_notice_counter_last_no_check" CHECK ("last_no" >= 0)
);

-- BR2: the service refuses a change to the three audience tables when the version is not DRAFT, under the
-- conditional update of the version (data.md chooses the service check, no trigger).
CREATE TABLE "privacy_notice_version_companies" (
    "version_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,

    CONSTRAINT "privacy_notice_version_companies_pkey" PRIMARY KEY ("version_id", "company_id"),
    CONSTRAINT "privacy_notice_version_companies_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_version_companies_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "privacy_notice_version_companies_company_id_idx" ON "privacy_notice_version_companies" ("company_id");

CREATE TABLE "privacy_notice_version_employee_types" (
    "version_id" TEXT NOT NULL,
    "employee_type_kind" VARCHAR(50) NOT NULL DEFAULT 'employee_type',
    "employee_type_id" TEXT NOT NULL,

    CONSTRAINT "privacy_notice_version_employee_types_pkey" PRIMARY KEY ("version_id", "employee_type_id"),
    CONSTRAINT "privacy_notice_version_employee_types_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_version_employee_types_kind_check" CHECK ("employee_type_kind" = 'employee_type'),
    CONSTRAINT "privacy_notice_version_employee_types_type_fkey" FOREIGN KEY ("employee_type_kind", "employee_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "privacy_notice_version_employee_types_type_idx" ON "privacy_notice_version_employee_types" ("employee_type_kind", "employee_type_id");

CREATE TABLE "privacy_notice_version_categories" (
    "version_id" TEXT NOT NULL,
    "category_kind" VARCHAR(50) NOT NULL DEFAULT 'privacy_change_category',
    "category_id" TEXT NOT NULL,

    CONSTRAINT "privacy_notice_version_categories_pkey" PRIMARY KEY ("version_id", "category_id"),
    CONSTRAINT "privacy_notice_version_categories_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_version_categories_kind_check" CHECK ("category_kind" = 'privacy_change_category'),
    CONSTRAINT "privacy_notice_version_categories_category_fkey" FOREIGN KEY ("category_kind", "category_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "privacy_notice_version_categories_category_idx" ON "privacy_notice_version_categories" ("category_kind", "category_id");

-- BR4, BR5: the steps copied at submit, per round. The conditional update decides one step, so no extra unique index.
CREATE TABLE "privacy_notice_steps" (
    "version_id" TEXT NOT NULL,
    "round" INTEGER NOT NULL,
    "step_order" SMALLINT NOT NULL,
    "approver_permission" VARCHAR(100) NOT NULL,
    "escalation_permission" VARCHAR(100),
    "time_limit_hours" INTEGER,
    "status" "privacy_notice_step_status" NOT NULL,
    "due_at" TIMESTAMPTZ(3),
    -- Copy of the version author for the check below (BR4, data.md Normalization).
    "author_account_id" TEXT NOT NULL,
    "decided_by" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "escalated_at" TIMESTAMPTZ(3),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "privacy_notice_steps_pkey" PRIMARY KEY ("version_id", "round", "step_order"),
    CONSTRAINT "privacy_notice_steps_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_steps_round_check" CHECK ("round" > 0),
    CONSTRAINT "privacy_notice_steps_step_order_check" CHECK ("step_order" > 0),
    CONSTRAINT "privacy_notice_steps_time_limit_check" CHECK ("time_limit_hours" IS NULL OR "time_limit_hours" > 0),
    CONSTRAINT "privacy_notice_steps_author_not_decider_check" CHECK ("decided_by" IS DISTINCT FROM "author_account_id"),
    CONSTRAINT "privacy_notice_steps_decided_by_check" CHECK (("status" IN ('APPROVED', 'REJECTED')) = ("decided_by" IS NOT NULL))
);

-- BR22: append-only history of decisions.
CREATE TABLE "privacy_notice_decisions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "version_id" TEXT NOT NULL,
    "round" INTEGER NOT NULL,
    "step_order" SMALLINT NOT NULL,
    "actor_account_id" TEXT NOT NULL,
    "decision" "privacy_notice_decision_kind" NOT NULL,
    "reason" VARCHAR(500),
    "decided_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "privacy_notice_decisions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "privacy_notice_decisions_step_fkey" FOREIGN KEY ("version_id", "round", "step_order") REFERENCES "privacy_notice_steps"("version_id", "round", "step_order") ON DELETE RESTRICT ON UPDATE RESTRICT,
    -- BR4: one decision per step. This unique index also serves the foreign key.
    CONSTRAINT "privacy_notice_decisions_step_key" UNIQUE ("version_id", "round", "step_order"),
    CONSTRAINT "privacy_notice_decisions_reason_length_check" CHECK ("reason" IS NULL OR char_length("reason") <= 500),
    -- A rejection needs a reason that is not blank.
    CONSTRAINT "privacy_notice_decisions_reason_required_check" CHECK ("decision" <> 'REJECTED' OR ("reason" IS NOT NULL AND "reason" ~ '[^[:space:]]'))
);

-- BR14: append-only proof of acknowledgement.
CREATE TABLE "privacy_notice_acknowledgements" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "version_id" TEXT NOT NULL,
    -- Copy of the version hash on purpose: the proof of the exact text (data.md Normalization).
    "content_hash" VARCHAR(64) NOT NULL,
    -- No FK: the proof stays if the account is removed.
    "account_id" TEXT NOT NULL,
    "acknowledged_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "privacy_notice_acknowledgements_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "privacy_notice_acknowledgements_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_acknowledgements_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_acknowledgements_employee_version_key" UNIQUE ("employee_id", "version_id"),
    CONSTRAINT "privacy_notice_acknowledgements_content_hash_check" CHECK ("content_hash" ~ '^[0-9a-f]{64}$')
);

-- The counts read by version.
CREATE INDEX "privacy_notice_acknowledgements_version_id_idx" ON "privacy_notice_acknowledgements" ("version_id");

-- BR22, BR14: refuse update and delete on the two append-only tables.
-- +goose StatementBegin
CREATE FUNCTION "privacy_notice_append_only"() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER "privacy_notice_decisions_append_only"
    BEFORE UPDATE OR DELETE ON "privacy_notice_decisions"
    FOR EACH ROW EXECUTE FUNCTION "privacy_notice_append_only"();

CREATE TRIGGER "privacy_notice_acknowledgements_append_only"
    BEFORE UPDATE OR DELETE ON "privacy_notice_acknowledgements"
    FOR EACH ROW EXECUTE FUNCTION "privacy_notice_append_only"();

-- BR13: defense in depth. An insert must carry the hash of the PUBLISHED version it points to.
-- +goose StatementBegin
CREATE FUNCTION "privacy_notice_acknowledgements_hash_match"() RETURNS trigger AS $$
DECLARE
    version_status "privacy_notice_status";
    version_hash VARCHAR(64);
BEGIN
    SELECT "status", "content_hash" INTO version_status, version_hash
    FROM "privacy_notice_versions" WHERE "id" = NEW."version_id";
    IF version_status IS DISTINCT FROM 'PUBLISHED' OR version_hash IS DISTINCT FROM NEW."content_hash" THEN
        RAISE EXCEPTION 'privacy_notice_acknowledgements: content_hash does not match the published version'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER "privacy_notice_acknowledgements_hash_match"
    BEFORE INSERT ON "privacy_notice_acknowledgements"
    FOR EACH ROW EXECUTE FUNCTION "privacy_notice_acknowledgements_hash_match"();

-- S11, BR23: idempotency of a submit; same pattern as settings_requests.
CREATE TABLE "privacy_notice_requests" (
    "account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "version_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "privacy_notice_requests_pkey" PRIMARY KEY ("account_id", "idempotency_key"),
    CONSTRAINT "privacy_notice_requests_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "privacy_notice_requests_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "privacy_notice_requests_version_id_idx" ON "privacy_notice_requests" ("version_id");

-- BR16, AC27: notification dedupe. The publish job inserts with ON CONFLICT DO NOTHING.
CREATE TABLE "privacy_notice_notices" (
    "version_id" TEXT NOT NULL,
    "account_id" TEXT NOT NULL,
    "sent_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "privacy_notice_notices_pkey" PRIMARY KEY ("version_id", "account_id"),
    CONSTRAINT "privacy_notice_notices_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "privacy_notice_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- +goose Down
DROP TABLE IF EXISTS "privacy_notice_notices";
DROP TABLE IF EXISTS "privacy_notice_requests";
DROP TRIGGER IF EXISTS "privacy_notice_acknowledgements_hash_match" ON "privacy_notice_acknowledgements";
DROP TRIGGER IF EXISTS "privacy_notice_acknowledgements_append_only" ON "privacy_notice_acknowledgements";
DROP TRIGGER IF EXISTS "privacy_notice_decisions_append_only" ON "privacy_notice_decisions";
DROP TABLE IF EXISTS "privacy_notice_acknowledgements";
DROP TABLE IF EXISTS "privacy_notice_decisions";
DROP TABLE IF EXISTS "privacy_notice_steps";
DROP TABLE IF EXISTS "privacy_notice_version_categories";
DROP TABLE IF EXISTS "privacy_notice_version_employee_types";
DROP TABLE IF EXISTS "privacy_notice_version_companies";
DROP TABLE IF EXISTS "privacy_notice_counter";
DROP TRIGGER IF EXISTS "privacy_notice_versions_published_immutable" ON "privacy_notice_versions";
DROP TABLE IF EXISTS "privacy_notice_versions";
DROP FUNCTION IF EXISTS "privacy_notice_acknowledgements_hash_match"();
DROP FUNCTION IF EXISTS "privacy_notice_append_only"();
DROP FUNCTION IF EXISTS "privacy_notice_versions_published_immutable"();
DROP TYPE IF EXISTS "privacy_notice_decision_kind";
DROP TYPE IF EXISTS "privacy_notice_step_status";
DROP TYPE IF EXISTS "privacy_notice_status";
