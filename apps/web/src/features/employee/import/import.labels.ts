import type {
    EmployeeImportIssueCodeDTO,
    ResponseEmployeeImportBatchDTO,
    ResponseEmployeeImportConfigDTO,
    ResponseEmployeeImportRowDTO,
} from "@/lib/contract-types";
import type { QueryEmployeeImportRowDTO } from "@hris/shared/employee/employee-import-query.schema";

/** The Indonesian name of each import column (`employee/ui.md` → Import wizard, step 1). The keys follow the contract enum. */
export type ImportColumnKey = ResponseEmployeeImportConfigDTO["columns"][number]["key"];

export const IMPORT_COLUMN_LABELS: Readonly<Record<ImportColumnKey, string>> = {
    company_code: "Kode Perusahaan",
    employee_number: "Nomor Karyawan",
    full_name: "Nama Lengkap",
    preferred_name: "Nama Panggilan",
    email: "Email",
    join_date: "Tanggal Masuk",
    resign_date: "Tanggal Keluar",
    birth_date: "Tanggal Lahir",
    birth_place: "Tempat Lahir",
    gender: "Jenis Kelamin",
    religion: "Agama",
    marital_status: "Status Pernikahan",
    blood_type: "Golongan Darah",
    nik: "NIK",
    phone: "Telepon",
    personal_email: "Email Pribadi",
    address_id_card: "Alamat KTP",
    address_residential: "Alamat Domisili",
    division: "Divisi",
    position: "Posisi",
    location_code: "Kode Lokasi",
    employee_type: "Tipe Karyawan",
    work_arrangement: "Mode Kerja",
    manager_number: "Nomor Atasan",
    grade: "Grade",
    employee_class: "Kelas",
    job_level: "Level Jabatan",
};

/** One fixed list of the import: the texts that the importer maps to a stored value (README → Import revision r2, value table). */
export type ImportFixedList = { id: string; title: string; entries: readonly { stored: string; texts: readonly string[] }[] };

/** The lists are fixed in code, like gender; the matching ignores case and edge spaces. Text outside the table is a warning. */
export const IMPORT_FIXED_LISTS: readonly ImportFixedList[] = [
    {
        id: "religion",
        title: "Agama",
        entries: [
            { stored: "ISLAM", texts: ["Islam", "Muslim", "Moslem"] },
            { stored: "CHRISTIAN", texts: ["Kristen", "Protestan", "Christian", "Protestant"] },
            { stored: "CATHOLIC", texts: ["Katolik", "Catholic"] },
            { stored: "HINDU", texts: ["Hindu"] },
            { stored: "BUDDHIST", texts: ["Buddha", "Budha", "Buddhist"] },
            { stored: "CONFUCIAN", texts: ["Konghucu", "Khonghucu", "Confucius"] },
            { stored: "OTHERS", texts: ["Lainnya", "Other", "Others"] },
        ],
    },
    {
        id: "gender",
        title: "Jenis Kelamin",
        entries: [
            { stored: "MALE", texts: ["Laki-laki", "Laki laki", "Pria", "Male"] },
            { stored: "FEMALE", texts: ["Perempuan", "Wanita", "Female"] },
        ],
    },
    {
        id: "marital_status",
        title: "Status Pernikahan",
        entries: [
            { stored: "SINGLE", texts: ["Belum menikah", "Belum kawin", "Lajang", "Single"] },
            { stored: "MARRIED", texts: ["Menikah", "Kawin", "Married"] },
            { stored: "DIVORCED", texts: ["Cerai hidup", "Divorced"] },
            { stored: "WIDOWED", texts: ["Cerai mati", "Widow", "Widower", "Widowed"] },
        ],
    },
    {
        id: "blood_type",
        title: "Golongan Darah",
        entries: [{ stored: "A, B, AB, O", texts: ["A", "B", "AB", "O (tanda + atau - di belakang diabaikan)"] }],
    },
];

/** The status of a batch as the list and the batch page show it. */
export type ImportBatchStatus = ResponseEmployeeImportBatchDTO["status"];

export const IMPORT_STATUS_LABELS: Readonly<Record<ImportBatchStatus, string>> = {
    STAGED: "Belum Diajukan",
    SUBMITTED: "Menunggu Persetujuan",
    APPROVED: "Disetujui",
    PUBLISHING: "Sedang Dipublikasikan",
    PUBLISHED: "Selesai",
    REJECTED: "Ditolak",
    CANCELLED: "Dibatalkan",
    FAILED: "Gagal",
    EXPIRED: "Kedaluwarsa",
};

/** Colors come from the tokens of `styles.css` only (DS-C08): success, warning, destructive, and the neutral pair. */
export const IMPORT_STATUS_STYLES: Readonly<Record<ImportBatchStatus, string>> = {
    STAGED: "border-border bg-muted text-muted-foreground",
    SUBMITTED: "border-warning/25 bg-warning/10 text-warning",
    APPROVED: "border-success/25 bg-success/10 text-success",
    PUBLISHING: "border-warning/25 bg-warning/10 text-warning",
    PUBLISHED: "border-success/25 bg-success/10 text-success",
    REJECTED: "border-destructive/25 bg-destructive/10 text-destructive",
    CANCELLED: "border-border bg-muted text-muted-foreground",
    FAILED: "border-destructive/25 bg-destructive/10 text-destructive",
    EXPIRED: "border-border bg-muted text-muted-foreground",
};

type ImportIssue = ResponseEmployeeImportRowDTO["issues"][number];
/** The code list of the registered enum, not the item type: `ImportRowIssue.code` is a plain string (BR64). */
export type ImportIssueCode = EmployeeImportIssueCodeDTO;

/** One fixed Indonesian message per issue code (`employee/ui.md` → Import issue messages). A message never holds a cell value (BR28). */
export const IMPORT_ISSUE_MESSAGES: Readonly<Record<ImportIssueCode, string>> = {
    REQUIRED: "Wajib diisi",
    FORMULA_CHARACTER: "Tidak boleh diawali karakter rumus (=, +, -, @)",
    TOO_LONG: "Terlalu panjang",
    INVALID_VALUE: "Nilai tidak sesuai daftar yang diizinkan",
    INVALID_EMAIL: "Format email tidak valid",
    EMAIL_RESERVED_DOMAIN: "Domain email ini tidak boleh dipakai",
    EMAIL_TAKEN: "Email sudah dipakai akun lain",
    INVALID_DATE: "Tanggal harus berformat TTTT-BB-HH",
    RESIGN_BEFORE_JOIN: "Tanggal resign tidak boleh sebelum tanggal masuk",
    INVALID_PHONE: "Nomor telepon tidak valid",
    INVALID_NIK: "NIK harus 16 digit angka",
    INVALID_NUMBER_FORMAT: "Format nomor karyawan tidak valid",
    NUMBER_GENERATED_SHAPE: "Nomor karyawan menyerupai nomor otomatis",
    NUMBER_REPEATED_IN_FILE: "Nomor karyawan muncul lebih dari sekali di file",
    COMPANY_NOT_FOUND: "Perusahaan tidak ditemukan",
    DIVISION_NOT_FOUND: "Divisi tidak ditemukan",
    LOCATION_NOT_FOUND: "Lokasi tidak ditemukan",
    LOCATION_COMPANY_MISMATCH: "Lokasi bukan milik perusahaan baris ini",
    EMPLOYEE_TYPE_NOT_FOUND: "Tipe karyawan tidak ditemukan",
    WORK_ARRANGEMENT_NOT_FOUND: "Pola kerja tidak ditemukan",
    JABATAN_NOT_ASSIGNABLE: "Jabatan tidak dapat Anda berikan",
    JABATAN_CREATE_FORBIDDEN: "Anda tidak berhak membuat posisi atau jabatan baru",
    NEW_POSITION_LIMIT: "Jumlah posisi baru melebihi batas",
    NEW_POSITION: "Posisi baru akan dibuat",
    NEW_JABATAN: "Jabatan baru akan dibuat",
    VALUE_UNMAPPED: "Nilai tidak dikenali dan dikosongkan",
    MANAGER_NOT_FOUND: "Atasan tidak ditemukan; dikosongkan",
    POSSIBLE_DUPLICATE_PERSON: "Nama dan tanggal lahir sama dengan karyawan yang ada",
    USERNAME_NOT_GENERATED: "Nama kurang dari 3 huruf; username tidak dibuat dan perlu diatur manual",
};

const ISSUE_FALLBACK_TEXT = "Ada masalah pada kolom ini";

const isIssueCode = (code: string): code is ImportIssueCode => Object.hasOwn(IMPORT_ISSUE_MESSAGES, code);
const isColumnKey = (column: string): column is ImportColumnKey => Object.hasOwn(IMPORT_COLUMN_LABELS, column);

/**
 * "Kolom: pesan" for one issue. The text holds the column label and the fixed message, never the cell (AC54, AC55).
 * `code` and `column` are plain strings on the wire (BR64): an unknown code gets the fallback text, and a `null` or
 * unknown column gives the message alone.
 */
export const importIssueText = (issue: ImportIssue): string => {
    const message = isIssueCode(issue.code) ? IMPORT_ISSUE_MESSAGES[issue.code] : ISSUE_FALLBACK_TEXT;
    if (issue.column === null || !isColumnKey(issue.column)) return message;
    return `${IMPORT_COLUMN_LABELS[issue.column]}: ${message}`;
};

/** The status tabs of the row list; the value is the URL and API `state` filter. */
export type ImportRowFilter = NonNullable<QueryEmployeeImportRowDTO["state"]>;
export const IMPORT_ROW_FILTER_LABELS: Readonly<Record<ImportRowFilter, string>> = {
    all: "Semua",
    error: "Error",
    warning: "Peringatan",
    duplicate: "Duplikat",
    ready: "Siap",
};

export const IMPORT_ROW_STATE_LABELS: Readonly<Record<ResponseEmployeeImportRowDTO["state"], string>> = {
    READY: "Siap",
    DUPLICATE: "Duplikat",
    ERROR: "Error",
};

export const IMPORT_ROW_STATE_STYLES: Readonly<Record<ResponseEmployeeImportRowDTO["state"], string>> = {
    READY: "border-success/25 bg-success/10 text-success",
    DUPLICATE: "border-border bg-muted text-muted-foreground",
    ERROR: "border-destructive/25 bg-destructive/10 text-destructive",
};

export const IMPORT_SOURCE_LABELS: Readonly<Record<NonNullable<ResponseEmployeeImportBatchDTO["source_format"]>, string>> = {
    HRIS_TEMPLATE: "Templat HRIS",
    TALENTA: "Ekspor Talenta",
};

type ImportFailureCode = NonNullable<ResponseEmployeeImportBatchDTO["failed_code"]>;

/** One fixed Indonesian message per `failed_code` of a FAILED batch (`employee/ui.md` → Failure reason messages). Never a cell value. */
export const IMPORT_FAILURE_MESSAGES: Readonly<Record<ImportFailureCode, string>> = {
    ROW_INVALID: "Data baris tidak lagi memenuhi aturan: kolom wajib, format, atau data master.",
    EMAIL_TAKEN: "Email login baris ini sudah dipakai akun lain.",
    LOCATION_INVALID: "Lokasi baris ini tidak lagi valid untuk perusahaannya.",
    JABATAN_NOT_ASSIGNABLE: "Jabatan untuk divisi dan posisi baris ini tidak ada atau tidak dapat diberikan oleh pengunggah.",
    UPLOADER_UNAVAILABLE: "Akun pengunggah tidak ada atau tidak lagi punya izin impor.",
    SCOPE_LOST: "Pengunggah tidak lagi punya akses ke salah satu perusahaan dalam batch ini.",
    CONTENT_CHANGED: "Isi baris berubah setelah disetujui.",
    ROW_LIMIT: "Jumlah baris melebihi batas yang berlaku saat ini.",
    TIMEOUT: "Proses terlalu lama dan dihentikan. Unggah ulang file dengan baris lebih sedikit.",
    LOCK_TIMEOUT: "Sistem sedang sibuk dan proses dihentikan. Unggah ulang file nanti.",
    INTERNAL: "Terjadi kesalahan sistem. Hubungi administrator.",
    NUMBER_TAKEN: "Nomor karyawan dari file ini sudah dipakai karyawan lain.",
    JABATAN_CREATE_FORBIDDEN: "Pengunggah tidak lagi punya izin membuat posisi atau jabatan.",
};

export const IMPORT_NEW_POSITION_NOTE = "Posisi yang belum ada akan dibuat di divisi yang sudah ada.";

/** The two Talenta parameters (`ui.md` → Parameters of a Talenta file). */
export const IMPORT_TALENTA_PARAMS_REASON = "Pilih perusahaan dan mode kerja untuk file Talenta sebelum mengunggah.";

/** Bytes → "5 MiB" (whole mebibytes) or "512 KiB". The limit comes from the config, never from a constant. */
export function formatImportFileLimit(bytes: number): string {
    const mib = bytes / (1024 * 1024);
    if (mib >= 1) return `${Number.isInteger(mib) ? mib : mib.toFixed(1)} MiB`;
    return `${Math.max(1, Math.round(bytes / 1024))} KiB`;
}

/** The row limit with the Indonesian thousands separator: "1.000 baris". */
export const formatImportRowLimit = (rows: number): string => `${new Intl.NumberFormat("id-ID").format(rows)} baris`;
