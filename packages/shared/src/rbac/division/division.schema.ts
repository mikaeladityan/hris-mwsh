import { z } from "zod";
import type { ContractSchema } from "../../lib/contract.ts";
import { RbacEntityNameSchema } from "../name.schema.js";

const DivisionIdSchema = z.string({ message: "ID divisi harus berupa teks" }).guid("ID divisi tidak valid");

// Form of the Division dialog and sheet.
export const RequestDivisionSchema = z.object({
  name: RbacEntityNameSchema,
  parent_id: DivisionIdSchema.nullable().optional(),
});
export type RequestDivisionFormValues = z.input<typeof RequestDivisionSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestDivision = (values: z.output<typeof RequestDivisionSchema>) =>
  ({ name: values.name, parent_id: values.parent_id }) satisfies ContractSchema<"RequestDivision">;
