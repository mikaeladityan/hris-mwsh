import type { Schema } from "@/lib/contract-types";

/** Status pill styles of a calendar (DS-C08 semantic map). */
export const CALENDAR_ACTIVE_STYLES: Record<"active" | "inactive", string> = {
    active: "border-success/25 bg-success/10 text-success",
    inactive: "border-border bg-muted text-muted-foreground",
};

export const CALENDAR_ACTIVE_LABELS: Record<"active" | "inactive", string> = { active: "Aktif", inactive: "Nonaktif" };

/** Toast of a refused deactivation (`calendar/ui.md` → List, C-AC2). */
export const CALENDAR_IN_USE_MESSAGE = "Kalender masih dipakai. Lepas lokasi atau pilih kalender default lain dulu.";
export const NAME_TAKEN_MESSAGE = "Nama kalender sudah dipakai.";
export const DEFAULT_EXISTS_MESSAGE = "Perusahaan sudah punya kalender default.";
/** 409 `ASSIGNMENT_OVERLAP` of "Tautkan Lokasi" (C-AC19). */
export const ASSIGNMENT_OVERLAP_MESSAGE = "Lokasi sudah punya kalender di periode ini.";

export const CALENDAR_EFFECT_LABELS: Record<Schema<"CalendarEffect">, string> = {
    OFF: "Libur",
    WORK: "Masuk",
    HALF: "Setengah Hari",
};

export const CALENDAR_ORIGIN_LABELS: Record<Schema<"CalendarEntryOrigin">, string> = {
    SOURCE: "Sumber",
    MANUAL: "Manual",
};

export const CALENDAR_ENTRY_STATUS_LABELS: Record<Schema<"CalendarEntryStatus">, string> = {
    LIVE: "Berlaku",
    CANCELLED: "Dibatalkan",
};

export const CALENDAR_ASSIGNMENT_STATUS_LABELS: Record<Schema<"CalendarAssignmentStatus">, string> = {
    ACTIVE: "Berlaku",
    UPCOMING: "Akan Berlaku",
    CLOSED: "Ditutup",
};

export const CALENDAR_ASSIGNMENT_STATUS_STYLES: Record<Schema<"CalendarAssignmentStatus">, string> = {
    ACTIVE: "border-success/25 bg-success/10 text-success",
    UPCOMING: "border-info/25 bg-info/10 text-info",
    CLOSED: "border-border bg-muted text-muted-foreground",
};

export const CALENDAR_ENTRY_STATUS_STYLES: Record<Schema<"CalendarEntryStatus">, string> = {
    LIVE: "border-success/25 bg-success/10 text-success",
    CANCELLED: "border-border bg-muted text-muted-foreground",
};

// ── Change request (T35) ──────────────────────────────────────────────────────
/** The maker of a request with the origin SYNC: the system, not a person (C-AC37, C-AC60). */
export const SYSTEM_MAKER_LABEL = "Sistem (sinkronisasi)";

export const CHANGE_STATUS_LABELS: Record<Schema<"CalendarChangeStatus">, string> = {
    PENDING: "Menunggu",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    EXPIRED: "Kedaluwarsa",
    CANCELLED: "Dibatalkan",
    SUPERSEDED: "Digantikan",
};

export const CHANGE_STATUS_STYLES: Record<Schema<"CalendarChangeStatus">, string> = {
    PENDING: "border-warning/25 bg-warning/10 text-warning",
    APPROVED: "border-success/25 bg-success/10 text-success",
    REJECTED: "border-destructive/25 bg-destructive/10 text-destructive",
    EXPIRED: "border-border bg-muted text-muted-foreground",
    CANCELLED: "border-border bg-muted text-muted-foreground",
    SUPERSEDED: "border-border bg-muted text-muted-foreground",
};

/** The `Alert` text of a request that ended without a decision (C-AC54, C-AC65, C-AC68). */
export const CHANGE_ENDED_ALERTS: Partial<Record<Schema<"CalendarChangeStatus">, string>> = {
    SUPERSEDED: "Digantikan oleh sinkronisasi terbaru.",
    EXPIRED: "Kedaluwarsa karena tanggal sudah dimulai.",
    CANCELLED: "Dibatalkan oleh pengaju.",
};

export const CHANGE_ACTION_LABELS: Record<Schema<"CalendarChangeAction">, string> = {
    ADD: "Tambah",
    MOVE: "Pindah",
    CHANGE: "Ubah",
    REMOVE: "Hapus",
};

export const CHANGE_STEP_STATUS_LABELS: Record<Schema<"CalendarStepStatus">, string> = {
    WAITING: "Menunggu",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    SKIPPED: "Dilewati",
    EXPIRED: "Kedaluwarsa",
};

export const CALENDAR_SOURCE_DAY_KIND_LABELS: Record<Schema<"CalendarSourceDayKind">, string> = {
    NATIONAL_HOLIDAY: "Libur Nasional",
    COLLECTIVE_LEAVE: "Cuti Bersama",
};

export const CHANGE_SCOPE_LABELS: Record<Schema<"CalendarChangeScope">, string> = {
    waiting_me: "Menunggu Saya",
    mine: "Saya Ajukan",
    decided: "Selesai",
};

export const CHANGE_SCOPE_EMPTY: Record<Schema<"CalendarChangeScope">, string> = {
    waiting_me: "Tidak ada perubahan yang menunggu Anda.",
    mine: "Anda belum mengajukan perubahan.",
    decided: "Belum ada perubahan yang selesai.",
};

/** The text of a refused decision, by the 409 code of endpoints 11 to 13 (C-AC14, C-AC15, C-AC54, C-AC66). */
export const CHANGE_DECISION_ERRORS: Record<string, string> = {
    CHANGE_EXPIRED: "Permintaan sudah kedaluwarsa karena tanggalnya sudah dimulai. Tidak ada yang diterapkan.",
    CHANGE_SUPERSEDED: "Permintaan sudah digantikan oleh sinkronisasi terbaru.",
    STEP_NOT_CURRENT: "Langkah ini bukan langkah yang sedang berjalan. Muat ulang halaman.",
    NOT_PENDING: "Permintaan sudah tidak menunggu keputusan.",
    CONFLICT: "Perubahan bertabrakan dengan isi kalender saat ini. Tidak ada yang diterapkan.",
    NOT_CANCELLABLE: "Permintaan sinkronisasi tidak punya pengaju, jadi tidak bisa dibatalkan.",
};

// ── Holiday source (T37) ──────────────────────────────────────────────────────
export const SOURCE_RUN_STATUS_LABELS: Record<Schema<"CalendarRunStatus">, string> = {
    QUEUED: "Antre",
    RUNNING: "Berjalan",
    SUCCEEDED: "Berhasil",
    FAILED: "Gagal",
    SKIPPED: "Dilewati",
};

export const SOURCE_RUN_STATUS_STYLES: Record<Schema<"CalendarRunStatus">, string> = {
    QUEUED: "border-info/25 bg-info/10 text-info",
    RUNNING: "border-info/25 bg-info/10 text-info",
    SUCCEEDED: "border-success/25 bg-success/10 text-success",
    FAILED: "border-destructive/25 bg-destructive/10 text-destructive",
    SKIPPED: "border-border bg-muted text-muted-foreground",
};

export const SOURCE_KIND_LABELS: Record<Schema<"CalendarSourceKind">, string> = { API: "API", CSV: "CSV" };

export const SOURCE_TRIGGER_LABELS: Record<Schema<"CalendarSourceTrigger">, string> = {
    SCHEDULE: "Terjadwal",
    MANUAL: "Manual",
    UPLOAD: "Unggah",
};

/** The `Alert` texts of `/calendar/source` (C-AC45, C-AC52). */
export const SOURCE_DISABLED_ALERT = "Sinkronisasi dimatikan di Pengaturan.";
export const SOURCE_NOT_CONFIGURED_ALERT = "Alamat sumber belum diatur. Hubungi administrator sistem.";
export const SOURCE_FAILED_ALERT = "Sinkron terakhir gagal. Data lama tetap dipakai.";

/** The reason on the disabled "Sinkronkan" button (DS-B03). */
export const SOURCE_SYNC_DISABLED_REASON = "Sinkronisasi dimatikan atau alamat sumber belum diatur.";

/** The text of a refused "Sinkronkan", by the 409 code of endpoint 16 (C-AC45, C-AC51). */
export const SOURCE_RUN_ERRORS: Record<string, string> = {
    SYNC_DISABLED: SOURCE_DISABLED_ALERT,
    SYNC_RUNNING: "Sinkronisasi sedang berjalan. Tunggu sampai selesai.",
};

/** The text of a refused CSV upload, by the 409 code of endpoint 18 (C-AC49). */
export const SOURCE_CSV_ERRORS: Record<string, string> = {
    SYNC_RUNNING: "Sinkronisasi sedang berjalan. Unggah lagi setelah selesai.",
};

export const SOURCE_CSV_TOO_LARGE_MESSAGE = "Berkas CSV maksimal 64 KB.";
