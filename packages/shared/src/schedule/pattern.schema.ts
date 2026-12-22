import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import {
  ScheduleBreakMinutesSchema,
  ScheduleDateSchema,
  ScheduleGuidSchema,
  ScheduleIdempotencyKeySchema,
  ScheduleMaxPeriods,
  ScheduleOptionalTimeSchema,
  ScheduleReasonSchema,
  ScheduleRowVersionSchema,
  ScheduleTimeSchema,
  minutesOfDay,
  timeOrNull,
} from "./common.schema.js";

// The pattern forms (BR1, BR2). A form holds a time as "" while it is empty; the `to…` functions send `null`.
// Zod 4 forbids `.extend()` on a refined schema, so each base stays exported (FF02, L397).

export const SchedulePatternTypes = ["FIXED", "FLEXIBLE", "SHIFT"] as const satisfies readonly ContractSchema<"SchedulePatternType">[];

/** The bound of the contract for `cycle_weeks` (BR61). */
export const ScheduleCycleMaxWeeksOfPattern = 4;

// ----- One weekday row -----
export const ScheduleDayBaseSchema = z
  .object({
    weekday: z.number().int().min(1).max(7),
    // BR61: the week of the cycle. Absent means week 1.
    week_no: z.number().int().min(1).max(ScheduleCycleMaxWeeksOfPattern).optional(),
    // BR62: the period of the weekday (split shifts). Absent means 1.
    period_no: z.number().int().min(1).max(ScheduleMaxPeriods).optional(),
    is_day_off: z.boolean(),
    start_time: ScheduleOptionalTimeSchema,
    end_time: ScheduleOptionalTimeSchema,
    earliest_start: ScheduleOptionalTimeSchema,
    latest_start: ScheduleOptionalTimeSchema,
    core_start: ScheduleOptionalTimeSchema,
    core_end: ScheduleOptionalTimeSchema,
    min_work_minutes: z.union([z.literal(""), z.number().int().min(1, "Durasi minimum minimal 1 menit").max(1440, "Durasi minimum maksimal 1440 menit")]),
    break_minutes: ScheduleBreakMinutesSchema,
    break_paid: z.boolean(),
  })
  .strict();
export type ScheduleDayFormValues = z.input<typeof ScheduleDayBaseSchema>;

export const toScheduleDay = (values: z.output<typeof ScheduleDayBaseSchema>) =>
  values.is_day_off
    ? ({
        weekday: values.weekday,
        week_no: values.week_no ?? 1,
        period_no: values.period_no ?? 1,
        is_day_off: true,
        start_time: null,
        end_time: null,
        earliest_start: null,
        latest_start: null,
        core_start: null,
        core_end: null,
        min_work_minutes: null,
        break_minutes: 0,
        break_paid: false,
      } satisfies ContractSchema<"ScheduleDay">)
    : ({
        weekday: values.weekday,
        week_no: values.week_no ?? 1,
        period_no: values.period_no ?? 1,
        is_day_off: false,
        start_time: timeOrNull(values.start_time),
        end_time: timeOrNull(values.end_time),
        earliest_start: timeOrNull(values.earliest_start),
        latest_start: timeOrNull(values.latest_start),
        core_start: timeOrNull(values.core_start),
        core_end: timeOrNull(values.core_end),
        min_work_minutes: values.min_work_minutes === "" ? null : values.min_work_minutes,
        break_minutes: values.break_minutes,
        break_paid: values.break_paid,
      } satisfies ContractSchema<"ScheduleDay">);

// ----- One shift -----
export const ScheduleShiftBaseSchema = z
  .object({
    code: z.string({ message: "Kode shift harus berupa teks" }).min(1, "Kode shift wajib diisi").max(20, "Kode shift maksimal 20 karakter"),
    name: z.string({ message: "Nama shift harus berupa teks" }).min(1, "Nama shift wajib diisi").max(100, "Nama shift maksimal 100 karakter"),
    start_time: ScheduleTimeSchema,
    end_time: ScheduleTimeSchema,
    ends_next_day: z.boolean(),
    break_minutes: ScheduleBreakMinutesSchema,
    break_paid: z.boolean(),
  })
  .strict();
// AC3: a shift ends after it starts, or it ends the next day and then ends before it starts.
const SHIFT_TIMES_MESSAGE = "Jam selesai harus setelah jam mulai, atau centang selesai hari berikutnya";
const shiftTimesValid = (shift: { start_time: string; end_time: string; ends_next_day: boolean }): boolean =>
  shift.ends_next_day
    ? minutesOfDay(shift.end_time) < minutesOfDay(shift.start_time)
    : minutesOfDay(shift.end_time) > minutesOfDay(shift.start_time);
export const ScheduleShiftSchema = ScheduleShiftBaseSchema.refine(shiftTimesValid, { message: SHIFT_TIMES_MESSAGE, path: ["end_time"] });
export type ScheduleShiftFormValues = z.input<typeof ScheduleShiftSchema>;
export const toScheduleShift = (values: z.output<typeof ScheduleShiftSchema>) =>
  ({
    code: values.code,
    name: values.name,
    start_time: values.start_time,
    end_time: values.end_time,
    ends_next_day: values.ends_next_day,
    break_minutes: values.break_minutes,
    break_paid: values.break_paid,
  }) satisfies ContractSchema<"ScheduleShiftInput">;

// ----- Version content (shared by the create, the version add, and the version edit) -----
export const versionContentIssues = (
  value: {
    pattern_type?: (typeof SchedulePatternTypes)[number];
    days?: z.output<typeof ScheduleDayBaseSchema>[];
    shifts?: z.output<typeof ScheduleShiftBaseSchema>[];
    substitute_start?: string;
    substitute_end?: string;
    cycle_weeks?: number;
    cycle_anchor?: string;
  },
  ctx: z.RefinementCtx,
) => {
  const type = value.pattern_type;
  const weeks = value.cycle_weeks ?? 1;
  const hasAnchor = (value.cycle_anchor ?? "") !== "";
  // BR61: only FIXED and FLEXIBLE repeat over several weeks; the anchor is a Monday and exists iff weeks > 1.
  if (type === "SHIFT" && weeks !== 1) ctx.addIssue({ code: "custom", path: ["cycle_weeks"], message: "Pola shift tidak berulang per minggu" });
  if (weeks > 1 && !hasAnchor) ctx.addIssue({ code: "custom", path: ["cycle_anchor"], message: "Pilih Senin minggu ke-1" });
  if (weeks === 1 && hasAnchor) ctx.addIssue({ code: "custom", path: ["cycle_anchor"], message: "Tanggal minggu ke-1 hanya untuk pola yang berulang lebih dari satu minggu" });
  if (hasAnchor && new Date(`${value.cycle_anchor}T00:00:00Z`).getUTCDay() !== 1) {
    ctx.addIssue({ code: "custom", path: ["cycle_anchor"], message: "Tanggal minggu ke-1 harus hari Senin" });
  }
  // BR9: both substitute times or none. A SHIFT pattern has none.
  const hasStart = (value.substitute_start ?? "") !== "";
  const hasEnd = (value.substitute_end ?? "") !== "";
  if (hasStart !== hasEnd) {
    ctx.addIssue({ code: "custom", path: [hasStart ? "substitute_end" : "substitute_start"], message: "Isi jam mulai dan jam selesai hari pengganti, atau kosongkan keduanya" });
  }
  if (type === "SHIFT" && (hasStart || hasEnd)) {
    ctx.addIssue({ code: "custom", path: ["substitute_start"], message: "Pola shift tidak punya jam hari pengganti" });
  }
  if (type === "SHIFT") {
    if (!value.shifts || value.shifts.length === 0) ctx.addIssue({ code: "custom", path: ["shifts"], message: "Tambah minimal satu shift" });
    // AC3: the array holds the unrefined shift, so the shift time rule runs here with the path of the row.
    value.shifts?.forEach((shift, index) => {
      if (!shiftTimesValid(shift)) ctx.addIssue({ code: "custom", path: ["shifts", index, "end_time"], message: SHIFT_TIMES_MESSAGE });
    });
    return;
  }
  // BR61, BR62: every weekday of every week has its periods 1 to k (k from 1 to 3, no gap, no repeat); a day off is the
  // only row of its weekday. The rows of one weekday are in time order and do not overlap.
  const rows = value.days ?? [];
  const slotRows = new Map<string, { period: number; index: number }[]>();
  rows.forEach((day, index) => {
    const key = `${day.week_no ?? 1}|${day.weekday}`;
    slotRows.set(key, [...(slotRows.get(key) ?? []), { period: day.period_no ?? 1, index }]);
  });
  let slotsValid = rows.length > 0 && rows.every((day) => (day.week_no ?? 1) <= weeks);
  for (let week = 1; week <= weeks && slotsValid; week += 1) {
    for (let weekday = 1; weekday <= 7 && slotsValid; weekday += 1) {
      const periods = (slotRows.get(`${week}|${weekday}`) ?? []).map((item) => item.period).sort((a, b) => a - b);
      slotsValid = periods.length >= 1 && periods.every((period, position) => period === position + 1);
    }
  }
  if (!slotsValid) {
    ctx.addIssue({ code: "custom", path: ["days"], message: weeks === 1 ? "Isi ketujuh hari" : "Isi ketujuh hari untuk setiap minggu" });
    return;
  }
  for (const items of slotRows.values()) {
    if (items.length > 1 && items.some((item) => rows[item.index]!.is_day_off)) {
      const off = items.find((item) => rows[item.index]!.is_day_off)!;
      ctx.addIssue({ code: "custom", path: ["days", off.index, "is_day_off"], message: "Hari libur tidak punya periode lain" });
    }
  }
  const periodBefore = (day: (typeof rows)[number]) => {
    const period = day.period_no ?? 1;
    if (period === 1) return undefined;
    const items = slotRows.get(`${day.week_no ?? 1}|${day.weekday}`) ?? [];
    const previous = items.find((item) => item.period === period - 1);
    return previous ? rows[previous.index] : undefined;
  };
  rows.forEach((day, index) => {
    if (day.is_day_off) return;
    const before = periodBefore(day);
    if (before && !before.is_day_off) {
      // Periods of one weekday follow each other in time and do not overlap (the database has an EXCLUDE constraint).
      if (type === "FIXED" && day.start_time !== "" && before.end_time !== "" && minutesOfDay(day.start_time) < minutesOfDay(before.end_time)) {
        ctx.addIssue({ code: "custom", path: ["days", index, "start_time"], message: "Periode harus mulai setelah periode sebelumnya selesai" });
      }
      if (type === "FLEXIBLE" && day.core_start !== "" && before.core_end !== "" && minutesOfDay(day.core_start) < minutesOfDay(before.core_end)) {
        ctx.addIssue({ code: "custom", path: ["days", index, "core_start"], message: "Periode harus mulai setelah periode sebelumnya selesai" });
      }
    }
    if (type === "FIXED") {
      if (day.start_time === "" || day.end_time === "") {
        ctx.addIssue({ code: "custom", path: ["days", index, "start_time"], message: "Jam mulai dan jam selesai wajib diisi" });
      } else if (minutesOfDay(day.end_time) <= minutesOfDay(day.start_time)) {
        ctx.addIssue({ code: "custom", path: ["days", index, "end_time"], message: "Jam selesai harus setelah jam mulai" });
      }
    } else if (type === "FLEXIBLE") {
      // AC2: the latest start is not before the earliest start.
      if (day.earliest_start === "" || day.latest_start === "") {
        ctx.addIssue({ code: "custom", path: ["days", index, "earliest_start"], message: "Rentang jam mulai wajib diisi" });
      } else if (minutesOfDay(day.latest_start) < minutesOfDay(day.earliest_start)) {
        ctx.addIssue({ code: "custom", path: ["days", index, "latest_start"], message: "Jam mulai paling akhir tidak boleh sebelum jam mulai paling awal" });
      }
      if (day.core_start === "" || day.core_end === "") {
        ctx.addIssue({ code: "custom", path: ["days", index, "core_start"], message: "Jam inti wajib diisi" });
      } else if (minutesOfDay(day.core_end) <= minutesOfDay(day.core_start)) {
        ctx.addIssue({ code: "custom", path: ["days", index, "core_end"], message: "Jam inti selesai harus setelah jam inti mulai" });
      }
      if (day.min_work_minutes === "") ctx.addIssue({ code: "custom", path: ["days", index, "min_work_minutes"], message: "Durasi kerja minimum wajib diisi" });
    }
  });
};

const versionContentFields = {
  days: z.array(ScheduleDayBaseSchema).max(7 * ScheduleCycleMaxWeeksOfPattern * ScheduleMaxPeriods).optional(),
  // BR61: the pattern repeats every N weeks; the anchor is the Monday of week 1.
  cycle_weeks: z.number().int("Jumlah minggu tidak valid").min(1, "Minimal 1 minggu").max(ScheduleCycleMaxWeeksOfPattern, "Maksimal 4 minggu").optional(),
  cycle_anchor: z.union([z.literal(""), ScheduleDateSchema]).optional(),
  shifts: z.array(ScheduleShiftBaseSchema).max(50).optional(),
  substitute_start: ScheduleOptionalTimeSchema.optional(),
  substitute_end: ScheduleOptionalTimeSchema.optional(),
};

const versionContent = (value: {
  pattern_type: (typeof SchedulePatternTypes)[number];
  days?: z.output<typeof ScheduleDayBaseSchema>[];
  shifts?: z.output<typeof ScheduleShiftBaseSchema>[];
  substitute_start?: string;
  substitute_end?: string;
  cycle_weeks?: number;
  cycle_anchor?: string;
}) =>
  value.pattern_type === "SHIFT"
    ? { shifts: (value.shifts ?? []).map(toScheduleShift) }
    : {
        days: (value.days ?? []).map(toScheduleDay),
        cycle_weeks: value.cycle_weeks ?? 1,
        cycle_anchor: (value.cycle_weeks ?? 1) > 1 && value.cycle_anchor ? value.cycle_anchor : null,
        substitute_start: timeOrNull(value.substitute_start),
        substitute_end: timeOrNull(value.substitute_end),
      };

// ----- Pattern create -----
// The form schema holds every field the user edits and no idempotency key (the hook adds it at submit). The base
// stays unrefined for `.pick` and `.extend`; the refined schema is the resolver of the form (FF02).
export const SchedulePatternFormBaseSchema = z
  .object({
    name: z.string({ message: "Nama pola harus berupa teks" }).min(1, "Nama pola wajib diisi").max(100, "Nama pola maksimal 100 karakter"),
    company_id: ScheduleGuidSchema,
    pattern_type: z.enum(SchedulePatternTypes, { message: "Tipe pola tidak valid" }),
    valid_from: ScheduleDateSchema,
    ...versionContentFields,
  })
  .strict();
export const SchedulePatternFormSchema = SchedulePatternFormBaseSchema.superRefine(versionContentIssues);
export type SchedulePatternFormValues = z.input<typeof SchedulePatternFormSchema>;

export const RequestSchedulePatternCreateBaseSchema = SchedulePatternFormBaseSchema.extend({
  idempotency_key: ScheduleIdempotencyKeySchema,
}).strict();
export const RequestSchedulePatternCreateSchema = RequestSchedulePatternCreateBaseSchema.superRefine(versionContentIssues);
export type RequestSchedulePatternCreateFormValues = z.input<typeof RequestSchedulePatternCreateSchema>;

export const toRequestSchedulePatternCreate = (values: z.output<typeof RequestSchedulePatternCreateSchema>): ContractSchema<"RequestSchedulePatternCreate"> =>
  ({
    name: values.name,
    company_id: values.company_id,
    pattern_type: values.pattern_type,
    valid_from: values.valid_from,
    ...versionContent(values),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSchedulePatternCreate">;

// ----- Pattern update (name, active) -----
export const RequestSchedulePatternUpdateSchema = z
  .object({
    name: z.string({ message: "Nama pola harus berupa teks" }).min(1, "Nama pola wajib diisi").max(100, "Nama pola maksimal 100 karakter").optional(),
    active: z.boolean().optional(),
  })
  .strict()
  .refine((value) => value.name !== undefined || value.active !== undefined, { message: "Ubah minimal satu kolom" });
export type RequestSchedulePatternUpdateFormValues = z.input<typeof RequestSchedulePatternUpdateSchema>;
export const toRequestSchedulePatternUpdate = (values: z.output<typeof RequestSchedulePatternUpdateSchema>) =>
  ({ name: values.name, active: values.active }) satisfies ContractSchema<"RequestSchedulePatternUpdate">;

// ----- Version create and edit. The type comes from the pattern, so the form carries it (not sent). -----
export const ScheduleVersionFormBaseSchema = z
  .object({
    pattern_type: z.enum(SchedulePatternTypes, { message: "Tipe pola tidak valid" }),
    valid_from: ScheduleDateSchema,
    ...versionContentFields,
  })
  .strict();
export const ScheduleVersionFormSchema = ScheduleVersionFormBaseSchema.superRefine(versionContentIssues);
export type ScheduleVersionFormValues = z.input<typeof ScheduleVersionFormSchema>;

export const RequestScheduleVersionCreateBaseSchema = ScheduleVersionFormBaseSchema.extend({
  idempotency_key: ScheduleIdempotencyKeySchema,
}).strict();
export const RequestScheduleVersionCreateSchema = RequestScheduleVersionCreateBaseSchema.superRefine(versionContentIssues);
export type RequestScheduleVersionCreateFormValues = z.input<typeof RequestScheduleVersionCreateSchema>;
export const toRequestScheduleVersionCreate = (values: z.output<typeof RequestScheduleVersionCreateSchema>): ContractSchema<"RequestScheduleVersionCreate"> =>
  ({
    valid_from: values.valid_from,
    ...versionContent(values),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestScheduleVersionCreate">;

export const RequestScheduleVersionUpdateBaseSchema = z
  .object({
    pattern_type: z.enum(SchedulePatternTypes, { message: "Tipe pola tidak valid" }),
    row_version: ScheduleRowVersionSchema,
    valid_from: ScheduleDateSchema,
    ...versionContentFields,
  })
  .strict();
export const RequestScheduleVersionUpdateSchema = RequestScheduleVersionUpdateBaseSchema.superRefine(versionContentIssues);
export type RequestScheduleVersionUpdateFormValues = z.input<typeof RequestScheduleVersionUpdateSchema>;
export const toRequestScheduleVersionUpdate = (values: z.output<typeof RequestScheduleVersionUpdateSchema>): ContractSchema<"RequestScheduleVersionUpdate"> =>
  ({
    row_version: values.row_version,
    valid_from: values.valid_from,
    ...versionContent(values),
  }) satisfies ContractSchema<"RequestScheduleVersionUpdate">;

// ----- Version cancel -----
export const RequestScheduleVersionCancelSchema = z.object({ reason: ScheduleReasonSchema }).strict();
export type RequestScheduleVersionCancelFormValues = z.input<typeof RequestScheduleVersionCancelSchema>;
export const toRequestScheduleVersionCancel = (values: z.output<typeof RequestScheduleVersionCancelSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestScheduleVersionCancel">;
