import { z } from "zod";
import { zDate, zQueryNumber, withListWindow } from "../lib/boundary.js";
import { zPaginated } from "../lib/paginated.js";
import { LogActivities } from "../enums.js";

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

export const ResponseActivityLogSchema = z.object({
  id: z.number().int(),
  email: z.string(),
  activity: z.enum(LogActivities),
  description: z.string(),
  created_at: zDate,
});
export type ResponseActivityLogDTO = z.infer<typeof ResponseActivityLogSchema>;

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

export const ParamActivityLogSchema = z.object({ jobId: z.string().min(1, "jobId wajib") });
export type ParamActivityLogDTO = z.infer<typeof ParamActivityLogSchema>;

export const ResponseActivityLogListSchema = zPaginated(ResponseActivityLogSchema, QueryActivityLogSchema).extend({
  // BR9: true when more than MAX_LIST_WINDOW rows match. Optional keeps the change additive (H06).
  total_capped: z.boolean().optional(),
});
export type ResponseActivityLogListDTO = z.infer<typeof ResponseActivityLogListSchema>;
