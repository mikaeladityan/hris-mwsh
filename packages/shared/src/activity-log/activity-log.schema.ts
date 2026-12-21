import { z } from "zod";
import { zDate, zQueryNumber, withListWindow } from "../lib/boundary.js";
import type { ContractQuery, ContractSchema } from "../lib/contract.ts";
import { LogActivities } from "../enums.js";

// URL filter state of the activity log list (form-class: the user edits it, the route parses it).
export const QueryActivityLogSchema = withListWindow(z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).trim().max(100, "Pencarian maksimal 100 karakter").optional(),
  email: z.string({ message: "Email harus berupa teks" }).trim().max(100, "Email maksimal 100 karakter").optional(),
  activity: z.enum(LogActivities).optional(),
  date_from: zDate.optional(),
  date_to: zDate.optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().min(1).max(500)).default(20).optional(),
}));
export type QueryActivityLogDTO = z.infer<typeof QueryActivityLogSchema>;

/** Filter state → the generated query. A server function carries JSON, so dates leave as ISO strings; empty text is omitted. */
export const toActivityLogQuery = (filters: QueryActivityLogDTO) =>
  ({
    ...(filters.search ? { search: filters.search } : {}),
    ...(filters.email ? { email: filters.email } : {}),
    ...(filters.activity ? { activity: filters.activity } : {}),
    ...(filters.date_from ? { date_from: filters.date_from.toISOString() } : {}),
    ...(filters.date_to ? { date_to: filters.date_to.toISOString() } : {}),
    ...(filters.page !== undefined ? { page: filters.page } : {}),
    ...(filters.take !== undefined ? { take: filters.take } : {}),
  }) satisfies ContractQuery<"/api/app/activity-logs", "get">;

// Form of the cleanup dialog: "older than N days".
export const RequestActivityLogSchema = z.object({
  mode: z.literal("olderThan"),
  // 36500 days is about 100 years: a larger value overflows the cutoff Date and the job fails after the 202.
  days: z
    .number({ message: "days harus berupa angka" })
    .int("days harus bilangan bulat")
    .min(365, "days minimal 365")
    .max(36500, "days maksimal 36500"),
});
export type RequestActivityLogDTO = z.input<typeof RequestActivityLogSchema>;

/** Form value → the generated request. */
export const toActivityLogCleanRequest = (values: z.output<typeof RequestActivityLogSchema>) =>
  ({ mode: values.mode, days: values.days }) satisfies ContractSchema<"RequestActivityLogClean">;
