import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import { SettingsDateSchema, SettingsIdempotencyKeySchema, SettingsReasonSchema } from "./common.schema.js";

/** The key of the Settings parameter that the page "Jam Tenang Notifikasi" edits (docs/modules/notification/quiet-hours.md BR49). */
export const QUIET_HOURS_KEY = "notification.quiet_hours";

/**
 * The form of an IANA zone name: the pattern of `docs/modules/notification/data.md` → Quiet hours value.
 * The area part is optional and a segment may hold digits, so `UTC` and `EST5EDT` pass. The form cannot load a
 * zone: a pattern-valid name that the server refuses (for example `Mars/Base`) is sent, and the server decides (BR60).
 */
export const QUIET_HOURS_TIME_ZONE_PATTERN = /^[A-Za-z][A-Za-z0-9_+-]*(\/[A-Za-z0-9_+-]+)*$/;

/** The 24-hour `HH:MM` form of `start` and `end`. The summary of the page reads a stored value with the same pattern (BR54). */
export const QUIET_HOURS_TIME_OF_DAY_PATTERN = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;

const TimeOfDaySchema = z
  .string({ message: "Jam wajib diisi" })
  .regex(QUIET_HOURS_TIME_OF_DAY_PATTERN, "Jam harus berformat JJ:MM, 00:00 sampai 23:59");

const TimeZoneSchema = z
  .string({ message: "Zona waktu wajib diisi" })
  .min(1, "Zona waktu wajib diisi")
  .max(64, "Zona waktu terlalu panjang")
  .regex(QUIET_HOURS_TIME_ZONE_PATTERN, "Nama zona waktu tidak valid")
  .refine((zone) => zone.toLowerCase() !== "local", "Zona waktu \"Local\" tidak dapat dipakai");

// Form of the page "Jam Tenang Notifikasi". The browser checks the time format, that `start` and `end` differ, and the
// form of the zone name. The server loads the zone and checks the value again (BR50, BR60).
// Export the base for a form that adds fields: Zod 4 forbids `.extend()` on a refined schema (L397).
export const RequestQuietHoursVersionBaseSchema = z
  .object({
    enabled: z.boolean({ message: "Pilih aktif atau tidak aktif" }),
    start: TimeOfDaySchema,
    end: TimeOfDaySchema,
    time_zone: TimeZoneSchema,
    effective_from: SettingsDateSchema,
    reason: SettingsReasonSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();

export const RequestQuietHoursVersionSchema = RequestQuietHoursVersionBaseSchema.superRefine((form, ctx) => {
  if (form.start === form.end) {
    ctx.addIssue({ code: "custom", path: ["end"], message: "Jam selesai harus berbeda dari jam mulai" });
  }
});
export type RequestQuietHoursVersionFormValues = z.input<typeof RequestQuietHoursVersionSchema>;

/** Form value → the generated version request (global scope, the value object of the parameter). */
export const toRequestQuietHoursVersion = (values: z.output<typeof RequestQuietHoursVersionSchema>) =>
  ({
    scope_level: "global",
    scope_id: null,
    value: { enabled: values.enabled, start: values.start, end: values.end, time_zone: values.time_zone },
    effective_from: values.effective_from,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsVersion">;
