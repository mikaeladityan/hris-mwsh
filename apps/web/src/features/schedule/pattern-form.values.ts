import {
    RequestSchedulePatternCreateSchema,
    toRequestSchedulePatternCreate,
    type RequestSchedulePatternCreateFormValues,
    type ScheduleDayFormValues,
    type ScheduleShiftFormValues,
} from "@hris/shared/schedule/pattern.schema";
import type { SchedulePatternCreateCommand } from "./use.schedule-form";

/**
 * The form schema is the shared create schema. Zod 4 forbids `.omit()` on a refined schema, so the form holds a
 * placeholder `idempotency_key` that passes the UUID check. The session command adds the real key per attempt (FS10, FS12),
 * and `toPatternCreateCommand` drops the placeholder. Ask for an exported content refinement in `@hris/shared` to remove this.
 */
export const PatternFormSchema = RequestSchedulePatternCreateSchema;
export type PatternFormValues = RequestSchedulePatternCreateFormValues;
export const KEY_PLACEHOLDER = "00000000-0000-4000-8000-000000000000";

/** The fields that the pattern form and the version form share: the day rows, the shift rows, and the substitute hours. */
export type VersionContentValues = Pick<PatternFormValues, "pattern_type" | "days" | "shifts" | "substitute_start" | "substitute_end">;

/** Weekday 1 is Monday (the contract `ScheduleDay.weekday`). */
export const WEEKDAY_NAMES = ["Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"] as const;

/** One empty weekday row. Saturday and Sunday start as days off. */
export const emptyDay = (weekday: number): ScheduleDayFormValues => ({
    weekday,
    is_day_off: weekday >= 6,
    start_time: "",
    end_time: "",
    earliest_start: "",
    latest_start: "",
    core_start: "",
    core_end: "",
    min_work_minutes: "",
    break_minutes: 0,
    break_paid: false,
});

/** One empty shift row. */
export const emptyShift = (): ScheduleShiftFormValues => ({
    code: "",
    name: "",
    start_time: "",
    end_time: "",
    ends_next_day: false,
    break_minutes: 0,
    break_paid: false,
});

export const patternFormDefaults = (): PatternFormValues => ({
    name: "",
    company_id: "",
    pattern_type: "FIXED",
    valid_from: "",
    days: [1, 2, 3, 4, 5, 6, 7].map(emptyDay),
    // Shift rows exist only for type Shift: a half-filled row of another type would fail the row check (see `shiftsForType`).
    shifts: [],
    substitute_start: "",
    substitute_end: "",
    idempotency_key: KEY_PLACEHOLDER,
});

/** The shift rows after a type change: type Shift starts with one empty row, any other type holds none. */
export const shiftsForType = (type: PatternFormValues["pattern_type"], current: ScheduleShiftFormValues[] | undefined): ScheduleShiftFormValues[] => {
    if (type !== "SHIFT") return [];
    return current && current.length > 0 ? current : [emptyShift()];
};

/** The wire command without the key the form never owns. The unused rows of the other types are not sent. */
export function toPatternCreateCommand(values: PatternFormValues): SchedulePatternCreateCommand {
    const { idempotency_key, ...command } = toRequestSchedulePatternCreate(PatternFormSchema.parse(values));
    void idempotency_key;
    return command;
}
