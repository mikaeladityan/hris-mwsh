import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

// Form of "Tautkan lokasi" (docs/modules/calendar/api.md endpoint 7). The past-date rule (BR20) needs the business
// date of the company, so only the API checks it; the form checks the shape.
export const RequestLocationAssignmentCreateSchema = z
  .object({
    calendar_id: EmployeeGuidSchema,
    location_id: EmployeeGuidSchema,
    start_date: EmployeeDateSchema,
  })
  .strict();
export type RequestLocationAssignmentCreateFormValues = z.input<typeof RequestLocationAssignmentCreateSchema>;

export const toRequestLocationAssignmentCreate = (values: z.output<typeof RequestLocationAssignmentCreateSchema>) =>
  ({
    calendar_id: values.calendar_id,
    location_id: values.location_id,
    start_date: values.start_date,
  }) satisfies ContractSchema<"RequestLocationAssignmentCreate">;
