import { z } from "zod";
import { CHANGED_FIELD_MESSAGE, hasChangedField } from "../employee/common.schema.js";
import { ContractCategories } from "../enums.js";
import type { ContractSchema } from "../lib/contract.js";

const NameSchema = z
  .string({ message: "Nama harus berupa teks" })
  .min(1, "Nama wajib diisi")
  .max(100, "Nama maksimal 100 karakter");
const CategorySchema = z.enum(ContractCategories, { message: "Kategori tidak valid" });
const DefaultMonthsSchema = z
  .number({ message: "Lama bulan harus berupa angka" })
  .int("Lama bulan harus bilangan bulat")
  .min(1, "Lama bulan minimal 1")
  .max(1200, "Lama bulan maksimal 1200");

export const RequestContractTypeCreateSchema = z
  .object({
    name: NameSchema,
    category: CategorySchema,
    default_months: DefaultMonthsSchema.optional(),
  })
  .strict();
export type RequestContractTypeCreateFormValues = z.input<typeof RequestContractTypeCreateSchema>;

export const toRequestContractTypeCreate = (values: z.output<typeof RequestContractTypeCreateSchema>) =>
  ({
    name: values.name,
    category: values.category,
    default_months: values.default_months ?? null,
  }) satisfies ContractSchema<"RequestContractTypeCreate">;

// A PATCH body has at least one field. Zod 4 forbids `.extend()` on a refined schema, so the base stays exported (FF02).
export const RequestContractTypeUpdateBaseSchema = z
  .object({
    name: NameSchema.optional(),
    category: CategorySchema.optional(),
    default_months: DefaultMonthsSchema.nullable().optional(),
    active: z.boolean({ message: "Status harus berupa ya atau tidak" }).optional(),
  })
  .strict();
export const RequestContractTypeUpdateSchema = RequestContractTypeUpdateBaseSchema.refine(hasChangedField, CHANGED_FIELD_MESSAGE);
export type RequestContractTypeUpdateFormValues = z.input<typeof RequestContractTypeUpdateSchema>;

export const toRequestContractTypeUpdate = (values: z.output<typeof RequestContractTypeUpdateSchema>) =>
  ({
    name: values.name,
    category: values.category,
    default_months: values.default_months,
    active: values.active,
  }) satisfies ContractSchema<"RequestContractTypeUpdate">;
