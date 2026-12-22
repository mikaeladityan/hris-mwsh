import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import { ScheduleDateSchema, ScheduleGuidSchema, ScheduleIdempotencyKeySchema, ScheduleReasonSchema } from "./common.schema.js";

// The assignment forms (BR3). An assignment period is `[from, to)`: `valid_until` is the first day that the row no
// longer applies. The target id is empty for the level COMPANY and required for every other level.
export const ScheduleTargetLevels = [
  "COMPANY",
  "LOCATION",
  "DIVISION",
  "POSITION",
  "EMPLOYEE_TYPE",
  "EMPLOYEE",
] as const satisfies readonly ContractSchema<"ScheduleTargetLevel">[];

const OptionalDateSchema = z.union([z.literal(""), ScheduleDateSchema]);

export const RequestScheduleAssignmentCreateBaseSchema = z
  .object({
    pattern_id: ScheduleGuidSchema,
    target_level: z.enum(ScheduleTargetLevels, { message: "Level target tidak valid" }),
    target_id: z.union([z.literal(""), ScheduleGuidSchema]).optional(),
    valid_from: ScheduleDateSchema,
    valid_until: OptionalDateSchema.optional(),
    idempotency_key: ScheduleIdempotencyKeySchema,
  })
  .strict();
export const RequestScheduleAssignmentCreateSchema = RequestScheduleAssignmentCreateBaseSchema.superRefine((value, ctx) => {
  const hasTarget = (value.target_id ?? "") !== "";
  if (value.target_level === "COMPANY" && hasTarget) {
    ctx.addIssue({ code: "custom", path: ["target_id"], message: "Level perusahaan tidak punya target" });
  }
  if (value.target_level !== "COMPANY" && !hasTarget) {
    ctx.addIssue({ code: "custom", path: ["target_id"], message: "Target wajib dipilih" });
  }
  if (value.valid_until && value.valid_until <= value.valid_from) {
    ctx.addIssue({ code: "custom", path: ["valid_until"], message: "Tanggal akhir harus setelah tanggal mulai" });
  }
});
export type RequestScheduleAssignmentCreateFormValues = z.input<typeof RequestScheduleAssignmentCreateSchema>;

export const toRequestScheduleAssignmentCreate = (values: z.output<typeof RequestScheduleAssignmentCreateSchema>) =>
  ({
    pattern_id: values.pattern_id,
    target_level: values.target_level,
    target_id: values.target_id ? values.target_id : null,
    valid_from: values.valid_from,
    valid_until: values.valid_until ? values.valid_until : null,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestScheduleAssignmentCreate">;

export const RequestScheduleAssignmentEndSchema = z.object({ valid_until: ScheduleDateSchema }).strict();
export type RequestScheduleAssignmentEndFormValues = z.input<typeof RequestScheduleAssignmentEndSchema>;
export const toRequestScheduleAssignmentEnd = (values: z.output<typeof RequestScheduleAssignmentEndSchema>) =>
  ({ valid_until: values.valid_until }) satisfies ContractSchema<"RequestScheduleAssignmentEnd">;

export const RequestScheduleAssignmentCancelSchema = z.object({ reason: ScheduleReasonSchema }).strict();
export type RequestScheduleAssignmentCancelFormValues = z.input<typeof RequestScheduleAssignmentCancelSchema>;
export const toRequestScheduleAssignmentCancel = (values: z.output<typeof RequestScheduleAssignmentCancelSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestScheduleAssignmentCancel">;
