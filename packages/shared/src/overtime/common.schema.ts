import { z } from "zod";
import { EmployeeGuidSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import { zInstant } from "../lib/instant.js";
import { zBoundedText } from "../lib/text.js";

// Field pieces that the Overtime forms share. They copy the bounds of packages/contract/openapi/components/overtime.yaml.
// Messages are Indonesian (FU08).

export const OvertimeGuidSchema = EmployeeGuidSchema;
export const OvertimeIdempotencyKeySchema = EmployeeIdempotencyKeySchema;

/**
 * An instant with seconds and with a zone or an offset. The form converts the local time of the work location. The
 * mapper sends it in UTC (`toUtcInstant`), as api.md requires.
 */
export const OvertimeInstantSchema = zInstant("Waktu tidak valid");

/** The reason of an order or of a verification that differs from the proposal: 10 to 1,000 characters. */
export const OvertimeReasonSchema = zBoundedText({
  type: "Alasan harus berupa teks",
  min: 10,
  minMessage: "Alasan minimal 10 karakter",
  max: 1000,
  maxMessage: "Alasan maksimal 1.000 karakter",
});

export const OvertimeCompensationSchema = z.enum(["PAY", "COMP_LEAVE"], { message: "Kompensasi tidak valid" });

/** The optional note of a decline or of an approval: 1 to 500 characters. */
export const OvertimeNoteSchema = zBoundedText({
  type: "Catatan harus berupa teks",
  min: 1,
  minMessage: "Catatan tidak boleh kosong",
  max: 500,
  maxMessage: "Catatan maksimal 500 karakter",
});

/** The shortest note of a refusal of a holiday work record: 10 characters. */
export const OVERTIME_REFUSE_NOTE_MIN = 10;

/** The optimistic guard of an order: `row_version`, at least 1. */
export const OvertimeRowVersionSchema = z
  .number({ message: "Versi data harus berupa angka" })
  .int("Versi data harus bilangan bulat")
  .min(1, "Versi data minimal 1");

/** Whole minutes of a day, 0 to 1,440. */
export const OvertimeMinutesSchema = z
  .number({ message: "Menit harus berupa angka" })
  .int("Menit harus bilangan bulat")
  .min(0, "Menit minimal 0")
  .max(1440, "Menit maksimal 1.440");

/** The window ends after it starts. Both are RFC 3339 instants, so `Date.parse` orders them. */
export const isWindowOrdered = (start: string, end: string): boolean => Date.parse(end) > Date.parse(start);
