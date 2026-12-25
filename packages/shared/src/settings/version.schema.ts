import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import {
  SettingsDateSchema,
  SettingsGuidSchema,
  SettingsIdempotencyKeySchema,
  SettingsReasonSchema,
} from "./common.schema.js";

const SCOPE_LEVELS = ["global", "company", "location", "division", "position", "employee_type", "leave_type", "employee"] as const;

// Form of the version page (create and correct). The browser checks the type and the required fields only;
// the server checks the value against the JSON Schema of the entry (BR3, docs/modules/settings/ui.md → Forms).
// Export the base for a form that adds fields: Zod 4 forbids `.extend()` on a refined schema (L397).
export const RequestSettingsVersionBaseSchema = z
  .object({
    scope_level: z.enum(SCOPE_LEVELS, { message: "Level cakupan tidak valid" }),
    scope_id: SettingsGuidSchema.nullable(),
    value: z.unknown().refine((value) => value !== undefined, "Nilai wajib diisi"),
    effective_from: SettingsDateSchema,
    reason: SettingsReasonSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();

export const RequestSettingsVersionSchema = RequestSettingsVersionBaseSchema.superRefine((form, ctx) => {
  if (form.scope_level === "employee") {
    ctx.addIssue({ code: "custom", path: ["scope_level"], message: "Level Karyawan belum tersedia" });
    return;
  }
  if (form.scope_level === "global" && form.scope_id !== null) {
    ctx.addIssue({ code: "custom", path: ["scope_id"], message: "Level Global tidak memakai target" });
  }
  if (form.scope_level !== "global" && form.scope_id === null) {
    ctx.addIssue({ code: "custom", path: ["scope_id"], message: "Pilih target" });
  }
});
export type RequestSettingsVersionFormValues = z.input<typeof RequestSettingsVersionSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestSettingsVersion = (values: z.output<typeof RequestSettingsVersionSchema>) =>
  ({
    scope_level: values.scope_level,
    scope_id: values.scope_id,
    value: values.value,
    effective_from: values.effective_from,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsVersion">;

// Form of the dialog "Batalkan versi".
export const RequestSettingsVersionCancelSchema = z
  .object({
    reason: SettingsReasonSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsVersionCancelFormValues = z.input<typeof RequestSettingsVersionCancelSchema>;

export const toRequestSettingsVersionCancel = (values: z.output<typeof RequestSettingsVersionCancelSchema>) =>
  ({ reason: values.reason, idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestSettingsVersionCancel">;
