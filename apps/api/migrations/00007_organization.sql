-- +goose Up
-- Organization module (docs/modules/organization/data.md; docs/plans/2026-12-22-hr-core.md T6, N1).
-- Creates: contract_types, employee_assignments, employee_contracts, contract_expiry_notices,
-- organization_requests. It drops nothing and seeds no row (the reference list kinds assignment_type
-- and work_arrangement and their items come in the seed migration, T12).
-- "updated_at" keeps no database default, as in 00001 and 00003. Ids are TEXT with a UUID default.
-- Times are TIMESTAMPTZ(3). The extension btree_gist comes from 00003; IF NOT EXISTS keeps this file standalone.
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- BR16: contract type master data. Category values equal the spec enum ContractCategory.
CREATE TABLE "contract_types" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "name" VARCHAR(100) NOT NULL,
    "category" VARCHAR(20) NOT NULL,
    "default_months" INTEGER,
    "active" BOOLEAN NOT NULL DEFAULT true,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,
    "updated_by" VARCHAR(100),

    CONSTRAINT "contract_types_pkey" PRIMARY KEY ("id"),
    -- The composite FK of employee_contracts points here. It freezes the category of a used type (BR16, AC22).
    CONSTRAINT "contract_types_id_category_key" UNIQUE ("id", "category"),
    CONSTRAINT "contract_types_name_length_check" CHECK (char_length("name") BETWEEN 1 AND 100),
    CONSTRAINT "contract_types_category_check" CHECK ("category" IN ('PERMANENT', 'FIXED_TERM', 'OTHER')),
    -- The upper bound keeps "start date + N months" inside the date range (BR18).
    CONSTRAINT "contract_types_default_months_check" CHECK ("default_months" IS NULL OR "default_months" BETWEEN 1 AND 1200)
);

-- BR16: the name is unique, case-insensitive.
CREATE UNIQUE INDEX "contract_types_name_lower_key" ON "contract_types" (lower("name"));

-- BR1-BR10: assignment rows. A live row is never edited except the close (period) and the cancel (BR8, BR10).
-- "period" is half-open [from, to): the end date is the first day that the row no longer applies (BR8).
CREATE TABLE "employee_assignments" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    -- Constant columns make each composite FK check its reference list kind.
    "assignment_type_kind" VARCHAR(50) NOT NULL DEFAULT 'assignment_type',
    "assignment_type_id" TEXT NOT NULL,
    "division_id" TEXT NOT NULL,
    "position_id" TEXT NOT NULL,
    "location_id" TEXT NOT NULL,
    "employee_type_kind" VARCHAR(50) NOT NULL DEFAULT 'employee_type',
    "employee_type_id" TEXT NOT NULL,
    "work_arrangement_kind" VARCHAR(50) NOT NULL DEFAULT 'work_arrangement',
    "work_arrangement_id" TEXT NOT NULL,
    "manager_id" TEXT,
    -- Snapshot of the Settings priority of the type at the write (BR2, BR11).
    "priority" INTEGER NOT NULL,
    "period" DATERANGE NOT NULL,
    -- BR13: the deciding actor, read again by the Jabatan job. No FK: the actor may be deleted later.
    "decided_by_account_id" TEXT NOT NULL,
    "decided_by_name" VARCHAR(200) NOT NULL,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancel_reason" VARCHAR(500),
    "cancelled_by_account_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "employee_assignments_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "employee_assignments_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_manager_id_fkey" FOREIGN KEY ("manager_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_division_id_fkey" FOREIGN KEY ("division_id") REFERENCES "divisions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_position_id_fkey" FOREIGN KEY ("position_id") REFERENCES "positions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_assignment_type_fkey" FOREIGN KEY ("assignment_type_kind", "assignment_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_employee_type_fkey" FOREIGN KEY ("employee_type_kind", "employee_type_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_work_arrangement_fkey" FOREIGN KEY ("work_arrangement_kind", "work_arrangement_id") REFERENCES "reference_list_items"("kind", "id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "employee_assignments_assignment_type_kind_check" CHECK ("assignment_type_kind" = 'assignment_type'),
    CONSTRAINT "employee_assignments_employee_type_kind_check" CHECK ("employee_type_kind" = 'employee_type'),
    CONSTRAINT "employee_assignments_work_arrangement_kind_check" CHECK ("work_arrangement_kind" = 'work_arrangement'),
    -- BR6: an employee is not its own manager (a cycle needs the recursive check in the service).
    CONSTRAINT "employee_assignments_manager_not_self_check" CHECK ("manager_id" IS DISTINCT FROM "employee_id"),
    CONSTRAINT "employee_assignments_priority_check" CHECK ("priority" > 0),
    -- A start date is required; the end may be open. The range is never empty and always [from, to).
    CONSTRAINT "employee_assignments_period_check" CHECK (
        NOT isempty("period") AND NOT lower_inf("period") AND lower_inc("period") AND NOT upper_inc("period")
    ),
    CONSTRAINT "employee_assignments_decided_by_name_length_check" CHECK (char_length("decided_by_name") BETWEEN 1 AND 200),
    -- BR10: a cancelled row holds the time, the reason, and the actor; a live row holds none of them.
    CONSTRAINT "employee_assignments_cancel_check" CHECK (
        ("cancelled_at" IS NULL AND "cancel_reason" IS NULL AND "cancelled_by_account_id" IS NULL)
        OR ("cancelled_at" IS NOT NULL AND "cancel_reason" IS NOT NULL AND "cancelled_by_account_id" IS NOT NULL
            AND char_length("cancel_reason") BETWEEN 1 AND 500)
    ),
    -- BR3: two live rows of one employee with the same priority never overlap. A cancelled row never blocks.
    CONSTRAINT "employee_assignments_no_overlap" EXCLUDE USING gist (
        "employee_id" WITH =,
        "priority" WITH =,
        "period" WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

CREATE INDEX "employee_assignments_employee_id_period_idx" ON "employee_assignments" ("employee_id", (lower("period")));
CREATE INDEX "employee_assignments_manager_id_idx" ON "employee_assignments" ("manager_id") WHERE "manager_id" IS NOT NULL;
-- BR24 and the rbac delete guard: a division or position that a row uses cannot be deleted (RESTRICT FK, D02).
CREATE INDEX "employee_assignments_division_id_idx" ON "employee_assignments" ("division_id");
CREATE INDEX "employee_assignments_position_id_idx" ON "employee_assignments" ("position_id");
CREATE INDEX "employee_assignments_location_id_idx" ON "employee_assignments" ("location_id");
CREATE INDEX "employee_assignments_assignment_type_idx" ON "employee_assignments" ("assignment_type_kind", "assignment_type_id");
CREATE INDEX "employee_assignments_employee_type_idx" ON "employee_assignments" ("employee_type_kind", "employee_type_id");
CREATE INDEX "employee_assignments_work_arrangement_idx" ON "employee_assignments" ("work_arrangement_kind", "work_arrangement_id");

-- BR17-BR20: contract rows. "period" holds the contract with its last day included: the application writes
-- daterange(start, last_day, '[]'), and Postgres stores it as [start, last_day + 1). An open end is allowed.
CREATE TABLE "employee_contracts" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "contract_type_id" TEXT NOT NULL,
    -- Snapshot of the type category (BR19). The composite FK keeps it equal to the type.
    "category" VARCHAR(20) NOT NULL,
    "contract_number" VARCHAR(100) NOT NULL,
    "period" DATERANGE NOT NULL,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancel_reason" VARCHAR(500),
    "cancelled_by_account_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "employee_contracts_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "employee_contracts_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- ON UPDATE RESTRICT: a category change of a used type is refused by the database, with no trigger race (BR16, AC22).
    CONSTRAINT "employee_contracts_type_category_fkey" FOREIGN KEY ("contract_type_id", "category") REFERENCES "contract_types"("id", "category") ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT "employee_contracts_employee_id_contract_number_key" UNIQUE ("employee_id", "contract_number"),
    CONSTRAINT "employee_contracts_contract_number_length_check" CHECK (char_length("contract_number") BETWEEN 1 AND 100),
    CONSTRAINT "employee_contracts_period_check" CHECK (NOT isempty("period") AND NOT lower_inf("period") AND lower_inc("period")),
    -- BR17: a fixed-term contract has an end date.
    CONSTRAINT "employee_contracts_fixed_term_end_check" CHECK ("category" <> 'FIXED_TERM' OR NOT upper_inf("period")),
    CONSTRAINT "employee_contracts_cancel_check" CHECK (
        ("cancelled_at" IS NULL AND "cancel_reason" IS NULL AND "cancelled_by_account_id" IS NULL)
        OR ("cancelled_at" IS NOT NULL AND "cancel_reason" IS NOT NULL AND "cancelled_by_account_id" IS NOT NULL
            AND char_length("cancel_reason") BETWEEN 1 AND 500)
    ),
    -- BR17: one employee has no two live contracts that overlap, the last day included.
    CONSTRAINT "employee_contracts_no_overlap" EXCLUDE USING gist (
        "employee_id" WITH =,
        "period" WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

CREATE INDEX "employee_contracts_type_category_idx" ON "employee_contracts" ("contract_type_id", "category");
-- The expiry job and the worklist read live contracts by their end (BR22).
CREATE INDEX "employee_contracts_upper_period_idx" ON "employee_contracts" ((upper("period"))) WHERE "cancelled_at" IS NULL;

-- BR22: one in-app notification per contract, last day, and recipient.
CREATE TABLE "contract_expiry_notices" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "contract_id" TEXT NOT NULL,
    "last_day" DATE NOT NULL,
    "recipient_account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "contract_expiry_notices_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "contract_expiry_notices_contract_id_fkey" FOREIGN KEY ("contract_id") REFERENCES "employee_contracts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "contract_expiry_notices_recipient_fkey" FOREIGN KEY ("recipient_account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "contract_expiry_notices_contract_last_day_recipient_key" UNIQUE ("contract_id", "last_day", "recipient_account_id")
);

CREATE INDEX "contract_expiry_notices_recipient_account_id_idx" ON "contract_expiry_notices" ("recipient_account_id");
-- The 90-day retention delete reads by age (organization/data.md, delete strategy).
CREATE INDEX "contract_expiry_notices_created_at_idx" ON "contract_expiry_notices" ("created_at");

-- S11: idempotency of the assignment and contract POSTs, as settings_requests (00003). The row is
-- inserted in the same transaction as the effect.
CREATE TABLE "organization_requests" (
    "actor_account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "result_type" VARCHAR(20) NOT NULL,
    "result_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "organization_requests_pkey" PRIMARY KEY ("actor_account_id", "idempotency_key"),
    CONSTRAINT "organization_requests_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "organization_requests_result_type_check" CHECK ("result_type" IN ('assignment', 'contract'))
);

CREATE INDEX "organization_requests_created_at_idx" ON "organization_requests" ("created_at");

-- +goose Down
DROP TABLE IF EXISTS "organization_requests";
DROP TABLE IF EXISTS "contract_expiry_notices";
DROP TABLE IF EXISTS "employee_contracts";
DROP TABLE IF EXISTS "employee_assignments";
DROP TABLE IF EXISTS "contract_types";
-- btree_gist stays: 00003 owns it.
