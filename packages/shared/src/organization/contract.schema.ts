import { z } from "zod";
import {
  EmployeeDateSchema,
  EmployeeGuidSchema,
  EmployeeIdempotencyKeySchema,
  EmployeeReasonSchema,
  emptyToNull,
} from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

// A contract end date is its last day, included (BR17). It may equal the start date. Zod 4 forbids `.extend()` on a
// refined schema, so the base stays exported (FF02).
export const RequestContractCreateBaseSchema = z
  .object({
    contract_type_id: EmployeeGuidSchema,
    contract_number: z
      .string({ message: "Nomor kontrak harus berupa teks" })
      .min(1, "Nomor kontrak wajib diisi")
      .max(100, "Nomor kontrak maksimal 100 karakter"),
    start_date: EmployeeDateSchema,
    last_day: z.union([z.literal(""), EmployeeDateSchema]).optional(),
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export const RequestContractCreateSchema = RequestContractCreateBaseSchema.refine(
  (value) => !value.last_day || value.last_day >= value.start_date,
  { message: "Hari terakhir tidak boleh sebelum tanggal mulai", path: ["last_day"] },
);
export type RequestContractCreateFormValues = z.input<typeof RequestContractCreateSchema>;

export const toRequestContractCreate = (values: z.output<typeof RequestContractCreateSchema>) =>
  ({
    contract_type_id: values.contract_type_id,
    contract_number: values.contract_number,
    start_date: values.start_date,
    last_day: emptyToNull(values.last_day) ?? null,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestContractCreate">;

export const RequestContractCancelSchema = z.object({ reason: EmployeeReasonSchema }).strict();
export type RequestContractCancelFormValues = z.input<typeof RequestContractCancelSchema>;

export const toRequestContractCancel = (values: z.output<typeof RequestContractCancelSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestContractCancel">;
