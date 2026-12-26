-- +goose Up
-- Permohonan tables (docs/modules/permohonan/data.md; docs/plans/2026-12-24-time-off.md T7, N3).
-- Creates five enums, the request header, three 1:1 detail tables, the steps, the day claims, the cancellation
-- days, the attachments, and the command (idempotency) table. It changes no existing object.
-- The enum "attendance_request_kind" already exists (00039). This file reuses it and never creates it again.
-- Ids are TEXT with a UUID default, as 00044 does. Times are TIMESTAMPTZ(3). A date is a DATE (local business date).
-- Delete strategy (D11, data.md "Delete strategy"): no table is ever deleted from. Requests and steps change status.
-- Day claims get "released_at". Attachments stay (a sick letter is evidence). Every FK is ON DELETE RESTRICT (S13).
-- Detail tables and day-claim tables have no ON DELETE CASCADE: a request is never deleted.
-- btree_gist comes from 00003 (the exclusion constraint on the day claims needs it).
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- One CREATE TYPE per enum: the parity script (scripts/parity/enum-parity.ts) reads CREATE TYPE.
CREATE TYPE "permohonan_kind" AS ENUM ('TIME_OFF', 'DAY_CHANGE', 'ATTENDANCE', 'CANCELLATION');
CREATE TYPE "permohonan_status" AS ENUM ('PENDING', 'APPROVED', 'REJECTED', 'CANCELLED', 'EXPIRED');
CREATE TYPE "permohonan_step_status" AS ENUM ('WAITING', 'APPROVED', 'REJECTED', 'SKIPPED', 'EXPIRED', 'CANCELLED');
CREATE TYPE "permohonan_approver_kind" AS ENUM ('ATASAN', 'KEY');
CREATE TYPE "permohonan_day_part" AS ENUM ('FULL', 'MORNING', 'AFTERNOON');

-- The header of every request (BR1, BR7).
CREATE TABLE "permohonan_requests" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    -- "PMH-" plus 8 hex digits, as the import batch reference (IMP-). The service retries on a unique violation (D03).
    "reference" VARCHAR(12) NOT NULL,
    "employee_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,
    "kind" "permohonan_kind" NOT NULL,
    "status" "permohonan_status" NOT NULL DEFAULT 'PENDING',
    -- The step that decides now. Null when no step waits (an APPROVED request).
    "current_step_order" INTEGER,
    -- The workflow version in force on the submit date (BR2). A later version never changes a request in flight.
    "workflow_version_id" TEXT NOT NULL,
    "submitted_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    -- The local business date of the submit (BR3: the Atasan is read on this date).
    "submit_date" DATE NOT NULL,
    -- The free-text reason of the form (all kinds). Null when the employee sends none.
    "reason" VARCHAR(1000),
    "previous_request_id" TEXT,
    "cancels_request_id" TEXT,
    "created_by_account_id" TEXT NOT NULL,
    -- HR on behalf (BR11): both columns are set together, or both are null.
    "created_on_behalf_by" TEXT,
    "on_behalf_reason" VARCHAR(1000),
    -- Idempotency of the create route (S11). The other commands use "permohonan_commands".
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" VARCHAR(128) NOT NULL,
    "decided_at" TIMESTAMPTZ(3),
    "cancelled_at" TIMESTAMPTZ(3),
    "expired_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "permohonan_requests_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "permohonan_requests_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_requests_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_requests_workflow_version_id_fkey" FOREIGN KEY ("workflow_version_id") REFERENCES "workflow_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_requests_previous_request_id_fkey" FOREIGN KEY ("previous_request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_requests_cancels_request_id_fkey" FOREIGN KEY ("cancels_request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_requests_created_by_account_id_fkey" FOREIGN KEY ("created_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_requests_created_on_behalf_by_fkey" FOREIGN KEY ("created_on_behalf_by") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The target of the composite FK of "permohonan_cancellation_days": the target request of a claim must be
    -- the request that the cancellation header cancels. "id" is already unique, so this key adds no new rule.
    CONSTRAINT "permohonan_requests_id_cancels_request_id_key" UNIQUE ("id", "cancels_request_id"),
    -- The target of the composite FKs of "permohonan_attendance" and "permohonan_day_claims" (D13): a detail row or a
    -- claim names the employee of its header, never another one.
    CONSTRAINT "permohonan_requests_id_employee_id_key" UNIQUE ("id", "employee_id"),
    CONSTRAINT "permohonan_requests_reference_check" CHECK ("reference" ~ '^PMH-[0-9A-F]{8}$'),
    CONSTRAINT "permohonan_requests_current_step_order_check" CHECK ("current_step_order" IS NULL OR "current_step_order" >= 1),
    -- Data rules: an approved request has no current step.
    CONSTRAINT "permohonan_requests_approved_no_current_step_check" CHECK ("status" <> 'APPROVED' OR "current_step_order" IS NULL),
    -- BR7: the timestamps of the status. PENDING has none. APPROVED and REJECTED set "decided_at" only.
    -- CANCELLED sets "cancelled_at" only. EXPIRED sets "expired_at" only.
    CONSTRAINT "permohonan_requests_status_timestamps_check" CHECK (
        ("status" = 'PENDING' AND "decided_at" IS NULL AND "cancelled_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" IN ('APPROVED', 'REJECTED') AND "decided_at" IS NOT NULL AND "cancelled_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" = 'CANCELLED' AND "cancelled_at" IS NOT NULL AND "decided_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" = 'EXPIRED' AND "expired_at" IS NOT NULL AND "decided_at" IS NULL AND "cancelled_at" IS NULL)
    ),
    CONSTRAINT "permohonan_requests_on_behalf_pair_check" CHECK (("created_on_behalf_by" IS NULL) = ("on_behalf_reason" IS NULL)),
    CONSTRAINT "permohonan_requests_on_behalf_reason_length_check" CHECK ("on_behalf_reason" IS NULL OR char_length("on_behalf_reason") BETWEEN 10 AND 1000),
    CONSTRAINT "permohonan_requests_reason_length_check" CHECK ("reason" IS NULL OR char_length("reason") BETWEEN 1 AND 1000),
    -- BR17: a CANCELLATION names the request it cancels, and no other kind does.
    CONSTRAINT "permohonan_requests_cancels_kind_check" CHECK (("kind" = 'CANCELLATION') = ("cancels_request_id" IS NOT NULL)),
    CONSTRAINT "permohonan_requests_no_self_link_check" CHECK ("previous_request_id" IS DISTINCT FROM "id" AND "cancels_request_id" IS DISTINCT FROM "id"),
    CONSTRAINT "permohonan_requests_idempotency_key_length_check" CHECK (char_length("idempotency_key") BETWEEN 1 AND 64),
    CONSTRAINT "permohonan_requests_request_hash_length_check" CHECK (char_length("request_hash") BETWEEN 1 AND 128)
);

CREATE UNIQUE INDEX "permohonan_requests_reference_key" ON "permohonan_requests" ("reference");
-- S11: one create key per account.
CREATE UNIQUE INDEX "permohonan_requests_created_by_account_id_idempotency_key_key" ON "permohonan_requests" ("created_by_account_id", "idempotency_key");
-- BR9: one re-submit per rejected request, enforced by the database.
CREATE UNIQUE INDEX "permohonan_requests_previous_request_id_key" ON "permohonan_requests" ("previous_request_id") WHERE "previous_request_id" IS NOT NULL;
CREATE INDEX "permohonan_requests_employee_id_submitted_at_idx" ON "permohonan_requests" ("employee_id", "submitted_at" DESC);
CREATE INDEX "permohonan_requests_company_id_status_submitted_at_idx" ON "permohonan_requests" ("company_id", "status", "submitted_at" DESC);
-- The jobs (expire, escalate) read by status and current step.
CREATE INDEX "permohonan_requests_status_current_step_order_idx" ON "permohonan_requests" ("status", "current_step_order");
-- FK check indexes (D02). The FKs of employee_id, company_id, and the unique keys above are covered by their leading column.
CREATE INDEX "permohonan_requests_workflow_version_id_idx" ON "permohonan_requests" ("workflow_version_id");
CREATE INDEX "permohonan_requests_cancels_request_id_idx" ON "permohonan_requests" ("cancels_request_id") WHERE "cancels_request_id" IS NOT NULL;
CREATE INDEX "permohonan_requests_created_by_account_id_idx" ON "permohonan_requests" ("created_by_account_id");
CREATE INDEX "permohonan_requests_created_on_behalf_by_idx" ON "permohonan_requests" ("created_on_behalf_by") WHERE "created_on_behalf_by" IS NOT NULL;

-- Detail of TIME_OFF (1:1).
CREATE TABLE "permohonan_time_off" (
    "request_id" TEXT NOT NULL,
    -- The leave type is an item of the reference list "leave_type" (the table "leave_types" of T8 is 1:1 with the item).
    -- The FK points at the item, as "settings_parameter_versions" does (00042), so this file needs no later table.
    "leave_type_kind" VARCHAR(50) NOT NULL DEFAULT 'leave_type',
    "leave_type_id" TEXT NOT NULL,
    -- BR12: the type attributes as they were at submit. The approver sees this snapshot.
    "type_snapshot" JSONB NOT NULL,
    "start_date" DATE NOT NULL,
    "end_date" DATE NOT NULL,
    "day_part" "permohonan_day_part" NOT NULL DEFAULT 'FULL',
    -- Half-days (user decision Q7): one full day is 2 units. A snapshot of what the balance port held.
    "units" INTEGER NOT NULL,

    CONSTRAINT "permohonan_time_off_pkey" PRIMARY KEY ("request_id"),
    CONSTRAINT "permohonan_time_off_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_time_off_leave_type_fkey" FOREIGN KEY ("leave_type_kind", "leave_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_time_off_leave_type_kind_check" CHECK ("leave_type_kind" = 'leave_type'),
    CONSTRAINT "permohonan_time_off_units_check" CHECK ("units" > 0),
    CONSTRAINT "permohonan_time_off_dates_check" CHECK ("end_date" >= "start_date"),
    -- ASSUMPTION A9: a half day covers one date only.
    CONSTRAINT "permohonan_time_off_day_part_check" CHECK ("day_part" = 'FULL' OR "start_date" = "end_date")
);

CREATE INDEX "permohonan_time_off_leave_type_idx" ON "permohonan_time_off" ("leave_type_kind", "leave_type_id");

-- Detail of DAY_CHANGE (1:1).
CREATE TABLE "permohonan_day_change" (
    "request_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    "change_kind" VARCHAR(20) NOT NULL,
    -- Local times of the employee's location. An overnight span ends on the next day (custom_end < custom_start).
    "custom_start" TIME,
    "custom_end" TIME,

    CONSTRAINT "permohonan_day_change_pkey" PRIMARY KEY ("request_id"),
    CONSTRAINT "permohonan_day_change_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_day_change_change_kind_check" CHECK ("change_kind" IN ('DAY_OFF', 'CUSTOM_HOURS')),
    -- The same rule as "schedule_day_exceptions_hours_check" (00044).
    CONSTRAINT "permohonan_day_change_hours_check" CHECK (
        ("change_kind" = 'DAY_OFF' AND "custom_start" IS NULL AND "custom_end" IS NULL)
        OR ("change_kind" = 'CUSTOM_HOURS' AND "custom_start" IS NOT NULL AND "custom_end" IS NOT NULL AND "custom_end" <> "custom_start")
    )
);

-- Detail of ATTENDANCE (1:1).
CREATE TABLE "permohonan_attendance" (
    "request_id" TEXT NOT NULL,
    -- Denormalized from the header for the partial unique index below (BR10). The service sets it once at insert.
    "employee_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    "occurrence_no" SMALLINT NOT NULL,
    "attendance_kind" "attendance_request_kind" NOT NULL,
    "proposed_in" TIMESTAMPTZ(3),
    "proposed_out" TIMESTAMPTZ(3),
    -- Text with no FK: attendance owns the punch and the correction (A04). The correction id is written at approval.
    "punch_id" TEXT,
    "correction_id" TEXT,
    -- True while the request is PENDING. The one status writer sets it in the same statement as the status.
    "open" BOOLEAN NOT NULL DEFAULT true,

    CONSTRAINT "permohonan_attendance_pkey" PRIMARY KEY ("request_id"),
    CONSTRAINT "permohonan_attendance_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_attendance_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- D13: the employee of the detail row equals the employee of the header.
    CONSTRAINT "permohonan_attendance_request_employee_fkey" FOREIGN KEY ("request_id", "employee_id") REFERENCES "permohonan_requests"("id", "employee_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_attendance_occurrence_no_check" CHECK ("occurrence_no" BETWEEN 1 AND 3),
    CONSTRAINT "permohonan_attendance_proposed_order_check" CHECK ("proposed_in" IS NULL OR "proposed_out" IS NULL OR "proposed_out" > "proposed_in")
);

-- BR10: one open request per employee, work date, and sub-kind, with no check-then-act race (D03, D13).
CREATE UNIQUE INDEX "permohonan_attendance_one_open_key" ON "permohonan_attendance" ("employee_id", "work_date", "attendance_kind") WHERE "open";
-- The OpenRequestReader: WHERE punch_id = ANY(ids) AND open.
CREATE INDEX "permohonan_attendance_punch_id_open_idx" ON "permohonan_attendance" ("punch_id") WHERE "punch_id" IS NOT NULL AND "open";
-- FK check index (D02): the partial unique index above holds open rows only.
CREATE INDEX "permohonan_attendance_employee_id_work_date_idx" ON "permohonan_attendance" ("employee_id", "work_date");
-- Child index of the composite FK to the header (D02, D13).
CREATE INDEX "permohonan_attendance_request_id_employee_id_idx" ON "permohonan_attendance" ("request_id", "employee_id");

-- One row per workflow step instance of a request (BR2, BR3).
CREATE TABLE "permohonan_steps" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "request_id" TEXT NOT NULL,
    "step_order" INTEGER NOT NULL,
    "approver_kind" "permohonan_approver_kind" NOT NULL,
    -- An HR step stores 'permohonan:hr-step:approve'. Null for an ATASAN step. Same type as "workflow_steps".
    "approver_permission" VARCHAR(100),
    -- The Atasan on the submit date (BR3). It decides the step for its whole life.
    "resolved_approver_employee_id" TEXT,
    "status" "permohonan_step_status" NOT NULL DEFAULT 'WAITING',
    "decided_by_account_id" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "decided_step_order" INTEGER,
    "note" VARCHAR(500),
    -- Null until the step becomes current. Only the current step of a PENDING request has it.
    "due_at" TIMESTAMPTZ(3),
    "activated_at" TIMESTAMPTZ(3),
    "escalated_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "permohonan_steps_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "permohonan_steps_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_steps_resolved_approver_employee_id_fkey" FOREIGN KEY ("resolved_approver_employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_steps_decided_by_account_id_fkey" FOREIGN KEY ("decided_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_steps_request_id_step_order_key" UNIQUE ("request_id", "step_order"),
    -- A workflow holds at most 10 steps ("workflow_steps_step_order_check"); the HR fallback step of BR4 can be the 11th.
    CONSTRAINT "permohonan_steps_step_order_check" CHECK ("step_order" BETWEEN 1 AND 11),
    CONSTRAINT "permohonan_steps_approver_kind_permission_check" CHECK (("approver_kind" = 'ATASAN') = ("approver_permission" IS NULL)),
    CONSTRAINT "permohonan_steps_note_length_check" CHECK ("note" IS NULL OR char_length("note") BETWEEN 1 AND 500),
    -- The columns of a step per status (BR3, BR4, BR6).
    CONSTRAINT "permohonan_steps_status_columns_check" CHECK (
        ("status" = 'WAITING' AND "decided_at" IS NULL AND "decided_by_account_id" IS NULL)
        OR ("status" IN ('APPROVED', 'REJECTED') AND "decided_at" IS NOT NULL AND "decided_by_account_id" IS NOT NULL AND "decided_step_order" IS NOT NULL)
        OR ("status" = 'SKIPPED' AND "approver_kind" = 'ATASAN' AND "decided_by_account_id" IS NULL)
        OR ("status" IN ('EXPIRED', 'CANCELLED') AND "decided_at" IS NOT NULL AND "decided_by_account_id" IS NULL)
    ),
    -- BR4: an ATASAN step with no Atasan is SKIPPED at creation, never WAITING.
    CONSTRAINT "permohonan_steps_atasan_waiting_approver_check" CHECK ("approver_kind" <> 'ATASAN' OR "status" <> 'WAITING' OR "resolved_approver_employee_id" IS NOT NULL)
);

-- The queue of one approver (the covering index of the resolved employee FK for waiting steps).
CREATE INDEX "permohonan_steps_resolved_approver_waiting_idx" ON "permohonan_steps" ("resolved_approver_employee_id") WHERE "status" = 'WAITING';
-- FK check index (D02) for the decided and skipped steps too. The queue index above holds WAITING rows only.
CREATE INDEX "permohonan_steps_resolved_approver_employee_id_idx" ON "permohonan_steps" ("resolved_approver_employee_id") WHERE "resolved_approver_employee_id" IS NOT NULL;
-- The escalation job: only the current step of a PENDING request has "due_at".
CREATE INDEX "permohonan_steps_due_at_waiting_idx" ON "permohonan_steps" ("due_at") WHERE "status" = 'WAITING' AND "escalated_at" IS NULL;
-- FK check index (D02). The request_id key above serves "request_id".
CREATE INDEX "permohonan_steps_decided_by_account_id_idx" ON "permohonan_steps" ("decided_by_account_id") WHERE "decided_by_account_id" IS NOT NULL;

-- One row per employee, date, and half-day slot that a live request holds (BR15).
CREATE TABLE "permohonan_day_claims" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "request_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    -- [0,2) full day, [0,1) morning, [1,2) afternoon.
    "slot" int4range NOT NULL,
    "released_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "permohonan_day_claims_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "permohonan_day_claims_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_day_claims_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- D13: the employee of a claim equals the employee of its request, so the exclusion below checks the right employee.
    CONSTRAINT "permohonan_day_claims_request_employee_fkey" FOREIGN KEY ("request_id", "employee_id") REFERENCES "permohonan_requests"("id", "employee_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The target of the composite FK of "permohonan_cancellation_days".
    CONSTRAINT "permohonan_day_claims_id_request_id_key" UNIQUE ("id", "request_id"),
    CONSTRAINT "permohonan_day_claims_slot_check" CHECK ("slot" IN ('[0,2)'::int4range, '[0,1)'::int4range, '[1,2)'::int4range)),
    -- BR15: two live claims never overlap. A morning and an afternoon half day pass. Two mornings fail.
    CONSTRAINT "permohonan_day_claims_no_overlap" EXCLUDE USING gist ("employee_id" WITH =, "work_date" WITH =, "slot" WITH &&) WHERE ("released_at" IS NULL)
);

-- The batch reader (employee and date pairs). The request_id key is below; "id" and "request_id" are also in the unique key.
CREATE INDEX "permohonan_day_claims_employee_id_work_date_idx" ON "permohonan_day_claims" ("employee_id", "work_date");
CREATE INDEX "permohonan_day_claims_request_id_idx" ON "permohonan_day_claims" ("request_id");
-- Child index of the composite FK to the header (D02, D13).
CREATE INDEX "permohonan_day_claims_request_id_employee_id_idx" ON "permohonan_day_claims" ("request_id", "employee_id");

-- The claims that a CANCELLATION request names (BR17). Stored at submit: the approval releases exactly what the approver saw.
CREATE TABLE "permohonan_cancellation_days" (
    "request_id" TEXT NOT NULL,
    "claim_id" TEXT NOT NULL,
    "target_request_id" TEXT NOT NULL,

    CONSTRAINT "permohonan_cancellation_days_pkey" PRIMARY KEY ("request_id", "claim_id"),
    CONSTRAINT "permohonan_cancellation_days_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The chosen claim belongs to the target request.
    CONSTRAINT "permohonan_cancellation_days_claim_fkey" FOREIGN KEY ("claim_id", "target_request_id") REFERENCES "permohonan_day_claims"("id", "request_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The target is the request that the cancellation header cancels (the "CHECK or service rule" of data.md, kept in the database).
    CONSTRAINT "permohonan_cancellation_days_cancels_fkey" FOREIGN KEY ("request_id", "target_request_id") REFERENCES "permohonan_requests"("id", "cancels_request_id") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- FK check indexes (D02): one per composite FK. The first also checks that a claim belongs to its target request.
CREATE INDEX "permohonan_cancellation_days_claim_id_target_request_id_idx" ON "permohonan_cancellation_days" ("claim_id", "target_request_id");
CREATE INDEX "permohonan_cancellation_days_request_id_target_request_id_idx" ON "permohonan_cancellation_days" ("request_id", "target_request_id");

-- Files of a request (BR13).
CREATE TABLE "permohonan_attachments" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "request_id" TEXT NOT NULL,
    "position" SMALLINT NOT NULL,
    "storage_key" VARCHAR(500) NOT NULL,
    "name" VARCHAR(120) NOT NULL,
    "mime" VARCHAR(100) NOT NULL,
    "size_bytes" INTEGER NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "permohonan_attachments_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "permohonan_attachments_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- At most 3 files per request, with no trigger: the position is 1 to 3 and unique per request.
    CONSTRAINT "permohonan_attachments_request_id_position_key" UNIQUE ("request_id", "position"),
    CONSTRAINT "permohonan_attachments_storage_key_key" UNIQUE ("storage_key"),
    CONSTRAINT "permohonan_attachments_position_check" CHECK ("position" BETWEEN 1 AND 3),
    CONSTRAINT "permohonan_attachments_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 120),
    CONSTRAINT "permohonan_attachments_mime_check" CHECK ("mime" IN ('image/jpeg', 'image/png', 'application/pdf')),
    CONSTRAINT "permohonan_attachments_size_bytes_check" CHECK ("size_bytes" BETWEEN 1 AND 5242880)
);

-- Idempotency record of a decision, a cancel, and a cancellation (BR25, S11). The create route keeps its key on the header.
CREATE TABLE "permohonan_commands" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "account_id" TEXT NOT NULL,
    "scope" VARCHAR(20) NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_id" TEXT NOT NULL,
    -- The hash of the scope, the target id, and the canonical body: the same key and body on another target never match.
    "request_hash" VARCHAR(128) NOT NULL,
    "response_snapshot" JSONB NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "permohonan_commands_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "permohonan_commands_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_commands_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "permohonan_requests"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "permohonan_commands_account_id_scope_idempotency_key_key" UNIQUE ("account_id", "scope", "idempotency_key"),
    CONSTRAINT "permohonan_commands_scope_check" CHECK ("scope" IN ('DECISION', 'CANCEL', 'CANCELLATION')),
    CONSTRAINT "permohonan_commands_idempotency_key_length_check" CHECK (char_length("idempotency_key") BETWEEN 1 AND 64),
    CONSTRAINT "permohonan_commands_request_hash_length_check" CHECK (char_length("request_hash") BETWEEN 1 AND 128)
);

-- FK check index (D02). The unique key above serves "account_id".
CREATE INDEX "permohonan_commands_request_id_idx" ON "permohonan_commands" ("request_id");

-- +goose Down
-- Drops only what Up created, children first. The enum "attendance_request_kind" and the extension btree_gist
-- belong to 00039 and 00003 and stay.
DROP TABLE "permohonan_commands";
DROP TABLE "permohonan_attachments";
DROP TABLE "permohonan_cancellation_days";
DROP TABLE "permohonan_day_claims";
DROP TABLE "permohonan_steps";
DROP TABLE "permohonan_attendance";
DROP TABLE "permohonan_day_change";
DROP TABLE "permohonan_time_off";
DROP TABLE "permohonan_requests";
DROP TYPE "permohonan_day_part";
DROP TYPE "permohonan_approver_kind";
DROP TYPE "permohonan_step_status";
DROP TYPE "permohonan_status";
DROP TYPE "permohonan_kind";
