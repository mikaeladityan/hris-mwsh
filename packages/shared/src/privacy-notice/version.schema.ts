import { z } from "zod";
import { CHANGED_FIELD_MESSAGE, EmployeeGuidSchema, hasChangedField } from "../employee/common.schema.js";
import { PrivacyNoticeScopes, PrivacyNoticeStatuses } from "../enums.js";
import { withListWindow, zListTake, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery, ContractSchema } from "../lib/contract.js";

// Form and URL-filter schemas of the privacy notice version (docs/modules/privacy-notice/api.md endpoints 1, 2, and 4).
// The bounds copy packages/contract/openapi/components/privacy-notice.yaml. Messages are Indonesian (FU08).
// Zod 4 forbids `.extend()` on a refined schema, so each refined schema keeps its unrefined base exported (FF02).

export const PrivacyNoticeTitleSchema = z
  .string({ message: "Judul harus berupa teks" })
  .trim()
  .min(1, "Judul wajib diisi")
  .max(200, "Judul maksimal 200 karakter");

/** Plain text, 1 to 20,000 characters, no NUL byte (BR20). */
export const PrivacyNoticeBodySchema = z
  .string({ message: "Isi harus berupa teks" })
  .min(1, "Isi wajib diisi")
  .max(20_000, "Isi maksimal 20.000 karakter")
  .refine((text) => !text.includes("\u0000"), "Isi tidak boleh memuat karakter NUL")
  .refine((text) => text.trim().length > 0, "Isi wajib diisi");

const CompanyIdsSchema = z.array(EmployeeGuidSchema).min(1, "Pilih minimal 1 perusahaan").max(100, "Maksimal 100 perusahaan");
const EmployeeTypeIdsSchema = z.array(EmployeeGuidSchema).max(50, "Maksimal 50 tipe karyawan");
const CategoryIdsSchema = z.array(EmployeeGuidSchema).max(20, "Maksimal 20 kategori");

export const RequestPrivacyNoticeVersionCreateSchema = z
  .object({
    title: PrivacyNoticeTitleSchema,
    body: PrivacyNoticeBodySchema,
    company_ids: CompanyIdsSchema,
    employee_type_ids: EmployeeTypeIdsSchema,
    category_ids: CategoryIdsSchema,
  })
  .strict();
export type RequestPrivacyNoticeVersionCreateFormValues = z.input<typeof RequestPrivacyNoticeVersionCreateSchema>;

export const toRequestPrivacyNoticeVersionCreate = (values: z.output<typeof RequestPrivacyNoticeVersionCreateSchema>) =>
  ({
    title: values.title,
    body: values.body,
    company_ids: values.company_ids,
    employee_type_ids: values.employee_type_ids,
    category_ids: values.category_ids,
  }) satisfies ContractSchema<"RequestPrivacyNoticeVersionCreate">;

// An update body needs at least one field (`minProperties: 1`).
export const RequestPrivacyNoticeVersionUpdateBaseSchema = z
  .object({
    title: PrivacyNoticeTitleSchema.optional(),
    body: PrivacyNoticeBodySchema.optional(),
    company_ids: CompanyIdsSchema.optional(),
    employee_type_ids: EmployeeTypeIdsSchema.optional(),
    category_ids: CategoryIdsSchema.optional(),
  })
  .strict();
export const RequestPrivacyNoticeVersionUpdateSchema = RequestPrivacyNoticeVersionUpdateBaseSchema.refine(hasChangedField, {
  message: CHANGED_FIELD_MESSAGE,
});
export type RequestPrivacyNoticeVersionUpdateFormValues = z.input<typeof RequestPrivacyNoticeVersionUpdateSchema>;

export const toRequestPrivacyNoticeVersionUpdate = (values: z.output<typeof RequestPrivacyNoticeVersionUpdateSchema>) =>
  ({
    ...(values.title !== undefined ? { title: values.title } : {}),
    ...(values.body !== undefined ? { body: values.body } : {}),
    ...(values.company_ids !== undefined ? { company_ids: values.company_ids } : {}),
    ...(values.employee_type_ids !== undefined ? { employee_type_ids: values.employee_type_ids } : {}),
    ...(values.category_ids !== undefined ? { category_ids: values.category_ids } : {}),
  }) satisfies ContractSchema<"RequestPrivacyNoticeVersionUpdate">;

// URL filter state of the version list.
export const QueryPrivacyNoticeVersionFieldsSchema = z.object({
  scope: z.enum(PrivacyNoticeScopes, { message: "Tab tidak valid" }).optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).trim().max(200, "Pencarian maksimal 200 karakter").optional(),
  status: z.enum(PrivacyNoticeStatuses, { message: "Status tidak valid" }).optional(),
  company_id: EmployeeGuidSchema.optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zListTake.optional(),
});
export const QueryPrivacyNoticeVersionSchema = withListWindow(QueryPrivacyNoticeVersionFieldsSchema);
export type QueryPrivacyNoticeVersionDTO = z.infer<typeof QueryPrivacyNoticeVersionSchema>;

export const toPrivacyNoticeVersionQuery = (filters: QueryPrivacyNoticeVersionDTO) =>
  ({
    scope: filters.scope,
    search: filters.search || undefined,
    status: filters.status,
    company_id: filters.company_id,
    page: filters.page,
    take: filters.take,
  }) satisfies ContractQuery<"/api/app/privacy-notice/versions", "get">;
