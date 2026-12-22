import { z } from "zod";

/** The helper text of every username field (BR58). */
export const USERNAME_HELPER_TEXT = "3 sampai 30 karakter: huruf kecil dan angka, diawali huruf.";
/** The error text of the format rule in the browser. */
export const USERNAME_RULE_MESSAGE = `Username ${USERNAME_HELPER_TEXT}`;

/** 3 to 30 characters, `a-z` and `0-9` only, the first a letter (BR58). The API checks again and refuses a generated number shape. */
export const UsernameSchema = z
  .string({ message: "Username harus berupa teks" })
  .min(3, USERNAME_RULE_MESSAGE)
  .max(30, USERNAME_RULE_MESSAGE)
  .regex(/^[a-z][a-z0-9]*$/, USERNAME_RULE_MESSAGE);
