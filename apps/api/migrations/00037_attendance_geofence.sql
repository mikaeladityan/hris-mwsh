-- +goose Up
-- Attendance module, part 1 (docs/modules/attendance/data.md; docs/plans/2026-12-23-attendance.md T6, N2).
-- Creates: attendance_geofence_versions, attendance_geofence_zones, attendance_geofence_exceptions.
-- It alters and drops no existing object and seeds no row. Ids are TEXT with a UUID default.
-- The extension btree_gist comes from 00003; IF NOT EXISTS keeps this file standalone.
-- Delete strategy (D11): a version is hard deleted only while no punch uses it and it has not begun
-- (the service checks; the FK of the punch is RESTRICT). A cancelled version stays. An exception is
-- cancelled, never deleted. Actor columns hold the account id with no FK, as in 00007.
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- BR11: a version of the zones of one work location. valid_until is exclusive; null means an open version.
CREATE TABLE "attendance_geofence_versions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "location_id" TEXT NOT NULL,
    "valid_from" DATE NOT NULL,
    "valid_until" DATE,
    -- BR42, D12: optimistic guard of a cancel and of the "in use" check.
    "row_version" INTEGER NOT NULL DEFAULT 1,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by_account_id" TEXT,
    "created_by_account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "attendance_geofence_versions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_geofence_versions_location_id_fkey" FOREIGN KEY ("location_id") REFERENCES "locations"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_geofence_versions_range_check" CHECK ("valid_until" IS NULL OR "valid_until" > "valid_from"),
    CONSTRAINT "attendance_geofence_versions_row_version_check" CHECK ("row_version" >= 1),
    CONSTRAINT "attendance_geofence_versions_cancel_check" CHECK (("cancelled_at" IS NULL) = ("cancelled_by_account_id" IS NULL)),
    -- BR11: no two live versions of one location overlap. A cancelled version does not count.
    CONSTRAINT "attendance_geofence_versions_no_overlap" EXCLUDE USING gist (
        "location_id" WITH =,
        daterange("valid_from", "valid_until") WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

-- ActiveVersionAt(location, local date) and the list of versions of a location.
CREATE INDEX "attendance_geofence_versions_location_id_valid_from_idx" ON "attendance_geofence_versions" ("location_id", "valid_from");

-- BR11: a zone of a version. Radius range 1 to 10,000 m is a code invariant; at most 100 zones per version
-- is checked by the service under the lock of the location row (flow.md, Locks step 8).
CREATE TABLE "attendance_geofence_zones" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "version_id" TEXT NOT NULL,
    "name" VARCHAR(100) NOT NULL,
    "latitude" NUMERIC(9,6) NOT NULL,
    "longitude" NUMERIC(9,6) NOT NULL,
    "radius_m" INTEGER NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),

    CONSTRAINT "attendance_geofence_zones_pkey" PRIMARY KEY ("id"),
    -- A version is deleted only while unused, so its zones go with it.
    CONSTRAINT "attendance_geofence_zones_version_id_fkey" FOREIGN KEY ("version_id") REFERENCES "attendance_geofence_versions"("id") ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT "attendance_geofence_zones_version_id_name_key" UNIQUE ("version_id", "name"),
    CONSTRAINT "attendance_geofence_zones_name_check" CHECK (char_length(btrim("name")) BETWEEN 1 AND 100),
    CONSTRAINT "attendance_geofence_zones_latitude_check" CHECK ("latitude" BETWEEN -90 AND 90),
    CONSTRAINT "attendance_geofence_zones_longitude_check" CHECK ("longitude" BETWEEN -180 AND 180),
    CONSTRAINT "attendance_geofence_zones_radius_check" CHECK ("radius_m" BETWEEN 1 AND 10000)
);

-- BR11: per employee, no zone check for a date range, with a reason. One mode today; a column keeps room for a later mode.
CREATE TABLE "attendance_geofence_exceptions" (
    "id" TEXT NOT NULL DEFAULT gen_random_uuid()::text,
    "employee_id" TEXT NOT NULL,
    "mode" VARCHAR(20) NOT NULL DEFAULT 'NO_ZONE_CHECK',
    "valid_from" DATE NOT NULL,
    "valid_until" DATE NOT NULL,
    "reason" VARCHAR(1000) NOT NULL,
    "cancelled_at" TIMESTAMPTZ(3),
    "cancelled_by_account_id" TEXT,
    "cancel_reason" VARCHAR(1000),
    "created_by_account_id" TEXT NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "attendance_geofence_exceptions_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "attendance_geofence_exceptions_employee_id_fkey" FOREIGN KEY ("employee_id") REFERENCES "employees"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "attendance_geofence_exceptions_mode_check" CHECK ("mode" = 'NO_ZONE_CHECK'),
    -- valid_until is exclusive, so a one-day exception is [d, d + 1).
    CONSTRAINT "attendance_geofence_exceptions_range_check" CHECK ("valid_until" > "valid_from"),
    CONSTRAINT "attendance_geofence_exceptions_reason_check" CHECK (char_length("reason") BETWEEN 10 AND 1000),
    CONSTRAINT "attendance_geofence_exceptions_cancel_check" CHECK (
        ("cancelled_at" IS NULL AND "cancelled_by_account_id" IS NULL AND "cancel_reason" IS NULL)
        OR ("cancelled_at" IS NOT NULL AND "cancelled_by_account_id" IS NOT NULL AND char_length("cancel_reason") BETWEEN 10 AND 1000)
    ),
    -- One live exception per employee and date. A cancelled one does not count.
    CONSTRAINT "attendance_geofence_exceptions_no_overlap" EXCLUDE USING gist (
        "employee_id" WITH =,
        daterange("valid_from", "valid_until") WITH &&
    ) WHERE ("cancelled_at" IS NULL)
);

CREATE INDEX "attendance_geofence_exceptions_employee_id_valid_from_idx" ON "attendance_geofence_exceptions" ("employee_id", "valid_from");

-- +goose Down
DROP TABLE IF EXISTS "attendance_geofence_exceptions";
DROP TABLE IF EXISTS "attendance_geofence_zones";
DROP TABLE IF EXISTS "attendance_geofence_versions";
-- btree_gist stays: 00003 owns it.
