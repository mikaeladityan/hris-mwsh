import { z } from "zod";
import { STATUS } from "../enums.js";

export const RequestLoginSchema = z.object({
  email: z.string().email().max(100).transform(v => v.toLowerCase()),
  password: z.string().min(1).max(128),
});
export type RequestLoginDTO = z.infer<typeof RequestLoginSchema>;

export const RequestRefreshSchema = z.object({
  refreshToken: z.string().min(1).optional(),
});
export type RequestRefreshDTO = z.infer<typeof RequestRefreshSchema>;

const AuthProfileSchema = z.object({
  first_name: z.string(),
  last_name: z.string().nullable(),
  photo: z.string().nullable(),
});

const AuthMasterRefSchema = z.object({ name: z.string(), slug: z.string() });

/**
 * Feature flags of the bootstrap response, keyed by flag name. HRIS has no flag yet; the API omits the field.
 * The web treats a missing flag as `false`.
 */
const AuthFeaturesSchema = z.record(z.string(), z.boolean());

const ResponseAuthMeAccountSchema = z.object({
  id: z.string(),
  email: z.string(),
  status: z.enum(STATUS),
  /** Slug of the account's Role. Same value as the token claim `role`. */
  role: z.string(),
  /** Optional: sessions cached before these fields shipped omit them. */
  position: AuthMasterRefSchema.optional(),
  division: AuthMasterRefSchema.optional(),
  permissions: z.array(z.string()),
  is_system: z.boolean().optional(),
  profile: AuthProfileSchema,
  created_at: z.string(),
  features: AuthFeaturesSchema.optional(),
});

export const ResponseAuthMeSchema = z.object({ account: ResponseAuthMeAccountSchema });
export type ResponseAuthMeDTO = z.infer<typeof ResponseAuthMeSchema>;
