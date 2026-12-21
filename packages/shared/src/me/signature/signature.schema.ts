import { z } from "zod";
import { zDate } from "../../lib/boundary.js";

export const ResponseSignatureSchema = z.object(
  {
    id: z.string({ message: "ID harus berupa teks" }).guid("ID tidak valid"),
    url: z
      .string({ message: "URL tanda tangan harus berupa teks" })
      .min(1, "URL tanda tangan wajib diisi"),
    created_at: zDate,
  },
  { message: "Response harus berupa objek" },
);
export type ResponseSignatureDTO = z.infer<typeof ResponseSignatureSchema>;
