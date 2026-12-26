-- +goose Up
-- Attendance delta of time off (docs/modules/attendance/delta-time-off.md §4; docs/plans/2026-12-24-time-off.md T6, N3).
-- Adds the daily status EXCUSED and the anomaly kind PUNCH_ON_EXCUSED_DAY.
-- The delta and the plan say "CHECK". The real schema holds both lists as Postgres enums (00038, 00039) and has no
-- CHECK on them, so this file changes the two enums. Old rows stay valid: every old member is kept.
-- The types are rebuilt, not extended with ALTER TYPE ... ADD VALUE, as in 00024: scripts/parity/enum-parity.ts reads
-- the CREATE TYPE statements, so one CREATE TYPE must hold all members of the spec enums AttendanceDailyStatus and
-- AttendanceAnomalyKind. Columns of these types: attendance_records.daily_status and attendance_anomalies.kind.
-- The USING casts go through text. Indexes and constraints on the columns are rebuilt by PostgreSQL.

-- attendance_daily_status (the column has a default of the old type: drop it, change the type, set it again).
ALTER TABLE "attendance_records" ALTER COLUMN "daily_status" DROP DEFAULT;
ALTER TYPE "attendance_daily_status" RENAME TO "attendance_daily_status_old";
CREATE TYPE "attendance_daily_status" AS ENUM ('PLANNED', 'IN_PROGRESS', 'COMPLETE', 'MISSING_CLOCK_OUT', 'NOT_CLOCKED_IN', 'ABSENT', 'EXCUSED');
ALTER TABLE "attendance_records" ALTER COLUMN "daily_status" TYPE "attendance_daily_status" USING "daily_status"::text::"attendance_daily_status";
ALTER TABLE "attendance_records" ALTER COLUMN "daily_status" SET DEFAULT 'PLANNED';
DROP TYPE "attendance_daily_status_old";

-- attendance_anomaly_kind (soft anomaly for HR; informational).
ALTER TYPE "attendance_anomaly_kind" RENAME TO "attendance_anomaly_kind_old";
CREATE TYPE "attendance_anomaly_kind" AS ENUM (
    'NOT_CLOCKED_IN', 'MISSING_CLOCK_OUT', 'OPEN_PAST_END', 'LATE', 'EARLY_LEAVE', 'OUT_OF_ZONE', 'BREAK_OVER', 'BREAK_OPEN', 'ABSENT',
    'PUNCH_ON_EXCUSED_DAY'
);
ALTER TABLE "attendance_anomalies" ALTER COLUMN "kind" TYPE "attendance_anomaly_kind" USING "kind"::text::"attendance_anomaly_kind";
DROP TYPE "attendance_anomaly_kind_old";

-- +goose Down
-- The old types have no EXCUSED and no PUNCH_ON_EXCUSED_DAY. A row with a new member would make the cast fail halfway,
-- so the Down stops first and names the count. The judgment job rebuilds both from the approved time off; remove the
-- rows by hand when a rollback is intended.
-- +goose StatementBegin
DO $$
DECLARE
  v_days integer;
  v_anomalies integer;
BEGIN
  SELECT count(*) INTO v_days FROM "attendance_records" WHERE "daily_status"::text = 'EXCUSED';
  SELECT count(*) INTO v_anomalies FROM "attendance_anomalies" WHERE "kind"::text = 'PUNCH_ON_EXCUSED_DAY';
  IF v_days > 0 OR v_anomalies > 0 THEN
    RAISE EXCEPTION 'cannot roll back: % record(s) are EXCUSED and % anomaly row(s) are PUNCH_ON_EXCUSED_DAY', v_days, v_anomalies;
  END IF;
END;
$$;
-- +goose StatementEnd

-- The old types are built with format(): the parity script reads every CREATE TYPE ... AS ENUM of a file, the Down
-- section included, and the last one would win. The members equal 00038 and 00039.
-- +goose StatementBegin
DO $$
BEGIN
  ALTER TABLE "attendance_records" ALTER COLUMN "daily_status" DROP DEFAULT;
  ALTER TYPE "attendance_daily_status" RENAME TO "attendance_daily_status_new";
  EXECUTE format('CREATE TYPE %I AS ENUM (%L, %L, %L, %L, %L, %L)', 'attendance_daily_status',
    'PLANNED', 'IN_PROGRESS', 'COMPLETE', 'MISSING_CLOCK_OUT', 'NOT_CLOCKED_IN', 'ABSENT');
  ALTER TABLE "attendance_records" ALTER COLUMN "daily_status" TYPE "attendance_daily_status" USING "daily_status"::text::"attendance_daily_status";
  ALTER TABLE "attendance_records" ALTER COLUMN "daily_status" SET DEFAULT 'PLANNED';
  DROP TYPE "attendance_daily_status_new";

  ALTER TYPE "attendance_anomaly_kind" RENAME TO "attendance_anomaly_kind_new";
  EXECUTE format('CREATE TYPE %I AS ENUM (%L, %L, %L, %L, %L, %L, %L, %L, %L)', 'attendance_anomaly_kind',
    'NOT_CLOCKED_IN', 'MISSING_CLOCK_OUT', 'OPEN_PAST_END', 'LATE', 'EARLY_LEAVE', 'OUT_OF_ZONE', 'BREAK_OVER', 'BREAK_OPEN', 'ABSENT');
  ALTER TABLE "attendance_anomalies" ALTER COLUMN "kind" TYPE "attendance_anomaly_kind" USING "kind"::text::"attendance_anomaly_kind";
  DROP TYPE "attendance_anomaly_kind_new";
END;
$$;
-- +goose StatementEnd
