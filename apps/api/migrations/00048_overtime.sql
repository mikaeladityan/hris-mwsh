-- +goose Up
-- Overtime tables (docs/modules/overtime/data.md; docs/plans/2026-12-24-time-off.md T9, N3).
-- Creates the orders, the order steps, the realizations, the verifications, the commands (idempotency),
-- the holiday work records, and the link table of holiday work to orders. It changes no existing object.
-- All enums are TEXT with a CHECK (data.md "Enums"), as 00047 does, so this file has no CREATE TYPE.
-- Ids are TEXT with a UUID default, as 00046 does. Times are TIMESTAMPTZ(3). A date is a DATE (local business date).
-- No column or index reads CURRENT_DATE or now()::date: a business date always comes from the service (zone of the work location).
-- Delete strategy (D11, data.md "Delete strategy"): no table is ever deleted from. Orders, steps, and records change status.
-- Verifications are append-only (S13): a trigger refuses UPDATE and DELETE. Every FK is ON DELETE RESTRICT.
-- btree_gist comes from 00003 (the exclusion constraint on the orders needs it).
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- The order (BR1, BR4).
CREATE TABLE "overtime_orders" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    -- "LMB-" plus 8 hex digits, as "PMH-" of the permohonan requests. The service retries on a unique violation (D03).
    "reference" VARCHAR(12) NOT NULL,
    "employee_id" TEXT NOT NULL,
    "company_id" TEXT NOT NULL,
    -- The employee row used to resolve the approver (the Atasan of the creator). The server writes it from the token (AB8).
    "created_by_employee_id" TEXT NOT NULL,
    -- The account that created the order. The server writes it from the token (AB8).
    "created_by_account_id" TEXT NOT NULL,
    -- The local date of "window_start" in the zone of the work location (data.md rule 1a). The service derives it.
    "work_date" DATE NOT NULL,
    "window_start" TIMESTAMPTZ(3) NOT NULL,
    "window_end" TIMESTAMPTZ(3) NOT NULL,
    -- The length of the window in whole minutes (data.md rule 2).
    "window_minutes" INTEGER GENERATED ALWAYS AS ((EXTRACT(EPOCH FROM ("window_end" - "window_start")) / 60)::integer) STORED,
    -- The day type is read once at create and stored (data.md rule 1).
    "day_type" VARCHAR(20) NOT NULL,
    "compensation" VARCHAR(20) NOT NULL,
    "reason" VARCHAR(1000) NOT NULL,
    "status" VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    -- The step that decides now. Null when no step waits (an order that no longer needs a decision).
    "current_step_order" INTEGER,
    -- The workflow version in force at submit (BR2). A later version never changes an order in flight.
    "workflow_version_id" TEXT NOT NULL,
    -- +1 on every status change. Accept, decline, and cancel carry the version the caller saw (flow.md section 3).
    "row_version" INTEGER NOT NULL DEFAULT 1,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" VARCHAR(128) NOT NULL,
    -- The employee accepts an APPROVED order (flow.md section 3). Both columns are set together, or both are null.
    "accepted_at" TIMESTAMPTZ(3),
    "accepted_by_account_id" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "cancelled_at" TIMESTAMPTZ(3),
    "expired_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "overtime_orders_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "overtime_orders_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_orders_company_id_fkey" FOREIGN KEY ("company_id") REFERENCES "companies"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_orders_created_by_employee_id_fkey" FOREIGN KEY ("created_by_employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_orders_created_by_account_id_fkey" FOREIGN KEY ("created_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_orders_accepted_by_account_id_fkey" FOREIGN KEY ("accepted_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_orders_workflow_version_id_fkey" FOREIGN KEY ("workflow_version_id") REFERENCES "workflow_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The target of the composite FK of "overtime_holiday_work_orders" (D13): a link names the employee and the date of its order.
    -- "id" is already unique, so this key adds no new rule.
    CONSTRAINT "overtime_orders_id_employee_id_work_date_key" UNIQUE ("id", "employee_id", "work_date"),
    CONSTRAINT "overtime_orders_reference_check" CHECK ("reference" ~ '^LMB-[0-9A-F]{8}$'),
    CONSTRAINT "overtime_orders_status_check" CHECK ("status" IN ('PENDING', 'APPROVED', 'ACTIVE', 'REJECTED', 'DECLINED', 'CANCELLED', 'EXPIRED')),
    CONSTRAINT "overtime_orders_day_type_check" CHECK ("day_type" IN ('WORKDAY', 'WEEKLY_REST', 'PUBLIC_HOLIDAY')),
    CONSTRAINT "overtime_orders_compensation_check" CHECK ("compensation" IN ('PAY', 'COMP_LEAVE')),
    -- BR1: a workday order is paid. Only a rest-day order can give compensatory leave.
    CONSTRAINT "overtime_orders_workday_pay_check" CHECK ("day_type" <> 'WORKDAY' OR "compensation" = 'PAY'),
    CONSTRAINT "overtime_orders_window_order_check" CHECK ("window_end" > "window_start"),
    -- BR6: at most 24 hours.
    CONSTRAINT "overtime_orders_window_length_check" CHECK ("window_end" - "window_start" <= interval '24 hours'),
    -- Data rule 2: the window is whole minutes. Both ends sit on a minute.
    CONSTRAINT "overtime_orders_window_whole_minutes_check" CHECK (EXTRACT(SECOND FROM "window_start") = 0 AND EXTRACT(SECOND FROM "window_end") = 0),
    CONSTRAINT "overtime_orders_reason_length_check" CHECK (char_length("reason") BETWEEN 10 AND 1000),
    -- AB2: an Atasan does not order self.
    CONSTRAINT "overtime_orders_not_self_check" CHECK ("created_by_employee_id" <> "employee_id"),
    CONSTRAINT "overtime_orders_current_step_order_check" CHECK ("current_step_order" IS NULL OR "current_step_order" >= 1),
    -- BR2: a PENDING order always points at the step that decides now (also the HR fallback step). Every other status has none.
    CONSTRAINT "overtime_orders_pending_current_step_check" CHECK (("status" = 'PENDING') = ("current_step_order" IS NOT NULL)),
    CONSTRAINT "overtime_orders_row_version_check" CHECK ("row_version" >= 1),
    CONSTRAINT "overtime_orders_idempotency_key_length_check" CHECK (char_length("idempotency_key") BETWEEN 1 AND 64),
    CONSTRAINT "overtime_orders_request_hash_length_check" CHECK (char_length("request_hash") BETWEEN 1 AND 128),
    -- Acceptance has an actor (a user action): the time and the account come together.
    CONSTRAINT "overtime_orders_accepted_pair_check" CHECK (("accepted_at" IS NULL) = ("accepted_by_account_id" IS NULL)),
    -- An acceptance follows an approval, so it never exists without "decided_at". A cancel from ACTIVE keeps both.
    CONSTRAINT "overtime_orders_accepted_after_decision_check" CHECK ("accepted_at" IS NULL OR "decided_at" IS NOT NULL),
    -- The timestamps of the status, one group per status as "permohonan_requests_status_timestamps_check".
    -- PENDING has none. APPROVED and REJECTED have "decided_at". ACTIVE adds "accepted_at". DECLINED has "decided_at" (the approval).
    -- CANCELLED has "cancelled_at" and may keep "decided_at" and "accepted_at" of an earlier status.
    -- EXPIRED has "expired_at" and may keep "decided_at" (an APPROVED order that expires).
    CONSTRAINT "overtime_orders_status_timestamps_check" CHECK (
        ("status" = 'PENDING' AND "decided_at" IS NULL AND "accepted_at" IS NULL AND "cancelled_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" = 'APPROVED' AND "decided_at" IS NOT NULL AND "accepted_at" IS NULL AND "cancelled_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" = 'ACTIVE' AND "decided_at" IS NOT NULL AND "accepted_at" IS NOT NULL AND "cancelled_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" IN ('REJECTED', 'DECLINED') AND "decided_at" IS NOT NULL AND "accepted_at" IS NULL AND "cancelled_at" IS NULL AND "expired_at" IS NULL)
        OR ("status" = 'CANCELLED' AND "cancelled_at" IS NOT NULL AND "expired_at" IS NULL)
        OR ("status" = 'EXPIRED' AND "expired_at" IS NOT NULL AND "cancelled_at" IS NULL AND "accepted_at" IS NULL)
    ),
    -- BR7, AC9: two live orders of one employee never overlap. A window is half-open, so an end and a start may touch.
    CONSTRAINT "overtime_orders_no_overlap" EXCLUDE USING gist ("employee_id" WITH =, tstzrange("window_start", "window_end") WITH &&) WHERE ("status" IN ('PENDING', 'APPROVED', 'ACTIVE'))
);

CREATE UNIQUE INDEX "overtime_orders_reference_key" ON "overtime_orders" ("reference");
-- S11: one create key per account.
CREATE UNIQUE INDEX "overtime_orders_created_by_account_id_idempotency_key_key" ON "overtime_orders" ("created_by_account_id", "idempotency_key");
-- The employee list, DayWeekMinutes, and ActiveOrderWindows. It also serves the FK of "employee_id".
CREATE INDEX "overtime_orders_employee_id_work_date_idx" ON "overtime_orders" ("employee_id", "work_date" DESC);
CREATE INDEX "overtime_orders_company_id_status_work_date_idx" ON "overtime_orders" ("company_id", "status", "work_date" DESC);
-- DueExpiry reads by status and window start.
CREATE INDEX "overtime_orders_status_window_start_idx" ON "overtime_orders" ("status", "window_start");
-- FK check indexes (D02). The unique key above serves "created_by_account_id".
CREATE INDEX "overtime_orders_created_by_employee_id_idx" ON "overtime_orders" ("created_by_employee_id");
CREATE INDEX "overtime_orders_workflow_version_id_idx" ON "overtime_orders" ("workflow_version_id");
CREATE INDEX "overtime_orders_accepted_by_account_id_idx" ON "overtime_orders" ("accepted_by_account_id") WHERE "accepted_by_account_id" IS NOT NULL;

-- One row per workflow step instance of an order (BR2). Same shape as "permohonan_steps" (00046).
CREATE TABLE "overtime_order_steps" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "order_id" TEXT NOT NULL,
    "step_order" INTEGER NOT NULL,
    "approver_kind" VARCHAR(20) NOT NULL,
    -- The Atasan resolved at submit (kind ATASAN). It decides the step for its whole life.
    "approver_employee_id" TEXT,
    -- The key of an HR or key step (kind PERMISSION). Same type as "workflow_steps".
    "permission_key" VARCHAR(100),
    "status" VARCHAR(20) NOT NULL DEFAULT 'WAITING',
    "decided_by_account_id" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "note" VARCHAR(500),
    -- Both are null until the step becomes PENDING (not at submit), so a later step never escalates before its turn.
    "due_at" TIMESTAMPTZ(3),
    "activated_at" TIMESTAMPTZ(3),
    "escalated_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "overtime_order_steps_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "overtime_order_steps_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "overtime_orders"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_order_steps_approver_employee_id_fkey" FOREIGN KEY ("approver_employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_order_steps_decided_by_account_id_fkey" FOREIGN KEY ("decided_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_order_steps_order_id_step_order_key" UNIQUE ("order_id", "step_order"),
    -- A workflow holds at most 10 steps ("workflow_steps_step_order_check"); the HR fallback step of BR2 can be the 11th.
    CONSTRAINT "overtime_order_steps_step_order_check" CHECK ("step_order" BETWEEN 1 AND 11),
    CONSTRAINT "overtime_order_steps_status_check" CHECK ("status" IN ('WAITING', 'PENDING', 'APPROVED', 'REJECTED', 'SKIPPED')),
    CONSTRAINT "overtime_order_steps_approver_kind_check" CHECK ("approver_kind" IN ('ATASAN', 'PERMISSION')),
    -- A kind owns its own column only.
    CONSTRAINT "overtime_order_steps_kind_columns_check" CHECK (
        ("approver_kind" = 'ATASAN' AND "permission_key" IS NULL)
        OR ("approver_kind" = 'PERMISSION' AND "approver_employee_id" IS NULL)
    ),
    -- A step that can be decided has its approver. A SKIPPED step may have neither (an ATASAN step with no Atasan, BR2).
    CONSTRAINT "overtime_order_steps_decidable_approver_check" CHECK (
        "status" = 'SKIPPED'
        OR ("approver_kind" = 'ATASAN' AND "approver_employee_id" IS NOT NULL)
        OR ("approver_kind" = 'PERMISSION' AND "permission_key" IS NOT NULL)
    ),
    CONSTRAINT "overtime_order_steps_note_length_check" CHECK ("note" IS NULL OR char_length("note") BETWEEN 1 AND 500),
    -- The columns of a step per status (BR2). APPROVED and REJECTED are user actions and need the account.
    -- SKIPPED is a system action (no Atasan, a cancel, an expiry) and has no account.
    CONSTRAINT "overtime_order_steps_status_columns_check" CHECK (
        ("status" = 'WAITING' AND "decided_at" IS NULL AND "decided_by_account_id" IS NULL AND "due_at" IS NULL AND "activated_at" IS NULL)
        OR ("status" = 'PENDING' AND "decided_at" IS NULL AND "decided_by_account_id" IS NULL AND "due_at" IS NOT NULL AND "activated_at" IS NOT NULL)
        OR ("status" IN ('APPROVED', 'REJECTED') AND "decided_at" IS NOT NULL AND "decided_by_account_id" IS NOT NULL AND "activated_at" IS NOT NULL)
        OR ("status" = 'SKIPPED' AND "decided_at" IS NOT NULL AND "decided_by_account_id" IS NULL)
    ),
    CONSTRAINT "overtime_order_steps_due_after_activated_check" CHECK ("due_at" IS NULL OR "activated_at" IS NULL OR "due_at" > "activated_at")
);

-- The approver worklist and the FK of "approver_employee_id" (D02).
CREATE INDEX "overtime_order_steps_approver_employee_id_status_idx" ON "overtime_order_steps" ("approver_employee_id", "status") WHERE "approver_employee_id" IS NOT NULL;
CREATE INDEX "overtime_order_steps_permission_key_status_idx" ON "overtime_order_steps" ("permission_key", "status") WHERE "permission_key" IS NOT NULL;
-- DueEscalation: only a PENDING step has "due_at".
CREATE INDEX "overtime_order_steps_status_due_at_idx" ON "overtime_order_steps" ("status", "due_at") WHERE "status" = 'PENDING' AND "escalated_at" IS NULL;
-- FK check index (D02). The unique key above serves "order_id".
CREATE INDEX "overtime_order_steps_decided_by_account_id_idx" ON "overtime_order_steps" ("decided_by_account_id") WHERE "decided_by_account_id" IS NOT NULL;

-- Validates the snapshot of "overtime_realizations.worked_intervals": an array whose every element is an object with the
-- text keys "in" and "out". Each value is an RFC 3339 timestamp with "Z" or an explicit offset, so the cast does not
-- depend on the session time zone (the function is IMMUTABLE for that reason). "out" is later than "in". An open pair
-- is not stored (flow.md: an open pair adds nothing). An invalid date makes the cast fail and the function answers false.
-- This file drops the function in "Down" after the table.
-- +goose StatementBegin
CREATE FUNCTION "overtime_valid_worked_intervals"("intervals" jsonb) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  item jsonb;
  ts_in text;
  ts_out text;
  ts_pattern constant text := '^[0-9]{4}-[0-9]{2}-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$';
BEGIN
  IF jsonb_typeof("intervals") IS DISTINCT FROM 'array' THEN
    RETURN false;
  END IF;
  FOR item IN SELECT "value" FROM jsonb_array_elements("intervals") LOOP
    IF jsonb_typeof(item) IS DISTINCT FROM 'object'
       OR jsonb_typeof(item -> 'in') IS DISTINCT FROM 'string'
       OR jsonb_typeof(item -> 'out') IS DISTINCT FROM 'string' THEN
      RETURN false;
    END IF;
    ts_in := item ->> 'in';
    ts_out := item ->> 'out';
    IF ts_in !~ ts_pattern OR ts_out !~ ts_pattern THEN
      RETURN false;
    END IF;
    IF ts_out::timestamptz <= ts_in::timestamptz THEN
      RETURN false;
    END IF;
  END LOOP;
  RETURN true;
EXCEPTION WHEN others THEN
  RETURN false;
END;
$$;
-- +goose StatementEnd

-- The proposal after the window (BR8). One per order.
CREATE TABLE "overtime_realizations" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "order_id" TEXT NOT NULL,
    "proposed_minutes" INTEGER NOT NULL,
    -- The list of effective pairs {in, out} that the proposal used, as a snapshot (data.md "Normalization").
    "worked_intervals" JSONB NOT NULL,
    "status" VARCHAR(20) NOT NULL DEFAULT 'PROPOSED',
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "overtime_realizations_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "overtime_realizations_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "overtime_orders"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- One realization per order. It also serves the FK of "order_id".
    CONSTRAINT "overtime_realizations_order_id_key" UNIQUE ("order_id"),
    CONSTRAINT "overtime_realizations_proposed_minutes_check" CHECK ("proposed_minutes" BETWEEN 0 AND 1440),
    -- An array of {"in", "out"} objects. "[]" is valid: a proposal with no complete pair (flow.md section 5, rule 1).
    CONSTRAINT "overtime_realizations_worked_intervals_check" CHECK ("overtime_valid_worked_intervals"("worked_intervals")),
    CONSTRAINT "overtime_realizations_status_check" CHECK ("status" IN ('PROPOSED', 'VERIFIED'))
);

-- ListRealizations: the HR list with tabs.
CREATE INDEX "overtime_realizations_status_created_at_idx" ON "overtime_realizations" ("status", "created_at");

-- HR verification rows, append-only (BR8, BR14, S13). The current value is the row with the largest "revision_no".
CREATE TABLE "overtime_verifications" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "realization_id" TEXT NOT NULL,
    -- Assigned as max + 1 under the lock of the realization row.
    "revision_no" INTEGER NOT NULL,
    "verified_minutes" INTEGER NOT NULL,
    -- Revision 1 may hold "Sesuai usulan" when HR keeps the proposal. Every later revision holds the reason that HR wrote.
    "reason" VARCHAR(1000) NOT NULL,
    -- A verification is a user action, so the account is required.
    "verified_by_account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" VARCHAR(128) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "overtime_verifications_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "overtime_verifications_realization_id_fkey" FOREIGN KEY ("realization_id") REFERENCES "overtime_realizations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_verifications_verified_by_account_id_fkey" FOREIGN KEY ("verified_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_verifications_revision_no_check" CHECK ("revision_no" >= 1),
    -- Data rule 4. The "only lower" rule against the proposal is a service rule.
    CONSTRAINT "overtime_verifications_verified_minutes_check" CHECK ("verified_minutes" BETWEEN 0 AND 1440),
    CONSTRAINT "overtime_verifications_reason_length_check" CHECK (char_length("reason") BETWEEN 10 AND 1000),
    CONSTRAINT "overtime_verifications_idempotency_key_length_check" CHECK (char_length("idempotency_key") BETWEEN 1 AND 64),
    CONSTRAINT "overtime_verifications_request_hash_length_check" CHECK (char_length("request_hash") BETWEEN 1 AND 128)
);

-- One row per revision. The DESC order serves CurrentVerification (DISTINCT ON) and the FK of "realization_id".
CREATE UNIQUE INDEX "overtime_verifications_realization_id_revision_no_key" ON "overtime_verifications" ("realization_id", "revision_no" DESC);
-- S11: one key per account.
CREATE UNIQUE INDEX "overtime_verifications_verified_by_idempotency_key_key" ON "overtime_verifications" ("verified_by_account_id", "idempotency_key");

-- BR14, S13: a verification never changes and never goes away. The row trigger refuses every role, the owner included.
-- The deployment gives the application role SELECT and INSERT only (as 00047). A role that owns the table can still drop a trigger.
-- A TRUNCATE is refused too, by "leave_truncate_guard" of 00047 (one function, no second copy), unless the transaction sets
-- "hris.ledger_maintenance" to 'on'. Only dbtest.TruncateCascade sets it. The application never does.
-- +goose StatementBegin
CREATE FUNCTION "overtime_verifications_append_only"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only (% refused)', TG_TABLE_NAME, TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "overtime_verifications_append_only"
BEFORE UPDATE OR DELETE ON "overtime_verifications"
FOR EACH ROW EXECUTE FUNCTION "overtime_verifications_append_only"();

CREATE TRIGGER "overtime_verifications_truncate_guard"
BEFORE TRUNCATE ON "overtime_verifications"
FOR EACH STATEMENT EXECUTE FUNCTION "leave_truncate_guard"();

REVOKE UPDATE, DELETE, TRUNCATE ON "overtime_verifications" FROM PUBLIC;

-- Idempotency of the other mutations (S11): a queue decision, accept, decline, cancel, and a holiday work decision.
-- The create route keeps its key on the order. The verification keeps its key on its own row.
CREATE TABLE "overtime_commands" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "actor_account_id" TEXT NOT NULL,
    "operation" VARCHAR(30) NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    -- The hash of the operation, the target id, and the canonical body: the same key and body on another target never match.
    "request_hash" BYTEA NOT NULL,
    -- The id of an order or of a holiday work record, by operation. No FK: the table holds two kinds of target.
    "target_id" TEXT NOT NULL,
    "result_ref" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "overtime_commands_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "overtime_commands_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_commands_actor_operation_idempotency_key_key" UNIQUE ("actor_account_id", "operation", "idempotency_key"),
    CONSTRAINT "overtime_commands_operation_check" CHECK ("operation" IN ('DECISION', 'ACCEPT', 'DECLINE', 'CANCEL', 'HOLIDAY_WORK_DECISION')),
    CONSTRAINT "overtime_commands_idempotency_key_length_check" CHECK (char_length("idempotency_key") BETWEEN 1 AND 64),
    CONSTRAINT "overtime_commands_request_hash_length_check" CHECK (octet_length("request_hash") BETWEEN 1 AND 64)
);

-- The unique key above serves the FK of "actor_account_id". A replay reads by the unique key; a target read has its own index.
CREATE INDEX "overtime_commands_target_id_idx" ON "overtime_commands" ("target_id");

-- A holiday work record (BR11, BR12). One per employee and date.
CREATE TABLE "overtime_holiday_work" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    "source" VARCHAR(10) NOT NULL,
    -- Recomputed from the linked orders while the status is PROPOSED and the source is ORDER. A ROSTER record is never recomputed.
    "reference_minutes" INTEGER NOT NULL,
    "worked_minutes" INTEGER NOT NULL,
    "proposed_units" INTEGER NOT NULL,
    -- Raised by 1 in the same statement whenever a recompute changes units or minutes. The decision checks it (to3-s0-F5, to3-s1-F2).
    "proposal_revision" INTEGER NOT NULL DEFAULT 1,
    "status" VARCHAR(20) NOT NULL DEFAULT 'PROPOSED',
    -- A decision is a user action, so the account is required with it.
    "decided_by_account_id" TEXT,
    "decided_at" TIMESTAMPTZ(3),
    "decision_note" VARCHAR(500),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "overtime_holiday_work_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "overtime_holiday_work_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_holiday_work_decided_by_account_id_fkey" FOREIGN KEY ("decided_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- AB5, AC15: one record per employee and date. It also serves the FK of "employee_id".
    CONSTRAINT "overtime_holiday_work_employee_id_work_date_key" UNIQUE ("employee_id", "work_date"),
    -- The target of the composite FK of "overtime_holiday_work_orders" (D13): a link names the employee, the date, and the
    -- source of its record. "id" is already unique, so this key adds no new rule.
    CONSTRAINT "overtime_holiday_work_id_employee_id_work_date_source_key" UNIQUE ("id", "employee_id", "work_date", "source"),
    CONSTRAINT "overtime_holiday_work_source_check" CHECK ("source" IN ('ROSTER', 'ORDER')),
    CONSTRAINT "overtime_holiday_work_status_check" CHECK ("status" IN ('PROPOSED', 'APPROVED', 'REFUSED')),
    -- The reference window is never empty (the unit formula would pass 0 >= 0). Worked minutes may exceed the reference:
    -- an ORDER record takes them from the realization proposals, which the order window does not clip (BR12).
    CONSTRAINT "overtime_holiday_work_minutes_check" CHECK ("reference_minutes" > 0 AND "worked_minutes" BETWEEN 0 AND 1440),
    CONSTRAINT "overtime_holiday_work_proposed_units_check" CHECK ("proposed_units" IN (0, 1, 2)),
    CONSTRAINT "overtime_holiday_work_proposal_revision_check" CHECK ("proposal_revision" >= 1),
    -- The decision columns are set exactly when the status is not PROPOSED.
    CONSTRAINT "overtime_holiday_work_decision_columns_check" CHECK (
        ("status" = 'PROPOSED' AND "decided_at" IS NULL AND "decided_by_account_id" IS NULL AND "decision_note" IS NULL)
        OR ("status" IN ('APPROVED', 'REFUSED') AND "decided_at" IS NOT NULL AND "decided_by_account_id" IS NOT NULL)
    ),
    CONSTRAINT "overtime_holiday_work_refused_note_check" CHECK ("status" <> 'REFUSED' OR ("decision_note" IS NOT NULL AND char_length("decision_note") BETWEEN 10 AND 500)),
    CONSTRAINT "overtime_holiday_work_note_length_check" CHECK ("decision_note" IS NULL OR char_length("decision_note") BETWEEN 1 AND 500)
);

-- ListHolidayWork: the HR list with tabs.
CREATE INDEX "overtime_holiday_work_status_work_date_idx" ON "overtime_holiday_work" ("status", "work_date");
-- FK check index (D02).
CREATE INDEX "overtime_holiday_work_decided_by_account_id_idx" ON "overtime_holiday_work" ("decided_by_account_id") WHERE "decided_by_account_id" IS NOT NULL;

-- The orders behind an ORDER record (BR11). A record can hold several COMP_LEAVE orders of one date.
-- A ROSTER record has no row here: "source" is fixed to 'ORDER' and the composite FK ties it to the source of the record.
-- "one or more rows for an ORDER record" and "the order is an ACTIVE rest-day COMP_LEAVE order" are service rules.
CREATE TABLE "overtime_holiday_work_orders" (
    "holiday_work_id" TEXT NOT NULL,
    "order_id" TEXT NOT NULL,
    -- Denormalized from the record and the order so that two composite FKs bind them (D13). The service sets them once at insert.
    "employee_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    "source" VARCHAR(10) NOT NULL DEFAULT 'ORDER',

    CONSTRAINT "overtime_holiday_work_orders_pkey" PRIMARY KEY ("holiday_work_id", "order_id"),
    CONSTRAINT "overtime_holiday_work_orders_source_check" CHECK ("source" = 'ORDER'),
    -- D13: the record and the order name the same employee and the same date as the link.
    CONSTRAINT "overtime_holiday_work_orders_holiday_work_fkey" FOREIGN KEY ("holiday_work_id", "employee_id", "work_date", "source") REFERENCES "overtime_holiday_work"("id", "employee_id", "work_date", "source") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "overtime_holiday_work_orders_order_fkey" FOREIGN KEY ("order_id", "employee_id", "work_date") REFERENCES "overtime_orders"("id", "employee_id", "work_date") ON DELETE RESTRICT ON UPDATE CASCADE
);

-- An order is counted in one record at most: its employee and date fix the record, and the record is unique per employee and date.
-- The index also serves the lookup by order (HolidayWorkReady, OrderHolidayCandidates).
CREATE UNIQUE INDEX "overtime_holiday_work_orders_order_id_key" ON "overtime_holiday_work_orders" ("order_id");
-- Child index of the composite FK to the order (D02, D13).
CREATE INDEX "overtime_holiday_work_orders_order_id_employee_id_work_date_idx" ON "overtime_holiday_work_orders" ("order_id", "employee_id", "work_date");
-- Child index of the composite FK to the record (D02, D13). The primary key leads with "holiday_work_id" only.
CREATE INDEX "overtime_holiday_work_orders_holiday_work_employee_date_idx" ON "overtime_holiday_work_orders" ("holiday_work_id", "employee_id", "work_date", "source");

-- +goose Down
-- Drops only what Up created, children first. The extension btree_gist belongs to 00003 and stays.
-- This file creates no enum. "leave_truncate_guard" belongs to 00047 and stays: Down drops only the trigger that uses it.
-- The table drops remove their own indexes and constraints. The CHECK of "overtime_realizations" uses
-- "overtime_valid_worked_intervals", so that function goes after its table.
DROP TABLE "overtime_holiday_work_orders";
DROP TABLE "overtime_holiday_work";
DROP TABLE "overtime_commands";
DROP TRIGGER "overtime_verifications_truncate_guard" ON "overtime_verifications";
DROP TRIGGER "overtime_verifications_append_only" ON "overtime_verifications";
DROP TABLE "overtime_verifications";
DROP FUNCTION "overtime_verifications_append_only"();
DROP TABLE "overtime_realizations";
DROP FUNCTION "overtime_valid_worked_intervals"(jsonb);
DROP TABLE "overtime_order_steps";
DROP TABLE "overtime_orders";
