import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { apiErrorCode, ApiClientError } from "@/lib/api-error";
import type { EntryImportIssueCodeDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";

/** The platform issue code that the contract enum of the module leaves out (`FORMULA_CHARACTER`). */
type EntryIssueCode = EntryImportIssueCodeDTO | "FORMULA_CHARACTER";

/**
 * One Indonesian text for each issue code (ui.md → Import messages, DS-W03). `Record` over the contract enum makes a new code
 * a type error until it has a text; a test checks the enum of the spec too (C-AC70 to C-AC77).
 */
export const ENTRY_IMPORT_MESSAGES: Readonly<Record<EntryIssueCode, string>> = {
    REQUIRED_MISSING: "Kolom wajib masih kosong. Isi kolom ini.",
    COMPANY_NOT_FOUND: "Kode perusahaan tidak ditemukan. Periksa kolom COMPANY_CODE.",
    CALENDAR_NOT_FOUND: "Kalender tidak ditemukan di perusahaan ini. Periksa kolom CALENDAR_NAME.",
    LOCATION_NOT_FOUND: "Kode lokasi tidak ditemukan di perusahaan ini. Periksa kolom LOCATION_CODE.",
    TARGET_MISMATCH: "Kalender dan lokasi menunjuk kalender yang berbeda. Kosongkan salah satu kolom.",
    NO_CALENDAR: "Perusahaan belum punya kalender default. Isi CALENDAR_NAME atau buat kalender default.",
    DATE_INVALID: "Tanggal tidak valid. Tulis dengan format YYYY-MM-DD.",
    DATE_BEGUN: "Tanggal sudah dimulai di salah satu lokasi. Pilih tanggal yang belum dimulai.",
    EFFECT_INVALID: "Efek harus OFF, WORK, atau HALF.",
    DAY_TYPE_INVALID: "Kode jenis hari tidak ada atau tidak aktif.",
    EMPLOYEE_TYPE_INVALID: "Kode tipe karyawan tidak ada. Pisahkan beberapa kode dengan tanda |.",
    NAME_INVALID: "Nama harus 1 sampai 100 karakter.",
    TIME_INVALID: "Jam tidak valid. Tulis dengan format HH:MM.",
    TIME_REQUIRED: "Setengah hari butuh jam mulai, jam selesai, atau keduanya.",
    TIME_NOT_ALLOWED: "Jam hanya boleh diisi untuk efek HALF. Kosongkan jam.",
    TIME_ORDER: "Jam mulai harus lebih awal dari jam selesai.",
    DUPLICATE_IN_FILE: "Baris ini mengulang kalender, tanggal, dan tipe karyawan dari baris lain.",
    ENTRY_EXISTS: "Tanggal ini sudah punya hari aktif untuk tipe karyawan yang sama.",
    FORMULA_CHARACTER: "Sel diawali tanda = + - atau @. Hapus tanda itu.",
    ITEM_LIMIT: "Baris ini melebihi batas baris per permintaan untuk kalender ini. Unggah baris ini dalam impor berikutnya.",
    NO_APPROVAL_FLOW: "Perusahaan ini belum punya alur persetujuan. Hubungi administrator Pengaturan.",
    LOCATION_SHARED_CALENDAR: "Kalender ini dipakai beberapa lokasi. Hari ini berlaku untuk semuanya.",
};

/** The texts of the error codes of the upload and the execute (ui.md → Import messages, last paragraph). */
export const ENTRY_IMPORT_ERROR_MESSAGES: Readonly<Record<string, string>> = {
    IMPORT_FILE_INVALID: "Berkas tidak dapat dibaca sebagai CSV. Simpan ulang sebagai CSV, lalu unggah lagi.",
    IMPORT_HEADER_INVALID: "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang.",
    IMPORT_FILE_TOO_LARGE: "Berkas melebihi batas ukuran. Kecilkan berkas, lalu unggah lagi.",
    IMPORT_ROW_LIMIT: "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi.",
    IMPORT_NO_VALID_ROWS: "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang.",
    IMPORT_PREVIEW_EXPIRED: "Pratinjau kedaluwarsa. Unggah berkas lagi.",
};

export const ENTRY_IMPORT_ALREADY_RUN_MESSAGE = "Impor ini sudah dijalankan.";

/** The text of the confirm dialog (DS-M03, DS-W04). It always names both counts, also when the error count is 0 (C-AC76). */
export const entryImportConfirmText = (valid: number, invalid: number): string =>
    `${formatNumber(valid)} baris valid akan diajukan sebagai permintaan perubahan kalender. ${formatNumber(invalid)} baris galat tidak ikut.`;

/** The text of a failed upload or execute: by the error code, then by the status, then the API message (DS-W09). */
export function entryImportErrorText(error: unknown): string | null {
    if (!(error instanceof ApiClientError)) return null;
    if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
    const code = apiErrorCode(error);
    if (code !== undefined && code in ENTRY_IMPORT_ERROR_MESSAGES) return ENTRY_IMPORT_ERROR_MESSAGES[code] ?? null;
    if (error.status === 409) return ENTRY_IMPORT_ALREADY_RUN_MESSAGE;
    return error.message;
}
