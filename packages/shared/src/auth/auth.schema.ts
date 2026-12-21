import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";

// Form of the sign-in page.
export const RequestLoginSchema = z.object({
  email: z.string().email().max(100).transform(v => v.toLowerCase()),
  password: z.string().min(1).max(128),
});
export type RequestLoginFormValues = z.input<typeof RequestLoginSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestLogin = (values: z.output<typeof RequestLoginSchema>) =>
  ({ email: values.email, password: values.password }) satisfies ContractSchema<"RequestLogin">;
