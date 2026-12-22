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
