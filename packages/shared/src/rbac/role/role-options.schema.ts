import { z } from "zod";

export const ResponseRoleOptionSchema = z.object({
  id: z.string().guid(),
  slug: z.string(),
  name: z.string(),
  is_system: z.boolean(),
});
export type ResponseRoleOptionDTO = z.infer<typeof ResponseRoleOptionSchema>;
