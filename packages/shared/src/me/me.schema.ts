import { z } from "zod";
import { STATUS } from "../enums.js";

export const RequestMeProfileSchema = z.object({
  first_name: z.string({ message: 'Nama depan harus berupa teks' }).min(1, 'Nama depan tidak boleh kosong').max(100, 'Nama depan maksimal 100 karakter').optional(),
  last_name: z.string({ message: 'Nama belakang harus berupa teks' }).min(1, 'Nama belakang tidak boleh kosong').max(100, 'Nama belakang maksimal 100 karakter').nullable().optional(),
  phone: z.string({ message: 'Nomor telepon harus berupa teks' }).min(1, 'Nomor telepon tidak boleh kosong').max(20, 'Nomor telepon maksimal 20 karakter').nullable().optional(),
  whatsapp: z.string({ message: 'Nomor WhatsApp harus berupa teks' }).min(1, 'Nomor WhatsApp tidak boleh kosong').max(20, 'Nomor WhatsApp maksimal 20 karakter').nullable().optional(),
});
export type RequestMeProfileDTO = z.input<typeof RequestMeProfileSchema>;

export const RequestMePasswordSchema = z.object({
  current_password: z.string({ message: 'Password saat ini wajib diisi' }).min(1, 'Password saat ini tidak boleh kosong').max(128, 'Password maksimal 128 karakter'),
  new_password: z.string({ message: 'Password baru wajib diisi' }).min(8, 'Password baru minimal 8 karakter').max(128, 'Password maksimal 128 karakter'),
});
export type RequestMePasswordDTO = z.input<typeof RequestMePasswordSchema>;

const accountShape = z.object({
  id: z.string({ message: 'ID harus berupa teks' }),
  email: z.string({ message: 'Email harus berupa teks' }).email('Format email tidak valid'),
  status: z.enum(STATUS, { message: 'Status tidak valid' }),
  role: z.object({
    slug: z.string({ message: 'Slug jabatan harus berupa teks' }),
    name: z.string({ message: 'Nama jabatan harus berupa teks' }),
    division: z.object({ name: z.string(), slug: z.string() }, { message: 'Divisi harus berupa objek' }),
    position: z.object({ name: z.string(), slug: z.string() }, { message: 'Posisi harus berupa objek' }),
  }, { message: 'Jabatan harus berupa objek' }),
  created_at: z.string({ message: 'Created at harus berupa teks' }),
});

const profileShape = z.object({
  first_name: z.string({ message: 'Nama depan harus berupa teks' }),
  last_name: z.string({ message: 'Nama belakang harus berupa teks' }).nullable(),
  photo: z.string({ message: 'Foto harus berupa teks' }).nullable(),
  phone: z.string({ message: 'Nomor telepon harus berupa teks' }).nullable(),
  whatsapp: z.string({ message: 'Nomor WhatsApp harus berupa teks' }).nullable(),
});

export const ResponseMeProfileSchema = z.object({ account: accountShape, profile: profileShape }, { message: 'Response harus berupa objek' });
export const ResponsePhotoSchema = z.object({ photo: z.string({ message: 'Foto harus berupa teks' }) }, { message: 'Response harus berupa objek' });
export const ResponseOkSchema = z.object({ ok: z.literal(true, { message: 'Status ok harus berupa true' }) }, { message: 'Response harus berupa objek' });

export type ResponseMeProfileDTO = z.infer<typeof ResponseMeProfileSchema>;
export type ResponsePhotoDTO = z.infer<typeof ResponsePhotoSchema>;
export type ResponseOkDTO = z.infer<typeof ResponseOkSchema>;
