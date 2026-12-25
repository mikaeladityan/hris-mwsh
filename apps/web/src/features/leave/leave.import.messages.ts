import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { apiErrorCode, ApiClientError } from "@/lib/api-error";
import type { LeaveAdjustmentIssueCodeDTO } from "@/lib/contract-types";

/** The platform issue code that the contract enum of the module leaves out (`FORMULA_CHARACTER`). */
type LeaveIssueCode = LeaveAdjustmentIssueCodeDTO | "FORMULA_CHARACTER";

/**
 * One Indonesian text for each issue code (leave ui.md → Upload wizard, DS-W03). `Record` over the contract enum makes a new
 * code a type error until it has a text; a test reads the enum of the spec too. An unknown number and a number out of the
 * company access list share one text, so the file never reveals another company (S05, BR17).
 */
export const LEAVE_IMPORT_MESSAGES: Readonly<Record<LeaveIssueCode, string>> = {
    REQUIRED_MISSING: "Kolom wajib masih kosong",
    EMPLOYEE_NOT_FOUND: "Nomor karyawan tidak ditemukan",
    EMPLOYEE_INACTIVE: "Karyawan tidak aktif",
    DUPLICATE_EMPLOYEE: "Nomor muncul lebih dari sekali",
    DAYS_INVALID: "Hari harus berupa angka",
    DAYS_STEP: "Hari harus kelipatan 0,5",
    DAYS_ZERO: "Hari tidak boleh 0",
    SELF_ADJUST: "Tidak dapat menyesuaikan nomor sendiri",
    WOULD_GO_NEGATIVE: "Saldo akan kurang dari 0",
    FORMULA_CHARACTER: "Sel diawali tanda = + - atau @. Hapus tanda itu",
};

/** The texts of the error codes of the upload and the execute (leave ui.md → States). */
export const LEAVE_IMPORT_ERROR_MESSAGES: Readonly<Record<string, string>> = {
    IMPORT_FILE_INVALID: "Berkas tidak dapat dibaca",
    IMPORT_HEADER_INVALID: "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang",
    IMPORT_FILE_TOO_LARGE: "Berkas melebihi 5 MiB",
    FILE_TOO_LARGE: "Berkas melebihi 5 MiB",
    PAYLOAD_TOO_LARGE: "Berkas melebihi 5 MiB",
    IMPORT_ROW_LIMIT: "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi",
    IMPORT_PREVIEW_EXPIRED: "Pratinjau kedaluwarsa. Unggah berkas lagi",
    // The API sends this code for a run that was executed and for an execute before the preview (`leave/api.md`).
    NOT_PREVIEWED: "Penyesuaian ini sudah dijalankan atau pratinjaunya belum dibuat. Periksa riwayat unggahan",
};

export const LEAVE_IMPORT_ALREADY_RUN_MESSAGE = "Penyesuaian ini sudah dijalankan.";

/** The `Alert` of a run that failed: a chunk can already be saved (leave ui.md → States). */
export const LEAVE_IMPORT_FAILED_TEXT = "Sebagian penyesuaian sudah tersimpan. Lihat riwayat unggahan.";

/** The text of a failed upload or execute: by the error code, then by the status, then the API message (DS-W09). */
export function leaveImportErrorText(error: unknown): string | null {
    if (!(error instanceof ApiClientError)) return null;
    if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
    const code = apiErrorCode(error);
    if (code !== undefined && code in LEAVE_IMPORT_ERROR_MESSAGES) return LEAVE_IMPORT_ERROR_MESSAGES[code] ?? null;
    if (error.status === 409) return LEAVE_IMPORT_ALREADY_RUN_MESSAGE;
    return error.message;
}
