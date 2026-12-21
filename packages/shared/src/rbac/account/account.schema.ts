import { z } from "zod";
import { zQueryNumber, withListWindow } from "../../lib/boundary.js";
import { zPaginated } from "../../lib/paginated.js";

// Unrefined fields: derive `.pick`, `.omit`, or `.partial` from this object (ADR 0013).
export const QueryRbacAccountFieldsSchema = z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100).optional(),
  role_id: z.string().guid("ID jabatan tidak valid").optional(),
  page: zQueryNumber.pipe(z.number().int().min(1)).default(1),
  take: zQueryNumber.pipe(z.number().int().min(1).max(100)).default(20),
});
export type QueryRbacAccountFieldsDTO = z.infer<typeof QueryRbacAccountFieldsSchema>;
export const QueryRbacAccountSchema = withListWindow(QueryRbacAccountFieldsSchema);
export type QueryRbacAccountDTO = z.infer<typeof QueryRbacAccountSchema>;

export const ParamRbacAccountSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID akun tidak valid"),
});
export type ParamRbacAccountDTO = z.infer<typeof ParamRbacAccountSchema>;

export const RequestRbacAccountRoleSchema = z.object({
  role_id: z.string({ message: "Jabatan wajib dipilih" }).guid("ID jabatan tidak valid"),
});
export type RequestRbacAccountRoleDTO = z.input<typeof RequestRbacAccountRoleSchema>;

export const ResponseRbacAccountSchema = z.object({
  id: z.string().guid(),
  email: z.string(),
  first_name: z.string(),
  last_name: z.string().nullable(),
  role: z.object({ id: z.string().guid(), slug: z.string(), name: z.string(), is_system: z.boolean() }),
});
export type ResponseRbacAccountDTO = z.infer<typeof ResponseRbacAccountSchema>;

export const ResponseRbacAccountListSchema = zPaginated(ResponseRbacAccountSchema, QueryRbacAccountFieldsSchema.partial());
export type ResponseRbacAccountListDTO = z.infer<typeof ResponseRbacAccountListSchema>;
