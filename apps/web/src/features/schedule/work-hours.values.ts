import { set, type FieldErrors, type Resolver } from "react-hook-form";
import type { z } from "zod";
import type { ScheduleShiftFormValues } from "@hris/shared/schedule/pattern.schema";
import type { ResponseSchedulePatternDTO, ScheduleTargetLevelDTO } from "@/lib/contract-types";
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

/** One period of a day: a start, an end, and a break (BR62). */
export interface HoursPeriod {
    start_time: string;
    end_time: string;
    break_minutes: number;
    break_paid: boolean;
}

/** The most periods of one day (BR62). */
export const MAX_PERIODS = 3;
/** The most weeks of one cycle (BR61). */
export const MAX_CYCLE_WEEKS = 4;

/** One line of hours: the work days of one week that share the same periods (ui.md → Atur Jam Kerja). */
export interface HoursRow {
    /** The week of the cycle (BR61). 1 when the pattern does not alternate. */
    week_no: number;
    /** Weekday 1 is Monday. A weekday belongs to one row of its week only. */
    weekdays: number[];
    /** One to three periods, in time order (BR62). */
    periods: HoursPeriod[];
}

export interface WorkHoursGroupValues {
    name: string;
    pattern_type: "FIXED" | "SHIFT";
    /** 1 = the same days every week; 2 to 4 = the pattern alternates (BR61). */
    cycle_weeks: number;
    /** The Monday of week 1. Empty while `cycle_weeks` is 1. */
    cycle_anchor: string;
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

export const emptyPeriod = (defaultBreak: DefaultBreak | undefined): HoursPeriod => ({
    start_time: "",
    end_time: "",
    break_minutes: defaultBreak?.minutes ?? 0,
    break_paid: defaultBreak?.paid ?? false,
});

export const emptyHoursRow = (weekdays: number[], defaultBreak: DefaultBreak | undefined, weekNo = 1): HoursRow => ({
    week_no: weekNo,
    weekdays,
    periods: [emptyPeriod(defaultBreak)],
});

export const emptyWorkHoursGroup = (defaultBreak: DefaultBreak | undefined, validFrom: string): WorkHoursGroupValues => ({
    name: "",
    pattern_type: "FIXED",
    cycle_weeks: 1,
    cycle_anchor: "",
    rows: [emptyHoursRow([...DEFAULT_WORK_WEEKDAYS], defaultBreak)],
    shifts: [],
    target_level: "COMPANY",
    target_ids: [],
    valid_from: validFrom,
});

export const workHoursDefaults = (
    companyId: string,
    defaultBreak: DefaultBreak | undefined,
    validFrom: string,
    firstGroup?: WorkHoursGroupValues,
): WorkHoursValues => ({
    company_id: companyId,
    groups: [firstGroup ?? emptyWorkHoursGroup(defaultBreak, validFrom)],
});

/** A shift row of type Shift carries the default break too, so hours and break stay in one row (BR57). */
export const newShiftRow = (defaultBreak: DefaultBreak | undefined): ScheduleShiftFormValues => ({
    ...emptyShift(),
    break_minutes: defaultBreak?.minutes ?? 0,
    break_paid: defaultBreak?.paid ?? false,
});

/** The pattern types that the quick form can show. A FLEXIBLE pattern has core hours, which only the full form holds. */
export const canDuplicate = (patternType: string): boolean => patternType === "FIXED" || patternType === "SHIFT";

/**
 * A new group from an existing pattern (`Duplikat`): the name gets "(Salinan)", the hours, the periods, the weeks, and the
 * shifts come from the newest version that is not cancelled. Days with the same periods share one row (ui.md → Atur Jam Kerja).
 */
export function patternToGroup(pattern: ResponseSchedulePatternDTO, defaultBreak: DefaultBreak | undefined, validFrom: string): WorkHoursGroupValues {
    const version = [...pattern.versions].filter((entry) => entry.status !== "CANCELLED").sort((a, b) => b.version_no - a.version_no)[0];
    const group = emptyWorkHoursGroup(defaultBreak, validFrom);
    group.name = `${pattern.name} (Salinan)`.slice(0, 100);
    if (!version) return group;
    if (pattern.pattern_type === "SHIFT") {
        group.pattern_type = "SHIFT";
        group.shifts = version.shifts.map((shift) => ({
            code: shift.code,
            name: shift.name,
            start_time: shift.start_time,
            end_time: shift.end_time,
            ends_next_day: shift.ends_next_day,
            break_minutes: shift.break_minutes,
            break_paid: shift.break_paid,
        }));
        group.rows = [];
        return group;
    }
    const weeks = version.cycle_weeks ?? 1;
    group.cycle_weeks = weeks;
    group.cycle_anchor = weeks > 1 ? (version.cycle_anchor ?? "") : "";
    group.rows = [];
    for (let week = 1; week <= weeks; week += 1) {
        const bySignature = new Map<string, HoursRow>();
        for (let weekday = 1; weekday <= 7; weekday += 1) {
            const days = version.days
                .filter((day) => (day.week_no ?? 1) === week && day.weekday === weekday && !day.is_day_off)
                .sort((a, b) => (a.period_no ?? 1) - (b.period_no ?? 1));
            if (days.length === 0) continue;
            const periods = days.map((day) => ({ start_time: day.start_time ?? "", end_time: day.end_time ?? "", break_minutes: day.break_minutes, break_paid: day.break_paid }));
            const signature = JSON.stringify(periods);
            const row = bySignature.get(signature) ?? { week_no: week, weekdays: [], periods };
            row.weekdays.push(weekday);
            bySignature.set(signature, row);
        }
        group.rows.push(...(bySignature.size > 0 ? bySignature.values() : [emptyHoursRow([], defaultBreak, week)]));
    }
    return group;
}

/** The weekdays of one week that no row holds yet. A new "different day" row takes from them. */
export const freeWeekdays = (rows: readonly HoursRow[], weekNo = 1): number[] =>
    [1, 2, 3, 4, 5, 6, 7].filter((day) => !rows.some((row) => row.week_no === weekNo && row.weekdays.includes(day)));

/** Toggle a weekday chip of one row. A weekday belongs to one row of its week only, so it leaves the other rows of that week (ui.md → Tambah Hari Berbeda). */
export function toggleWeekday(rows: readonly HoursRow[], rowIndex: number, weekday: number): HoursRow[] {
    const target = rows[rowIndex];
    const holds = target?.weekdays.includes(weekday) === true;
    return rows.map((row, index) => {
        if (index === rowIndex) {
            const weekdays = holds ? row.weekdays.filter((day) => day !== weekday) : [...row.weekdays, weekday].sort((a, b) => a - b);
            return { ...row, weekdays };
        }
        if (holds || row.week_no !== target?.week_no) return row;
        return { ...row, weekdays: row.weekdays.filter((day) => day !== weekday) };
    });
}

/** Fill week `to` with a copy of the rows of week `from` (`Salin dari Minggu 1`). */
export function copyWeek(rows: readonly HoursRow[], from: number, to: number): HoursRow[] {
    const copies = rows.filter((row) => row.week_no === from).map((row) => ({ ...row, week_no: to, weekdays: [...row.weekdays], periods: row.periods.map((period) => ({ ...period })) }));
    return [...rows.filter((row) => row.week_no !== to), ...copies].sort((a, b) => a.week_no - b.week_no);
}

/** The rows for a new number of weeks: a new week starts as a copy of week 1, and a week beyond the number is dropped (BR61). */
export function setCycleWeeks(rows: readonly HoursRow[], weeks: number): HoursRow[] {
    let next = rows.filter((row) => row.week_no <= weeks);
    for (let week = 2; week <= weeks; week += 1) {
        if (!next.some((row) => row.week_no === week)) next = copyWeek(next, 1, week);
    }
    return next;
}

/** True when a week after week 1 differs from a plain copy of week 1: HR filled it, so turning the switch off asks first. */
export function hasFilledOtherWeek(rows: readonly HoursRow[]): boolean {
    const shape = (week: number) => JSON.stringify(rows.filter((row) => row.week_no === week).map(({ weekdays, periods }) => ({ weekdays, periods })));
    const first = shape(1);
    const weeks = new Set(rows.map((row) => row.week_no));
    return [...weeks].some((week) => week > 1 && shape(week) !== first);
}

/** The Monday on or after a date: the default "Senin Minggu ke-1" (ui.md → Berbeda per minggu). */
export function mondayOnOrAfter(date: string): string {
    if (date === "") return "";
    const day = new Date(`${date}T00:00:00Z`);
    const isoWeekday = day.getUTCDay() === 0 ? 7 : day.getUTCDay();
    return new Date(day.getTime() + ((8 - isoWeekday) % 7) * 86_400_000).toISOString().slice(0, 10);
}

/** One slot of the day list that the shared form sends: where it came from, so an issue can return to its field. */
interface DaySlot {
    week: number;
    weekday: number;
    period: number;
    row: number;
}

/** The slots in the order of the shared `days` array: week, weekday, period. A weekday with no row is one day-off slot with row -1. */
function daySlots(rows: readonly HoursRow[], weeks: number): DaySlot[] {
    const slots: DaySlot[] = [];
    for (let week = 1; week <= weeks; week += 1) {
        for (let weekday = 1; weekday <= 7; weekday += 1) {
            const row = rows.findIndex((candidate) => candidate.week_no === week && candidate.weekdays.includes(weekday));
            const count = row < 0 ? 1 : (rows[row]?.periods.length ?? 1);
            for (let period = 1; period <= count; period += 1) slots.push({ week, weekday, period, row });
        }
    }
    return slots;
}

/** The weekday rows of the shared pattern form: every week, every weekday, every period. A weekday that no row holds is a day off. */
export function rowsToDays(rows: readonly HoursRow[], weeks = 1) {
    return daySlots(rows, weeks).map(({ week, weekday, period, row }) => {
        const base = { ...emptyDay(weekday), week_no: week, period_no: period };
        const hours = rows[row]?.periods[period - 1];
        if (!hours) return { ...base, is_day_off: true };
        return { ...base, is_day_off: false, start_time: hours.start_time, end_time: hours.end_time, break_minutes: hours.break_minutes, break_paid: hours.break_paid };
    });
}

/** The shared form values of the page. The key is a placeholder that the shared schema needs; the real key is derived per call. */
export function toSharedValues(values: WorkHoursValues, idempotencyKey: string): ScheduleWorkHoursFormValues {
    return {
        idempotency_key: idempotencyKey,
        company_id: values.company_id,
        groups: values.groups.map((group) => ({
            name: group.name,
            pattern_type: group.pattern_type,
            valid_from: group.valid_from,
            cycle_weeks: group.pattern_type === "SHIFT" ? 1 : group.cycle_weeks,
            cycle_anchor: group.pattern_type !== "SHIFT" && group.cycle_weeks > 1 ? group.cycle_anchor : "",
            days:
                group.pattern_type === "SHIFT"
                    ? [1, 2, 3, 4, 5, 6, 7].map((weekday) => ({ ...emptyDay(weekday), is_day_off: true }))
                    : rowsToDays(group.rows, group.cycle_weeks),
            shifts: group.pattern_type === "SHIFT" ? group.shifts : [],
            substitute_start: "",
            substitute_end: "",
            target_level: group.target_level,
            target_ids: group.target_ids,
        })),
    };
}

/** An issue of the shared schema, moved to the field of this page: a `days.N` issue shows on the period of that day (BR61, BR62). */
export function uiPathOf(values: WorkHoursValues, path: readonly PropertyKey[]): string {
    const [root, groupIndex, key, dayIndex, ...rest] = path;
    if (root === "groups" && typeof groupIndex === "number" && key === "days") {
        const group = values.groups[groupIndex];
        if (!group) return path.join(".");
        if (typeof dayIndex !== "number") return ["groups", groupIndex, "rows", 0, "weekdays"].join(".");
        const slot = daySlots(group.rows, group.cycle_weeks)[dayIndex];
        const row = slot && slot.row >= 0 ? slot.row : 0;
        const field = rest[0];
        if (field === "start_time" || field === "end_time" || field === "break_minutes") {
            return ["groups", groupIndex, "rows", row, "periods", (slot?.period ?? 1) - 1, field].join(".");
        }
        return ["groups", groupIndex, "rows", row, "weekdays"].join(".");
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
