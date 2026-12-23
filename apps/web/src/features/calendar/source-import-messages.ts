import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { apiErrorCode, ApiClientError } from "@/lib/api-error";
import type { SourceImportIssueCodeDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";

/** The platform issue code that the contract enum of the module leaves out (`FORMULA_CHARACTER`). */
type SourceIssueCode = SourceImportIssueCodeDTO | "FORMULA_CHARACTER";

/**
 * One Indonesian text for each issue code (calendar/ui.md → Source import messages, DS-W03). `Record` over the contract enum
 * makes a new code a type error until it has a text; a test checks the enum of the spec too (C-AC87).
 */
export const SOURCE_IMPORT_MESSAGES: Readonly<Record<SourceIssueCode, string>> = {
    REQUIRED_MISSING: "Kolom wajib masih kosong. Isi kolom ini.",
    DATE_INVALID: "Tanggal tidak valid. Tulis dengan format YYYY-MM-DD.",
    YEAR_OUT_OF_RANGE: "Tahun harus antara 2000 dan 2100.",
    KIND_INVALID: "Jenis hari harus NATIONAL_HOLIDAY atau COLLECTIVE_LEAVE.",
    NAME_INVALID: "Nama harus 1 sampai 200 karakter.",
    DUPLICATE_DATE: "Tanggal ini muncul dua kali. Hapus salah satu baris.",
    YEAR_TOO_MANY_DAYS: "Tahun ini punya lebih dari 100 hari. Periksa berkas.",
    FORMULA_CHARACTER: "Sel diawali tanda = + - atau @. Hapus tanda itu.",
};

/** The texts of the error codes of the upload and the execute. */
export const SOURCE_IMPORT_ERROR_MESSAGES: Readonly<Record<string, string>> = {
    IMPORT_FILE_INVALID: "Berkas tidak dapat dibaca sebagai CSV. Simpan ulang sebagai CSV, lalu unggah lagi.",
    IMPORT_HEADER_INVALID: "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang.",
    IMPORT_FILE_TOO_LARGE: "Berkas melebihi batas ukuran. Kecilkan berkas, lalu unggah lagi.",
    IMPORT_ROW_LIMIT: "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi.",
    IMPORT_NO_VALID_ROWS: "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang.",
    IMPORT_PREVIEW_EXPIRED: "Pratinjau kedaluwarsa. Unggah berkas lagi.",
    IMPORT_HAS_ERRORS: "Berkas masih punya baris galat. Perbaiki berkas, lalu unggah ulang.",
    SYNC_RUNNING: "Sinkronisasi sedang berjalan. Tunggu sampai selesai.",
};

export const SOURCE_IMPORT_ALREADY_RUN_MESSAGE = "Impor ini sudah dijalankan.";

/** The text of the confirm dialog (DS-M03, DS-W04). It always names both counts, also when the error count is 0 (C-AC87). */
export const sourceImportConfirmText = (days: number, years: number, invalid: number): string =>
    `${formatNumber(days)} hari dari ${formatNumber(years)} tahun akan disimpan sebagai data sumber. ${formatNumber(invalid)} baris galat.`;

/** The text of a failed upload or execute: by the error code, then by the status, then the API message (DS-W09). */
export function sourceImportErrorText(error: unknown): string | null {
    if (!(error instanceof ApiClientError)) return null;
    if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
    const code = apiErrorCode(error);
    if (code !== undefined && code in SOURCE_IMPORT_ERROR_MESSAGES) return SOURCE_IMPORT_ERROR_MESSAGES[code] ?? null;
    if (error.status === 409) return SOURCE_IMPORT_ALREADY_RUN_MESSAGE;
    return error.message;
}
