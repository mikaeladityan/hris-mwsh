-- +goose Up
-- Schedule module, part 4 (docs/modules/schedule/data.md; docs/plans/2026-12-22-schedule.md T6, N2, N8).
-- Creates: schedule_requests (idempotency identity, S11, BR32) and schedule_roster_notices (BR23).
-- It alters and drops no existing object and seeds no row. The notice table comes last because it
-- depends on schedule_rosters (00022).

-- S11, BR32: the idempotency identity of the POST routes and of PUT /rosters/{id}/entries. The row is inserted in
-- the transaction of the effect, after the advisory lock of the key. The request hash is over the canonical body.
CREATE TABLE "schedule_requests" (
    "actor_account_id" TEXT NOT NULL,
    "idempotency_key" VARCHAR(64) NOT NULL,
    "request_hash" BYTEA NOT NULL,
    "result_type" VARCHAR(20) NOT NULL,
    -- The id of the created or saved row. A bulk fill stores the id of its first roster here and all ids in "result".
    "result_id" TEXT NOT NULL,
    -- The stored answer of a replay. For the entry save: the new row_version and the findings (BR32).
    "result" JSONB,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "schedule_requests_pkey" PRIMARY KEY ("actor_account_id", "idempotency_key"),
    CONSTRAINT "schedule_requests_actor_account_id_fkey" FOREIGN KEY ("actor_account_id") REFERENCES "accounts"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "schedule_requests_result_type_check" CHECK (
        "result_type" IN ('pattern', 'version', 'assignment', 'roster', 'entries', 'bulk_fill', 'revision', 'correction')
    ),
    CONSTRAINT "schedule_requests_result_check" CHECK ("result" IS NULL OR jsonb_typeof("result") = 'object')
);

CREATE INDEX "schedule_requests_created_at_idx" ON "schedule_requests" ("created_at");

-- BR23: marks that an employee was notified for one roster revision. A repeat lock never notifies twice (AC41, AB11).
-- A notice row is history: RESTRICT on both parents.
CREATE TABLE "schedule_roster_notices" (
    "roster_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "notified_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "schedule_roster_notices_pkey" PRIMARY KEY ("roster_id", "employee_id"),
    CONSTRAINT "schedule_roster_notices_roster_id_fkey" FOREIGN KEY ("roster_id") REFERENCES "schedule_rosters"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_roster_notices_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);

CREATE INDEX "schedule_roster_notices_employee_id_idx" ON "schedule_roster_notices" ("employee_id");

-- +goose Down
DROP TABLE IF EXISTS "schedule_roster_notices";
DROP TABLE IF EXISTS "schedule_requests";
