import { z } from "zod";
import { zQueryNumber, zQueryBool, withListWindow, zListTake } from "../lib/boundary.js";
import type { ContractQuery, ContractSchema } from "../lib/contract.ts";
import { STATUS } from "../enums.js";
import { UsernameSchema } from "../lib/username.js";

// Fields of the user dialogs. Each dialog derives its form with `.pick` or `.omit`; the converters below build the
// generated request of each operation.
export const RequestUserSchema = z.object({
  email: z
    .string({ message: "Email harus berupa teks" })
    .email("Format email tidak valid")
    .max(100, "Email maksimal 100 karakter")
    .transform((v) => v.toLowerCase()),
  password: z
    .string({ message: "Password harus berupa teks" })
    .min(8, "Password minimal 8 karakter")
    .max(128, "Password maksimal 128 karakter")
    .regex(/[A-Z]/, "Password harus memiliki setidaknya satu huruf besar")
    .regex(/[a-z]/, "Password harus memiliki setidaknya satu huruf kecil")
    .regex(/[0-9]/, "Password harus memiliki setidaknya satu angka")
    .regex(
      /[^A-Za-z0-9]/,
      "Password harus memiliki setidaknya satu karakter spesial",
    ),
  role_id: z
    .string({ message: "Jabatan wajib dipilih" })
    .guid("ID jabatan tidak valid"),
  first_name: z
    .string({ message: "Nama depan harus berupa teks" })
    .trim()
    .min(1, "Nama depan tidak boleh kosong")
    .max(100, "Nama depan maksimal 100 karakter"),
  last_name: z
    .string({ message: "Nama belakang harus berupa teks" })
    .trim()
    .max(100, "Nama belakang maksimal 100 karakter")
    .transform((value) => value === "" ? null : value)
    .nullable()
    .optional(),
  status: z.enum(STATUS, {
    message: "Status tidak valid",
  }),
  // Company access list of a new account (`POST /users` only). Required by the API for a caller without the
  // all-companies scope; the create panel enforces it from the lookup.
  company_ids: z
    .array(z.string({ message: "Perusahaan tidak valid" }).guid("ID perusahaan tidak valid"))
    .max(50, "Maksimal 50 perusahaan")
    .refine((ids) => new Set(ids).size === ids.length, "Perusahaan tidak boleh duplikat")
    .optional(),
});
export type RequestUserFormValues = z.input<typeof RequestUserSchema>;
type RequestUserOutput = z.output<typeof RequestUserSchema>;

/** `POST /users`. The create dialog has no `status` field. */
export const toRequestUserCreate = (values: Omit<RequestUserOutput, "status">) =>
  ({
    email: values.email,
    password: values.password,
    role_id: values.role_id,
    first_name: values.first_name,
    last_name: values.last_name,
    ...(values.company_ids !== undefined ? { company_ids: values.company_ids } : {}),
  }) satisfies ContractSchema<"RequestUserCreate">;

/** `PATCH /users/:id/profile`. */
export const toRequestUserProfile = (values: Pick<RequestUserOutput, "first_name" | "last_name">) =>
  ({ first_name: values.first_name, last_name: values.last_name }) satisfies ContractSchema<"RequestUserProfile">;

/** `PATCH /users/:id/role`. */
export const toRequestUserRole = (values: Pick<RequestUserOutput, "role_id">) =>
  ({ role_id: values.role_id }) satisfies ContractSchema<"RequestUserRole">;

/** `PATCH /users/:id/status`. */
export const toRequestUserStatus = (values: Pick<RequestUserOutput, "status">) =>
  ({ status: values.status }) satisfies ContractSchema<"RequestUserStatus">;

// Form of the username that HR sets for a user (BR58, BR59).
export const RequestUserUsernameSchema = z.object({ username: UsernameSchema }).strict();
export type RequestUserUsernameFormValues = z.input<typeof RequestUserUsernameSchema>;

export const toRequestUserUsername = (values: z.output<typeof RequestUserUsernameSchema>) =>
  ({ username: values.username }) satisfies ContractSchema<"RequestUserUsername">;

// URL filter state of the user list (form-class: the user edits it, the route parses it).
export const QueryUserSchema = withListWindow(z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).optional(),
  role_id: z
    .string({ message: "Jabatan wajib dipilih" })
    .guid("ID jabatan tidak valid")
    .optional(),
  status: z
    .enum(STATUS, { message: "Status tidak valid" })
    .optional(),
  without_company: zQueryBool.optional(),
  page: zQueryNumber
    .pipe(z.number().int().min(1))
    .default(1)
    .optional(),
  take: zListTake.optional(),
}));
export type QueryUserDTO = z.infer<typeof QueryUserSchema>;

/** Filter state → the generated query. */
export const toUserQuery = (filters: QueryUserDTO) =>
  ({
    search: filters.search,
    role_id: filters.role_id,
    status: filters.status,
    without_company: filters.without_company,
    page: filters.page,
    take: filters.take,
  }) satisfies ContractQuery<"/api/app/users", "get">;
