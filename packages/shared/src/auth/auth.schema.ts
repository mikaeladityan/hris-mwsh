import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";

// Form of the sign-in page. One field takes the login email, the employee number, or the username (BR43, BR58).
// The API lower-cases and looks it up; the form only trims and lower-cases so the text is stable.
export const RequestLoginSchema = z.object({
  identifier: z
    .string({ message: "Email, nomor karyawan, atau username wajib diisi" })
    .trim()
    .min(1, "Email, nomor karyawan, atau username wajib diisi")
    .max(100, "Maksimal 100 karakter")
    .transform((value) => value.toLowerCase()),
  password: z.string().min(1).max(128),
});
export type RequestLoginFormValues = z.input<typeof RequestLoginSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestLogin = (values: z.output<typeof RequestLoginSchema>) =>
  ({ identifier: values.identifier, password: values.password }) satisfies ContractSchema<"RequestLogin">;
