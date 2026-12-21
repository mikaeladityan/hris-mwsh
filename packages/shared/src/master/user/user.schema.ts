import { z } from "zod";
import { zQueryNumber, withListWindow } from "../../lib/boundary.js";

export const QueryMasterUserSchema = withListWindow(z.object({
  search: z
    .string({ message: "Pencarian harus berupa teks" })
    .trim()
    .optional(),
  page: zQueryNumber
    .pipe(z.number().int().min(1))
    .default(1)
    .optional(),
  take: zQueryNumber
    .pipe(z.number().int().min(1).max(500))
    .default(20)
    .optional(),
}));
export type QueryMasterUserDTO = z.infer<typeof QueryMasterUserSchema>;

export const ResponseMasterUserSchema = z.object({
  id: z.string().guid(),
  email: z.string(),
  first_name: z.string(),
  last_name: z.string().nullable(),
});
export type ResponseMasterUserDTO = z.infer<typeof ResponseMasterUserSchema>;
