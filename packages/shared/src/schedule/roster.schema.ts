import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import {
  ScheduleDateSchema,
  ScheduleGuidSchema,
  ScheduleIdempotencyKeySchema,
  SchedulePeriodNoSchema,
  ScheduleReasonSchema,
  ScheduleRowVersionSchema,
} from "./common.schema.js";

// The roster forms (BR11 to BR18, BR32, BR36, BR37). Dates are `YYYY-MM-DD`. A shift code is a string of 1 to 20
// characters. `shift_code` null is an explicit day off in an entry; a cell "Ikut pola" has no entry (BR37).

export const ScheduleRuleCodes = [
  "EMPTY_SHIFT",
  "DOUBLE_ASSIGNMENT",
  "OVERLAP",
  "INACTIVE_EMPLOYEE",
  "WEEKLY_OFF_COUNT",
  "MIN_REST",
  "TIME_ZONE",
  "PLACEMENT_MISMATCH",
  "MODE_WITHOUT_HOURS",
  "MODE_ON_DAY_OFF",
  "MODE_ARRANGEMENT_MISMATCH",
  "EMPTY_WORK_MODE",
  "EMPLOYEE_ON_TIME_OFF",
] as const satisfies readonly ContractSchema<"ScheduleRuleCode">[];

/** The nine rules that are fixed WARN (BR14, BR51, time off decision 6). Only these can hold a reason at submit (BR15). */
export const ScheduleWarnRuleCodes = [
  "EMPTY_SHIFT",
  "WEEKLY_OFF_COUNT",
  "MIN_REST",
  "TIME_ZONE",
  "PLACEMENT_MISMATCH",
  "MODE_ON_DAY_OFF",
  "MODE_ARRANGEMENT_MISMATCH",
  "EMPTY_WORK_MODE",
  "EMPLOYEE_ON_TIME_OFF",
] as const satisfies readonly ContractSchema<"ScheduleRuleCode">[];

export const ScheduleCellKinds = ["SHIFT", "DAY_OFF", "FOLLOW_PATTERN", "WORK_MODE"] as const satisfies readonly ContractSchema<"ScheduleCellKind">[];

/** The Tempat Kerja of a cell (BR46). */
export const ScheduleWorkModes = ["WFO", "WFA"] as const satisfies readonly ContractSchema<"ScheduleWorkMode">[];

const ShiftCodeSchema = z.string({ message: "Kode shift harus berupa teks" }).min(1, "Kode shift wajib diisi").max(20, "Kode shift maksimal 20 karakter");
const WorkModeSchema = z.enum(ScheduleWorkModes, { message: "Tempat Kerja tidak valid" });

/** The version of the entries of one employee (BR60): SHA-256 in lowercase hex. */
export const ScheduleScopeVersionSchema = z.string({ message: "Versi baris harus berupa teks" }).regex(/^[0-9a-f]{64}$/, "Versi baris tidak valid");

export const ScheduleScopeEmployeeVersionSchema = z
  .object({ employee_id: ScheduleGuidSchema, version: ScheduleScopeVersionSchema })
  .strict();

export const ScheduleScopePeriodVersionSchema = z
  .object({ period_start: ScheduleDateSchema, employee_id: ScheduleGuidSchema, version: ScheduleScopeVersionSchema })
  .strict();

const ScopeEmployeeIdsSchema = z.array(ScheduleGuidSchema).min(1, "Pilih minimal satu baris").max(500, "Maksimal 500 baris");

// ----- Roster create -----
export const RequestScheduleRosterCreateSchema = z
  .object({
    location_id: ScheduleGuidSchema,
    period_start: ScheduleDateSchema,
    copy_previous: z.boolean().optional(),
    source_period_start: ScheduleDateSchema.optional(),
    idempotency_key: ScheduleIdempotencyKeySchema,
  })
  .strict();
export type RequestScheduleRosterCreateFormValues = z.input<typeof RequestScheduleRosterCreateSchema>;
export const toRequestScheduleRosterCreate = (values: z.output<typeof RequestScheduleRosterCreateSchema>) =>
  ({
    location_id: values.location_id,
    period_start: values.period_start,
    copy_previous: values.copy_previous ?? false,
    ...(values.copy_previous && values.source_period_start ? { source_period_start: values.source_period_start } : {}),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestScheduleRosterCreate">;

// ----- Cell value (bulk fill and correction) -----
// The unrefined base stays exported for `.extend` (FF02).
export const ScheduleCellValueBaseSchema = z
  .object({
    kind: z.enum(ScheduleCellKinds, { message: "Nilai sel tidak valid" }),
    shift_code: z.union([z.literal(""), ShiftCodeSchema]).optional(),
    work_mode: z.union([z.literal(""), WorkModeSchema]).optional(),
    wfa_area_id: z.union([z.literal(""), ScheduleGuidSchema]).optional(),
    // BR62: the period that a SHIFT or WORK_MODE value writes. Absent means 1.
    period_no: SchedulePeriodNoSchema.optional(),
  })
  .strict();
export const ScheduleCellValueSchema = ScheduleCellValueBaseSchema.superRefine((value, ctx) => {
  if ((value.kind === "DAY_OFF" || value.kind === "FOLLOW_PATTERN") && (value.period_no ?? 1) > 1) {
    ctx.addIssue({ code: "custom", path: ["period_no"], message: "Libur dan Ikut pola berlaku untuk seluruh hari" });
  }
  const hasCode = (value.shift_code ?? "") !== "";
  const hasMode = (value.work_mode ?? "") !== "";
  const hasArea = (value.wfa_area_id ?? "") !== "";
  if (value.kind === "SHIFT" && !hasCode) ctx.addIssue({ code: "custom", path: ["shift_code"], message: "Pilih shift" });
  if (value.kind !== "SHIFT" && hasCode) ctx.addIssue({ code: "custom", path: ["shift_code"], message: "Hanya sel shift yang memakai shift" });
  if (value.kind === "WORK_MODE" && !hasMode) ctx.addIssue({ code: "custom", path: ["work_mode"], message: "Pilih Tempat Kerja" });
  if (value.kind !== "WORK_MODE" && hasMode) ctx.addIssue({ code: "custom", path: ["work_mode"], message: "Hanya sel Tempat Kerja yang memakai Tempat Kerja" });
  if (hasArea && value.work_mode !== "WFA") ctx.addIssue({ code: "custom", path: ["wfa_area_id"], message: "Area WFA hanya untuk Tempat Kerja WFA" });
});
export type ScheduleCellValueFormValues = z.input<typeof ScheduleCellValueSchema>;
export const toScheduleCellValue = (values: z.output<typeof ScheduleCellValueSchema>) =>
  ({
    kind: values.kind,
    shift_code: values.kind === "SHIFT" && values.shift_code ? values.shift_code : null,
    // The mode fields go on the wire only for a Tempat Kerja cell (additive, H06).
    ...(values.kind === "WORK_MODE" && values.work_mode
      ? { work_mode: values.work_mode, wfa_area_id: values.work_mode === "WFA" && values.wfa_area_id ? values.wfa_area_id : null }
      : {}),
    ...((values.kind === "SHIFT" || values.kind === "WORK_MODE") && values.period_no && values.period_no > 1 ? { period_no: values.period_no } : {}),
  }) satisfies ContractSchema<"ScheduleCellValue">;

// ----- Entry save (PUT) -----
// A shift code with a mode is refused (BR46); an area needs WFA (BR49). A null code with no mode is a day off.
export const ScheduleEntryInputBaseSchema = z
  .object({
    employee_id: ScheduleGuidSchema,
    work_date: ScheduleDateSchema,
    // BR62: the period of the date (split shifts). Absent means 1.
    period_no: SchedulePeriodNoSchema.optional(),
    shift_code: ShiftCodeSchema.nullable(),
    work_mode: WorkModeSchema.nullable().optional(),
    wfa_area_id: ScheduleGuidSchema.nullable().optional(),
  })
  .strict();
export const ScheduleEntryInputSchema = ScheduleEntryInputBaseSchema.superRefine((value, ctx) => {
  // A day off (null code, no mode) is the one entry of its date: it takes no period above 1.
  if (value.shift_code === null && !value.work_mode && (value.period_no ?? 1) > 1) {
    ctx.addIssue({ code: "custom", path: ["period_no"], message: "Libur berlaku untuk seluruh hari" });
  }
  if (value.work_mode && value.shift_code !== null) ctx.addIssue({ code: "custom", path: ["work_mode"], message: "Sel shift tidak boleh punya Tempat Kerja" });
  if (value.wfa_area_id && value.work_mode !== "WFA") ctx.addIssue({ code: "custom", path: ["wfa_area_id"], message: "Area WFA hanya untuk Tempat Kerja WFA" });
});
export type ScheduleEntryInputFormValues = z.input<typeof ScheduleEntryInputSchema>;
export const toScheduleEntryInput = (values: z.output<typeof ScheduleEntryInputSchema>) =>
  ({
    employee_id: values.employee_id,
    work_date: values.work_date,
    shift_code: values.shift_code,
    ...(values.period_no && values.period_no > 1 ? { period_no: values.period_no } : {}),
    ...(values.work_mode ? { work_mode: values.work_mode, wfa_area_id: values.work_mode === "WFA" ? (values.wfa_area_id ?? null) : null } : {}),
  }) satisfies ContractSchema<"ScheduleEntryInput">;

export const RequestScheduleEntriesSaveBaseSchema = z
  .object({
    idempotency_key: ScheduleIdempotencyKeySchema,
    row_version: ScheduleRowVersionSchema,
    entries: z.array(ScheduleEntryInputSchema).max(4000, "Maksimal 4000 entri"),
    scope_employee_ids: ScopeEmployeeIdsSchema.optional(),
    scope_versions: z.array(ScheduleScopeEmployeeVersionSchema).max(500).optional(),
  })
  .strict();
// BR12, AC62, BR62: one employee has one entry per date and period in a save body. The periods of one date are 1 to k
// with no gap, and a day off is the only entry of its date.
// BR60: a scoped save has one version per scoped employee and no entry outside the scope.
export const RequestScheduleEntriesSaveSchema = RequestScheduleEntriesSaveBaseSchema.superRefine((value, ctx) => {
  const seen = new Set<string>();
  const periodsByDate = new Map<string, { periods: number[]; dayOff: number | null; first: number }>();
  value.entries.forEach((entry, index) => {
    const period = entry.period_no ?? 1;
    const key = `${entry.employee_id}|${entry.work_date}|${period}`;
    if (seen.has(key)) ctx.addIssue({ code: "custom", path: ["entries", index], message: "Satu pegawai hanya boleh punya satu entri per tanggal dan periode" });
    seen.add(key);
    const dateKey = `${entry.employee_id}|${entry.work_date}`;
    const current = periodsByDate.get(dateKey) ?? { periods: [], dayOff: null, first: index };
    current.periods.push(period);
    if (entry.shift_code === null && !entry.work_mode) current.dayOff = index;
    periodsByDate.set(dateKey, current);
  });
  for (const { periods, dayOff, first } of periodsByDate.values()) {
    const sorted = [...periods].sort((a, b) => a - b);
    if (!sorted.every((period, position) => period === position + 1)) {
      ctx.addIssue({ code: "custom", path: ["entries", first], message: "Periode dalam satu hari harus berurutan mulai dari 1" });
    }
    if (dayOff !== null && periods.length > 1) {
      ctx.addIssue({ code: "custom", path: ["entries", dayOff], message: "Libur tidak boleh bersama periode kerja" });
    }
  }
  scopeIssues(value, ctx);
});
export type RequestScheduleEntriesSaveFormValues = z.input<typeof RequestScheduleEntriesSaveSchema>;
export const toRequestScheduleEntriesSave = (values: z.output<typeof RequestScheduleEntriesSaveSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    row_version: values.row_version,
    entries: values.entries.map(toScheduleEntryInput),
    ...(values.scope_employee_ids ? { scope_employee_ids: values.scope_employee_ids, scope_versions: values.scope_versions ?? [] } : {}),
  }) satisfies ContractSchema<"RequestScheduleEntriesSave">;

/** BR60: `scope_versions` holds exactly one version per id of `scope_employee_ids`; `entries` stays inside the scope. */
function scopeIssues(
  value: {
    entries?: { employee_id: string }[];
    scope_employee_ids?: string[];
    scope_versions?: { employee_id: string }[];
  },
  ctx: z.RefinementCtx,
) {
  const scope = value.scope_employee_ids;
  if (!scope) {
    if (value.scope_versions && value.scope_versions.length > 0) ctx.addIssue({ code: "custom", path: ["scope_versions"], message: "Versi baris hanya dipakai bersama pilihan baris" });
    return;
  }
  const scoped = new Set(scope);
  if (scoped.size !== scope.length) ctx.addIssue({ code: "custom", path: ["scope_employee_ids"], message: "Baris tidak boleh dobel" });
  const versions = new Set((value.scope_versions ?? []).map((item) => item.employee_id));
  if (versions.size !== (value.scope_versions ?? []).length || [...scoped].some((id) => !versions.has(id)) || [...versions].some((id) => !scoped.has(id))) {
    ctx.addIssue({ code: "custom", path: ["scope_versions"], message: "Setiap baris yang dipilih harus punya satu versi" });
  }
  value.entries?.forEach((entry, index) => {
    if (!scoped.has(entry.employee_id)) ctx.addIssue({ code: "custom", path: ["entries", index], message: "Entri di luar baris yang dipilih" });
  });
}

// ----- Bulk fill (BR36, BR53) -----
// Two sources that exclude each other: the value source (employees, weekdays, value) or the Siklus source (cycle_id).
export const RequestScheduleBulkFillBaseSchema = z
  .object({
    idempotency_key: ScheduleIdempotencyKeySchema,
    location_id: ScheduleGuidSchema,
    from_period_start: ScheduleDateSchema,
    until_date: ScheduleDateSchema,
    employee_ids: z.array(ScheduleGuidSchema).min(1, "Pilih minimal satu pegawai").max(500, "Maksimal 500 pegawai").optional(),
    weekdays: z.array(z.number().int().min(1).max(7)).min(1, "Pilih minimal satu hari").max(7).optional(),
    value: ScheduleCellValueSchema.optional(),
    cycle_id: ScheduleGuidSchema.optional(),
    scope_employee_ids: ScopeEmployeeIdsSchema.optional(),
    scope_versions: z.array(ScheduleScopePeriodVersionSchema).max(26000).optional(),
    dry_run: z.boolean(),
  })
  .strict();
export const RequestScheduleBulkFillSchema = RequestScheduleBulkFillBaseSchema.superRefine((value, ctx) => {
  if (value.until_date < value.from_period_start) ctx.addIssue({ code: "custom", path: ["until_date"], message: "Tanggal akhir tidak boleh sebelum awal periode" });
  const hasValueSource = value.employee_ids !== undefined || value.weekdays !== undefined || value.value !== undefined;
  if (value.cycle_id !== undefined && hasValueSource) {
    ctx.addIssue({ code: "custom", path: ["cycle_id"], message: "Pilih satu sumber: siklus, atau nilai untuk pegawai terpilih" });
  } else if (value.cycle_id === undefined) {
    if (value.employee_ids === undefined) ctx.addIssue({ code: "custom", path: ["employee_ids"], message: "Pilih minimal satu pegawai" });
    if (value.weekdays === undefined) ctx.addIssue({ code: "custom", path: ["weekdays"], message: "Pilih minimal satu hari" });
    if (value.value === undefined) ctx.addIssue({ code: "custom", path: ["value"], message: "Pilih nilai sel" });
  }
  if (value.cycle_id === undefined && value.scope_employee_ids !== undefined) {
    ctx.addIssue({ code: "custom", path: ["scope_employee_ids"], message: "Pilihan baris hanya untuk sumber siklus" });
  }
});
export type RequestScheduleBulkFillFormValues = z.input<typeof RequestScheduleBulkFillSchema>;
export const toRequestScheduleBulkFill = (values: z.output<typeof RequestScheduleBulkFillSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    location_id: values.location_id,
    from_period_start: values.from_period_start,
    until_date: values.until_date,
    // One source only. A key of the other source stays undefined, so JSON leaves it out.
    cycle_id: values.cycle_id,
    scope_employee_ids: values.cycle_id ? values.scope_employee_ids : undefined,
    employee_ids: values.cycle_id ? undefined : values.employee_ids,
    weekdays: values.cycle_id ? undefined : values.weekdays,
    value: values.cycle_id || !values.value ? undefined : toScheduleCellValue(values.value),
    scope_versions: values.dry_run ? undefined : (values.scope_versions ?? []),
    dry_run: values.dry_run,
  }) satisfies ContractSchema<"RequestScheduleBulkFill">;

// ----- Copy previous, submit, return, revision, correction -----
// BR56: `source_period_start` selects the period to copy. BR60: a scoped copy replaces only the chosen employees.
export const RequestScheduleRosterCopyPreviousBaseSchema = z
  .object({
    row_version: ScheduleRowVersionSchema,
    source_period_start: ScheduleDateSchema.optional(),
    scope_employee_ids: ScopeEmployeeIdsSchema.optional(),
    scope_versions: z.array(ScheduleScopeEmployeeVersionSchema).max(500).optional(),
  })
  .strict();
export const RequestScheduleRosterCopyPreviousSchema = RequestScheduleRosterCopyPreviousBaseSchema.superRefine(scopeIssues);
export const toRequestScheduleRosterCopyPrevious = (values: z.output<typeof RequestScheduleRosterCopyPreviousSchema>) =>
  ({
    row_version: values.row_version,
    ...(values.source_period_start ? { source_period_start: values.source_period_start } : {}),
    ...(values.scope_employee_ids ? { scope_employee_ids: values.scope_employee_ids, scope_versions: values.scope_versions ?? [] } : {}),
  }) satisfies ContractSchema<"RequestScheduleRosterCopyPrevious">;

export const ScheduleWarnReasonSchema = z
  .object({
    rule_code: z.enum(ScheduleWarnRuleCodes, { message: "Aturan tidak valid" }),
    reason: ScheduleReasonSchema,
  })
  .strict();
export const RequestScheduleRosterSubmitSchema = z
  .object({
    row_version: ScheduleRowVersionSchema,
    warn_reasons: z.array(ScheduleWarnReasonSchema).max(8),
  })
  .strict();
export type RequestScheduleRosterSubmitFormValues = z.input<typeof RequestScheduleRosterSubmitSchema>;
export const toRequestScheduleRosterSubmit = (values: z.output<typeof RequestScheduleRosterSubmitSchema>) =>
  ({
    row_version: values.row_version,
    warn_reasons: values.warn_reasons.map((item) => ({ rule_code: item.rule_code, reason: item.reason })),
  }) satisfies ContractSchema<"RequestScheduleRosterSubmit">;

export const RequestScheduleRosterReturnSchema = z.object({ reason: ScheduleReasonSchema }).strict();
export type RequestScheduleRosterReturnFormValues = z.input<typeof RequestScheduleRosterReturnSchema>;
export const toRequestScheduleRosterReturn = (values: z.output<typeof RequestScheduleRosterReturnSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestScheduleRosterReturn">;

export const RequestScheduleRosterRevisionSchema = z.object({ idempotency_key: ScheduleIdempotencyKeySchema }).strict();
export const toRequestScheduleRosterRevision = (values: z.output<typeof RequestScheduleRosterRevisionSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestScheduleRosterRevision">;

export const RequestScheduleRosterCorrectionSchema = z
  .object({
    idempotency_key: ScheduleIdempotencyKeySchema,
    employee_id: ScheduleGuidSchema,
    work_date: ScheduleDateSchema,
    value: ScheduleCellValueSchema,
    reason: ScheduleReasonSchema,
  })
  .strict();
export type RequestScheduleRosterCorrectionFormValues = z.input<typeof RequestScheduleRosterCorrectionSchema>;
export const toRequestScheduleRosterCorrection = (values: z.output<typeof RequestScheduleRosterCorrectionSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    employee_id: values.employee_id,
    work_date: values.work_date,
    value: toScheduleCellValue(values.value),
    reason: values.reason,
  }) satisfies ContractSchema<"RequestScheduleRosterCorrection">;
