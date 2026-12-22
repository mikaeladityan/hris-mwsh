import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import { SettingsDateSchema, SettingsIdempotencyKeySchema, SettingsReasonSchema } from "./common.schema.js";

// Form of the template version panel. The browser does not check placeholders: the server refuses an
// unknown one with 422 on `body` (BR24).
export const RequestSettingsTemplateVersionSchema = z
  .object({
    title: z.string({ message: "Judul harus berupa teks" }).min(1, "Judul wajib diisi").max(200, "Judul maksimal 200 karakter"),
    body: z.string({ message: "Isi harus berupa teks" }).min(1, "Isi wajib diisi").max(2000, "Isi maksimal 2000 karakter"),
    effective_from: SettingsDateSchema,
    reason: SettingsReasonSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsTemplateVersionFormValues = z.input<typeof RequestSettingsTemplateVersionSchema>;

export const toRequestSettingsTemplateVersion = (values: z.output<typeof RequestSettingsTemplateVersionSchema>) =>
  ({
    title: values.title,
    body: values.body,
    effective_from: values.effective_from,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsTemplateVersion">;
