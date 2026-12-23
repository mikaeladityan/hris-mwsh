import { z } from "zod";

/** The helper text of every username field (BR58). */
export const USERNAME_HELPER_TEXT = "Tepat 3 huruf kecil, a sampai z.";
/** The error text of the format rule in the browser. */
export const USERNAME_RULE_MESSAGE = `Username tepat 3 huruf kecil, a sampai z.`;

/** Exactly 3 lowercase letters `a-z` (BR58, rule of 2026-12-23). The API checks again. */
export const UsernameSchema = z
  .string({ message: "Username harus berupa teks" })
  .regex(/^[a-z]{3}$/, USERNAME_RULE_MESSAGE);
