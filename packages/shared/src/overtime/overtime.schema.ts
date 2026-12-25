import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import { toUtcInstant } from "../lib/instant.js";
import { codePointLength } from "../lib/text.js";
import {
  OVERTIME_REFUSE_NOTE_MIN,
  OvertimeCompensationSchema,
  OvertimeGuidSchema,
  OvertimeIdempotencyKeySchema,
  OvertimeInstantSchema,
  OvertimeMinutesSchema,
  OvertimeNoteSchema,
  OvertimeReasonSchema,
  OvertimeRowVersionSchema,
  isWindowOrdered,
} from "./common.schema.js";

// Forms of the Overtime module (docs/modules/overtime/api.md): the order panel with its live check line, the
// accept and decline of the employee, the cancel, the HR verification, and the holiday work decision. The checks
// that need data (day type, schedule overlap, sums, stale revision) stay in the API.
// `...FieldsSchema` is the unrefined base: `.pick`, `.omit`, `.extend`, and `.partial` throw on a refined schema (L397, FF02).

const WINDOW_MESSAGE = "Waktu selesai harus setelah waktu mulai";

export const RequestOvertimePreviewFieldsSchema = z
  .object({ employee_id: OvertimeGuidSchema, window_start: OvertimeInstantSchema, window_end: OvertimeInstantSchema })
  .strict();
export const RequestOvertimePreviewSchema = RequestOvertimePreviewFieldsSchema.refine((v) => isWindowOrdered(v.window_start, v.window_end), {
  path: ["window_end"],
  message: WINDOW_MESSAGE,
});
export type RequestOvertimePreviewFormValues = z.input<typeof RequestOvertimePreviewSchema>;
export const toRequestOvertimePreview = (values: z.output<typeof RequestOvertimePreviewSchema>) =>
  ({
    employee_id: values.employee_id,
    window_start: toUtcInstant(values.window_start),
    window_end: toUtcInstant(values.window_end),
  }) satisfies ContractSchema<"RequestOvertimePreview">;

/** The server derives `work_date`, the day type, and the minutes from the window, so the form sends no `work_date` (AB8). */
export const RequestOvertimeOrderCreateFieldsSchema = RequestOvertimePreviewFieldsSchema.extend({
  reason: OvertimeReasonSchema,
  compensation: OvertimeCompensationSchema,
  idempotency_key: OvertimeIdempotencyKeySchema,
});
export const RequestOvertimeOrderCreateSchema = RequestOvertimeOrderCreateFieldsSchema.refine((v) => isWindowOrdered(v.window_start, v.window_end), {
  path: ["window_end"],
  message: WINDOW_MESSAGE,
});
export type RequestOvertimeOrderCreateFormValues = z.input<typeof RequestOvertimeOrderCreateSchema>;
export const toRequestOvertimeOrderCreate = (values: z.output<typeof RequestOvertimeOrderCreateSchema>) =>
  ({
    employee_id: values.employee_id,
    window_start: toUtcInstant(values.window_start),
    window_end: toUtcInstant(values.window_end),
    reason: values.reason,
    compensation: values.compensation,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestOvertimeOrderCreate">;

export const RequestOvertimeAcceptSchema = z
  .object({ expected_version: OvertimeRowVersionSchema, idempotency_key: OvertimeIdempotencyKeySchema })
  .strict();
export const toRequestOvertimeAccept = (values: z.output<typeof RequestOvertimeAcceptSchema>) =>
  ({ expected_version: values.expected_version, idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestOvertimeAccept">;

export const RequestOvertimeDeclineSchema = z
  .object({ expected_version: OvertimeRowVersionSchema, note: OvertimeNoteSchema.optional(), idempotency_key: OvertimeIdempotencyKeySchema })
  .strict();
export const toRequestOvertimeDecline = (values: z.output<typeof RequestOvertimeDeclineSchema>) =>
  ({
    expected_version: values.expected_version,
    ...(values.note === undefined ? {} : { note: values.note }),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestOvertimeDecline">;

export const RequestOvertimeOrderCancelSchema = z
  .object({ expected_version: OvertimeRowVersionSchema, idempotency_key: OvertimeIdempotencyKeySchema })
  .strict();
export const toRequestOvertimeOrderCancel = (values: z.output<typeof RequestOvertimeOrderCancelSchema>) =>
  ({ expected_version: values.expected_version, idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestOvertimeOrderCancel">;

/**
 * `reason` is required for a correction: `expected_revision` above 0 (api.md). The first verification
 * (`expected_revision` 0) may omit it when the value equals the proposal; the form cannot know the proposal, so the
 * API checks that case (422).
 */
export const RequestOvertimeVerificationFieldsSchema = z
  .object({
    verified_minutes: OvertimeMinutesSchema,
    reason: OvertimeReasonSchema.optional(),
    expected_revision: z.number({ message: "Revisi harus berupa angka" }).int("Revisi harus bilangan bulat").min(0, "Revisi minimal 0"),
    idempotency_key: OvertimeIdempotencyKeySchema,
  })
  .strict();
export const RequestOvertimeVerificationSchema = RequestOvertimeVerificationFieldsSchema.refine(
  (v) => v.expected_revision === 0 || v.reason !== undefined,
  { path: ["reason"], message: "Alasan wajib diisi untuk koreksi" },
);
export type RequestOvertimeVerificationFormValues = z.input<typeof RequestOvertimeVerificationSchema>;
export const toRequestOvertimeVerification = (values: z.output<typeof RequestOvertimeVerificationSchema>) =>
  ({
    verified_minutes: values.verified_minutes,
    ...(values.reason === undefined ? {} : { reason: values.reason }),
    expected_revision: values.expected_revision,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestOvertimeVerification">;

export const RequestOvertimeHolidayDecisionFieldsSchema = z
  .object({
    decision: z.enum(["APPROVE", "REFUSE"], { message: "Keputusan tidak valid" }),
    expected_proposal_revision: z
      .number({ message: "Revisi usulan harus berupa angka" })
      .int("Revisi usulan harus bilangan bulat")
      .min(1, "Revisi usulan minimal 1"),
    note: OvertimeNoteSchema.optional(),
    idempotency_key: OvertimeIdempotencyKeySchema,
  })
  .strict();
/** `APPROVE` takes an optional note of 1 to 500 characters. `REFUSE` needs a note of 10 to 500 characters (api.md). */
export const RequestOvertimeHolidayDecisionSchema = RequestOvertimeHolidayDecisionFieldsSchema.superRefine((v, ctx) => {
  if (v.decision !== "REFUSE") return;
  if (v.note === undefined) ctx.addIssue({ code: "custom", path: ["note"], message: "Catatan wajib diisi saat menolak" });
  else if (codePointLength(v.note) < OVERTIME_REFUSE_NOTE_MIN) ctx.addIssue({ code: "custom", path: ["note"], message: "Catatan minimal 10 karakter" });
});
export type RequestOvertimeHolidayDecisionFormValues = z.input<typeof RequestOvertimeHolidayDecisionSchema>;
export const toRequestOvertimeHolidayDecision = (values: z.output<typeof RequestOvertimeHolidayDecisionSchema>) =>
  ({
    decision: values.decision,
    expected_proposal_revision: values.expected_proposal_revision,
    ...(values.note === undefined ? {} : { note: values.note }),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestOvertimeHolidayDecision">;
