-- +goose Up
-- Leave tables (docs/modules/leave/data.md; docs/plans/2026-12-24-time-off.md T8, N3).
-- Creates the leave types (1:1 with an item of the list "leave_type"), the lots, the operations, the append-only ledger
-- entries, the grant marks, the balance heads, the adjust counters, the commands, the adjustment runs, and the cursor.
-- It adds one foreign key to an existing table: permohonan_time_off.leave_type_id -> leave_types (carry-over of the T7 review).
-- All enums are TEXT with a CHECK (data.md "Enums"), so this file has no CREATE TYPE.
-- Ids are TEXT with a UUID default, as 00046 does. Times are TIMESTAMPTZ(3). A date is a DATE (local business date).
-- Units are half-days as INTEGER (one full day is 2 units, BR2).
-- The cursor "leave_cursors" gets no seed row here: the post-sync seed of cmd/migrate (T68) inserts it with the business date.
-- Delete strategy (D11, data.md "Delete strategy"): the ledger entries and the lots are never updated and never deleted.
-- The other history tables are only inserted into by the service. The head and the adjustment run are the only updated tables.
-- Every FK is ON DELETE RESTRICT (S13), except the 1:1 configuration row of a type, which follows its item (L514).

-- The attributes of one item of the list "leave_type" (BR11). The item stays in "reference_list_items".
CREATE TABLE "leave_types" (
    "item_id" TEXT NOT NULL,
    "item_kind" VARCHAR(50) NOT NULL DEFAULT 'leave_type',
    "deducts" VARCHAR(20) NOT NULL,
    "paid" BOOLEAN NOT NULL,
    "document_rule" VARCHAR(20) NOT NULL,
    "count_basis" VARCHAR(20) NOT NULL,
    "allows_half_day" BOOLEAN NOT NULL,
    "excuses_attendance" BOOLEAN NOT NULL,
    -- Null means every gender may use the type.
    "eligible_gender" VARCHAR(10),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,
    -- The actor's email (S10).
    "updated_by" VARCHAR(100),

    CONSTRAINT "leave_types_pkey" PRIMARY KEY ("item_id"),
    -- ON DELETE CASCADE: a per-item configuration row follows its item (L514). A type that a request or a setting
    -- references still refuses the item delete, because those foreign keys are RESTRICT.
    CONSTRAINT "leave_types_item_fkey" FOREIGN KEY ("item_kind", "item_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "leave_types_item_kind_check" CHECK ("item_kind" = 'leave_type'),
    CONSTRAINT "leave_types_deducts_check" CHECK ("deducts" IN ('NONE', 'ANNUAL', 'COMPENSATORY')),
    CONSTRAINT "leave_types_document_rule_check" CHECK ("document_rule" IN ('NEVER', 'FROM_NTH_DAY', 'ALWAYS')),
    CONSTRAINT "leave_types_count_basis_check" CHECK ("count_basis" IN ('WORK_DAYS', 'CALENDAR_DAYS')),
    CONSTRAINT "leave_types_eligible_gender_check" CHECK ("eligible_gender" IS NULL OR "eligible_gender" = 'FEMALE')
);

-- Carry-over of the T7 review (to-t7-r1-F5): a request names a leave type that has its attributes row.
-- The composite FK of 00046 points at the item. This FK points at the attributes. Both stay.
-- No existing row can break it: "permohonan_time_off" is new in 00046 and the branch is not deployed.
ALTER TABLE "permohonan_time_off"
    ADD CONSTRAINT "permohonan_time_off_leave_type_id_fkey" FOREIGN KEY ("leave_type_id") REFERENCES "leave_types"("item_id") ON DELETE RESTRICT ON UPDATE CASCADE;
-- FK check index (D02). "permohonan_time_off_leave_type_idx" of 00046 starts with "leave_type_kind", so it does not cover this FK.
CREATE INDEX "permohonan_time_off_leave_type_id_idx" ON "permohonan_time_off" ("leave_type_id");

-- One summary row per adjustment upload run (BR16, BR18). It outlives the import run record.
-- It is the only table of this file that the service updates: "state", the two counts, and "error_code".
CREATE TABLE "leave_adjustment_runs" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    -- Plain text, no FK: the run record in "import_runs" is hard deleted after 7 days and this row must survive.
    "import_id" TEXT NOT NULL,
    "actor_account_id" TEXT NOT NULL,
    "state" VARCHAR(20) NOT NULL DEFAULT 'QUEUED',
    "error_code" VARCHAR(50),
    "reason" TEXT NOT NULL,
    "applied_rows" INTEGER NOT NULL DEFAULT 0,
    "skipped_rows" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "leave_adjustment_runs_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "leave_adjustment_runs_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- One summary per run (AB8).
    CONSTRAINT "leave_adjustment_runs_import_id_key" UNIQUE ("import_id"),
    CONSTRAINT "leave_adjustment_runs_state_check" CHECK ("state" IN ('QUEUED', 'ACTIVE', 'COMPLETED', 'FAILED')),
    CONSTRAINT "leave_adjustment_runs_reason_length_check" CHECK (char_length("reason") BETWEEN 10 AND 1000),
    CONSTRAINT "leave_adjustment_runs_rows_check" CHECK ("applied_rows" >= 0 AND "skipped_rows" >= 0),
    CONSTRAINT "leave_adjustment_runs_error_code_check" CHECK (("state" = 'FAILED') = ("error_code" IS NOT NULL))
);

-- The history of the owner. It also serves the FK of "actor_account_id".
CREATE INDEX "leave_adjustment_runs_actor_account_id_created_at_idx" ON "leave_adjustment_runs" ("actor_account_id", "created_at" DESC);

-- One group of days with one lapse date (BR3 to BR6, BR14). Insert only.
CREATE TABLE "leave_lots" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "bucket" VARCHAR(20) NOT NULL,
    "source" VARCHAR(20) NOT NULL,
    "granted_units" INTEGER NOT NULL,
    -- The period dates and the number exist for a GRANT lot only.
    "period_start" DATE,
    "period_end" DATE,
    "expires_on" DATE NOT NULL,
    -- 1, 2, 3 in settle order. Display only.
    "period_no" INTEGER,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "leave_lots_pkey" PRIMARY KEY ("id"),
    -- The target of the composite FK of "leave_ledger_entries" (D13): an entry names the employee and the bucket of its lot.
    -- "id" is already unique, so this key adds no new rule.
    CONSTRAINT "leave_lots_id_employee_id_bucket_key" UNIQUE ("id", "employee_id", "bucket"),
    -- The target of the composite FK of "leave_grant_marks" (D13): a mark names the employee and the period of its lot.
    CONSTRAINT "leave_lots_id_employee_id_period_start_key" UNIQUE ("id", "employee_id", "period_start"),
    CONSTRAINT "leave_lots_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_lots_bucket_check" CHECK ("bucket" IN ('ANNUAL', 'COMPENSATORY')),
    CONSTRAINT "leave_lots_source_check" CHECK ("source" IN ('GRANT', 'CARRY', 'COMP_CREDIT', 'ADJUST', 'OPENING')),
    CONSTRAINT "leave_lots_granted_units_check" CHECK ("granted_units" > 0),
    CONSTRAINT "leave_lots_expires_on_check" CHECK ("expires_on" >= "period_start"),
    CONSTRAINT "leave_lots_period_dates_check" CHECK ("period_end" IS NULL OR "period_end" >= "period_start"),
    CONSTRAINT "leave_lots_period_no_check" CHECK (("source" = 'GRANT') = ("period_no" IS NOT NULL)),
    CONSTRAINT "leave_lots_period_no_positive_check" CHECK ("period_no" IS NULL OR "period_no" >= 1),
    CONSTRAINT "leave_lots_grant_period_check" CHECK ("source" <> 'GRANT' OR ("period_start" IS NOT NULL AND "period_end" IS NOT NULL))
);

-- BR3, AB9: one grant per employee and period. The start date stays stable when "leave.annual.period_months" changes.
CREATE UNIQUE INDEX "leave_lots_employee_id_period_start_grant_key" ON "leave_lots" ("employee_id", "period_start") WHERE "source" = 'GRANT';
-- First-expiring-first allocation and the expiry job. It also serves the FK of "employee_id".
CREATE INDEX "leave_lots_employee_id_bucket_expires_on_idx" ON "leave_lots" ("employee_id", "bucket", "expires_on");
-- The daily expiry job pages by (expires_on, id) (DueExpiryLots).
CREATE INDEX "leave_lots_expires_on_id_idx" ON "leave_lots" ("expires_on", "id");

-- One row per port or HR operation. It is the idempotency record (BR7, AB3, S11). Insert only.
CREATE TABLE "leave_operations" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "operation_kind" VARCHAR(20) NOT NULL,
    "employee_id" TEXT NOT NULL,
    "reference_type" VARCHAR(20) NOT NULL,
    -- A request id, a holiday work record id, "<actor id>:<idempotency key>", "<import_id>:<csv row number>",
    -- "<lot id>:<run date>", or "<employee id>:<period start>". Text with no FK (data rule 6).
    "reference_id" TEXT NOT NULL,
    -- Set for ADJUST. The same key with another hash gives 409 (S11).
    "request_hash" BYTEA,
    -- Null for a system operation.
    "actor_account_id" TEXT,
    -- The business date used for the usable balance.
    "as_of" DATE NOT NULL,
    -- Set for the operation of an upload row. Null for a single adjustment.
    "adjustment_run_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "leave_operations_pkey" PRIMARY KEY ("id"),
    -- The target of the composite FK of "leave_ledger_entries" (D13): an entry names the employee of its operation.
    CONSTRAINT "leave_operations_id_employee_id_key" UNIQUE ("id", "employee_id"),
    CONSTRAINT "leave_operations_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_operations_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_operations_adjustment_run_id_fkey" FOREIGN KEY ("adjustment_run_id") REFERENCES "leave_adjustment_runs"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_operations_operation_kind_check" CHECK ("operation_kind" IN ('HOLD', 'USE', 'RELEASE', 'REVERSE', 'CREDIT', 'ADJUST', 'EXPIRE', 'GRANT', 'CARRY')),
    CONSTRAINT "leave_operations_reference_type_check" CHECK ("reference_type" IN ('REQUEST', 'OVERTIME', 'ADJUST_KEY', 'SYSTEM')),
    CONSTRAINT "leave_operations_reference_id_length_check" CHECK (char_length("reference_id") BETWEEN 1 AND 200),
    CONSTRAINT "leave_operations_adjust_request_hash_check" CHECK ("operation_kind" <> 'ADJUST' OR "request_hash" IS NOT NULL),
    -- A user action has an actor. The actor is null only for a system operation: EXPIRE, GRANT, CARRY, and the RELEASE
    -- that the request expiry job writes (a request that expires has no deciding account).
    CONSTRAINT "leave_operations_user_action_actor_check" CHECK ("operation_kind" NOT IN ('HOLD', 'USE', 'REVERSE', 'CREDIT', 'ADJUST') OR "actor_account_id" IS NOT NULL)
);

-- The idempotency key (BR7, S11, D03): the second guard against a lost employee lock.
CREATE UNIQUE INDEX "leave_operations_reference_type_reference_id_operation_kind_key" ON "leave_operations" ("reference_type", "reference_id", "operation_kind");
-- FK check indexes (D02). "employee_id" also serves the history of one employee.
CREATE INDEX "leave_operations_employee_id_created_at_idx" ON "leave_operations" ("employee_id", "created_at");
CREATE INDEX "leave_operations_adjustment_run_id_idx" ON "leave_operations" ("adjustment_run_id") WHERE "adjustment_run_id" IS NOT NULL;
CREATE INDEX "leave_operations_actor_account_id_idx" ON "leave_operations" ("actor_account_id") WHERE "actor_account_id" IS NOT NULL;

-- The append-only ledger (BR1). Insert only. "lot_id" is NOT NULL for every kind: a HOLD and a RELEASE are written per lot.
CREATE TABLE "leave_ledger_entries" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "lot_id" TEXT NOT NULL,
    "operation_id" TEXT NOT NULL,
    "bucket" VARCHAR(20) NOT NULL,
    "kind" VARCHAR(20) NOT NULL,
    "balance_units" INTEGER NOT NULL,
    "held_units" INTEGER NOT NULL,
    -- Display copies of the operation (data rule 5). Text with no FK (data rule 6).
    "reference_type" VARCHAR(20) NOT NULL,
    "reference_id" TEXT NOT NULL,
    "reference_date" DATE,
    "occurred_on" DATE NOT NULL,
    -- Null only for a system kind.
    "actor_account_id" TEXT,
    "reason" TEXT,
    -- Set only for CARRY: one entry out of the source lot and one entry into the carry lot share it.
    "transfer_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "leave_ledger_entries_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "leave_ledger_entries_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- D13: the employee and the bucket of an entry equal those of its lot, and the employee equals that of its operation.
    -- These composite FKs also carry the existence check of "lot_id" and "operation_id".
    CONSTRAINT "leave_ledger_entries_lot_employee_bucket_fkey" FOREIGN KEY ("lot_id", "employee_id", "bucket") REFERENCES "leave_lots"("id", "employee_id", "bucket") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_ledger_entries_operation_employee_fkey" FOREIGN KEY ("operation_id", "employee_id") REFERENCES "leave_operations"("id", "employee_id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_ledger_entries_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_ledger_entries_bucket_check" CHECK ("bucket" IN ('ANNUAL', 'COMPENSATORY')),
    CONSTRAINT "leave_ledger_entries_kind_check" CHECK ("kind" IN ('GRANT', 'HOLD', 'USE', 'RELEASE', 'EXPIRE', 'ADJUST', 'COMP_CREDIT', 'CARRY', 'REVERSAL')),
    CONSTRAINT "leave_ledger_entries_reference_type_check" CHECK ("reference_type" IN ('REQUEST', 'OVERTIME', 'ADJUST_KEY', 'SYSTEM')),
    -- IS NOT NULL is explicit: a NULL reason would pass a plain length CHECK.
    CONSTRAINT "leave_ledger_entries_adjust_reason_check" CHECK ("kind" <> 'ADJUST' OR ("reason" IS NOT NULL AND char_length("reason") BETWEEN 10 AND 1000)),
    CONSTRAINT "leave_ledger_entries_reason_length_check" CHECK ("reason" IS NULL OR char_length("reason") <= 1000),
    -- A user action has an actor. The actor is null only for a system kind: GRANT, EXPIRE, CARRY, and the RELEASE
    -- that the request expiry job writes.
    CONSTRAINT "leave_ledger_entries_user_action_actor_check" CHECK ("kind" NOT IN ('HOLD', 'USE', 'COMP_CREDIT', 'ADJUST', 'REVERSAL') OR "actor_account_id" IS NOT NULL),
    CONSTRAINT "leave_ledger_entries_nonzero_check" CHECK ("balance_units" <> 0 OR "held_units" <> 0),
    CONSTRAINT "leave_ledger_entries_transfer_id_check" CHECK (("kind" = 'CARRY') = ("transfer_id" IS NOT NULL)),
    -- Signs per kind (data rule 1): one CHECK per kind, so no hand-built entry can break the head.
    CONSTRAINT "leave_ledger_entries_grant_signs_check" CHECK ("kind" <> 'GRANT' OR ("balance_units" > 0 AND "held_units" = 0)),
    CONSTRAINT "leave_ledger_entries_comp_credit_signs_check" CHECK ("kind" <> 'COMP_CREDIT' OR ("balance_units" > 0 AND "held_units" = 0)),
    CONSTRAINT "leave_ledger_entries_carry_signs_check" CHECK ("kind" <> 'CARRY' OR ("balance_units" <> 0 AND "held_units" = 0)),
    CONSTRAINT "leave_ledger_entries_hold_signs_check" CHECK ("kind" <> 'HOLD' OR ("balance_units" = 0 AND "held_units" > 0)),
    CONSTRAINT "leave_ledger_entries_release_signs_check" CHECK ("kind" <> 'RELEASE' OR ("balance_units" = 0 AND "held_units" < 0)),
    CONSTRAINT "leave_ledger_entries_use_signs_check" CHECK ("kind" <> 'USE' OR ("balance_units" < 0 AND "held_units" <= 0)),
    CONSTRAINT "leave_ledger_entries_expire_signs_check" CHECK ("kind" <> 'EXPIRE' OR ("balance_units" < 0 AND "held_units" = 0)),
    CONSTRAINT "leave_ledger_entries_adjust_signs_check" CHECK ("kind" <> 'ADJUST' OR ("balance_units" <> 0 AND "held_units" = 0)),
    CONSTRAINT "leave_ledger_entries_reversal_signs_check" CHECK ("kind" <> 'REVERSAL' OR ("balance_units" <> 0 AND "held_units" = 0))
);

-- One out entry and one in entry per carry transfer (data rule 5a). The second key part is the direction.
CREATE UNIQUE INDEX "leave_ledger_entries_transfer_id_direction_key" ON "leave_ledger_entries" ("transfer_id", ("balance_units" > 0)) WHERE "kind" = 'CARRY';
-- The ledger read (keyset and page). It also serves the FK of "employee_id".
CREATE INDEX "leave_ledger_entries_employee_id_occurred_on_id_idx" ON "leave_ledger_entries" ("employee_id", "occurred_on" DESC, "id" DESC);
-- The lot balance and the held units of a lot (the leading "lot_id"). It is also the child index of the composite FK (D02, D13).
CREATE INDEX "leave_ledger_entries_lot_id_employee_id_bucket_idx" ON "leave_ledger_entries" ("lot_id", "employee_id", "bucket");
-- The replay read (the leading "operation_id"). It is also the child index of the composite FK (D02, D13).
CREATE INDEX "leave_ledger_entries_operation_id_employee_id_idx" ON "leave_ledger_entries" ("operation_id", "employee_id");
-- The actor read. It also serves the FK of "actor_account_id".
CREATE INDEX "leave_ledger_entries_actor_account_id_occurred_on_idx" ON "leave_ledger_entries" ("actor_account_id", "occurred_on");

-- BR1, AC26, S13: an entry and a lot never change and never go away. The row triggers refuse every role, the owner included.
-- A TRUNCATE is refused too, unless the transaction sets "hris.ledger_maintenance" to 'on' (SET LOCAL). Only the test
-- cleanup of dbtest sets it. The application never does.
-- The REVOKE below covers PUBLIC only. The name of the application role is deployment configuration and is not in the repo.
-- The deployment gives that role SELECT and INSERT only, on tables that a separate owner role owns (data.md, operations note).
-- A role that owns the table can still drop a trigger on purpose.
-- +goose StatementBegin
CREATE FUNCTION "leave_append_only"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only (% refused)', TG_TABLE_NAME, TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "leave_ledger_entries_append_only"
BEFORE UPDATE OR DELETE ON "leave_ledger_entries"
FOR EACH ROW EXECUTE FUNCTION "leave_append_only"();

CREATE TRIGGER "leave_lots_append_only"
BEFORE UPDATE OR DELETE ON "leave_lots"
FOR EACH ROW EXECUTE FUNCTION "leave_append_only"();

-- +goose StatementBegin
CREATE FUNCTION "leave_truncate_guard"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('hris.ledger_maintenance', true) IS DISTINCT FROM 'on' THEN
    RAISE EXCEPTION '% is append-only (TRUNCATE refused)', TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
  END IF;
  RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "leave_ledger_entries_truncate_guard"
BEFORE TRUNCATE ON "leave_ledger_entries"
FOR EACH STATEMENT EXECUTE FUNCTION "leave_truncate_guard"();

CREATE TRIGGER "leave_lots_truncate_guard"
BEFORE TRUNCATE ON "leave_lots"
FOR EACH STATEMENT EXECUTE FUNCTION "leave_truncate_guard"();

REVOKE UPDATE, DELETE, TRUNCATE ON "leave_ledger_entries", "leave_lots" FROM PUBLIC;

-- One row per employee and period that the grant job settled, also a zero or skipped grant (BR3). Insert only.
-- It is also the chain of periods: each mark stores the date of the next period.
CREATE TABLE "leave_grant_marks" (
    "employee_id" TEXT NOT NULL,
    "period_start" DATE NOT NULL,
    -- 0 for the opening mark that has no grant.
    "period_no" INTEGER NOT NULL,
    -- The length that was read at "period_start".
    "period_months" INTEGER NOT NULL,
    "next_due_on" DATE NOT NULL,
    "granted_units" INTEGER NOT NULL,
    -- Null for a zero or skipped grant.
    "lot_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "leave_grant_marks_pkey" PRIMARY KEY ("employee_id", "period_start"),
    CONSTRAINT "leave_grant_marks_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- D13: the employee and the period of a mark equal those of its lot. A zero grant has a null "lot_id": the FK
    -- (MATCH SIMPLE) then checks nothing, and "leave_grant_marks_lot_granted_check" keeps that case exact.
    CONSTRAINT "leave_grant_marks_lot_employee_period_fkey" FOREIGN KEY ("lot_id", "employee_id", "period_start") REFERENCES "leave_lots"("id", "employee_id", "period_start") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_grant_marks_period_no_check" CHECK ("period_no" >= 0),
    CONSTRAINT "leave_grant_marks_period_months_check" CHECK ("period_months" > 0),
    CONSTRAINT "leave_grant_marks_next_due_on_check" CHECK ("next_due_on" > "period_start"),
    CONSTRAINT "leave_grant_marks_granted_units_check" CHECK ("granted_units" >= 0),
    -- A mark has a lot when, and only when, it granted units.
    CONSTRAINT "leave_grant_marks_lot_granted_check" CHECK (("granted_units" > 0) = ("lot_id" IS NOT NULL))
);

-- The latest mark of an employee is the first row of this index (DISTINCT ON), so no "latest" flag exists (to3-s0-F7).
CREATE INDEX "leave_grant_marks_employee_id_period_start_desc_idx" ON "leave_grant_marks" ("employee_id", "period_start" DESC);
-- FK check index (D02). The primary key serves "employee_id".
CREATE INDEX "leave_grant_marks_lot_id_employee_id_period_start_idx" ON "leave_grant_marks" ("lot_id", "employee_id", "period_start") WHERE "lot_id" IS NOT NULL;

-- The balance and the held units per employee and bucket, kept in the ledger transaction (AC26). A derived value.
CREATE TABLE "leave_balance_heads" (
    "employee_id" TEXT NOT NULL,
    "bucket" VARCHAR(20) NOT NULL,
    "balance_units" INTEGER NOT NULL DEFAULT 0,
    "held_units" INTEGER NOT NULL DEFAULT 0,

    CONSTRAINT "leave_balance_heads_pkey" PRIMARY KEY ("employee_id", "bucket"),
    CONSTRAINT "leave_balance_heads_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_balance_heads_bucket_check" CHECK ("bucket" IN ('ANNUAL', 'COMPENSATORY')),
    CONSTRAINT "leave_balance_heads_balance_units_check" CHECK ("balance_units" >= 0),
    CONSTRAINT "leave_balance_heads_held_units_check" CHECK ("held_units" >= 0),
    -- Never overdrawn (BR7).
    CONSTRAINT "leave_balance_heads_held_le_balance_check" CHECK ("held_units" <= "balance_units")
);

-- The count of adjustment operations per actor and business date for the audit alert (BR18, BR21).
CREATE TABLE "leave_adjust_counters" (
    "actor_account_id" TEXT NOT NULL,
    "day" DATE NOT NULL,
    "count" INTEGER NOT NULL,
    -- Null until the alert is raised.
    "alerted_at" TIMESTAMPTZ(3),

    CONSTRAINT "leave_adjust_counters_pkey" PRIMARY KEY ("actor_account_id", "day"),
    CONSTRAINT "leave_adjust_counters_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "leave_adjust_counters_count_check" CHECK ("count" > 0)
);

-- Idempotency of the other HR writes: type create, change, activate, deactivate (S11).
CREATE TABLE "leave_commands" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "actor_account_id" TEXT NOT NULL,
    "operation" VARCHAR(50) NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    -- The id of the result (the leave type item id). Text with no FK.
    "result_ref" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "leave_commands_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "leave_commands_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- The key also serves the FK of "actor_account_id".
    CONSTRAINT "leave_commands_actor_account_id_operation_idempotency_key_key" UNIQUE ("actor_account_id", "operation", "idempotency_key"),
    -- One stable constant per action (the leave type writes of Data Master).
    CONSTRAINT "leave_commands_operation_check" CHECK ("operation" IN ('TYPE_CREATE', 'TYPE_UPDATE', 'TYPE_ACTIVATE', 'TYPE_DEACTIVATE')),
    CONSTRAINT "leave_commands_idempotency_key_length_check" CHECK (char_length("idempotency_key") BETWEEN 1 AND 64)
);

-- The fixed go-live date of the annual grant job (open item O1, flow.md §2). One row, never updated.
-- Job progress lives in "leave_grant_marks"."next_due_on" per employee.
-- This file inserts no row: CURRENT_DATE follows the session time zone, not BUSINESS_TIME_ZONE. The post-sync seed of
-- cmd/migrate (T68) inserts the row with ON CONFLICT DO NOTHING and the business date of BUSINESS_TIME_ZONE.
CREATE TABLE "leave_cursors" (
    "name" TEXT NOT NULL,
    "grant_from" DATE NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "leave_cursors_pkey" PRIMARY KEY ("name"),
    CONSTRAINT "leave_cursors_name_check" CHECK ("name" = 'annual_grant')
);

-- +goose Down
-- Drops only what Up created, children first. The Down of 00046 still drops "permohonan_time_off" later,
-- so this file first removes the FK and the index that it added to that table.
ALTER TABLE "permohonan_time_off" DROP CONSTRAINT "permohonan_time_off_leave_type_id_fkey";
DROP INDEX "permohonan_time_off_leave_type_id_idx";
DROP TRIGGER "leave_lots_truncate_guard" ON "leave_lots";
DROP TRIGGER "leave_ledger_entries_truncate_guard" ON "leave_ledger_entries";
DROP TRIGGER "leave_lots_append_only" ON "leave_lots";
DROP TRIGGER "leave_ledger_entries_append_only" ON "leave_ledger_entries";
DROP FUNCTION "leave_truncate_guard"();
DROP FUNCTION "leave_append_only"();
DROP TABLE "leave_cursors";
DROP TABLE "leave_commands";
DROP TABLE "leave_adjust_counters";
DROP TABLE "leave_balance_heads";
DROP TABLE "leave_grant_marks";
DROP TABLE "leave_ledger_entries";
DROP TABLE "leave_operations";
DROP TABLE "leave_lots";
DROP TABLE "leave_adjustment_runs";
DROP TABLE "leave_types";
