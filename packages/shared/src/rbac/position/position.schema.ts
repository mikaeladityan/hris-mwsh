import { z } from "zod";
import type { ContractSchema } from "../../lib/contract.ts";
import { RbacEntityNameSchema } from "../name.schema.js";

// Form of the Position picker, the rank panel, and the rename dialog.
export const RequestPositionSchema = z.object({
  name: RbacEntityNameSchema,
  is_cross_division: z.boolean({ message: "Lintas divisi harus berupa boolean" }).optional(),
});
export type RequestPositionFormValues = z.input<typeof RequestPositionSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestPosition = (values: z.output<typeof RequestPositionSchema>) =>
  ({ name: values.name, is_cross_division: values.is_cross_division }) satisfies ContractSchema<"RequestPosition">;
