import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import { UsernameSchema } from "../lib/username.js";

// Form of the own-profile screen.
export const RequestMeProfileSchema = z.object({
  first_name: z.string({ message: 'Nama depan harus berupa teks' }).min(1, 'Nama depan tidak boleh kosong').max(100, 'Nama depan maksimal 100 karakter').optional(),
  last_name: z.string({ message: 'Nama belakang harus berupa teks' }).min(1, 'Nama belakang tidak boleh kosong').max(100, 'Nama belakang maksimal 100 karakter').nullable().optional(),
  phone: z.string({ message: 'Nomor telepon harus berupa teks' }).min(1, 'Nomor telepon tidak boleh kosong').max(20, 'Nomor telepon maksimal 20 karakter').nullable().optional(),
  whatsapp: z.string({ message: 'Nomor WhatsApp harus berupa teks' }).min(1, 'Nomor WhatsApp tidak boleh kosong').max(20, 'Nomor WhatsApp maksimal 20 karakter').nullable().optional(),
});
export type RequestMeProfileFormValues = z.input<typeof RequestMeProfileSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestMeProfile = (values: z.output<typeof RequestMeProfileSchema>) =>
  ({
    first_name: values.first_name,
    last_name: values.last_name,
    phone: values.phone,
    whatsapp: values.whatsapp,
  }) satisfies ContractSchema<"RequestMeProfile">;

// Form of the own username (BR58, BR59).
export const RequestMeUsernameSchema = z.object({ username: UsernameSchema }).strict();
export type RequestMeUsernameFormValues = z.input<typeof RequestMeUsernameSchema>;

export const toRequestMeUsername = (values: z.output<typeof RequestMeUsernameSchema>) =>
  ({ username: values.username }) satisfies ContractSchema<"RequestMeUsername">;

// Form of the change-password dialog.
export const RequestMePasswordSchema = z.object({
  current_password: z.string({ message: 'Password saat ini wajib diisi' }).min(1, 'Password saat ini tidak boleh kosong').max(128, 'Password maksimal 128 karakter'),
  new_password: z.string({ message: 'Password baru wajib diisi' }).min(8, 'Password baru minimal 8 karakter').max(128, 'Password maksimal 128 karakter'),
});
export type RequestMePasswordFormValues = z.input<typeof RequestMePasswordSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestMePassword = (values: z.output<typeof RequestMePasswordSchema>) =>
  ({
    current_password: values.current_password,
    new_password: values.new_password,
  }) satisfies ContractSchema<"RequestMePassword">;

// Form of the step-up password field (sessions card and act-as start). The password is sent as typed.
export const RequestMeReauthSchema = z.object({
  password: z.string({ message: 'Password wajib diisi' }).min(1, 'Password tidak boleh kosong').max(128, 'Password maksimal 128 karakter'),
});
export type RequestMeReauthFormValues = z.input<typeof RequestMeReauthSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestMeReauth = (values: z.output<typeof RequestMeReauthSchema>) =>
  ({ password: values.password }) satisfies ContractSchema<"RequestMeReauth">;
