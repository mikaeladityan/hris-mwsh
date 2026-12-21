import { z } from "zod";

export const RbacEntityNameSchema = z
  .string({ message: "Nama wajib diisi" })
  .trim()
  .min(1, "Nama wajib diisi")
  .max(100, "Nama maksimal 100 karakter")
  .refine((name) => /[a-z0-9]/i.test(name), {
    message: "Nama harus mengandung minimal satu huruf atau angka",
  });
export type RbacEntityNameDTO = z.input<typeof RbacEntityNameSchema>;
