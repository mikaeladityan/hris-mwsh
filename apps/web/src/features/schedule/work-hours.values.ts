import { set, type FieldErrors, type Resolver } from "react-hook-form";
import type { z } from "zod";
import type { ScheduleShiftFormValues } from "@hris/shared/schedule/pattern.schema";
import type { ScheduleTargetLevelDTO } from "@/lib/contract-types";
import {
    ScheduleWorkHoursFormSchema,
    ScheduleWorkHoursMaxGroups,
    toWorkHoursAssignmentRequest,
    toWorkHoursPatternRequest,
    type ScheduleWorkHoursFormValues,
} from "@hris/shared/schedule/work-hours.schema";
import { emptyDay, emptyShift } from "./pattern-form.values";

export { ScheduleWorkHoursMaxGroups as WORK_HOURS_MAX_GROUPS };

/** The break that a new group starts with. It comes from Settings (BR59); the form never holds a business value of its own. */
export interface DefaultBreak {
    minutes: number;
    paid: boolean;
}

/** One line of hours: the work days that share one start, one end, and one break (ui.md → Atur Jam Kerja). */
export interface HoursRow {
    /** Weekday 1 is Monday. A weekday belongs to one row only. */
    weekdays: number[];
    start_time: string;
    end_time: string;
    break_minutes: number;
    break_paid: boolean;
}

export interface WorkHoursGroupValues {
    name: string;
    pattern_type: "FIXED" | "SHIFT";
    rows: HoursRow[];
    shifts: ScheduleShiftFormValues[];
    target_level: ScheduleTargetLevelDTO;
    target_ids: string[];
    valid_from: string;
}

export interface WorkHoursValues {
    company_id: string;
    groups: WorkHoursGroupValues[];
}

/** Monday to Friday, the default work days of a new group. */
export const DEFAULT_WORK_WEEKDAYS = [1, 2, 3, 4, 5] as const;
/** The short names of the weekday chips. */
export const WEEKDAY_CHIPS = ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"] as const;

export const emptyHoursRow = (weekdays: number[], defaultBreak: DefaultBreak | undefined): HoursRow => ({
    weekdays,
    start_time: "",
    end_time: "",
    break_minutes: defaultBreak?.minutes ?? 0,
    break_paid: defaultBreak?.paid ?? false,
});

export const emptyWorkHoursGroup = (defaultBreak: DefaultBreak | undefined, validFrom: string): WorkHoursGroupValues => ({
    name: "",
    pattern_type: "FIXED",
    rows: [emptyHoursRow([...DEFAULT_WORK_WEEKDAYS], defaultBreak)],
    shifts: [],
    target_level: "COMPANY",
    target_ids: [],
    valid_from: validFrom,
});

export const workHoursDefaults = (companyId: string, defaultBreak: DefaultBreak | undefined, validFrom: string): WorkHoursValues => ({
    company_id: companyId,
    groups: [emptyWorkHoursGroup(defaultBreak, validFrom)],
});

/** A shift row of type Shift carries the default break too, so hours and break stay in one row (BR57). */
export const newShiftRow = (defaultBreak: DefaultBreak | undefined): ScheduleShiftFormValues => ({
    ...emptyShift(),
    break_minutes: defaultBreak?.minutes ?? 0,
    break_paid: defaultBreak?.paid ?? false,
});

/** The weekdays that no row holds yet. A new "different day" row takes from them. */
export const freeWeekdays = (rows: readonly HoursRow[]): number[] => [1, 2, 3, 4, 5, 6, 7].filter((day) => !rows.some((row) => row.weekdays.includes(day)));

/** Toggle a weekday chip of one row. A weekday belongs to one row only, so it leaves every other row (ui.md → Tambah Hari Berbeda). */
export function toggleWeekday(rows: readonly HoursRow[], rowIndex: number, weekday: number): HoursRow[] {
    const holds = rows[rowIndex]?.weekdays.includes(weekday) === true;
    return rows.map((row, index) => {
        if (index === rowIndex) {
            const weekdays = holds ? row.weekdays.filter((day) => day !== weekday) : [...row.weekdays, weekday].sort((a, b) => a - b);
            return { ...row, weekdays };
        }
        return holds ? row : { ...row, weekdays: row.weekdays.filter((day) => day !== weekday) };
    });
}

/** The seven weekday rows of the shared pattern form. A weekday that no row holds is a day off. */
export function rowsToDays(rows: readonly HoursRow[]) {
    return [1, 2, 3, 4, 5, 6, 7].map((weekday) => {
        const row = rows.find((candidate) => candidate.weekdays.includes(weekday));
        if (!row) return { ...emptyDay(weekday), is_day_off: true };
        return {
            ...emptyDay(weekday),
            is_day_off: false,
            start_time: row.start_time,
            end_time: row.end_time,
            break_minutes: row.break_minutes,
            break_paid: row.break_paid,
        };
    });
}

/** The row that holds a weekday: where an issue of `days.N` shows. */
const rowOfWeekday = (rows: readonly HoursRow[], weekday: number): number => rows.findIndex((row) => row.weekdays.includes(weekday));

/** The shared form values of the page. The key is a placeholder that the shared schema needs; the real key is derived per call. */
export function toSharedValues(values: WorkHoursValues, idempotencyKey: string): ScheduleWorkHoursFormValues {
    return {
        idempotency_key: idempotencyKey,
        company_id: values.company_id,
        groups: values.groups.map((group) => ({
            name: group.name,
            pattern_type: group.pattern_type,
            valid_from: group.valid_from,
            days: group.pattern_type === "SHIFT" ? [1, 2, 3, 4, 5, 6, 7].map((weekday) => ({ ...emptyDay(weekday), is_day_off: true })) : rowsToDays(group.rows),
            shifts: group.pattern_type === "SHIFT" ? group.shifts : [],
            substitute_start: "",
            substitute_end: "",
            target_level: group.target_level,
            target_ids: group.target_ids,
        })),
    };
}

/** An issue of the shared schema, moved to the field of this page: a `days.N` issue shows on the row of that weekday. */
export function uiPathOf(values: WorkHoursValues, path: readonly PropertyKey[]): string {
    const [root, groupIndex, key, dayIndex, ...rest] = path;
    if (root === "groups" && typeof groupIndex === "number" && key === "days" && typeof dayIndex === "number") {
        const rowIndex = rowOfWeekday(values.groups[groupIndex]?.rows ?? [], dayIndex + 1);
        return ["groups", groupIndex, "rows", rowIndex < 0 ? 0 : rowIndex, ...rest].join(".");
    }
    return path.join(".");
}

/** The resolver of the page: the shared schema decides, and each issue lands on a field of this page (FF02). */
export const workHoursResolver =
    (idempotencyKey: string): Resolver<WorkHoursValues> =>
    (values) => {
        const result = ScheduleWorkHoursFormSchema.safeParse(toSharedValues(values, idempotencyKey));
        if (result.success) return { values, errors: {} };
        const errors: FieldErrors<WorkHoursValues> = {};
        for (const issue of result.error.issues) {
            const path = uiPathOf(values, issue.path);
            if (!path || (errors as Record<string, unknown>)[path]) continue;
            set(errors, path, { type: issue.code, message: issue.message });
        }
        return { values: {}, errors };
    };

type SharedOutput = z.output<typeof ScheduleWorkHoursFormSchema>;

type PatternBody = Omit<ReturnType<typeof toWorkHoursPatternRequest>, "idempotency_key">;
type AssignmentBody = Omit<ReturnType<typeof toWorkHoursAssignmentRequest>, "idempotency_key" | "pattern_id">;

/** One group of the request that the server function receives: the pattern body and one assignment body for each target (BR57). */
export interface WorkHoursGroupRequest {
    group_index: number;
    /** Set on a retry when the pattern of this group exists already. The server then skips the pattern create. */
    pattern_id: string | null;
    pattern: PatternBody;
    assignments: { target_id: string | null; body: AssignmentBody }[];
}

export interface WorkHoursRequest {
    form_key: string;
    groups: WorkHoursGroupRequest[];
}

/**
 * The server request without its keys: the server derives the key of each call from `form_key`, the group, and the step.
 * `known` holds the pattern ids of the groups that an earlier try created, so a retry never makes a second pattern (AC124).
 */
export function toWorkHoursRequest(values: WorkHoursValues, formKey: string, known: ReadonlyMap<number, string> = new Map()): WorkHoursRequest {
    const parsed: SharedOutput = ScheduleWorkHoursFormSchema.parse(toSharedValues(values, formKey));
    return {
        form_key: formKey,
        groups: parsed.groups.map((group, index) => {
            const targets: (string | null)[] = group.target_level === "COMPANY" ? [null] : group.target_ids;
            const { idempotency_key: _patternKey, ...pattern } = toWorkHoursPatternRequest(group, parsed.company_id, formKey);
            return {
                group_index: index,
                pattern_id: known.get(index) ?? null,
                pattern,
                assignments: targets.map((target) => {
                    const { idempotency_key: _assignmentKey, pattern_id: _patternId, ...body } = toWorkHoursAssignmentRequest(group, "", target, formKey);
                    return { target_id: target, body };
                }),
            };
        }),
    };
}
