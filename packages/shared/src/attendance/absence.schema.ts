import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";
import { AttendanceOccurrenceNoSchema, AttendanceReasonSchema } from "./common.schema.js";

// Form of the dialog "Tetapkan Tidak Hadir" (docs/modules/attendance/api.md → POST /absences). The record may not
// exist yet: the API creates it (BR20, BR22). This schema has no cross-field refinement, so it is its own base.
export const RequestAttendanceAbsenceSchema = z
  .object({
    employee_id: EmployeeGuidSchema,
    work_date: EmployeeDateSchema,
    occurrence_no: AttendanceOccurrenceNoSchema,
    reason: AttendanceReasonSchema,
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export type RequestAttendanceAbsenceFormValues = z.input<typeof RequestAttendanceAbsenceSchema>;

export const toRequestAttendanceAbsence = (values: z.output<typeof RequestAttendanceAbsenceSchema>) =>
  ({
    employee_id: values.employee_id,
    work_date: values.work_date,
    occurrence_no: values.occurrence_no,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAttendanceAbsence">;
