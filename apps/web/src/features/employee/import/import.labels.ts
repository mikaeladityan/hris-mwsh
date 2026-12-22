import type { ResponseEmployeeImportBatchDTO, ResponseEmployeeImportConfigDTO } from "@/lib/contract-types";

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

/** The reference of a batch: "IMP-" and the first 8 characters of its id (`IMP-3F9A12BC`). The contract has no reference field. */
export const importReference = (id: string): string => `IMP-${id.slice(0, 8).toUpperCase()}`;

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
