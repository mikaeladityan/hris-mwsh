import { z } from "zod";

// Field pieces that the Employee and Organization forms share. They copy the bounds of
// packages/contract/openapi/components/{employee,organization}.yaml. Messages are Indonesian (FU08).

/** One key per form submission (S11). The web hook sets it; the form never shows it. */
export const EmployeeIdempotencyKeySchema = z
  .string({ message: "Kunci permintaan harus berupa teks" })
  .guid("Kunci permintaan tidak valid");

export const EmployeeGuidSchema = z.string({ message: "ID harus berupa teks" }).guid("ID tidak valid");

/** `YYYY-MM-DD`, a real calendar date. */
export const EmployeeDateSchema = z.iso.date("Tanggal tidak valid");

export const EmployeeReasonSchema = z
  .string({ message: "Alasan harus berupa teks" })
  .min(1, "Alasan wajib diisi")
  .max(500, "Alasan maksimal 500 karakter");

/** A form text field that may stay empty. The request carries `null` for an empty value (`emptyToNull`). */
export const optionalText = (label: string, max: number) =>
  z.string({ message: `${label} harus berupa teks` }).max(max, `${label} maksimal ${max} karakter`);

/** An empty optional form value becomes `null` on the wire; a missing key stays `undefined`. */
export const emptyToNull = (value: string | undefined): string | null | undefined =>
  value === undefined ? undefined : value === "" ? null : value;

/** An update body needs at least one field (`minProperties: 1` in the contract). */
export const hasChangedField = (value: object): boolean => Object.values(value).some((field) => field !== undefined);
export const CHANGED_FIELD_MESSAGE = "Ubah minimal satu kolom";
