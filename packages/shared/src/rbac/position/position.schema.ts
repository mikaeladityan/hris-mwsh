import { z } from "zod";
import { zDate, zQueryBool } from "../../lib/boundary.js";
import { RbacEntityNameSchema } from "../name.schema.js";

export const RequestPositionSchema = z.object({
  name: RbacEntityNameSchema,
  is_cross_division: z.boolean({ message: "Lintas divisi harus berupa boolean" }).optional(),
});
export type RequestPositionDTO = z.input<typeof RequestPositionSchema>;

export const RequestPositionOrderSchema = z.object({
  ids: z
    .array(z.string().guid("ID posisi tidak valid"), { message: "Urutan posisi wajib diisi" })
    .min(1, "Urutan posisi wajib diisi")
    .refine((ids) => new Set(ids).size === ids.length, { message: "ID posisi tidak boleh ganda" }),
});
export type RequestPositionOrderDTO = z.input<typeof RequestPositionOrderSchema>;

export const ResponsePositionSchema = z.object({
  id: z.string().guid(),
  name: z.string(),
  slug: z.string(),
  rank: z.number().int().nullable(),
  is_cross_division: z.boolean(),
  is_system: z.boolean(),
  role_count: z.number().int().nonnegative(),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponsePositionDTO = z.infer<typeof ResponsePositionSchema>;

export const QueryPositionSchema = z.object({
  include_system: zQueryBool.optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
});
export type QueryPositionDTO = z.infer<typeof QueryPositionSchema>;

export const ParamPositionSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID posisi tidak valid"),
});
export type ParamPositionDTO = z.infer<typeof ParamPositionSchema>;
