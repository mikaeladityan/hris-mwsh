import { z } from "zod";
import { zDate, zQueryNumber, withListWindow, zListTake } from "../../lib/boundary.js";

// The account that the actor acts as (docs/modules/act-as/api.md → Target row).
const ActAsTargetIdentitySchema = z.object({
  id: z.guid({ message: "ID akun tidak valid" }),
  email: z.string(),
  name: z.string(),
});

// GET /me/act-as: whether the caller may start, and the active session or null.
export const ResponseActAsStatusSchema = z.object({
  can_start: z.boolean({ message: "can_start harus berupa boolean" }),
  session: z
    .object({
      target: ActAsTargetIdentitySchema,
      started_at: zDate,
      expires_at: zDate,
    })
    .nullable(),
});
export type ResponseActAsStatusDTO = z.infer<typeof ResponseActAsStatusSchema>;

// GET /me/act-as/targets: page of eligible targets (api.md → List query).
export const QueryActAsTargetSchema = withListWindow(z.object({
  search: z.string({ message: "Pencarian harus berupa teks" }).max(100, "Pencarian maksimal 100 karakter").optional(),
  page: zQueryNumber
    .pipe(z.number().int().min(1))
    .default(1),
  take: zListTake,
}));
export type QueryActAsTargetDTO = z.infer<typeof QueryActAsTargetSchema>;

export const ResponseActAsTargetSchema = ActAsTargetIdentitySchema.extend({
  role_name: z.string(),
  division_name: z.string(),
});
export type ResponseActAsTargetDTO = z.infer<typeof ResponseActAsTargetSchema>;

export const RequestActAsSessionStartSchema = z.object({
  target_account_id: z.guid({ message: "ID akun target tidak valid" }),
}).strict();
export type RequestActAsSessionStartDTO = z.input<typeof RequestActAsSessionStartSchema>;

// Start and resume both return it. `tokens` is the H04 exception of the module:
// the act-as access token is issued the way login issues one (README → SOP decisions).
export const ResponseActAsSessionSchema = z.object({
  tokens: z.object({
    accessToken: z.string(),
    accessTokenExpiresIn: z.number().int(),
  }),
  started_at: zDate,
  expires_at: zDate,
  target: ActAsTargetIdentitySchema,
});
export type ResponseActAsSessionDTO = z.infer<typeof ResponseActAsSessionSchema>;

export const ResponseActAsSessionEndSchema = z.object({
  ended: z.boolean({ message: "ended harus berupa boolean" }),
});
export type ResponseActAsSessionEndDTO = z.infer<typeof ResponseActAsSessionEndSchema>;
