-- +goose Up
-- Announcement module (docs/modules/announcement/data.md; docs/plans/2026-12-22-announcement.md T6, N1).
-- Creates: the enums announcement_version_status and announcement_audience_mode; the tables announcements,
-- announcement_audience_companies, _employee_types, _divisions, _positions, _locations, _employees,
-- announcement_versions, announcement_recipients, announcement_acknowledgements, announcement_reminders,
-- announcement_requests (13 tables); the guard, audience, company-rule, and append-only triggers.
-- It needs UNIQUE (id, account_id) on "employees" from 00025 and 00026.
-- It drops nothing and changes no existing table. It seeds no row: the Settings entries come from the code catalog sync.
-- "updated_at" keeps no database default, as in 00001, 00003, and 00006: a query sets it.
-- Ids are TEXT with a UUID default, as in 00003. Times are TIMESTAMPTZ(3).

-- Values equal the spec enums AnnouncementVersionStatus and AnnouncementAudienceMode
-- (packages/contract/openapi/components/announcement.yaml).
CREATE TYPE "announcement_version_status" AS ENUM ('DRAFT', 'SCHEDULED', 'PUBLISHED', 'SUPERSEDED', 'EXPIRED', 'ARCHIVED');
CREATE TYPE "announcement_audience_mode" AS ENUM ('filters', 'employees');

-- BR6, BR8: the identity of an announcement. The creator is stored with no FK because the actor may be deleted later
-- (as employee_assignments.decided_by_*). The company name is read by join, not stored.
CREATE TABLE "announcements" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "audience_mode" "announcement_audience_mode" NOT NULL,
    -- True when the audience has no company filter (BR7). The deferred trigger below keeps it equal to "no company row".
    "all_companies" BOOLEAN NOT NULL DEFAULT false,
    -- Set once by ClaimRecipientSnapshot at the first publish (BR8). The date is the business date of that publish.
    "recipients_fixed_at" TIMESTAMPTZ(3),
    "recipients_fixed_date" DATE,
    "created_by_account_id" TEXT NOT NULL,
    "created_by_name" VARCHAR(200) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "announcements_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "announcements_employees_mode_check" CHECK (NOT ("audience_mode" = 'employees' AND "all_companies")),
    CONSTRAINT "announcements_recipients_fixed_check" CHECK (("recipients_fixed_at" IS NULL) = ("recipients_fixed_date" IS NULL)),
    CONSTRAINT "announcements_created_by_name_length_check" CHECK (char_length("created_by_name") BETWEEN 1 AND 200)
);

-- The HR list (api.md endpoint 1).
CREATE INDEX "announcements_created_at_id_idx" ON "announcements" ("created_at" DESC, "id");

-- BR6, BR7: the companies of the audience. Always stored: for the mode "employees" they are the companies of the
-- listed employees, derived at the save.
CREATE TABLE "announcement_audience_companies" (
    "announcement_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,

    CONSTRAINT "announcement_audience_companies_pkey" PRIMARY KEY ("announcement_id", "company_id"),
    CONSTRAINT "announcement_audience_companies_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_companies_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- The company scope filter of the list (NOT EXISTS a company outside the access list) and the FK check on companies (D02).
CREATE INDEX "announcement_audience_companies_company_id_idx" ON "announcement_audience_companies" ("company_id");

-- BR6: filter by employee type. The constant column makes the composite FK check the list kind, as employee_assignments does.
CREATE TABLE "announcement_audience_employee_types" (
    "announcement_id" TEXT NOT NULL,
    "employee_type_kind" VARCHAR(50) NOT NULL DEFAULT 'employee_type',
    "employee_type_id" TEXT NOT NULL,

    CONSTRAINT "announcement_audience_employee_types_pkey" PRIMARY KEY ("announcement_id", "employee_type_id"),
    CONSTRAINT "announcement_audience_employee_types_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_employee_types_employee_type_fkey" FOREIGN KEY ("employee_type_kind", "employee_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_employee_types_kind_check" CHECK ("employee_type_kind" = 'employee_type')
);

-- D02: the FK to the reference list (a list item that an audience uses cannot be deleted).
CREATE INDEX "announcement_audience_employee_types_employee_type_idx" ON "announcement_audience_employee_types" ("employee_type_kind", "employee_type_id");

-- BR6: filters by division (with its children), position, and location.
CREATE TABLE "announcement_audience_divisions" (
    "announcement_id" TEXT NOT NULL,
    "division_id" TEXT NOT NULL,

    CONSTRAINT "announcement_audience_divisions_pkey" PRIMARY KEY ("announcement_id", "division_id"),
    CONSTRAINT "announcement_audience_divisions_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_divisions_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE TABLE "announcement_audience_positions" (
    "announcement_id" TEXT NOT NULL,
    "position_id" TEXT NOT NULL,

    CONSTRAINT "announcement_audience_positions_pkey" PRIMARY KEY ("announcement_id", "position_id"),
    CONSTRAINT "announcement_audience_positions_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_positions_position_id_fkey" FOREIGN KEY ("position_id") REFERENCES "positions"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE TABLE "announcement_audience_locations" (
    "announcement_id" TEXT NOT NULL,
    "location_id" TEXT NOT NULL,

    CONSTRAINT "announcement_audience_locations_pkey" PRIMARY KEY ("announcement_id", "location_id"),
    CONSTRAINT "announcement_audience_locations_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_locations_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- D02: the FK checks when a division, position, or location is deleted.
CREATE INDEX "announcement_audience_divisions_division_id_idx" ON "announcement_audience_divisions" ("division_id");
CREATE INDEX "announcement_audience_positions_position_id_idx" ON "announcement_audience_positions" ("position_id");
CREATE INDEX "announcement_audience_locations_location_id_idx" ON "announcement_audience_locations" ("location_id");

-- BR6, BR27: the mode "employees" lists the employees one by one.
CREATE TABLE "announcement_audience_employees" (
    "announcement_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,

    CONSTRAINT "announcement_audience_employees_pkey" PRIMARY KEY ("announcement_id", "employee_id"),
    CONSTRAINT "announcement_audience_employees_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_audience_employees_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- D02: the FK check when an employee is deleted.
CREATE INDEX "announcement_audience_employees_employee_id_idx" ON "announcement_audience_employees" ("employee_id");

-- BR1-BR5, BR12, BR23: one version of an announcement. The statuses, the flags, and the hash are checked below.
CREATE TABLE "announcement_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "announcement_id" TEXT NOT NULL,
    "number" INTEGER NOT NULL,
    "title" VARCHAR(200) NOT NULL,
    "body" TEXT NOT NULL,
    "status" "announcement_version_status" NOT NULL DEFAULT 'DRAFT',
    -- BR1, BR22: the flag "acknowledgement required"; the request sends an explicit value, so the table has no default.
    "ack_required" BOOLEAN NOT NULL,
    "due_date" DATE,
    "display_ends_at" TIMESTAMPTZ(3),
    "publish_at" TIMESTAMPTZ(3),
    "published_at" TIMESTAMPTZ(3),
    -- Lower-case hex SHA-256 of the JSON array [title, body]. Null while DRAFT or SCHEDULED (BR1, BR16).
    "content_hash" CHAR(64),
    -- BR23: {<parameter key>: <Settings version id>} of the parameters that the publish read.
    "settings_versions" JSONB,
    -- The time the version stopped to accept acknowledgements (BR12).
    "ended_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "announcement_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "announcement_versions_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_versions_announcement_id_number_key" UNIQUE ("announcement_id", "number"),
    -- Target of the acknowledgement FK: the version id and its exact hash (BR15, BR16).
    CONSTRAINT "announcement_versions_announcement_id_id_content_hash_key" UNIQUE ("announcement_id", "id", "content_hash"),
    -- BR1, BR26: limits of the text.
    CONSTRAINT "announcement_versions_title_length_check" CHECK (char_length("title") BETWEEN 1 AND 200),
    CONSTRAINT "announcement_versions_body_length_check" CHECK (char_length("body") BETWEEN 1 AND 20000),
    CONSTRAINT "announcement_versions_number_check" CHECK ("number" > 0),
    -- BR1, BR22: a due date needs the flag.
    CONSTRAINT "announcement_versions_due_date_check" CHECK ("due_date" IS NULL OR "ack_required"),
    CONSTRAINT "announcement_versions_content_hash_format_check" CHECK ("content_hash" IS NULL OR "content_hash" ~ '^[0-9a-f]{64}$'),
    -- BR1, BR2, BR12, BR23, L223: the status says which fields are set, so no backfill is needed.
    CONSTRAINT "announcement_versions_status_fields_check" CHECK (
        ("status" = 'DRAFT'
            AND "publish_at" IS NULL AND "published_at" IS NULL AND "content_hash" IS NULL
            AND "settings_versions" IS NULL AND "ended_at" IS NULL)
        OR ("status" = 'SCHEDULED'
            AND "publish_at" IS NOT NULL AND "published_at" IS NULL AND "content_hash" IS NULL
            AND "settings_versions" IS NULL AND "ended_at" IS NULL)
        OR ("status" IN ('PUBLISHED', 'SUPERSEDED', 'EXPIRED', 'ARCHIVED')
            AND "published_at" IS NOT NULL AND "content_hash" IS NOT NULL
            AND "display_ends_at" IS NOT NULL AND "settings_versions" IS NOT NULL)
    ),
    -- BR12: "ended_at" is set only for EXPIRED and ARCHIVED.
    CONSTRAINT "announcement_versions_ended_at_check" CHECK ("ended_at" IS NULL OR "status" IN ('EXPIRED', 'ARCHIVED')),
    -- BR1, BR16, S13: the stored hash is always the hash of the stored text, whatever code wrote the row.
    CONSTRAINT "announcement_versions_content_hash_matches_content" CHECK (
        "content_hash" IS NULL
        OR "content_hash" = encode(sha256(convert_to(jsonb_build_array("title", "body")::text, 'UTF8')), 'hex')
    )
);

-- BR4: one current published version, and at most one open (DRAFT or SCHEDULED) version beyond it.
CREATE UNIQUE INDEX "announcement_versions_one_published" ON "announcement_versions" ("announcement_id") WHERE "status" = 'PUBLISHED';
CREATE UNIQUE INDEX "announcement_versions_one_open_draft" ON "announcement_versions" ("announcement_id") WHERE "status" IN ('DRAFT', 'SCHEDULED');
CREATE INDEX "announcement_versions_announcement_id_number_idx" ON "announcement_versions" ("announcement_id", "number" DESC);
-- The expiry job and the schedule job (flow.md → Jobs).
CREATE INDEX "announcement_versions_display_ends_at_idx" ON "announcement_versions" ("display_ends_at") WHERE "status" = 'PUBLISHED';
CREATE INDEX "announcement_versions_publish_at_idx" ON "announcement_versions" ("publish_at") WHERE "status" = 'SCHEDULED';

-- BR8, BR9: the recipient snapshot, one row per employee, fixed once and never changed.
CREATE TABLE "announcement_recipients" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "announcement_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "announcement_recipients_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "announcement_recipients_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_recipients_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- Also serves the recipient page by announcement and the recipient count.
    CONSTRAINT "announcement_recipients_announcement_id_employee_id_key" UNIQUE ("announcement_id", "employee_id"),
    -- Target of the acknowledgement FK: the recipient row is of the same announcement and the same employee.
    CONSTRAINT "announcement_recipients_announcement_id_id_employee_id_key" UNIQUE ("announcement_id", "id", "employee_id")
);

-- The own list (ListOwnAnnouncements) and the FK check when an employee is deleted.
CREATE INDEX "announcement_recipients_employee_id_announcement_id_idx" ON "announcement_recipients" ("employee_id", "announcement_id");

-- BR15, BR16, BR17: one acknowledgement of one recipient for one version. "employee_id" and "account_id" are stored from
-- the recipient row and the token account, so both composite FKs always apply. "content_hash" is copied from the
-- version on purpose: the composite FK then proves the exact text.
CREATE TABLE "announcement_acknowledgements" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "announcement_id" TEXT NOT NULL,
    "version_id" TEXT NOT NULL,
    "recipient_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "account_id" TEXT NOT NULL,
    "content_hash" CHAR(64) NOT NULL,
    -- Server time of the acknowledgement.
    "acknowledged_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "announcement_acknowledgements_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "announcement_acknowledgements_recipient_id_version_id_key" UNIQUE ("recipient_id", "version_id"),
    -- The recipient belongs to the same announcement and the same employee.
    CONSTRAINT "announcement_acknowledgements_recipient_fkey" FOREIGN KEY ("announcement_id", "recipient_id", "employee_id") REFERENCES "announcement_recipients"("announcement_id", "id", "employee_id") ON DELETE RESTRICT ON UPDATE RESTRICT,
    -- The account is the account of the recipient employee.
    CONSTRAINT "announcement_acknowledgements_employee_account_fkey" FOREIGN KEY ("employee_id", "account_id") REFERENCES "employees"("id", "account_id") ON DELETE RESTRICT ON UPDATE RESTRICT,
    -- The version belongs to the same announcement and has exactly this hash.
    CONSTRAINT "announcement_acknowledgements_version_fkey" FOREIGN KEY ("announcement_id", "version_id", "content_hash") REFERENCES "announcement_versions"("announcement_id", "id", "content_hash") ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT "announcement_acknowledgements_content_hash_format_check" CHECK ("content_hash" ~ '^[0-9a-f]{64}$')
);

-- The counts, the pending and acknowledged filters, and the reminder anti-join.
CREATE INDEX "announcement_acknowledgements_version_id_recipient_id_idx" ON "announcement_acknowledgements" ("version_id", "recipient_id");
-- D02: the FK check when an employee is deleted.
CREATE INDEX "announcement_acknowledgements_employee_account_idx" ON "announcement_acknowledgements" ("employee_id", "account_id");

-- BR22: the log of sent reminders. The primary key makes the reminder job idempotent.
CREATE TABLE "announcement_reminders" (
    "version_id" TEXT NOT NULL,
    "recipient_id" TEXT NOT NULL,
    "offset_days" INTEGER NOT NULL,
    "sent_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "announcement_reminders_pkey" PRIMARY KEY ("version_id", "recipient_id", "offset_days"),
    CONSTRAINT "announcement_reminders_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "announcement_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_reminders_recipient_id_fkey" FOREIGN KEY ("recipient_id") REFERENCES "announcement_recipients"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "announcement_reminders_offset_days_check" CHECK ("offset_days" BETWEEN 0 AND 30)
);

-- BR14, S11: idempotency of publish, schedule, expire, and archive. The pair (actor, key) is the scope, as employee_create_requests.
-- The row is inserted in the same transaction as the effect, so a failed request leaves no row.
-- "version_id" names the version that the request acted on, so a replay returns the stored result.
CREATE TABLE "announcement_requests" (
    "actor_account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "action" VARCHAR(20) NOT NULL,
    "announcement_id" TEXT NOT NULL,
    "version_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "announcement_requests_pkey" PRIMARY KEY ("actor_account_id", "idempotency_key"),
    CONSTRAINT "announcement_requests_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    -- CASCADE (not RESTRICT): a request row is a replay log, not a record. Without it, "schedule, cancel the
    -- schedule, delete the first DRAFT" would fail on the request row of the schedule.
    CONSTRAINT "announcement_requests_announcement_id_fkey" FOREIGN KEY ("announcement_id") REFERENCES "announcements"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "announcement_requests_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "announcement_versions"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "announcement_requests_action_check" CHECK ("action" IN ('publish', 'schedule', 'expire', 'archive'))
);

CREATE INDEX "announcement_requests_announcement_id_idx" ON "announcement_requests" ("announcement_id");
CREATE INDEX "announcement_requests_version_id_idx" ON "announcement_requests" ("version_id");
-- The 90-day retention delete reads by age (data.md → Delete strategy).
CREATE INDEX "announcement_requests_created_at_idx" ON "announcement_requests" ("created_at");

-- BR2, BR3, D12, D13: the guard of the version rows. It allows only the status pairs of BR2 and freezes every field that a
-- status freezes, so no code path can edit a published text, and a publish can carry the publish fields and nothing else.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "announcement_versions_guard"() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  both_draft BOOLEAN := OLD."status" = 'DRAFT' AND NEW."status" = 'DRAFT';
  publishing BOOLEAN := NEW."status" = 'PUBLISHED' AND OLD."status" IN ('DRAFT', 'SCHEDULED');
BEGIN
  IF NEW."id" IS DISTINCT FROM OLD."id" OR NEW."announcement_id" IS DISTINCT FROM OLD."announcement_id"
     OR NEW."number" IS DISTINCT FROM OLD."number" OR NEW."created_at" IS DISTINCT FROM OLD."created_at" THEN
    RAISE EXCEPTION 'announcement_versions: id, announcement_id, number, and created_at never change'
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  IF NEW."status" <> OLD."status" AND NOT (
       (OLD."status" = 'DRAFT' AND NEW."status" IN ('PUBLISHED', 'SCHEDULED'))
    OR (OLD."status" = 'SCHEDULED' AND NEW."status" IN ('PUBLISHED', 'DRAFT'))
    OR (OLD."status" = 'PUBLISHED' AND NEW."status" IN ('SUPERSEDED', 'EXPIRED'))
    OR (OLD."status" = 'EXPIRED' AND NEW."status" = 'ARCHIVED')
  ) THEN
    RAISE EXCEPTION 'announcement_versions: the status change % to % is not allowed', OLD."status", NEW."status"
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  -- The text and the flags change only in a DRAFT that stays a DRAFT.
  IF NOT both_draft AND (
       NEW."title" IS DISTINCT FROM OLD."title" OR NEW."body" IS DISTINCT FROM OLD."body"
    OR NEW."ack_required" IS DISTINCT FROM OLD."ack_required" OR NEW."due_date" IS DISTINCT FROM OLD."due_date"
  ) THEN
    RAISE EXCEPTION 'announcement_versions: title, body, ack_required, and due_date change only in a DRAFT'
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  -- The display end changes in a DRAFT, or is set from null by the move to PUBLISHED.
  IF NEW."display_ends_at" IS DISTINCT FROM OLD."display_ends_at"
     AND NOT both_draft AND NOT (publishing AND OLD."display_ends_at" IS NULL) THEN
    RAISE EXCEPTION 'announcement_versions: display_ends_at is frozen'
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  -- publish_at is set only by DRAFT to SCHEDULED and cleared only by SCHEDULED to DRAFT.
  IF NEW."publish_at" IS DISTINCT FROM OLD."publish_at" AND NOT (
       (OLD."status" = 'DRAFT' AND NEW."status" = 'SCHEDULED' AND OLD."publish_at" IS NULL)
    OR (OLD."status" = 'SCHEDULED' AND NEW."status" = 'DRAFT' AND NEW."publish_at" IS NULL)
  ) THEN
    RAISE EXCEPTION 'announcement_versions: publish_at changes only when a version is scheduled or unscheduled'
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  -- The publish fields are set from null, in the same update, only by the move to PUBLISHED.
  IF (NEW."published_at" IS DISTINCT FROM OLD."published_at" OR NEW."content_hash" IS DISTINCT FROM OLD."content_hash"
      OR NEW."settings_versions" IS DISTINCT FROM OLD."settings_versions")
     AND NOT (publishing AND OLD."published_at" IS NULL AND OLD."content_hash" IS NULL AND OLD."settings_versions" IS NULL) THEN
    RAISE EXCEPTION 'announcement_versions: published_at, content_hash, and settings_versions are set once, by the publish'
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  -- ended_at is set only by PUBLISHED to EXPIRED.
  IF NEW."ended_at" IS DISTINCT FROM OLD."ended_at" AND NOT (
       OLD."status" = 'PUBLISHED' AND NEW."status" = 'EXPIRED' AND OLD."ended_at" IS NULL
  ) THEN
    RAISE EXCEPTION 'announcement_versions: ended_at is set only when a version expires'
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_versions_guard';
  END IF;

  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "announcement_versions_guard"
BEFORE UPDATE ON "announcement_versions"
FOR EACH ROW EXECUTE FUNCTION "announcement_versions_guard"();

-- BR9, BR10: before the first publish HR changes the audience freely; after it (recipients_fixed_at is set) never.
-- The announcement row is read FOR SHARE, so a claim that sets recipients_fixed_at waits for an open audience write,
-- and an audience write waits for an open claim (L321, L457).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "announcement_audience_locked"() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  target_id TEXT;
  fixed_at TIMESTAMPTZ;
BEGIN
  IF TG_OP = 'UPDATE' AND NEW."announcement_id" IS DISTINCT FROM OLD."announcement_id" THEN
    RAISE EXCEPTION '% : announcement_id never changes', TG_TABLE_NAME
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_audience_locked';
  END IF;
  IF TG_OP = 'DELETE' THEN
    target_id := OLD."announcement_id";
  ELSE
    target_id := NEW."announcement_id";
  END IF;
  SELECT "recipients_fixed_at" INTO fixed_at FROM "announcements" WHERE "id" = target_id FOR SHARE;
  IF fixed_at IS NOT NULL THEN
    RAISE EXCEPTION '% : the audience is locked after the recipients are fixed (% refused)', TG_TABLE_NAME, TG_OP
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'announcement_audience_locked';
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "announcement_audience_locked" BEFORE INSERT OR UPDATE OR DELETE ON "announcement_audience_companies"
FOR EACH ROW EXECUTE FUNCTION "announcement_audience_locked"();
CREATE TRIGGER "announcement_audience_locked" BEFORE INSERT OR UPDATE OR DELETE ON "announcement_audience_employee_types"
FOR EACH ROW EXECUTE FUNCTION "announcement_audience_locked"();
CREATE TRIGGER "announcement_audience_locked" BEFORE INSERT OR UPDATE OR DELETE ON "announcement_audience_divisions"
FOR EACH ROW EXECUTE FUNCTION "announcement_audience_locked"();
CREATE TRIGGER "announcement_audience_locked" BEFORE INSERT OR UPDATE OR DELETE ON "announcement_audience_positions"
FOR EACH ROW EXECUTE FUNCTION "announcement_audience_locked"();
CREATE TRIGGER "announcement_audience_locked" BEFORE INSERT OR UPDATE OR DELETE ON "announcement_audience_locations"
FOR EACH ROW EXECUTE FUNCTION "announcement_audience_locked"();
CREATE TRIGGER "announcement_audience_locked" BEFORE INSERT OR UPDATE OR DELETE ON "announcement_audience_employees"
FOR EACH ROW EXECUTE FUNCTION "announcement_audience_locked"();

-- BR6, BR7: at commit, "all_companies" is true exactly when the announcement has no company row.
-- A deferred constraint trigger, because the company rows and the announcement row are written in one transaction.
-- An announcement that no longer exists (the delete of a first DRAFT) passes.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "announcement_audience_companies_rule"() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  target_id TEXT;
  every_company BOOLEAN;
  company_rows INTEGER;
BEGIN
  IF TG_TABLE_NAME = 'announcements' THEN
    target_id := COALESCE(NEW."id", OLD."id");
  ELSE
    target_id := COALESCE(NEW."announcement_id", OLD."announcement_id");
  END IF;
  SELECT "all_companies" INTO every_company FROM "announcements" WHERE "id" = target_id;
  IF NOT FOUND THEN
    RETURN NULL;
  END IF;
  SELECT count(*) INTO company_rows FROM "announcement_audience_companies" WHERE "announcement_id" = target_id;
  IF every_company <> (company_rows = 0) THEN
    RAISE EXCEPTION 'announcement %: all_companies must be true exactly when no company row exists', target_id
      USING ERRCODE = 'check_violation', CONSTRAINT = 'announcement_audience_companies_rule';
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER "announcement_audience_companies_rule" AFTER INSERT OR UPDATE OR DELETE ON "announcement_audience_companies"
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION "announcement_audience_companies_rule"();
CREATE CONSTRAINT TRIGGER "announcement_audience_companies_rule" AFTER INSERT OR UPDATE OF "all_companies" ON "announcements"
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION "announcement_audience_companies_rule"();

-- BR9, BR16, S17, AB10: the recipients and the acknowledgements never change and never go away
-- (the pattern of employee_status_history_append_only in 00006).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "announcement_append_only"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only (% refused)', TG_TABLE_NAME, TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "announcement_recipients_append_only" BEFORE UPDATE OR DELETE ON "announcement_recipients"
FOR EACH ROW EXECUTE FUNCTION "announcement_append_only"();
CREATE TRIGGER "announcement_acknowledgements_append_only" BEFORE UPDATE OR DELETE ON "announcement_acknowledgements"
FOR EACH ROW EXECUTE FUNCTION "announcement_append_only"();

-- +goose Down
-- Reverse order of the FKs. A trigger goes with its table; each function is dropped after its triggers.
DROP TABLE IF EXISTS "announcement_requests";
DROP TABLE IF EXISTS "announcement_reminders";
DROP TABLE IF EXISTS "announcement_acknowledgements";
DROP TABLE IF EXISTS "announcement_recipients";
DROP TABLE IF EXISTS "announcement_versions";
DROP TABLE IF EXISTS "announcement_audience_employees";
DROP TABLE IF EXISTS "announcement_audience_locations";
DROP TABLE IF EXISTS "announcement_audience_positions";
DROP TABLE IF EXISTS "announcement_audience_divisions";
DROP TABLE IF EXISTS "announcement_audience_employee_types";
DROP TABLE IF EXISTS "announcement_audience_companies";
DROP TABLE IF EXISTS "announcements";

DROP FUNCTION IF EXISTS "announcement_append_only"();
DROP FUNCTION IF EXISTS "announcement_audience_companies_rule"();
DROP FUNCTION IF EXISTS "announcement_audience_locked"();
DROP FUNCTION IF EXISTS "announcement_versions_guard"();

DROP TYPE IF EXISTS "announcement_audience_mode";
DROP TYPE IF EXISTS "announcement_version_status";
