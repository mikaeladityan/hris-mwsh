import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import { SettingsGuidSchema, SettingsIdempotencyKeySchema } from "./common.schema.js";

// Form of the dialog "Akses Perusahaan" (module `rbac`, ADR 0035). PUT replaces the whole list; an empty
// list is valid and leaves the account with no company-bound data.
export const RequestRbacAccountCompaniesSchema = z
  .object({
    company_ids: z
      .array(SettingsGuidSchema, { message: "Perusahaan harus berupa daftar" })
      .max(100, "Maksimal 100 perusahaan")
      .refine((ids) => new Set(ids).size === ids.length, "Perusahaan tidak boleh duplikat"),
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestRbacAccountCompaniesFormValues = z.input<typeof RequestRbacAccountCompaniesSchema>;

export const toRequestRbacAccountCompanies = (values: z.output<typeof RequestRbacAccountCompaniesSchema>) =>
  ({
    company_ids: values.company_ids,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestRbacAccountCompanies">;
