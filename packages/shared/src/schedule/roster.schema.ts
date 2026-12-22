import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import {
  ScheduleDateSchema,
  ScheduleGuidSchema,
  ScheduleIdempotencyKeySchema,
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
] as const satisfies readonly ContractSchema<"ScheduleRuleCode">[];

/** The five rules that are fixed WARN (BR14). Only these can hold a reason at submit (BR15). */
export const ScheduleWarnRuleCodes = ["EMPTY_SHIFT", "WEEKLY_OFF_COUNT", "MIN_REST", "TIME_ZONE", "PLACEMENT_MISMATCH"] as const satisfies readonly ContractSchema<"ScheduleRuleCode">[];

export const ScheduleCellKinds = ["SHIFT", "DAY_OFF", "FOLLOW_PATTERN"] as const satisfies readonly ContractSchema<"ScheduleCellKind">[];

const ShiftCodeSchema = z.string({ message: "Kode shift harus berupa teks" }).min(1, "Kode shift wajib diisi").max(20, "Kode shift maksimal 20 karakter");

// ----- Roster create -----
export const RequestScheduleRosterCreateSchema = z
  .object({
    location_id: ScheduleGuidSchema,
    period_start: ScheduleDateSchema,
    copy_previous: z.boolean().optional(),
    idempotency_key: ScheduleIdempotencyKeySchema,
  })
  .strict();
export type RequestScheduleRosterCreateFormValues = z.input<typeof RequestScheduleRosterCreateSchema>;
export const toRequestScheduleRosterCreate = (values: z.output<typeof RequestScheduleRosterCreateSchema>) =>
  ({
    location_id: values.location_id,
    period_start: values.period_start,
    copy_previous: values.copy_previous ?? false,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestScheduleRosterCreate">;

// ----- Cell value (bulk fill and correction) -----
export const ScheduleCellValueSchema = z
  .object({
    kind: z.enum(ScheduleCellKinds, { message: "Nilai sel tidak valid" }),
    shift_code: z.union([z.literal(""), ShiftCodeSchema]).optional(),
  })
  .strict()
  .superRefine((value, ctx) => {
    const hasCode = (value.shift_code ?? "") !== "";
    if (value.kind === "SHIFT" && !hasCode) ctx.addIssue({ code: "custom", path: ["shift_code"], message: "Pilih shift" });
    if (value.kind !== "SHIFT" && hasCode) ctx.addIssue({ code: "custom", path: ["shift_code"], message: "Libur dan Ikut pola tidak memakai shift" });
  });
export type ScheduleCellValueFormValues = z.input<typeof ScheduleCellValueSchema>;
export const toScheduleCellValue = (values: z.output<typeof ScheduleCellValueSchema>) =>
  ({
    kind: values.kind,
    shift_code: values.kind === "SHIFT" && values.shift_code ? values.shift_code : null,
  }) satisfies ContractSchema<"ScheduleCellValue">;

// ----- Entry save (PUT) -----
export const ScheduleEntryInputSchema = z
  .object({
    employee_id: ScheduleGuidSchema,
    work_date: ScheduleDateSchema,
    shift_code: ShiftCodeSchema.nullable(),
  })
  .strict();
export type ScheduleEntryInputFormValues = z.input<typeof ScheduleEntryInputSchema>;

export const RequestScheduleEntriesSaveBaseSchema = z
  .object({
    idempotency_key: ScheduleIdempotencyKeySchema,
    row_version: ScheduleRowVersionSchema,
    entries: z.array(ScheduleEntryInputSchema).max(4000, "Maksimal 4000 entri"),
  })
  .strict();
// BR12, AC62: one employee has one entry per date in a save body.
export const RequestScheduleEntriesSaveSchema = RequestScheduleEntriesSaveBaseSchema.superRefine((value, ctx) => {
  const seen = new Set<string>();
  value.entries.forEach((entry, index) => {
    const key = `${entry.employee_id}|${entry.work_date}`;
    if (seen.has(key)) ctx.addIssue({ code: "custom", path: ["entries", index], message: "Satu pegawai hanya boleh punya satu entri per tanggal" });
    seen.add(key);
  });
});
export type RequestScheduleEntriesSaveFormValues = z.input<typeof RequestScheduleEntriesSaveSchema>;
export const toRequestScheduleEntriesSave = (values: z.output<typeof RequestScheduleEntriesSaveSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    row_version: values.row_version,
    entries: values.entries.map((entry) => ({ employee_id: entry.employee_id, work_date: entry.work_date, shift_code: entry.shift_code })),
  }) satisfies ContractSchema<"RequestScheduleEntriesSave">;

// ----- Bulk fill (BR36) -----
export const RequestScheduleBulkFillBaseSchema = z
  .object({
    idempotency_key: ScheduleIdempotencyKeySchema,
    location_id: ScheduleGuidSchema,
    from_period_start: ScheduleDateSchema,
    until_date: ScheduleDateSchema,
    employee_ids: z.array(ScheduleGuidSchema).min(1, "Pilih minimal satu pegawai").max(500, "Maksimal 500 pegawai"),
    weekdays: z.array(z.number().int().min(1).max(7)).min(1, "Pilih minimal satu hari").max(7),
    value: ScheduleCellValueSchema,
    dry_run: z.boolean(),
  })
  .strict();
export const RequestScheduleBulkFillSchema = RequestScheduleBulkFillBaseSchema.refine((value) => value.until_date >= value.from_period_start, {
  message: "Tanggal akhir tidak boleh sebelum awal periode",
  path: ["until_date"],
});
export type RequestScheduleBulkFillFormValues = z.input<typeof RequestScheduleBulkFillSchema>;
export const toRequestScheduleBulkFill = (values: z.output<typeof RequestScheduleBulkFillSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    location_id: values.location_id,
    from_period_start: values.from_period_start,
    until_date: values.until_date,
    employee_ids: values.employee_ids,
    weekdays: values.weekdays,
    value: toScheduleCellValue(values.value),
    dry_run: values.dry_run,
  }) satisfies ContractSchema<"RequestScheduleBulkFill">;

// ----- Copy previous, submit, return, revision, correction -----
export const RequestScheduleRosterCopyPreviousSchema = z.object({ row_version: ScheduleRowVersionSchema }).strict();
export const toRequestScheduleRosterCopyPrevious = (values: z.output<typeof RequestScheduleRosterCopyPreviousSchema>) =>
  ({ row_version: values.row_version }) satisfies ContractSchema<"RequestScheduleRosterCopyPrevious">;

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
