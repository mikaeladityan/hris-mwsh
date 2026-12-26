import { z } from "zod";

// Field pieces that several Settings forms share. They copy the bounds of
// packages/contract/openapi/components/settings.yaml. Messages are Indonesian (FU08).

/** One key per form submission (S11). The web hook sets it; the form never shows it. */
export const SettingsIdempotencyKeySchema = z
  .string({ message: "Kunci permintaan harus berupa teks" })
  .guid("Kunci permintaan tidak valid");

export const SettingsGuidSchema = z.string({ message: "ID harus berupa teks" }).guid("ID tidak valid");

/** The scope levels of a Settings value: the values of the contract enum `SettingsScopeLevel`. */
export const SCOPE_LEVELS = ["global", "company", "location", "division", "position", "employee_type", "leave_type", "employee"] as const;

/** `YYYY-MM-DD`, a real calendar date. */
export const SettingsDateSchema = z.iso.date("Tanggal tidak valid");

export const SettingsReasonSchema = z
  .string({ message: "Alasan harus berupa teks" })
  .min(1, "Alasan wajib diisi")
  .max(500, "Alasan maksimal 500 karakter");

export const SettingsNoteSchema = z
  .string({ message: "Catatan harus berupa teks" })
  .min(1, "Catatan tidak boleh kosong")
  .max(500, "Catatan maksimal 500 karakter");

/** Upper case letters, digits, `_` and `-`, 1 to 20 characters (companies, locations, list items). */
export const SettingsCodeSchema = z
  .string({ message: "Kode harus berupa teks" })
  .regex(/^[A-Z0-9_-]{1,20}$/, "Kode: huruf besar, angka, _ atau -, 1–20 karakter");

export const SettingsNameSchema = z
  .string({ message: "Nama harus berupa teks" })
  .min(1, "Nama wajib diisi")
  .max(200, "Nama maksimal 200 karakter");

/** An update body needs at least one field (`minProperties: 1` in the contract). */
export const hasChangedField = (value: object): boolean => Object.values(value).some((field) => field !== undefined);
export const CHANGED_FIELD_MESSAGE = "Ubah minimal satu kolom";
