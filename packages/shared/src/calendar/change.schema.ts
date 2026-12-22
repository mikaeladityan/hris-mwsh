import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema, EmployeeIdempotencyKeySchema, EmployeeReasonSchema } from "../employee/common.schema.js";
import { CalendarChangeActions, CalendarChangeScopes, CalendarEffects } from "../enums.js";
import { withListWindow, zListTake, zQueryNumber } from "../lib/boundary.js";
import type { ContractQuery, ContractSchema } from "../lib/contract.js";

// Form and URL-filter schemas of the change request (docs/modules/calendar/api.md endpoints 8 and 9, BR28, BR38).
// The bounds copy packages/contract/openapi/components/calendar.yaml. Messages are Indonesian (FU08).
// Zod 4 forbids `.extend()` on a refined schema, so each refined schema keeps its unrefined base exported (FF02).

export const CalendarTimeSchema = z
  .string({ message: "Jam harus berupa teks" })
  .regex(/^([01][0-9]|2[0-3]):[0-5][0-9]$/, "Jam tidak valid (format HH:MM)");

/** A time field of a form may stay empty. The wire request leaves an empty value out. */
const OptionalTimeSchema = z.union([z.literal(""), CalendarTimeSchema]);

export const MAX_CHANGE_ITEMS = 100;

export const RequestCalendarChangeItemBaseSchema = z
  .object({
    action: z.enum(CalendarChangeActions, { message: "Aksi tidak valid" }),
    entry_id: EmployeeGuidSchema.optional(),
    entry_date: EmployeeDateSchema.optional(),
    effect: z.enum(CalendarEffects, { message: "Efek tidak valid" }).optional(),
    day_type_id: EmployeeGuidSchema.optional(),
    name: z
      .string({ message: "Nama harus berupa teks" })
      .trim()
      .min(1, "Nama wajib diisi")
      .max(100, "Nama maksimal 100 karakter")
      .optional(),
    work_from: OptionalTimeSchema.optional(),
    work_until: OptionalTimeSchema.optional(),
    employee_type_ids: z.array(EmployeeGuidSchema).max(50, "Maksimal 50 tipe karyawan").optional(),
  })
  .strict();

type ChangeItemValues = z.output<typeof RequestCalendarChangeItemBaseSchema>;

const filled = (value: string | undefined): value is string => value !== undefined && value !== "";

/** The fields that BR38 forbids for an action. A key that is present (even empty) counts as given. */
const FORBIDDEN_FIELDS: Record<(typeof CalendarChangeActions)[number], readonly (keyof ChangeItemValues)[]> = {
  ADD: ["entry_id"],
  CHANGE: ["entry_date"],
  MOVE: ["effect", "day_type_id", "name", "work_from", "work_until", "employee_type_ids"],
  REMOVE: ["entry_date", "effect", "day_type_id", "name", "work_from", "work_until", "employee_type_ids"],
};

const REQUIRED_FIELDS: Record<(typeof CalendarChangeActions)[number], readonly (keyof ChangeItemValues)[]> = {
  ADD: ["entry_date", "effect", "day_type_id", "name"],
  CHANGE: ["entry_id"],
  MOVE: ["entry_id", "entry_date"],
  REMOVE: ["entry_id"],
};

export const RequestCalendarChangeItemSchema = RequestCalendarChangeItemBaseSchema.superRefine((item, ctx) => {
  for (const field of FORBIDDEN_FIELDS[item.action]) {
    const value = item[field];
    if (value !== undefined && value !== "") {
      ctx.addIssue({ code: "custom", path: [field], message: "Kolom ini tidak berlaku untuk aksi ini" });
    }
  }
  for (const field of REQUIRED_FIELDS[item.action]) {
    if (item[field] === undefined || item[field] === "") {
      ctx.addIssue({ code: "custom", path: [field], message: "Kolom ini wajib diisi" });
    }
  }
  if (item.action === "CHANGE" && item.effect === undefined && item.day_type_id === undefined && item.name === undefined && item.employee_type_ids === undefined) {
    ctx.addIssue({ code: "custom", path: ["effect"], message: "Ubah minimal satu kolom" });
  }
  // BR28: HALF needs a start or an end time; OFF and WORK, and a CHANGE with no effect, have none.
  if (item.action === "ADD" || item.action === "CHANGE") {
    const hasTime = filled(item.work_from) || filled(item.work_until);
    if (item.effect === "HALF" && !hasTime) {
      ctx.addIssue({ code: "custom", path: ["work_from"], message: "Isi jam mulai atau jam selesai" });
    }
    if (item.effect !== "HALF" && hasTime) {
      ctx.addIssue({ code: "custom", path: ["work_from"], message: "Jam hanya untuk hari setengah kerja" });
    }
    if (filled(item.work_from) && filled(item.work_until) && item.work_from >= item.work_until) {
      ctx.addIssue({ code: "custom", path: ["work_until"], message: "Jam selesai harus setelah jam mulai" });
    }
  }
});
export type RequestCalendarChangeItemFormValues = z.input<typeof RequestCalendarChangeItemSchema>;

export const toRequestCalendarChangeItem = (item: z.output<typeof RequestCalendarChangeItemSchema>) =>
  ({
    action: item.action,
    ...(item.entry_id !== undefined ? { entry_id: item.entry_id } : {}),
    ...(item.entry_date !== undefined ? { entry_date: item.entry_date } : {}),
    ...(item.effect !== undefined ? { effect: item.effect } : {}),
    ...(item.day_type_id !== undefined ? { day_type_id: item.day_type_id } : {}),
    ...(item.name !== undefined ? { name: item.name } : {}),
    ...(filled(item.work_from) ? { work_from: item.work_from } : {}),
    ...(filled(item.work_until) ? { work_until: item.work_until } : {}),
    ...(item.employee_type_ids !== undefined ? { employee_type_ids: item.employee_type_ids } : {}),
  }) satisfies ContractSchema<"RequestCalendarChangeItem">;

export const RequestCalendarChangeCreateSchema = z
  .object({
    calendar_id: EmployeeGuidSchema,
    reason: EmployeeReasonSchema,
    idempotency_key: EmployeeIdempotencyKeySchema,
    items: z
      .array(RequestCalendarChangeItemSchema)
      .min(1, "Minimal 1 item perubahan")
      .max(MAX_CHANGE_ITEMS, "Maksimal 100 item perubahan"),
  })
  .strict();
export type RequestCalendarChangeCreateFormValues = z.input<typeof RequestCalendarChangeCreateSchema>;

export const toRequestCalendarChangeCreate = (values: z.output<typeof RequestCalendarChangeCreateSchema>) =>
  ({
    calendar_id: values.calendar_id,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
    items: values.items.map(toRequestCalendarChangeItem),
  }) satisfies ContractSchema<"RequestCalendarChangeCreate">;

// URL filter state of the request list. `scope` has no default: the first tab depends on the permissions of the account.
export const QueryCalendarChangeFieldsSchema = z.object({
  scope: z.enum(CalendarChangeScopes, { message: "Tab tidak valid" }).optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zListTake.optional(),
});
export const QueryCalendarChangeSchema = withListWindow(QueryCalendarChangeFieldsSchema);
export type QueryCalendarChangeDTO = z.infer<typeof QueryCalendarChangeSchema>;

export const toCalendarChangeQuery = (filters: QueryCalendarChangeDTO) =>
  ({
    scope: filters.scope,
    page: filters.page,
    take: filters.take,
  }) satisfies ContractQuery<"/api/app/calendar/changes", "get">;
