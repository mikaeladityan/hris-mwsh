import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";
import { AttendanceReasonSchema, isDateBefore } from "./common.schema.js";

// Form of the side panel "Tambah Pengecualian" (docs/modules/attendance/api.md → POST /geofence-exceptions).
// `valid_until` is exclusive (AC13): the exception ends at 00:00 of that date. One mode exists today (BR11).
export const RequestAttendanceGeofenceExceptionCreateFieldsSchema = z
  .object({
    employee_id: EmployeeGuidSchema,
    mode: z.literal("NO_ZONE_CHECK", { message: "Mode tidak valid" }).default("NO_ZONE_CHECK"),
    valid_from: EmployeeDateSchema,
    valid_until: EmployeeDateSchema,
    reason: AttendanceReasonSchema,
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();

export const RequestAttendanceGeofenceExceptionCreateSchema = RequestAttendanceGeofenceExceptionCreateFieldsSchema.superRefine(
  (values, ctx) => {
    if (!isDateBefore(values.valid_from, values.valid_until)) {
      ctx.addIssue({ code: "custom", path: ["valid_until"], message: "Tanggal akhir harus setelah tanggal mulai" });
    }
  },
);
export type RequestAttendanceGeofenceExceptionCreateFormValues = z.input<typeof RequestAttendanceGeofenceExceptionCreateSchema>;

export const toRequestAttendanceGeofenceExceptionCreate = (
  values: z.output<typeof RequestAttendanceGeofenceExceptionCreateSchema>,
) =>
  ({
    employee_id: values.employee_id,
    mode: values.mode,
    valid_from: values.valid_from,
    valid_until: values.valid_until,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAttendanceGeofenceExceptionCreate">;

export const RequestAttendanceGeofenceExceptionCancelSchema = z
  .object({
    reason: AttendanceReasonSchema,
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export type RequestAttendanceGeofenceExceptionCancelFormValues = z.input<typeof RequestAttendanceGeofenceExceptionCancelSchema>;

export const toRequestAttendanceGeofenceExceptionCancel = (
  values: z.output<typeof RequestAttendanceGeofenceExceptionCancelSchema>,
) =>
  ({
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAttendanceGeofenceExceptionCancel">;
