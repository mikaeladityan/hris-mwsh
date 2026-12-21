import { z } from "zod";
import { zDate, zQueryNumber, withListWindow } from "../../lib/boundary.js";
import { zPaginated } from "../../lib/paginated.js";
import { RbacEntityNameSchema } from "../name.schema.js";

const DivisionIdSchema = z.string({ message: "ID divisi harus berupa teks" }).guid("ID divisi tidak valid");

export const RequestDivisionSchema = z.object({
  name: RbacEntityNameSchema,
  parent_id: DivisionIdSchema.nullable().optional(),
});
export type RequestDivisionDTO = z.input<typeof RequestDivisionSchema>;

export const ResponseDivisionSchema = z.object({
  id: z.string().guid(),
  name: z.string(),
  slug: z.string(),
  parent_id: z.string().guid().nullable(),
  created_at: zDate,
  updated_at: zDate,
  deleted_at: zDate.nullable(),
});
export type ResponseDivisionDTO = z.infer<typeof ResponseDivisionSchema>;

export const ParamDivisionSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID divisi tidak valid"),
});
export type ParamDivisionDTO = z.infer<typeof ParamDivisionSchema>;

// active = visible Divisions (default); hidden and all need system:division:manage (#114).
export const DIVISION_VISIBILITIES = ["active", "hidden", "all"] as const;
export const DivisionVisibilitySchema = z.enum(DIVISION_VISIBILITIES, { message: "Filter visibilitas tidak valid" });
export type DivisionVisibilityDTO = z.infer<typeof DivisionVisibilitySchema>;

// Unrefined fields: derive `.pick`, `.omit`, or `.partial` from this object (ADR 0013).
export const QueryDivisionFieldsSchema = z.object({
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().min(1).max(500)).default(20).optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
  parent_id: DivisionIdSchema.optional(),
  visibility: DivisionVisibilitySchema.default("active").optional(),
});
export type QueryDivisionFieldsDTO = z.infer<typeof QueryDivisionFieldsSchema>;
export const QueryDivisionSchema = withListWindow(QueryDivisionFieldsSchema);
export type QueryDivisionDTO = z.infer<typeof QueryDivisionSchema>;

export const ChangeVisibilityQuerySchema = z.object({
  action: z.enum(["hide", "show"], { message: "Aksi tidak valid" }),
});
export type ChangeVisibilityQueryDTO = z.infer<typeof ChangeVisibilityQuerySchema>;

export const ResponseDivisionListSchema = zPaginated(ResponseDivisionSchema, QueryDivisionFieldsSchema.partial());
export type ResponseDivisionListDTO = z.infer<typeof ResponseDivisionListSchema>;

export const ResponseDivisionTreeRoleSchema = z.object({
  id: z.string(),
  slug: z.string(),
  name: z.string(),
  position: z.object({
    id: z.string(),
    name: z.string(),
    slug: z.string(),
    rank: z.number().int().nullable(),
    is_system: z.boolean(),
    is_cross_division: z.boolean(),
  }),
  account_count: z.number().int().nonnegative(),
});
export type ResponseDivisionTreeRoleDTO = z.infer<typeof ResponseDivisionTreeRoleSchema>;

export type ResponseDivisionTreeNodeDTO = {
  id: string;
  name: string;
  slug: string;
  parent_id: string | null;
  roles: ResponseDivisionTreeRoleDTO[];
  children: ResponseDivisionTreeNodeDTO[];
};

export const ResponseDivisionTreeNodeSchema: z.ZodType<ResponseDivisionTreeNodeDTO> = z.lazy(() =>
  z.object({
    id: z.string(),
    name: z.string(),
    slug: z.string(),
    parent_id: z.string().nullable(),
    roles: z.array(ResponseDivisionTreeRoleSchema),
    children: z.array(ResponseDivisionTreeNodeSchema),
  }),
);
