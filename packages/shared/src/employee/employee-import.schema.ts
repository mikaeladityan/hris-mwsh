import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";

// Form schemas of the employee import (docs/modules/employee/ui.md → Forms). Zod is for forms only: the wire
// types come from `@hris/contract`. Messages are Indonesian (FU08). The file checks are UX only: the API checks the
// size, the content type, and the headers again (BR24, BR26).

/** The file limit of BR24 (5 MiB). It copies `max_file_bytes` of the import config; the API is the authority. */
export const EMPLOYEE_IMPORT_MAX_FILE_BYTES = 5 * 1024 * 1024;

const ContentHashSchema = z
  .string({ message: "Hash isi harus berupa teks" })
  .min(1, "Hash isi wajib ada")
  .max(128, "Hash isi terlalu panjang");

// ----- Upload: one CSV file -----
// The form holds a browser `File`; the check reads only its name and size.
const isFileLike = (value: unknown): value is { name: string; size: number } =>
  typeof value === "object" &&
  value !== null &&
  typeof (value as { name?: unknown }).name === "string" &&
  typeof (value as { size?: unknown }).size === "number";

export const FormEmployeeImportUploadSchema = z.object({
  file: z
    .custom<{ name: string; size: number }>(isFileLike, "File wajib dipilih")
    .refine((file) => file.name.toLowerCase().endsWith(".csv"), "File harus berformat CSV")
    .refine((file) => file.size > 0, "File kosong")
    .refine((file) => file.size <= EMPLOYEE_IMPORT_MAX_FILE_BYTES, "File melebihi 5 MiB"),
  // A Talenta file needs both values (BR45). The screen shows them after it reads the headers; the API refuses a
  // Talenta file without them (400 `IMPORT_PARAMETERS_REQUIRED`).
  company_code: z.string({ message: "Kode perusahaan harus berupa teks" }).max(20, "Kode perusahaan maksimal 20 karakter").optional(),
  work_arrangement: z.string({ message: "Mode kerja harus berupa teks" }).max(100, "Mode kerja maksimal 100 karakter").optional(),
});
export type FormEmployeeImportUploadValues = z.input<typeof FormEmployeeImportUploadSchema>;

// ----- Submit: the hash that the screen read and the one check for all warnings (BR31, BR34) -----
export const RequestEmployeeImportSubmitSchema = z
  .object({
    content_hash: ContentHashSchema,
    warnings_acknowledged: z.boolean({ message: "Konfirmasi peringatan tidak valid" }),
  })
  .strict();
export type RequestEmployeeImportSubmitFormValues = z.input<typeof RequestEmployeeImportSubmitSchema>;

export const toRequestEmployeeImportSubmit = (values: z.output<typeof RequestEmployeeImportSubmitSchema>) =>
  ({
    content_hash: values.content_hash,
    warnings_acknowledged: values.warnings_acknowledged,
  }) satisfies ContractSchema<"RequestEmployeeImportSubmit">;

// ----- Approve (BR31) -----
export const RequestEmployeeImportApproveSchema = z.object({ content_hash: ContentHashSchema }).strict();
export type RequestEmployeeImportApproveFormValues = z.input<typeof RequestEmployeeImportApproveSchema>;

export const toRequestEmployeeImportApprove = (values: z.output<typeof RequestEmployeeImportApproveSchema>) =>
  ({ content_hash: values.content_hash }) satisfies ContractSchema<"RequestEmployeeImportApprove">;

// ----- Reject: a reason is required, at most 500 characters (BR31) -----
export const RequestEmployeeImportRejectSchema = z
  .object({
    reason: z
      .string({ message: "Alasan harus berupa teks" })
      .min(1, "Alasan wajib diisi")
      .max(500, "Alasan maksimal 500 karakter"),
  })
  .strict();
export type RequestEmployeeImportRejectFormValues = z.input<typeof RequestEmployeeImportRejectSchema>;

export const toRequestEmployeeImportReject = (values: z.output<typeof RequestEmployeeImportRejectSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestEmployeeImportReject">;
