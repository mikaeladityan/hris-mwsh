-- +goose Up
-- Schedule delta of time off (docs/modules/schedule/delta-time-off.md §1; docs/plans/2026-12-24-time-off.md T6, N3).
-- Creates the table schedule_day_exceptions: one day off, or custom hours for one day, of one employee.
-- Delete strategy (D11): never deleted. A removal sets "cancelled_at" and "cancelled_by_account_id".
-- Ids are TEXT with a UUID default. The table is never updated except by a cancel, so it has no "updated_at".
-- It seeds no row and changes no existing object.
CREATE TABLE "schedule_day_exceptions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "work_date" DATE NOT NULL,
    "kind" VARCHAR(20) NOT NULL,
    -- Local times of the employee's location. An overnight span ends on the next day (custom_end < custom_start).
    "custom_start" TIME,
    "custom_end" TIME,
    "reason" VARCHAR(500) NOT NULL,
    "source" VARCHAR(20) NOT NULL,
    -- Text with no FK: permohonan owns the request table and no module imports another (A04).
    "request_id" TEXT,
    "created_by_account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by_account_id" TEXT,

    CONSTRAINT "schedule_day_exceptions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "schedule_day_exceptions_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_day_exceptions_created_by_account_id_fkey" FOREIGN KEY ("created_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_day_exceptions_cancelled_by_account_id_fkey" FOREIGN KEY ("cancelled_by_account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "schedule_day_exceptions_kind_check" CHECK ("kind" IN ('DAY_OFF', 'CUSTOM_HOURS')),
    CONSTRAINT "schedule_day_exceptions_source_check" CHECK ("source" IN ('HR', 'REQUEST')),
    -- to-s8-F7: DAY_OFF has no hours; CUSTOM_HOURS has both, and they differ (an overnight span is allowed).
    CONSTRAINT "schedule_day_exceptions_hours_check" CHECK (
        ("kind" = 'DAY_OFF' AND "custom_start" IS NULL AND "custom_end" IS NULL)
        OR ("kind" = 'CUSTOM_HOURS' AND "custom_start" IS NOT NULL AND "custom_end" IS NOT NULL AND "custom_end" <> "custom_start")
    ),
    CONSTRAINT "schedule_day_exceptions_source_request_check" CHECK (("source" = 'REQUEST') = ("request_id" IS NOT NULL)),
    CONSTRAINT "schedule_day_exceptions_cancel_pair_check" CHECK (("cancelled_at" IS NULL) = ("cancelled_by_account_id" IS NULL)),
    CONSTRAINT "schedule_day_exceptions_reason_length_check" CHECK (char_length("reason") BETWEEN 1 AND 500)
);

-- One live exception per employee and day (D03). It also serves the reader (employee_id, work_date).
CREATE UNIQUE INDEX "schedule_day_exceptions_one_live_per_day" ON "schedule_day_exceptions" ("employee_id", "work_date") WHERE ("cancelled_at" IS NULL);
-- to-s8-F3: no "cancelled_at" condition. A replay of Apply after Remove finds the cancelled row and never revives it.
-- An HR exception has no request_id and is not covered.
CREATE UNIQUE INDEX "schedule_day_exceptions_request_id_work_date_key" ON "schedule_day_exceptions" ("request_id", "work_date") WHERE ("request_id" IS NOT NULL);
-- FK check indexes (D02). The request_id key above serves the removal by request (leading column).
CREATE INDEX "schedule_day_exceptions_created_by_account_id_idx" ON "schedule_day_exceptions" ("created_by_account_id");
CREATE INDEX "schedule_day_exceptions_cancelled_by_account_id_idx" ON "schedule_day_exceptions" ("cancelled_by_account_id") WHERE "cancelled_by_account_id" IS NOT NULL;

-- +goose Down
DROP TABLE "schedule_day_exceptions";
