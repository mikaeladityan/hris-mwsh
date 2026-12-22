import { z } from "zod";
import {
  EmployeeDateSchema,
  EmployeeGuidSchema,
  EmployeeIdempotencyKeySchema,
  EmployeeReasonSchema,
  emptyToNull,
} from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

const OptionalDateSchema = z.union([z.literal(""), EmployeeDateSchema]);

// An assignment period is `[from, to)`: the end date is the first day that the row no longer applies (BR1).
// The priority is never a field: the server reads it from Settings (BR2). Zod 4 forbids `.extend()` on a refined
// schema, so the base stays exported (FF02).
export const RequestAssignmentCreateBaseSchema = z
  .object({
    assignment_type_id: EmployeeGuidSchema,
    start_date: EmployeeDateSchema,
    end_date: OptionalDateSchema.optional(),
    division_id: EmployeeGuidSchema,
    position_id: EmployeeGuidSchema,
    location_id: EmployeeGuidSchema,
    employee_type_id: EmployeeGuidSchema,
    work_arrangement_id: EmployeeGuidSchema,
    manager_id: EmployeeGuidSchema.optional(),
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export const RequestAssignmentCreateSchema = RequestAssignmentCreateBaseSchema.refine(
  (value) => !value.end_date || value.end_date > value.start_date,
  { message: "Tanggal akhir harus setelah tanggal mulai", path: ["end_date"] },
);
export type RequestAssignmentCreateFormValues = z.input<typeof RequestAssignmentCreateSchema>;

export const toRequestAssignmentCreate = (values: z.output<typeof RequestAssignmentCreateSchema>) =>
  ({
    assignment_type_id: values.assignment_type_id,
    start_date: values.start_date,
    end_date: emptyToNull(values.end_date) ?? null,
    division_id: values.division_id,
    position_id: values.position_id,
    location_id: values.location_id,
    employee_type_id: values.employee_type_id,
    work_arrangement_id: values.work_arrangement_id,
    manager_id: values.manager_id ?? null,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAssignmentCreate">;

export const RequestAssignmentCancelSchema = z.object({ reason: EmployeeReasonSchema }).strict();
export type RequestAssignmentCancelFormValues = z.input<typeof RequestAssignmentCancelSchema>;

export const toRequestAssignmentCancel = (values: z.output<typeof RequestAssignmentCancelSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestAssignmentCancel">;
