import {
    RequestScheduleVersionCreateSchema,
    RequestScheduleVersionUpdateSchema,
    toRequestScheduleVersionCreate,
    toRequestScheduleVersionUpdate,
    type RequestScheduleVersionCreateFormValues,
    type RequestScheduleVersionUpdateFormValues,
    type ScheduleDayFormValues,
} from "@hris/shared/schedule/pattern.schema";
import type { RequestScheduleVersionUpdateDTO, SchedulePatternTypeDTO, ScheduleVersionDTO } from "@/lib/contract-types";
import { emptyDay, KEY_PLACEHOLDER, type VersionContentValues } from "./pattern-form.values";
import type { ScheduleVersionCreateCommand } from "./use.schedule-form";

// Same placeholder rule as `pattern-form.values.ts`: the create schema is refined, so the form keeps a valid placeholder
// `idempotency_key` and the command drops it.
export const VersionCreateSchema = RequestScheduleVersionCreateSchema;
export const VersionUpdateSchema = RequestScheduleVersionUpdateSchema;
export type VersionCreateValues = RequestScheduleVersionCreateFormValues;
export type VersionUpdateValues = RequestScheduleVersionUpdateFormValues;

/** The current version of a pattern: the live one, else the newest one that is not cancelled (`versions` is newest first). */
export const currentVersion = (versions: readonly ScheduleVersionDTO[]): ScheduleVersionDTO | undefined =>
    versions.find((version) => version.status === "ACTIVE") ?? versions.find((version) => version.status !== "CANCELLED");

/** A saved version as form values. A null time becomes "" and a missing weekday row is added, so the form always holds seven days. */
export function versionContent(version: ScheduleVersionDTO | undefined, type: SchedulePatternTypeDTO): VersionContentValues {
    const saved = new Map((version?.days ?? []).map((day) => [day.weekday, day]));
    const days: ScheduleDayFormValues[] =
        type === "SHIFT"
            ? []
            : [1, 2, 3, 4, 5, 6, 7].map((weekday) => {
                  const day = saved.get(weekday);
                  if (!day) return emptyDay(weekday);
                  return {
                      weekday,
                      is_day_off: day.is_day_off,
                      start_time: day.start_time ?? "",
                      end_time: day.end_time ?? "",
                      earliest_start: day.earliest_start ?? "",
                      latest_start: day.latest_start ?? "",
                      core_start: day.core_start ?? "",
                      core_end: day.core_end ?? "",
                      min_work_minutes: day.min_work_minutes ?? "",
                      break_minutes: day.break_minutes,
                      break_paid: day.break_paid,
                  };
              });
    return {
        pattern_type: type,
        days,
        shifts:
            type === "SHIFT"
                ? (version?.shifts ?? []).map((shift) => ({
                      code: shift.code,
                      name: shift.name,
                      start_time: shift.start_time,
                      end_time: shift.end_time,
                      ends_next_day: shift.ends_next_day,
                      break_minutes: shift.break_minutes,
                      break_paid: shift.break_paid,
                  }))
                : [],
        substitute_start: version?.substitute_start ?? "",
        substitute_end: version?.substitute_end ?? "",
    };
}

/** "Tambah Versi": the days or shifts start as a copy of the current version (schedule/ui.md). */
export const versionCreateDefaults = (current: ScheduleVersionDTO | undefined, type: SchedulePatternTypeDTO): VersionCreateValues => ({
    ...versionContent(current, type),
    valid_from: "",
    idempotency_key: KEY_PLACEHOLDER,
});

/** "Ubah Versi": the saved values of an unbegun version, with its `row_version` guard (D12). */
export const versionUpdateDefaults = (version: ScheduleVersionDTO, type: SchedulePatternTypeDTO): VersionUpdateValues => ({
    ...versionContent(version, type),
    row_version: version.row_version,
    valid_from: version.valid_from,
});

/** The codes of the shifts that a roster or a begun version uses (BR38). */
export const usedShiftCodes = (version: ScheduleVersionDTO): ReadonlySet<string> =>
    new Set(version.shifts.filter((shift) => shift.used).map((shift) => shift.code));

export function toVersionCreateCommand(values: VersionCreateValues): ScheduleVersionCreateCommand {
    const { idempotency_key, ...command } = toRequestScheduleVersionCreate(VersionCreateSchema.parse(values));
    void idempotency_key;
    return command;
}

export const toVersionUpdateRequest = (values: VersionUpdateValues): RequestScheduleVersionUpdateDTO =>
    toRequestScheduleVersionUpdate(VersionUpdateSchema.parse(values));
