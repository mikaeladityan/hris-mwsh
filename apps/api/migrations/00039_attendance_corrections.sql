-- +goose Up
-- Attendance module, part 3 (docs/modules/attendance/data.md; docs/plans/2026-12-23-attendance.md T6, N2).
-- Creates: the enums attendance_anomaly_kind, attendance_correction_target, attendance_correction_source,
-- attendance_request_kind, attendance_attempt_reason and the tables attendance_corrections, attendance_anomalies,
-- attendance_attempts. It alters and drops no existing object and seeds no row. Ids are TEXT with a UUID default.
-- Delete strategy (D11): a correction is never updated and never deleted. An anomaly is rebuilt by the status job and a
-- resolved row stays. An attempt row is deleted by the 90-day job (BR41). Actor columns hold the account id with no FK.

-- Same members as the spec enums AttendanceAnomalyKind, AttendanceCorrectionTarget, AttendanceCorrectionSource,
-- AttendanceRequestKind, AttendanceAttemptReason (parity).
CREATE TYPE "attendance_anomaly_kind" AS ENUM (
    'NOT_CLOCKED_IN', 'MISSING_CLOCK_OUT', 'OPEN_PAST_END', 'LATE', 'EARLY_LEAVE', 'OUT_OF_ZONE', 'BREAK_OVER', 'BREAK_OPEN', 'ABSENT'
);
CREATE TYPE "attendance_correction_target" AS ENUM ('IN', 'OUT', 'BREAK_START', 'BREAK_END', 'ABSENCE');
CREATE TYPE "attendance_correction_source" AS ENUM ('HR', 'REQUEST');
CREATE TYPE "attendance_request_kind" AS ENUM (
    'FORGOT_CLOCK_IN', 'FORGOT_CLOCK_OUT', 'DEVICE_OR_NETWORK_FAILURE', 'LATE_REASON', 'EARLY_LEAVE_REASON', 'OUT_OF_ZONE_REVIEW'
);
CREATE TYPE "attendance_attempt_reason" AS ENUM ('LOW_ACCURACY', 'CHALLENGE_INVALID', 'SUSPICIOUS_PUNCH');

-- BR22, BR23, BR43: append-only corrections. HR direct (source HR) and approved requests (source REQUEST).
CREATE TABLE "attendance_corrections" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "record_id" TEXT NOT NULL,
    "target" "attendance_correction_target" NOT NULL,
    -- The break that a BREAK_START or BREAK_END correction changes. Null for the other targets.
    "break_id" TEXT,
    -- Null for ABSENCE (value_after) and for a target that had no time (value_before).
    "value_before" TIMESTAMPTZ(3),
    "value_after" TIMESTAMPTZ(3),
    "reason" VARCHAR(1000) NOT NULL,
    "actor_account_id" TEXT NOT NULL,
    "source" "attendance_correction_source" NOT NULL,
    -- Permohonan owns the request; no FK. The kind is the port enum (README, Ports for Permohonan).
    "request_id" TEXT,
    "request_kind" "attendance_request_kind",
    "idempotency_key" UUID NOT NULL,
    "request_hash" BYTEA NOT NULL,
    -- BR42: the row version of the record that the actor saw.
    "row_version_before" INTEGER NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "attendance_corrections_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_corrections_record_id_fkey" FOREIGN KEY ("record_id") REFERENCES "attendance_records"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_corrections_break_id_fkey" FOREIGN KEY ("break_id") REFERENCES "attendance_breaks"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_corrections_record_id_idempotency_key_key" UNIQUE ("record_id", "idempotency_key"),
    CONSTRAINT "attendance_corrections_reason_check" CHECK (char_length("reason") BETWEEN 10 AND 1000),
    CONSTRAINT "attendance_corrections_request_hash_check" CHECK (octet_length("request_hash") = 32),
    CONSTRAINT "attendance_corrections_row_version_check" CHECK ("row_version_before" >= 1),
    CONSTRAINT "attendance_corrections_break_check" CHECK (("target" IN ('BREAK_START', 'BREAK_END')) = ("break_id" IS NOT NULL)),
    CONSTRAINT "attendance_corrections_absence_check" CHECK ("target" <> 'ABSENCE' OR "value_after" IS NULL),
    CONSTRAINT "attendance_corrections_request_check" CHECK (
        ("source" = 'REQUEST' AND "request_id" IS NOT NULL AND "request_kind" IS NOT NULL)
        OR ("source" = 'HR' AND "request_id" IS NULL AND "request_kind" IS NULL)
    )
);

CREATE INDEX "attendance_corrections_record_id_created_at_idx" ON "attendance_corrections" ("record_id", "created_at");
-- CountCorrectionsByActorAndDay (BR44) and the report of corrections (A14).
CREATE INDEX "attendance_corrections_actor_account_id_created_at_idx" ON "attendance_corrections" ("actor_account_id", "created_at");
CREATE INDEX "attendance_corrections_break_id_idx" ON "attendance_corrections" ("break_id") WHERE "break_id" IS NOT NULL;

-- BR43: no UPDATE and no DELETE, for every database role.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "attendance_corrections_append_only"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only (% refused)', TG_TABLE_NAME, TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "attendance_corrections_append_only" BEFORE UPDATE OR DELETE ON "attendance_corrections"
FOR EACH ROW EXECUTE FUNCTION "attendance_corrections_append_only"();

-- BR19, BR20: the anomaly projection of a record. RebuildDay and the live write own it.
CREATE TABLE "attendance_anomalies" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "record_id" TEXT NOT NULL,
    "kind" "attendance_anomaly_kind" NOT NULL,
    "since" TIMESTAMPTZ(3) NOT NULL,
    "resolved_at" TIMESTAMPTZ(3),
    "resolved_by_correction_id" TEXT,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "attendance_anomalies_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_anomalies_record_id_fkey" FOREIGN KEY ("record_id") REFERENCES "attendance_records"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_anomalies_resolved_by_correction_id_fkey" FOREIGN KEY ("resolved_by_correction_id") REFERENCES "attendance_corrections"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_anomalies_record_id_kind_key" UNIQUE ("record_id", "kind"),
    CONSTRAINT "attendance_anomalies_resolved_check" CHECK ("resolved_by_correction_id" IS NULL OR "resolved_at" IS NOT NULL)
);

-- ListAnomalies: the open queue by kind, oldest first.
CREATE INDEX "attendance_anomalies_open_kind_since_idx" ON "attendance_anomalies" ("kind", "since") WHERE "resolved_at" IS NULL;
CREATE INDEX "attendance_anomalies_resolved_by_correction_id_idx" ON "attendance_anomalies" ("resolved_by_correction_id") WHERE "resolved_by_correction_id" IS NOT NULL;

-- BR41: a refused punch. It holds no selfie and no GPS. The 90-day job deletes the rows.
CREATE TABLE "attendance_attempts" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "reason" "attendance_attempt_reason" NOT NULL,
    -- BR40: the flag that was refused. Null for LOW_ACCURACY and CHALLENGE_INVALID.
    "flag" VARCHAR(30),
    "ip" INET,
    "device_hash" BYTEA,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "attendance_attempts_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_attempts_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_attempts_flag_check" CHECK (
        "flag" IS NULL OR "flag" IN ('OUT_OF_ZONE', 'STALE_LOCATION', 'IMPLAUSIBLE_TRAVEL', 'DUPLICATE_PHOTO', 'NEW_DEVICE', 'SHARED_DEVICE', 'NON_MOBILE_AGENT')
    ),
    CONSTRAINT "attendance_attempts_flag_reason_check" CHECK (("reason" = 'SUSPICIOUS_PUNCH') = ("flag" IS NOT NULL)),
    CONSTRAINT "attendance_attempts_device_hash_check" CHECK ("device_hash" IS NULL OR octet_length("device_hash") = 32)
);

CREATE INDEX "attendance_attempts_employee_id_created_at_idx" ON "attendance_attempts" ("employee_id", "created_at");
-- DeleteAttemptsOlderThan (BR41).
CREATE INDEX "attendance_attempts_created_at_idx" ON "attendance_attempts" ("created_at");

-- +goose Down
DROP TABLE IF EXISTS "attendance_attempts";
DROP TABLE IF EXISTS "attendance_anomalies";
DROP TABLE IF EXISTS "attendance_corrections";
DROP FUNCTION IF EXISTS "attendance_corrections_append_only"();
DROP TYPE IF EXISTS "attendance_attempt_reason";
DROP TYPE IF EXISTS "attendance_request_kind";
DROP TYPE IF EXISTS "attendance_correction_source";
DROP TYPE IF EXISTS "attendance_correction_target";
DROP TYPE IF EXISTS "attendance_anomaly_kind";
