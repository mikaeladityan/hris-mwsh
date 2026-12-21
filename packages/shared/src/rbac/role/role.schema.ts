import { z } from "zod";
import { zDate, zQueryNumber, withListWindow } from "../../lib/boundary.js";
import { zPaginated } from "../../lib/paginated.js";
import { PERMISSION_KEY_MAX_LENGTH } from "../permissions.js";

const Guid = (message: string) => z.string({ message }).guid(message);

export const RequestRoleSchema = z.object({
  division_id: Guid("ID divisi tidak valid"),
  position_id: Guid("ID posisi tidak valid"),
});
export type RequestRoleDTO = z.input<typeof RequestRoleSchema>;

export const RequestRolePermissionSchema = z.object({
  permissions: z.array(z.string({ message: "Permission harus berupa teks" }).max(PERMISSION_KEY_MAX_LENGTH, `Permission maksimal ${PERMISSION_KEY_MAX_LENGTH} karakter`), {
    message: "Permissions wajib diisi",
  }),
});
export type RequestRolePermissionDTO = z.input<typeof RequestRolePermissionSchema>;

export const ResponseRoleSchema = z.object({
  id: z.string().guid(),
  slug: z.string(),
  name: z.string(),
  division: z.object({ id: z.string().guid(), name: z.string(), slug: z.string() }),
  position: z.object({
    id: z.string().guid(),
    name: z.string(),
    slug: z.string(),
    rank: z.number().int().nullable(),
    is_system: z.boolean(),
    is_cross_division: z.boolean(),
  }),
  permissions: z.array(z.string()),
  account_count: z.number().int().nonnegative(),
  created_at: zDate,
  updated_at: zDate,
});
export type ResponseRoleDTO = z.infer<typeof ResponseRoleSchema>;

// Unrefined fields: derive `.pick`, `.omit`, or `.partial` from this object (ADR 0013).
export const QueryRoleFieldsSchema = z.object({
  division_id: Guid("ID divisi tidak valid").optional(),
  position_id: Guid("ID posisi tidak valid").optional(),
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1).optional(),
  take: zQueryNumber.pipe(z.number().int().min(1).max(500)).default(20).optional(),
});
export type QueryRoleFieldsDTO = z.infer<typeof QueryRoleFieldsSchema>;
export const QueryRoleSchema = withListWindow(QueryRoleFieldsSchema);
export type QueryRoleDTO = z.infer<typeof QueryRoleSchema>;

export const ResponseRoleListSchema = zPaginated(ResponseRoleSchema, QueryRoleFieldsSchema.partial());
export type ResponseRoleListDTO = z.infer<typeof ResponseRoleListSchema>;

export const ParamRoleSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID jabatan tidak valid"),
});
export type ParamRoleDTO = z.infer<typeof ParamRoleSchema>;
