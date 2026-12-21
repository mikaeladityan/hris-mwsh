import { z } from "zod";
import type { ContractSchema } from "../../lib/contract.ts";

// Form of the address dialog.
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
export type RequestAddressFormValues = z.input<typeof RequestAddressSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestAddress = (values: z.output<typeof RequestAddressSchema>) =>
  ({
    label: values.label,
    street: values.street,
    city: values.city,
    province: values.province,
    postal_code: values.postal_code,
    is_default: values.is_default,
  }) satisfies ContractSchema<"RequestAddress">;
