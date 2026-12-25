import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";

// Form of the sign-in page. One field takes the login email, the employee number, or the username (BR43, BR58).
// The API lower-cases and looks it up; the form trims, refuses white space inside, and lower-cases so the text is stable.
export const RequestLoginSchema = z.object({
  identifier: z
    .string({ message: "Email, nomor karyawan, atau username wajib diisi" })
    .trim()
    .min(1, "Email, nomor karyawan, atau username wajib diisi")
    .max(100, "Maksimal 100 karakter")
    // No valid identifier holds white space (email format, BR42, BR58). The trim above keeps edge spaces valid (BR57).
    .refine((value) => !/\s/u.test(value), "Email, nomor karyawan, atau username tidak boleh berisi spasi")
    .transform((value) => value.toLowerCase()),
  password: z.string().min(1).max(128),
});
export type RequestLoginFormValues = z.input<typeof RequestLoginSchema>;

// Form of the public `/aktivasi` page (AA-BR7). The token is not a field: the page reads it from the URL fragment.
// `password_confirm` is a client-only check and never goes to the API. The API checks the same policy again.
// `...FieldsSchema` is the unrefined base: `.pick` and `.extend` throw on a refined schema (L397, FF02).
export const RequestAuthLinkRedeemFieldsSchema = z.object({
  password: z
    .string({ message: "Kata sandi baru wajib diisi" })
    .min(8, "Kata sandi minimal 8 karakter")
    .max(128, "Kata sandi maksimal 128 karakter")
    .regex(/[A-Z]/, "Kata sandi harus memiliki setidaknya satu huruf besar")
    .regex(/[a-z]/, "Kata sandi harus memiliki setidaknya satu huruf kecil")
    .regex(/[0-9]/, "Kata sandi harus memiliki setidaknya satu angka")
    .regex(/[^A-Za-z0-9]/, "Kata sandi harus memiliki setidaknya satu karakter spesial"),
  password_confirm: z.string({ message: "Ulangi kata sandi baru" }).min(1, "Ulangi kata sandi baru"),
});

export const RequestAuthLinkRedeemSchema = RequestAuthLinkRedeemFieldsSchema.refine(
  (values) => values.password === values.password_confirm,
  { message: "Kata sandi tidak sama", path: ["password_confirm"] },
);
export type RequestAuthLinkRedeemFormValues = z.input<typeof RequestAuthLinkRedeemSchema>;

/** Form value and the fragment token → the generated request. The confirm field is dropped. */
export const toRequestAuthLinkRedeem = (token: string, values: z.output<typeof RequestAuthLinkRedeemSchema>) =>
  ({ token, password: values.password }) satisfies ContractSchema<"RequestAuthLinkRedeem">;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestLogin = (values: z.output<typeof RequestLoginSchema>) =>
  ({ identifier: values.identifier, password: values.password }) satisfies ContractSchema<"RequestLogin">;
