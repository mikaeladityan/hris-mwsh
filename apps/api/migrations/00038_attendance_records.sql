-- +goose Up
-- Attendance module, part 2 (docs/modules/attendance/data.md; docs/plans/2026-12-23-attendance.md T6, N2).
-- Creates: the enums attendance_punch_kind, attendance_work_mode, attendance_daily_status, attendance_zone_result and
-- the tables attendance_devices, attendance_records, attendance_punches, attendance_punch_evidence, attendance_breaks.
-- It alters and drops no existing object and seeds no row. Ids are TEXT with a UUID default; times are TIMESTAMPTZ(3) in UTC.
-- Delete strategy (D11): a record is never deleted. A punch is never updated (original columns, BR43) and never deleted.
-- The retention job deletes only attendance_punch_evidence rows (BR25). A device is kept as long as a punch uses it.
-- The account FK is RESTRICT on purpose: an account with attendance history is never hard deleted (data.md, Account deletion policy).

-- Same members as the spec enums AttendancePunchKind, AttendanceWorkMode, AttendanceDailyStatus, AttendanceZoneResult (parity).
CREATE TYPE "attendance_punch_kind" AS ENUM ('CLOCK_IN', 'CLOCK_OUT', 'BREAK_START', 'BREAK_END');
CREATE TYPE "attendance_work_mode" AS ENUM ('WFO', 'WFA');
CREATE TYPE "attendance_daily_status" AS ENUM ('PLANNED', 'IN_PROGRESS', 'COMPLETE', 'MISSING_CLOCK_OUT', 'NOT_CLOCKED_IN', 'ABSENT');
CREATE TYPE "attendance_zone_result" AS ENUM ('IN_ZONE', 'OUT_OF_ZONE', 'NOT_CHECKED');

-- BR38: the SHA-256 hash of the random device id of a browser, per account. It is no fingerprint.
CREATE TABLE "attendance_devices" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "account_id" TEXT NOT NULL,
    "device_hash" BYTEA NOT NULL,
    "user_agent" VARCHAR(500),
    "first_seen_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "last_seen_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "attendance_devices_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_devices_account_id_fkey" FOREIGN KEY ("account_id") REFERENCES "accounts"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_devices_account_id_device_hash_key" UNIQUE ("account_id", "device_hash"),
    CONSTRAINT "attendance_devices_device_hash_check" CHECK (octet_length("device_hash") = 32),
    CONSTRAINT "attendance_devices_seen_check" CHECK ("last_seen_at" >= "first_seen_at")
);

-- CountAccountsOfDevice (SHARED_DEVICE, BR38).
CREATE INDEX "attendance_devices_device_hash_idx" ON "attendance_devices" ("device_hash");

-- BR4, BR19, BR21, A11: one occurrence of planned work of one employee on one work date. The planned columns are a
-- snapshot of the planned work answer at the first punch (data.md, Normalization): a later roster change must not
-- change a judged day. The status and minute columns are a projection that the live write and RebuildDay both compute.
CREATE TABLE "attendance_records" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    -- BR2: the local date of the planned start in the zone of the location.
    "work_date" DATE NOT NULL,
    -- A11: the reader value, 1 to 3 (schedule BR62).
    "occurrence_no" INTEGER NOT NULL,
    "location_id" TEXT NOT NULL,
    "work_mode" "attendance_work_mode" NOT NULL,
    -- BR9: a label only, no FK (the schedule module owns the area).
    "wfa_area_id" TEXT,
    "time_zone" VARCHAR(64) NOT NULL,
    "planned_start_at" TIMESTAMPTZ(3) NOT NULL,
    "planned_end_at" TIMESTAMPTZ(3) NOT NULL,
    -- BR13, A5: a FLEXIBLE answer gives the latest start and the required minutes. Null for FIXED and SHIFT.
    "latest_start_at" TIMESTAMPTZ(3),
    "required_minutes" INTEGER,
    -- BR14: the break minutes of the planned work answer, or null when the pattern has none (the fallback is a Settings value).
    "planned_break_minutes" INTEGER,
    -- BR5: the ids of the reader answer. No FK: the reader owns them and a FK would couple two modules.
    "assignment_id" TEXT,
    "pattern_version_id" TEXT,
    "roster_entry_id" TEXT,
    "daily_status" "attendance_daily_status" NOT NULL DEFAULT 'PLANNED',
    "effective_in_at" TIMESTAMPTZ(3),
    "effective_out_at" TIMESTAMPTZ(3),
    -- A9, BR15: set when the next occurrence's Clock In closes this one with no out time.
    "close_reason" VARCHAR(30),
    "late_minutes" INTEGER NOT NULL DEFAULT 0,
    "early_leave_minutes" INTEGER NOT NULL DEFAULT 0,
    "worked_minutes" INTEGER NOT NULL DEFAULT 0,
    "break_minutes" INTEGER NOT NULL DEFAULT 0,
    -- BR42: optimistic guard of a correction.
    "row_version" INTEGER NOT NULL DEFAULT 1,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "attendance_records_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_records_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_records_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    -- BR4, A11: one record per occurrence. The parallel Clock In test (AC5) rests on this key.
    CONSTRAINT "attendance_records_employee_id_work_date_occurrence_no_key" UNIQUE ("employee_id", "work_date", "occurrence_no"),
    CONSTRAINT "attendance_records_occurrence_no_check" CHECK ("occurrence_no" BETWEEN 1 AND 3),
    CONSTRAINT "attendance_records_planned_check" CHECK ("planned_end_at" > "planned_start_at"),
    CONSTRAINT "attendance_records_required_minutes_check" CHECK ("required_minutes" IS NULL OR "required_minutes" > 0),
    CONSTRAINT "attendance_records_planned_break_check" CHECK ("planned_break_minutes" IS NULL OR "planned_break_minutes" >= 0),
    CONSTRAINT "attendance_records_close_reason_check" CHECK ("close_reason" IS NULL OR "close_reason" = 'MISSING_CLOCK_OUT'),
    -- BR21, BR22: the out time is after the in time.
    CONSTRAINT "attendance_records_effective_range_check" CHECK ("effective_out_at" IS NULL OR "effective_in_at" IS NULL OR "effective_out_at" > "effective_in_at"),
    CONSTRAINT "attendance_records_minutes_check" CHECK (
        "late_minutes" >= 0 AND "early_leave_minutes" >= 0 AND "worked_minutes" >= 0 AND "break_minutes" >= 0
    ),
    CONSTRAINT "attendance_records_row_version_check" CHECK ("row_version" >= 1)
);

CREATE INDEX "attendance_records_work_date_employee_id_idx" ON "attendance_records" ("work_date", "employee_id");
CREATE INDEX "attendance_records_location_id_work_date_idx" ON "attendance_records" ("location_id", "work_date");
-- The open records of an employee: Clock In of the next occurrence and the status job (flow.md, Locks step 3).
CREATE INDEX "attendance_records_open_idx" ON "attendance_records" ("employee_id", "work_date") WHERE "effective_out_at" IS NULL;

-- BR5, BR21, BR43: the immutable core of each punch. A break punch is a light punch (A12): no GPS, no selfie.
CREATE TABLE "attendance_punches" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "record_id" TEXT NOT NULL,
    "employee_id" TEXT NOT NULL,
    "kind" "attendance_punch_kind" NOT NULL,
    -- BR2, BR21: the original time. Server time only.
    "server_at" TIMESTAMPTZ(3) NOT NULL,
    -- L458: stored as received (0 to 100,000), because the limit is a Settings value that HR may raise.
    "accuracy_m" NUMERIC(9,2),
    "zone_result" "attendance_zone_result" NOT NULL DEFAULT 'NOT_CHECKED',
    "distance_m" INTEGER,
    "geofence_version_id" TEXT,
    "assignment_id" TEXT,
    "pattern_version_id" TEXT,
    "roster_entry_id" TEXT,
    -- BR40: the flag list is the spec enum AttendanceFlag (parity).
    "flags" TEXT[] NOT NULL DEFAULT '{}',
    -- BR48: 10 to 500 characters when present.
    "note" VARCHAR(500),
    -- BR37: the SHA-256 checksum of the selfie.
    "photo_sha256" BYTEA,
    -- BR32: the client IP and the user agent.
    "ip" INET,
    "user_agent" VARCHAR(500),
    "device_id" TEXT,
    -- S11, D5: the key and the hash of the request, unique per employee.
    "idempotency_key" UUID NOT NULL,
    "request_hash" BYTEA NOT NULL,
    -- BR25: the only trace of the retention job. The guard trigger below lets this column change once.
    "evidence_removed_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "attendance_punches_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_punches_record_id_fkey" FOREIGN KEY ("record_id") REFERENCES "attendance_records"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_punches_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_punches_geofence_version_id_fkey" FOREIGN KEY ("geofence_version_id") REFERENCES "attendance_geofence_versions"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_punches_device_id_fkey" FOREIGN KEY ("device_id") REFERENCES "attendance_devices"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_punches_employee_id_idempotency_key_key" UNIQUE ("employee_id", "idempotency_key"),
    CONSTRAINT "attendance_punches_accuracy_check" CHECK ("accuracy_m" IS NULL OR "accuracy_m" BETWEEN 0 AND 100000),
    CONSTRAINT "attendance_punches_distance_check" CHECK ("distance_m" IS NULL OR "distance_m" >= 0),
    CONSTRAINT "attendance_punches_flags_check" CHECK (
        "flags" <@ ARRAY['OUT_OF_ZONE', 'STALE_LOCATION', 'IMPLAUSIBLE_TRAVEL', 'DUPLICATE_PHOTO', 'NEW_DEVICE', 'SHARED_DEVICE', 'NON_MOBILE_AGENT']::text[]
    ),
    CONSTRAINT "attendance_punches_note_check" CHECK ("note" IS NULL OR char_length("note") BETWEEN 10 AND 500),
    CONSTRAINT "attendance_punches_photo_sha256_check" CHECK ("photo_sha256" IS NULL OR octet_length("photo_sha256") = 32),
    CONSTRAINT "attendance_punches_request_hash_check" CHECK (octet_length("request_hash") = 32),
    -- A12: only a Clock In or a Clock Out carries a selfie, a point, and a zone result.
    CONSTRAINT "attendance_punches_break_light_check" CHECK (
        "kind" IN ('CLOCK_IN', 'CLOCK_OUT') OR ("photo_sha256" IS NULL AND "accuracy_m" IS NULL AND "zone_result" = 'NOT_CHECKED')
    )
);

-- BR4: one Clock In and one Clock Out per record.
CREATE UNIQUE INDEX "attendance_punches_one_clock_key" ON "attendance_punches" ("record_id", "kind") WHERE "kind" IN ('CLOCK_IN', 'CLOCK_OUT');
CREATE INDEX "attendance_punches_record_id_kind_server_at_idx" ON "attendance_punches" ("record_id", "kind", "server_at");
-- FindPhotoChecksumOwners (BR37), CountAccountsOfDevice, LastPunchOfEmployee (BR32), the FK of the geofence version.
CREATE INDEX "attendance_punches_photo_sha256_idx" ON "attendance_punches" ("photo_sha256") WHERE "photo_sha256" IS NOT NULL;
CREATE INDEX "attendance_punches_device_id_server_at_idx" ON "attendance_punches" ("device_id", "server_at") WHERE "device_id" IS NOT NULL;
CREATE INDEX "attendance_punches_employee_id_server_at_idx" ON "attendance_punches" ("employee_id", "server_at");
CREATE INDEX "attendance_punches_geofence_version_id_idx" ON "attendance_punches" ("geofence_version_id") WHERE "geofence_version_id" IS NOT NULL;

-- BR43, AC56: the original columns of a punch are written once. The only allowed change of a row is the first
-- setting of evidence_removed_at by the retention job. A delete is always refused, for every database role.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION "attendance_punches_guard"() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'UPDATE'
     AND OLD."evidence_removed_at" IS NULL
     AND NEW."evidence_removed_at" IS NOT NULL
     AND (to_jsonb(NEW) - 'evidence_removed_at') = (to_jsonb(OLD) - 'evidence_removed_at') THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION '% is immutable (% refused)', TG_TABLE_NAME, TG_OP USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER "attendance_punches_guard" BEFORE UPDATE OR DELETE ON "attendance_punches"
FOR EACH ROW EXECUTE FUNCTION "attendance_punches_guard"();

-- BR25, BR47: the selfie object key and the GPS point of a Clock In or a Clock Out. The retention job deletes the row.
-- No deleted_at: the row is removed and attendance_punches.evidence_removed_at is the only trace.
CREATE TABLE "attendance_punch_evidence" (
    "punch_id" TEXT NOT NULL,
    -- BR47: a random key with no employee id and no name.
    "selfie_key" VARCHAR(200) NOT NULL,
    "latitude" NUMERIC(9,6) NOT NULL,
    "longitude" NUMERIC(9,6) NOT NULL,
    -- BR36: the time of the position as the device reported it.
    "position_at" TIMESTAMPTZ(3) NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "attendance_punch_evidence_pkey" PRIMARY KEY ("punch_id"),
    CONSTRAINT "attendance_punch_evidence_punch_id_fkey" FOREIGN KEY ("punch_id") REFERENCES "attendance_punches"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_punch_evidence_selfie_key_key" UNIQUE ("selfie_key"),
    CONSTRAINT "attendance_punch_evidence_latitude_check" CHECK ("latitude" BETWEEN -90 AND 90),
    CONSTRAINT "attendance_punch_evidence_longitude_check" CHECK ("longitude" BETWEEN -180 AND 180)
);

-- BR14, BR22: one break with its effective times. The original times are the two punches.
CREATE TABLE "attendance_breaks" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "record_id" TEXT NOT NULL,
    "start_punch_id" TEXT NOT NULL,
    "end_punch_id" TEXT,
    "effective_start_at" TIMESTAMPTZ(3) NOT NULL,
    "effective_end_at" TIMESTAMPTZ(3),
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "attendance_breaks_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_breaks_record_id_fkey" FOREIGN KEY ("record_id") REFERENCES "attendance_records"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_breaks_start_punch_id_fkey" FOREIGN KEY ("start_punch_id") REFERENCES "attendance_punches"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_breaks_end_punch_id_fkey" FOREIGN KEY ("end_punch_id") REFERENCES "attendance_punches"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_breaks_start_punch_id_key" UNIQUE ("start_punch_id"),
    CONSTRAINT "attendance_breaks_end_punch_id_key" UNIQUE ("end_punch_id"),
    CONSTRAINT "attendance_breaks_range_check" CHECK ("effective_end_at" IS NULL OR "effective_end_at" > "effective_start_at"),
    -- An end punch and an end time come together, except that a correction may close a break without a punch (BR22).
    CONSTRAINT "attendance_breaks_end_punch_check" CHECK ("end_punch_id" IS NULL OR "effective_end_at" IS NOT NULL)
);

-- BR14: one open break per record.
CREATE UNIQUE INDEX "attendance_breaks_one_open_key" ON "attendance_breaks" ("record_id") WHERE "effective_end_at" IS NULL;
CREATE INDEX "attendance_breaks_record_id_idx" ON "attendance_breaks" ("record_id");

-- +goose Down
DROP TABLE IF EXISTS "attendance_breaks";
DROP TABLE IF EXISTS "attendance_punch_evidence";
DROP TABLE IF EXISTS "attendance_punches";
DROP FUNCTION IF EXISTS "attendance_punches_guard"();
DROP TABLE IF EXISTS "attendance_records";
DROP TABLE IF EXISTS "attendance_devices";
DROP TYPE IF EXISTS "attendance_zone_result";
DROP TYPE IF EXISTS "attendance_daily_status";
DROP TYPE IF EXISTS "attendance_work_mode";
DROP TYPE IF EXISTS "attendance_punch_kind";
