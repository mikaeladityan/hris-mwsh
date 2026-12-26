import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import {
  PermohonanDateSchema,
  PermohonanDayPartSchema,
  PermohonanIdempotencyKeySchema,
  PermohonanNoteSchema,
  PermohonanReasonSchema,
  PermohonanStepOrderSchema,
} from "./common.schema.js";

// Forms of the own cancel, the cancellation request, and the decision of an approver
// (docs/modules/permohonan/api.md → POST /me/requests/{id}/cancel, /cancellations, /requests/{id}/decisions).
// No schema here has a cross-field refinement, so each one is its own base.

export const RequestPermohonanCancelSchema = z.object({ idempotency_key: PermohonanIdempotencyKeySchema }).strict();
export type RequestPermohonanCancelFormValues = z.input<typeof RequestPermohonanCancelSchema>;
export const toRequestPermohonanCancel = (values: z.output<typeof RequestPermohonanCancelSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestPermohonanCancel">;

export const PermohonanCancellationDaySchema = z.object({ work_date: PermohonanDateSchema, day_part: PermohonanDayPartSchema }).strict();

export const RequestPermohonanCancellationSchema = z
  .object({
    idempotency_key: PermohonanIdempotencyKeySchema,
    days: z
      .array(PermohonanCancellationDaySchema, { message: "Pilih tanggal yang dibatalkan" })
      .min(1, "Pilih minimal satu tanggal")
      .max(732, "Maksimal 732 tanggal"),
    reason: PermohonanReasonSchema.optional(),
  })
  .strict();
export type RequestPermohonanCancellationFormValues = z.input<typeof RequestPermohonanCancellationSchema>;
export const toRequestPermohonanCancellation = (values: z.output<typeof RequestPermohonanCancellationSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    days: values.days.map((day) => ({ work_date: day.work_date, day_part: day.day_part })),
    ...(values.reason === undefined ? {} : { reason: values.reason }),
  }) satisfies ContractSchema<"RequestPermohonanCancellation">;

export const RequestPermohonanDecisionSchema = z
  .object({
    decision: z.enum(["APPROVE", "REJECT"], { message: "Keputusan tidak valid" }),
    step_order: PermohonanStepOrderSchema,
    note: PermohonanNoteSchema.optional(),
    idempotency_key: PermohonanIdempotencyKeySchema,
  })
  .strict();
export type RequestPermohonanDecisionFormValues = z.input<typeof RequestPermohonanDecisionSchema>;
export const toRequestPermohonanDecision = (values: z.output<typeof RequestPermohonanDecisionSchema>) =>
  ({
    decision: values.decision,
    step_order: values.step_order,
    ...(values.note === undefined ? {} : { note: values.note }),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestPermohonanDecision">;
