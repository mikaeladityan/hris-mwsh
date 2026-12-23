import type { z } from "zod";
import { RequestAttendanceGeofenceVersionCreateFieldsSchema } from "@hris/shared/attendance/geofence-version.schema";
import type { AttendanceGeofenceVersionDTO } from "@/lib/contract-types";
import type { GeofenceVersionCommand } from "./use.attendance-commands";

// Form of the page "Buat Versi" (attendance ui.md → Forms). It extends the unrefined base of `@hris/shared`: the page holds no
// idempotency key, because the outcome layer adds one for each attempt (FS10). The rule "starts today or later" needs the date
// of the zone of the location, so only the API checks it (shared note).
export const GeofenceVersionFormSchema = RequestAttendanceGeofenceVersionCreateFieldsSchema.omit({ idempotency_key: true }).superRefine(
  (values, ctx) => {
    const seen = new Set<string>();
    values.zones.forEach((zone, index) => {
      if (seen.has(zone.name)) ctx.addIssue({ code: "custom", path: ["zones", index, "name"], message: "Nama titik sudah dipakai di versi ini" });
      seen.add(zone.name);
    });
  },
);
export type GeofenceVersionFormValues = z.input<typeof GeofenceVersionFormSchema>;

/** A new line of the version. The radius starts at 100 m so the field is never empty. */
export const EMPTY_ZONE = { name: "", latitude: 0, longitude: 0, radius_m: 100 } as const;

export const toGeofenceVersionCommand = (values: z.output<typeof GeofenceVersionFormSchema>): GeofenceVersionCommand => ({
  valid_from: values.valid_from,
  zones: values.zones.map((zone) => ({ name: zone.name, latitude: zone.latitude, longitude: zone.longitude, radius_m: zone.radius_m })),
});

/** Only a version that has not begun and that no punch used may be cancelled (BR11, AC12). The API decides again. */
export const canCancelVersion = (version: AttendanceGeofenceVersionDTO): boolean => version.state === "UPCOMING" && !version.in_use;
