import { z } from "zod";
import {
  CHANGED_FIELD_MESSAGE,
  EmployeeDateSchema,
  EmployeeGuidSchema,
  hasChangedField,
} from "../employee/common.schema.js";
import { zQueryBool, zQueryNumber, withListWindow, zListTake } from "../lib/boundary.js";
import type { ContractQuery, ContractSchema } from "../lib/contract.js";

// Form and URL-filter schemas of the calendar list and the calendar detail (docs/modules/calendar/api.md endpoints
// 1 to 5). The bounds copy packages/contract/openapi/components/calendar.yaml. Messages are Indonesian (FU08).
// Zod 4 forbids `.extend()` on a refined schema, so each refined schema keeps its unrefined base exported (FF02).

export const CalendarNameSchema = z
  .string({ message: "Nama harus berupa teks" })
  .trim()
  .min(1, "Nama wajib diisi")
  .max(100, "Nama maksimal 100 karakter");

export const RequestCalendarCreateSchema = z
  .object({
    company_id: EmployeeGuidSchema,
    name: CalendarNameSchema,
    is_default: z.boolean({ message: "Pilihan tidak valid" }),
    follows_source: z.boolean({ message: "Pilihan tidak valid" }),
  })
  .strict();
export type RequestCalendarCreateFormValues = z.input<typeof RequestCalendarCreateSchema>;

export const toRequestCalendarCreate = (values: z.output<typeof RequestCalendarCreateSchema>) =>
  ({
    company_id: values.company_id,
    name: values.name,
    is_default: values.is_default,
    follows_source: values.follows_source,
  }) satisfies ContractSchema<"RequestCalendarCreate">;

// An update body needs at least one field (`minProperties: 1`). `company_id` cannot change, so it is no field.
export const RequestCalendarUpdateBaseSchema = z
  .object({
    name: CalendarNameSchema.optional(),
    is_default: z.boolean({ message: "Pilihan tidak valid" }).optional(),
    follows_source: z.boolean({ message: "Pilihan tidak valid" }).optional(),
    active: z.boolean({ message: "Pilihan tidak valid" }).optional(),
  })
  .strict();
export const RequestCalendarUpdateSchema = RequestCalendarUpdateBaseSchema.refine(hasChangedField, {
  message: CHANGED_FIELD_MESSAGE,
});
export type RequestCalendarUpdateFormValues = z.input<typeof RequestCalendarUpdateSchema>;

export const toRequestCalendarUpdate = (values: z.output<typeof RequestCalendarUpdateSchema>) =>
  ({
    ...(values.name !== undefined ? { name: values.name } : {}),
    ...(values.is_default !== undefined ? { is_default: values.is_default } : {}),
    ...(values.follows_source !== undefined ? { follows_source: values.follows_source } : {}),
    ...(values.active !== undefined ? { active: values.active } : {}),
  }) satisfies ContractSchema<"RequestCalendarUpdate">;

// URL filter state of the calendar list.
export const QueryCalendarFieldsSchema = z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).trim().max(100, "Pencarian maksimal 100 karakter").optional(),
  company_id: EmployeeGuidSchema.optional(),
  active: zQueryBool.optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zListTake.optional(),
});
export const QueryCalendarSchema = withListWindow(QueryCalendarFieldsSchema);
export type QueryCalendarDTO = z.infer<typeof QueryCalendarSchema>;

export const toCalendarQuery = (filters: QueryCalendarDTO) =>
  ({
    search: filters.search || undefined,
    company_id: filters.company_id,
    active: filters.active,
    page: filters.page,
    take: filters.take,
  }) satisfies ContractQuery<"/api/app/calendar/calendars", "get">;

const MAX_ENTRY_RANGE_DAYS = 366;
const DAY_MS = 86_400_000;

/** The number of days of `[from, to]`, both ends included. */
const rangeDays = (from: string, to: string): number => (Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / DAY_MS + 1;

// URL filter state of the entry range of one calendar: `from` and `to` are required, at most 366 days (BR: endpoint 5).
export const QueryCalendarEntryBaseSchema = z
  .object({
    from: EmployeeDateSchema,
    to: EmployeeDateSchema,
    include_cancelled: zQueryBool.default(false),
  })
  .strict();
export const QueryCalendarEntrySchema = QueryCalendarEntryBaseSchema.superRefine((value, ctx) => {
  const days = rangeDays(value.from, value.to);
  if (days < 1) ctx.addIssue({ code: "custom", path: ["to"], message: "Tanggal akhir tidak boleh sebelum tanggal mulai" });
  else if (days > MAX_ENTRY_RANGE_DAYS) ctx.addIssue({ code: "custom", path: ["to"], message: "Rentang maksimal 366 hari" });
});
export type QueryCalendarEntryDTO = z.infer<typeof QueryCalendarEntrySchema>;

export const toCalendarEntryQuery = (filters: QueryCalendarEntryDTO) =>
  ({
    from: filters.from,
    to: filters.to,
    include_cancelled: filters.include_cancelled,
  }) satisfies ContractQuery<"/api/app/calendar/calendars/{id}/entries", "get">;
