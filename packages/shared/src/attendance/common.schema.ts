import { z } from "zod";

// Field pieces that the Attendance forms share. They copy the bounds of
// packages/contract/openapi/components/attendance.yaml. Messages are Indonesian (FU08).

/** The reason of a correction, an absence, or an exception: 10 to 1,000 characters (BR22). */
export const AttendanceReasonSchema = z
  .string({ message: "Alasan harus berupa teks" })
  .min(10, "Alasan minimal 10 karakter")
  .max(1000, "Alasan maksimal 1.000 karakter");

/** The note of a punch: 10 to 500 characters (BR48). The text stays as typed; the UI shows it as plain text (AC69). */
export const AttendanceNoteSchema = z
  .string({ message: "Catatan harus berupa teks" })
  .min(10, "Catatan minimal 10 karakter")
  .max(500, "Catatan maksimal 500 karakter");

/** A UTC instant with a zone or an offset, `2027-01-05T10:35:00.000Z`. The form converts a local time before the call. */
export const AttendanceInstantSchema = z.iso.datetime({ offset: true, message: "Waktu tidak valid" });

/** The period of a date, 1 to 3 (A11). */
export const AttendanceOccurrenceNoSchema = z
  .number({ message: "Periode harus berupa angka" })
  .int("Periode harus bilangan bulat")
  .min(1, "Periode minimal 1")
  .max(3, "Periode maksimal 3");

/** The optimistic guard of a record or a version (BR42). */
export const AttendanceRowVersionSchema = z
  .number({ message: "Versi data harus berupa angka" })
  .int("Versi data harus bilangan bulat")
  .min(1, "Versi data minimal 1");

export const AttendanceLatitudeSchema = z
  .number({ message: "Latitude harus berupa angka" })
  .min(-90, "Latitude minimal -90")
  .max(90, "Latitude maksimal 90");

export const AttendanceLongitudeSchema = z
  .number({ message: "Longitude harus berupa angka" })
  .min(-180, "Longitude minimal -180")
  .max(180, "Longitude maksimal 180");

/** Whole meters, 1 to 10,000 (BR11). */
export const AttendanceRadiusSchema = z
  .number({ message: "Radius harus berupa angka" })
  .int("Radius harus bilangan bulat")
  .min(1, "Radius minimal 1 meter")
  .max(10000, "Radius maksimal 10.000 meter");

/** `a` is before `b` for two `YYYY-MM-DD` strings. Both are real dates, so the text order is the date order. */
export const isDateBefore = (a: string, b: string): boolean => a < b;

/** Days from `from` to `until`, both ends counted. */
export const inclusiveDays = (from: string, until: string): number =>
  Math.round((Date.parse(`${until}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000) + 1;
