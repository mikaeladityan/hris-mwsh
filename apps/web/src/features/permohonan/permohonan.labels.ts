// UI wording of the permohonan screens (permohonan ui.md → Names, DS-W06 to DS-W11). The enum codes never show.
import type { AttendanceRequestKindDTO, PermohonanInboxItemKindDTO, PermohonanInboxLevelDTO, PermohonanKindDTO, PermohonanStatusDTO, PermohonanStepStatusDTO } from "@/lib/contract-types";

export const KIND_LABELS: Record<PermohonanKindDTO, string> = {
    TIME_OFF: "Cuti dan Izin",
    DAY_CHANGE: "Ubah Hari Kerja",
    ATTENDANCE: "Perbaikan Absensi",
    CANCELLATION: "Pembatalan",
};

/** The kind of a queue row: the four kinds of a request and the overtime order item of the source `overtime`. */
export const INBOX_KIND_LABELS: Record<PermohonanInboxItemKindDTO, string> = { ...KIND_LABELS, OVERTIME_ORDER: "Perintah Lembur" };

/** `level` of a row of the tab `Tim Saya`. */
export const INBOX_LEVEL_LABELS: Record<PermohonanInboxLevelDTO, string> = { DIRECT: "Langsung", INDIRECT: "Tidak langsung" };

export const STATUS_LABELS: Record<PermohonanStatusDTO, string> = {
    PENDING: "Menunggu",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    CANCELLED: "Dibatalkan",
    EXPIRED: "Kedaluwarsa",
};

/** The status chips of the own list (ui.md: Semua, Menunggu, Disetujui, Ditolak). */
export const STATUS_FILTERS: ReadonlyArray<{ value: PermohonanStatusDTO | undefined; label: string }> = [
    { value: undefined, label: "Semua" },
    { value: "PENDING", label: "Menunggu" },
    { value: "APPROVED", label: "Disetujui" },
    { value: "REJECTED", label: "Ditolak" },
];

export const STEP_STATUS_LABELS: Record<PermohonanStepStatusDTO, string> = {
    WAITING: "Menunggu",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    SKIPPED: "Dilewati",
    EXPIRED: "Kedaluwarsa",
    CANCELLED: "Dibatalkan",
};

export const DAY_PART_LABELS = { FULL: "Penuh", MORNING: "Pagi", AFTERNOON: "Siang" } as const;
export const DAY_CHANGE_LABELS = { DAY_OFF: "Libur", CUSTOM_HOURS: "Jam kerja khusus" } as const;

/** The sub-kinds of an attendance fix (`attendance_kinds` of the form options). */
export const ATTENDANCE_KIND_LABELS: Record<AttendanceRequestKindDTO, string> = {
    FORGOT_CLOCK_IN: "Lupa absen masuk",
    FORGOT_CLOCK_OUT: "Lupa absen pulang",
    DEVICE_OR_NETWORK_FAILURE: "Perangkat atau jaringan bermasalah",
    LATE_REASON: "Alasan terlambat",
    EARLY_LEAVE_REASON: "Alasan pulang lebih awal",
    OUT_OF_ZONE_REVIEW: "Absen di luar area",
};

/** The kinds of the create form. */
export const FORM_KIND_OPTIONS = [
    { value: "TIME_OFF", label: KIND_LABELS.TIME_OFF },
    { value: "DAY_CHANGE", label: KIND_LABELS.DAY_CHANGE },
    { value: "ATTENDANCE", label: KIND_LABELS.ATTENDANCE },
] as const;

/** Status chip classes: text carries the meaning, colour never alone (DS-A05). */
export const STATUS_CLASSES: Record<PermohonanStatusDTO, string> = {
    PENDING: "border-warning/40 bg-warning/10 text-warning",
    APPROVED: "border-success/40 bg-success/10 text-success",
    REJECTED: "border-destructive/40 bg-destructive/10 text-destructive",
    CANCELLED: "border-border bg-muted text-muted-foreground",
    EXPIRED: "border-border bg-muted text-muted-foreground",
};

export const BACKDATE_MESSAGE = "Tanggal mulai melewati batas. Hubungi HR untuk membuat permohonan ini.";
export const FILE_REQUIRED_MESSAGE = "Lampiran wajib untuk permohonan ini.";
