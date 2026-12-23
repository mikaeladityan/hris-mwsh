import { z } from "zod";
import { EmployeeGuidSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";
import { AttendanceInstantSchema, AttendanceReasonSchema, AttendanceRowVersionSchema } from "./common.schema.js";

// Form of the side panel "Ubah Waktu" (docs/modules/attendance/api.md → POST /records/{id}/corrections). The panel
// converts the local time that HR typed into an instant before the call. The checks that need the record (out after
// in, not in the future, a break between in and out) stay in the API (BR22).
// `...FieldsSchema` is the unrefined base: `.pick`, `.omit`, and `.partial` throw on a refined schema (L397).
export const RequestAttendanceCorrectionFieldsSchema = z
  .object({
    target: z.enum(["IN", "OUT", "BREAK_START", "BREAK_END"], { message: "Jenis koreksi tidak valid" }),
    break_id: EmployeeGuidSchema.optional(),
    new_time: AttendanceInstantSchema,
    reason: AttendanceReasonSchema,
    row_version: AttendanceRowVersionSchema,
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();

export const RequestAttendanceCorrectionSchema = RequestAttendanceCorrectionFieldsSchema.superRefine((values, ctx) => {
  const isBreak = values.target === "BREAK_START" || values.target === "BREAK_END";
  if (isBreak && values.break_id === undefined) {
    ctx.addIssue({ code: "custom", path: ["break_id"], message: "Istirahat wajib dipilih" });
  }
  if (!isBreak && values.break_id !== undefined) {
    ctx.addIssue({ code: "custom", path: ["break_id"], message: "Istirahat hanya untuk koreksi istirahat" });
  }
});
export type RequestAttendanceCorrectionFormValues = z.input<typeof RequestAttendanceCorrectionSchema>;

export const toRequestAttendanceCorrection = (values: z.output<typeof RequestAttendanceCorrectionSchema>) =>
  ({
    target: values.target,
    ...(values.break_id === undefined ? {} : { break_id: values.break_id }),
    new_time: values.new_time,
    reason: values.reason,
    row_version: values.row_version,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAttendanceCorrection">;
