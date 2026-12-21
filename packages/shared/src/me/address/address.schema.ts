import { z } from "zod";

export const RequestAddressSchema = z.object({
  label: z
    .string({ message: "Label wajib diisi" })
    .min(1, "Label wajib diisi")
    .max(100, "Label maksimal 100 karakter"),
  street: z
    .string({ message: "Jalan wajib diisi" })
    .min(1, "Jalan wajib diisi")
    .max(255, "Jalan maksimal 255 karakter"),
  city: z
    .string({ message: "Kota wajib diisi" })
    .min(1, "Kota wajib diisi")
    .max(100, "Kota maksimal 100 karakter"),
  province: z
    .string({ message: "Provinsi wajib diisi" })
    .min(1, "Provinsi wajib diisi")
    .max(100, "Provinsi maksimal 100 karakter"),
  postal_code: z
    .string({ message: "Kode pos harus berupa teks" })
    .min(1, "Kode pos tidak boleh kosong")
    .max(10, "Kode pos maksimal 10 karakter")
    .nullable()
    .optional(),
  is_default: z
    .boolean({ message: "Is default harus berupa boolean" })
    .default(false),
});
export type RequestAddressDTO = z.input<typeof RequestAddressSchema>;

export const RequestAddressParamSchema = z.object({
  id: z.string({ message: "ID wajib diisi" }).guid("ID tidak valid"),
});
export type RequestAddressParamDTO = z.infer<typeof RequestAddressParamSchema>;

const addressShape = z.object({
  id: z.string({ message: "ID harus berupa teks" }),
  label: z.string({ message: "Label harus berupa teks" }),
  street: z.string({ message: "Jalan harus berupa teks" }),
  city: z.string({ message: "Kota harus berupa teks" }),
  province: z.string({ message: "Provinsi harus berupa teks" }),
  postal_code: z.string({ message: "Kode pos harus berupa teks" }).nullable(),
  is_default: z.boolean({ message: "Is default harus berupa boolean" }),
  created_at: z.string({ message: "Created at harus berupa teks" }),
  updated_at: z.string({ message: "Updated at harus berupa teks" }),
});

export const ResponseAddressListSchema = z.array(addressShape);
export const ResponseAddressItemSchema = addressShape;

export type ResponseAddressListDTO = z.infer<typeof ResponseAddressListSchema>;
export type ResponseAddressItemDTO = z.infer<typeof ResponseAddressItemSchema>;
