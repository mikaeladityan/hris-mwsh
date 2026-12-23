import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { apiErrorCode, ApiClientError } from "@/lib/api-error";
import type { ScheduleAssignmentImportIssueCodeDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";

/** The platform issue code that the contract enum of the module leaves out (`FORMULA_CHARACTER`). */
type AssignmentIssueCode = ScheduleAssignmentImportIssueCodeDTO | "FORMULA_CHARACTER";

/**
 * One Indonesian text for each issue code (schedule/ui.md → Impor Penetapan, DS-W03). `Record` over the contract enum makes
 * a new code a type error until it has a text; a test reads the enum of the spec too.
 */
export const ASSIGNMENT_IMPORT_MESSAGES: Readonly<Record<AssignmentIssueCode, string>> = {
    REQUIRED_MISSING: "Kolom wajib masih kosong. Isi kolom ini.",
    COMPANY_NOT_FOUND: "Kode perusahaan tidak ditemukan. Periksa kolom COMPANY_CODE.",
    PATTERN_NOT_FOUND: "Pola kerja tidak ditemukan di perusahaan ini. Periksa kolom PATTERN_NAME.",
    LEVEL_INVALID: "Tingkat target tidak dikenal. Periksa kolom TARGET_LEVEL.",
    TARGET_REQUIRED: "Tingkat target ini butuh isi kolom TARGET.",
    TARGET_NOT_ALLOWED: "Tingkat target ini tidak memakai kolom TARGET. Kosongkan kolom TARGET.",
    TARGET_NOT_FOUND: "Target tidak ditemukan di perusahaan ini. Periksa kolom TARGET.",
    TARGET_AMBIGUOUS: "Kolom TARGET cocok dengan lebih dari satu data. Pakai kode yang unik.",
    TARGET_COMPANY_MISMATCH: "Target berada di perusahaan lain. Pakai target dari perusahaan di kolom COMPANY_CODE.",
    DATE_INVALID: "Tanggal tidak valid. Tulis dengan format YYYY-MM-DD.",
    DATE_BEGUN: "Tanggal mulai sudah lewat. Pilih tanggal yang belum dimulai.",
    PERIOD_INVALID: "Tanggal VALID_UNTIL harus setelah tanggal VALID_FROM.",
    OVERLAP_LIVE: "Periode ini bertabrakan dengan penetapan lain yang masih berlaku untuk target yang sama.",
    OVERLAP_IN_FILE: "Baris ini bertabrakan dengan baris lain di berkas untuk target yang sama.",
    FORMULA_CHARACTER: "Sel diawali tanda = + - atau @. Hapus tanda itu.",
};

/** The texts of the error codes of the upload and the execute. */
export const ASSIGNMENT_IMPORT_ERROR_MESSAGES: Readonly<Record<string, string>> = {
    IMPORT_FILE_INVALID: "Berkas tidak dapat dibaca sebagai CSV. Simpan ulang sebagai CSV, lalu unggah lagi.",
    IMPORT_HEADER_INVALID: "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang.",
    IMPORT_FILE_TOO_LARGE: "Berkas melebihi batas ukuran. Kecilkan berkas, lalu unggah lagi.",
    IMPORT_ROW_LIMIT: "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi.",
    IMPORT_NO_VALID_ROWS: "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang.",
    IMPORT_PREVIEW_EXPIRED: "Pratinjau kedaluwarsa. Unggah berkas lagi.",
};

export const ASSIGNMENT_IMPORT_ALREADY_RUN_MESSAGE = "Impor ini sudah dijalankan.";

/** The text of the confirm dialog (DS-M03, DS-W04). It always names both counts, also when the invalid count is 0. */
export const assignmentImportConfirmText = (valid: number, invalid: number): string =>
    `${formatNumber(valid)} baris valid akan dibuat sebagai penetapan pola. ${formatNumber(invalid)} baris tidak valid tidak ikut.`;

/** The text of a failed upload or execute: by the error code, then by the status, then the API message (DS-W09). */
export function assignmentImportErrorText(error: unknown): string | null {
    if (!(error instanceof ApiClientError)) return null;
    if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
    const code = apiErrorCode(error);
    if (code !== undefined && code in ASSIGNMENT_IMPORT_ERROR_MESSAGES) return ASSIGNMENT_IMPORT_ERROR_MESSAGES[code] ?? null;
    if (error.status === 409) return ASSIGNMENT_IMPORT_ALREADY_RUN_MESSAGE;
    return error.message;
}
