import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import { SettingsIdempotencyKeySchema, SettingsNoteSchema } from "./common.schema.js";

// Form of the dialog "Setujui perubahan?" (BR16: the checker enters the password again).
export const RequestSettingsChangeApproveSchema = z
  .object({
    password: z.string({ message: "Password harus berupa teks" }).min(1, "Password wajib diisi").max(128, "Password maksimal 128 karakter"),
    note: SettingsNoteSchema.optional(),
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsChangeApproveFormValues = z.input<typeof RequestSettingsChangeApproveSchema>;

export const toRequestSettingsChangeApprove = (values: z.output<typeof RequestSettingsChangeApproveSchema>) =>
  ({
    password: values.password,
    note: values.note,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsChangeApprove">;

// Form of the dialog "Tolak perubahan?". The note is optional (D9).
export const RequestSettingsChangeRejectSchema = z
  .object({
    note: SettingsNoteSchema.optional(),
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsChangeRejectFormValues = z.input<typeof RequestSettingsChangeRejectSchema>;

export const toRequestSettingsChangeReject = (values: z.output<typeof RequestSettingsChangeRejectSchema>) =>
  ({ note: values.note, idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestSettingsChangeReject">;
