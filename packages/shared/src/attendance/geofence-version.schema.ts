import { z } from "zod";
import { EmployeeDateSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";
import {
  AttendanceLatitudeSchema,
  AttendanceLongitudeSchema,
  AttendanceRadiusSchema,
  AttendanceRowVersionSchema,
} from "./common.schema.js";

// Form of the page "Buat Versi" of a Titik Absen (docs/modules/attendance/api.md → POST /geofences/{locationId}/versions).
// 1 to 100 zones (BR11). The rule "starts today or later" needs the date of the zone of the location, so only the API checks it.
export const AttendanceZoneInputSchema = z
  .object({
    name: z.string({ message: "Nama harus berupa teks" }).trim().min(1, "Nama titik wajib diisi").max(100, "Nama titik maksimal 100 karakter"),
    latitude: AttendanceLatitudeSchema,
    longitude: AttendanceLongitudeSchema,
    radius_m: AttendanceRadiusSchema,
  })
  .strict();

// `...FieldsSchema` is the unrefined base (L397).
export const RequestAttendanceGeofenceVersionCreateFieldsSchema = z
  .object({
    valid_from: EmployeeDateSchema,
    zones: z.array(AttendanceZoneInputSchema).min(1, "Minimal satu titik absen").max(100, "Maksimal 100 titik absen"),
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();

export const RequestAttendanceGeofenceVersionCreateSchema = RequestAttendanceGeofenceVersionCreateFieldsSchema.superRefine(
  (values, ctx) => {
    const seen = new Set<string>();
    values.zones.forEach((zone, index) => {
      if (seen.has(zone.name)) {
        ctx.addIssue({ code: "custom", path: ["zones", index, "name"], message: "Nama titik sudah dipakai di versi ini" });
      }
      seen.add(zone.name);
    });
  },
);
export type RequestAttendanceGeofenceVersionCreateFormValues = z.input<typeof RequestAttendanceGeofenceVersionCreateSchema>;

export const toRequestAttendanceGeofenceVersionCreate = (
  values: z.output<typeof RequestAttendanceGeofenceVersionCreateSchema>,
) =>
  ({
    valid_from: values.valid_from,
    zones: values.zones.map((zone) => ({
      name: zone.name,
      latitude: zone.latitude,
      longitude: zone.longitude,
      radius_m: zone.radius_m,
    })),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAttendanceGeofenceVersionCreate">;

// Cancel of an unused version that has not begun (AC12). The row version is the optimistic guard.
export const RequestAttendanceGeofenceVersionCancelSchema = z
  .object({
    row_version: AttendanceRowVersionSchema,
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export type RequestAttendanceGeofenceVersionCancelFormValues = z.input<typeof RequestAttendanceGeofenceVersionCancelSchema>;

export const toRequestAttendanceGeofenceVersionCancel = (
  values: z.output<typeof RequestAttendanceGeofenceVersionCancelSchema>,
) =>
  ({
    row_version: values.row_version,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAttendanceGeofenceVersionCancel">;
