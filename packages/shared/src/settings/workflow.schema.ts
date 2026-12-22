import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import {
  SettingsDateSchema,
  SettingsGuidSchema,
  SettingsIdempotencyKeySchema,
  SettingsReasonSchema,
} from "./common.schema.js";

const PermissionKeySchema = (label: string) =>
  z.string({ message: `${label} harus berupa teks` }).min(1, `${label} wajib dipilih`).max(100, `${label} maksimal 100 karakter`);

// One row of the steps table. The order of the rows is the step order (from 1).
export const RequestSettingsWorkflowStepSchema = z
  .object({
    approver_permission: PermissionKeySchema("Penyetuju"),
    condition: z.string({ message: "Kondisi harus berupa teks" }).max(100, "Kondisi maksimal 100 karakter").nullable(),
    time_limit_hours: z
      .number({ message: "Batas waktu harus berupa angka" })
      .int("Batas waktu harus bilangan bulat")
      .min(1, "Batas waktu minimal 1 jam")
      .max(720, "Batas waktu maksimal 720 jam"),
    escalation_permission: PermissionKeySchema("Eskalasi"),
  })
  .strict();
export type RequestSettingsWorkflowStepFormValues = z.input<typeof RequestSettingsWorkflowStepSchema>;

// Form of the workflow version page. `company_id` null means all companies (it needs `company:access:all`).
// The form has no object-level rule, so the base and the schema are the same object; the base name stays for
// a form that adds fields (L397).
export const RequestSettingsWorkflowVersionBaseSchema = z
  .object({
    company_id: SettingsGuidSchema.nullable(),
    effective_from: SettingsDateSchema,
    reason: SettingsReasonSchema,
    steps: z
      .array(RequestSettingsWorkflowStepSchema, { message: "Langkah harus berupa daftar" })
      .min(1, "Minimal satu langkah")
      .max(10, "Maksimal 10 langkah"),
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export const RequestSettingsWorkflowVersionSchema = RequestSettingsWorkflowVersionBaseSchema;
export type RequestSettingsWorkflowVersionFormValues = z.input<typeof RequestSettingsWorkflowVersionSchema>;

export const toRequestSettingsWorkflowVersion = (values: z.output<typeof RequestSettingsWorkflowVersionSchema>) =>
  ({
    company_id: values.company_id,
    effective_from: values.effective_from,
    reason: values.reason,
    steps: values.steps.map((step) => ({
      approver_permission: step.approver_permission,
      condition: step.condition,
      time_limit_hours: step.time_limit_hours,
      escalation_permission: step.escalation_permission,
    })),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsWorkflowVersion">;
