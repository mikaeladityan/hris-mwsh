-- +goose Up
-- Time off delta, amendment A4 (docs/plans/2026-12-24-time-off.md; docs/modules/schedule/delta-time-off.md, user
-- decision 6): the spec enum ScheduleRuleCode gets the thirteenth member EMPLOYEE_ON_TIME_OFF (WARN, can hold a reason).
-- Same method as 00024: the type is rebuilt, so the parity check reads one CREATE TYPE with all thirteen members.
-- The only column of this type is schedule_roster_warn_reasons.rule_code. Every old row keeps passing the new CHECK.
ALTER TABLE "schedule_roster_warn_reasons" DROP CONSTRAINT "schedule_roster_warn_reasons_rule_code_check";
ALTER TYPE "schedule_rule_code" RENAME TO "schedule_rule_code_old";
CREATE TYPE "schedule_rule_code" AS ENUM (
    'EMPTY_SHIFT', 'DOUBLE_ASSIGNMENT', 'OVERLAP', 'INACTIVE_EMPLOYEE',
    'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH',
    'MODE_WITHOUT_HOURS', 'MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE',
    'EMPLOYEE_ON_TIME_OFF'
);
ALTER TABLE "schedule_roster_warn_reasons" ALTER COLUMN "rule_code" TYPE "schedule_rule_code" USING "rule_code"::text::"schedule_rule_code";
DROP TYPE "schedule_rule_code_old";
ALTER TABLE "schedule_roster_warn_reasons" ADD CONSTRAINT "schedule_roster_warn_reasons_rule_code_check" CHECK (
    "rule_code" IN (
        'EMPTY_SHIFT', 'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH',
        'MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE', 'EMPLOYEE_ON_TIME_OFF'
    )
);

-- +goose Down
-- An enum member cannot be dropped: rebuild the type with the twelve members of 00024. A stored reason for the new
-- code has no old value, so it is deleted first. The statement is built with format() on purpose: the parity check
-- reads the last literal CREATE TYPE of a type, and that must be the thirteen-member statement of the Up part.
DELETE FROM "schedule_roster_warn_reasons" WHERE "rule_code"::text = 'EMPLOYEE_ON_TIME_OFF';
ALTER TABLE "schedule_roster_warn_reasons" DROP CONSTRAINT "schedule_roster_warn_reasons_rule_code_check";
ALTER TYPE "schedule_rule_code" RENAME TO "schedule_rule_code_new";
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format(
        'CREATE TYPE %I AS ENUM (%L, %L, %L, %L, %L, %L, %L, %L, %L, %L, %L, %L)',
        'schedule_rule_code', 'EMPTY_SHIFT', 'DOUBLE_ASSIGNMENT', 'OVERLAP', 'INACTIVE_EMPLOYEE',
        'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH',
        'MODE_WITHOUT_HOURS', 'MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE'
    );
END
$$;
-- +goose StatementEnd
ALTER TABLE "schedule_roster_warn_reasons" ALTER COLUMN "rule_code" TYPE "schedule_rule_code" USING "rule_code"::text::"schedule_rule_code";
DROP TYPE "schedule_rule_code_new";
ALTER TABLE "schedule_roster_warn_reasons" ADD CONSTRAINT "schedule_roster_warn_reasons_rule_code_check" CHECK (
    "rule_code" IN (
        'EMPTY_SHIFT', 'WEEKLY_OFF_COUNT', 'MIN_REST', 'TIME_ZONE', 'PLACEMENT_MISMATCH',
        'MODE_ON_DAY_OFF', 'MODE_ARRANGEMENT_MISMATCH', 'EMPTY_WORK_MODE'
    )
);
