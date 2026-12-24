import { apiErrorCode, type ApiClientError } from "@/lib/api-error";
import { IMPORT_RATE_LIMIT_MESSAGE } from "./import-messages";

// The texts of the upload and execute errors of a module import page (settings/ui.md → Import, States). One channel: the wizard shows them inline.

export const IMPORT_EXECUTE_CONFLICT_MESSAGE = "Impor ini sudah dijalankan.";
export const IMPORT_PREVIEW_EXPIRED_MESSAGE = "Pratinjau kedaluwarsa. Unggah berkas lagi.";
export const IMPORT_RUN_GONE_MESSAGE = "Sesi impor tidak ditemukan atau sudah kedaluwarsa. Unggah berkas lagi.";

/** The issue codes that every import can answer: the platform formula guard, and a key that exists (a warning). */
export const COMMON_IMPORT_ISSUE_MESSAGES: Readonly<Record<string, string>> = {
  FORMULA_CHARACTER: "Sel diawali + atau -. Hapus karakter itu dari sel.",
  KEY_EXISTS: "Data dengan kunci ini sudah ada. Baris dilewati atau diperbarui menurut mode.",
};

/**
 * The Indonesian text of the four file codes of the platform reader (import-platform api.md §1). The API message of these
 * codes is English, so a module that adopts the map shows this text. `IMPORT_FILE_TOO_LARGE` also covers the column count
 * and the cell length, so its text names them (employee BR61).
 */
export const IMPORT_FILE_ERROR_MESSAGES = {
  IMPORT_FILE_INVALID: "Berkas tidak dapat dibaca sebagai CSV. Simpan ulang sebagai CSV, lalu unggah lagi.",
  IMPORT_HEADER_INVALID: "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang.",
  IMPORT_FILE_TOO_LARGE: "Berkas melebihi batas ukuran, 100 kolom, atau 4.096 byte per sel. Kecilkan berkas, lalu unggah lagi.",
  IMPORT_ROW_LIMIT: "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi.",
} as const satisfies Readonly<Record<string, string>>;

export type ImportFileErrorCode = keyof typeof IMPORT_FILE_ERROR_MESSAGES;

/** The text of an upload (preview) error. A file code shows its Indonesian map text, because the API message of these codes is English. */
export function importUploadErrorMessage(error: ApiClientError): string {
  if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
  const code = apiErrorCode(error);
  if (code && Object.hasOwn(IMPORT_FILE_ERROR_MESSAGES, code)) return IMPORT_FILE_ERROR_MESSAGES[code as ImportFileErrorCode];
  return error.message;
}

/** The text of an execute error, by the check order of the API (BR59). */
export function importExecuteErrorMessage(error: ApiClientError): string {
  if (error.status === 409) return IMPORT_EXECUTE_CONFLICT_MESSAGE;
  if (error.status === 400 && apiErrorCode(error) === "IMPORT_PREVIEW_EXPIRED") return IMPORT_PREVIEW_EXPIRED_MESSAGE;
  if (error.status === 404) return IMPORT_RUN_GONE_MESSAGE;
  if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
  return error.message;
}
