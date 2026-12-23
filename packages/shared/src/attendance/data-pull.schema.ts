import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema } from "../employee/common.schema.js";
import type { ContractQuery } from "../lib/contract.js";
import { inclusiveDays, isDateBefore } from "./common.schema.js";

// Form of the page "Tarik Data" (docs/modules/attendance/api.md → GET /export). The range is at most 366 days, both
// ends counted (BR29, AC40). The API checks the same range and answers 422 `RANGE_TOO_LONG`.
export const ATTENDANCE_DATA_PULL_MAX_DAYS = 366;

// `...FieldsSchema` is the unrefined base (L397).
export const AttendanceDataPullFieldsSchema = z
  .object({
    from: EmployeeDateSchema,
    until: EmployeeDateSchema,
    division_id: EmployeeGuidSchema.optional(),
  })
  .strict();

export const AttendanceDataPullSchema = AttendanceDataPullFieldsSchema.superRefine((values, ctx) => {
  if (isDateBefore(values.until, values.from)) {
    ctx.addIssue({ code: "custom", path: ["until"], message: "Tanggal akhir tidak boleh sebelum tanggal mulai" });
    return;
  }
  if (inclusiveDays(values.from, values.until) > ATTENDANCE_DATA_PULL_MAX_DAYS) {
    ctx.addIssue({ code: "custom", path: ["until"], message: "Rentang tanggal maksimal 366 hari" });
  }
});
export type AttendanceDataPullFormValues = z.input<typeof AttendanceDataPullSchema>;

export const toQueryAttendanceExport = (values: z.output<typeof AttendanceDataPullSchema>) =>
  ({
    from: values.from,
    until: values.until,
    ...(values.division_id === undefined ? {} : { division_id: values.division_id }),
  }) satisfies ContractQuery<"/api/app/attendance/export", "get">;
