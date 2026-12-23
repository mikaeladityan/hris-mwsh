import type { z } from "zod";
import { isDateBefore } from "@hris/shared/attendance/common.schema";
import { RequestAttendanceGeofenceExceptionCreateFieldsSchema } from "@hris/shared/attendance/geofence-exception.schema";
import type { GeofenceExceptionCommand } from "./use.attendance-commands";

// Form of the side panel "Tambah Pengecualian" (attendance ui.md → Forms). It extends the unrefined base of `@hris/shared`.
// `valid_until` is exclusive (AC13). The mode is not a field: one mode exists today, and the converter sends it (BR11).
export const ExceptionFormSchema = RequestAttendanceGeofenceExceptionCreateFieldsSchema.omit({ idempotency_key: true, mode: true }).superRefine(
  (values, ctx) => {
    if (!isDateBefore(values.valid_from, values.valid_until)) {
      ctx.addIssue({ code: "custom", path: ["valid_until"], message: "Tanggal akhir harus setelah tanggal mulai" });
    }
  },
);
export type ExceptionFormValues = z.input<typeof ExceptionFormSchema>;

export const toExceptionCommand = (values: z.output<typeof ExceptionFormSchema>): GeofenceExceptionCommand => ({
  employee_id: values.employee_id,
  mode: "NO_ZONE_CHECK",
  valid_from: values.valid_from,
  valid_until: values.valid_until,
  reason: values.reason,
});
