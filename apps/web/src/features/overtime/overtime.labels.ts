// UI words of the overtime screens (overtime ui.md → Names). The enum types come from the contract (FU07).
import type { OvertimeCompensationDTO, OvertimeDayTypeDTO, OvertimeOrderStatusDTO, OvertimeOwnChipDTO, OvertimeStepStatusDTO } from "@/lib/contract-types";

/** The chips of the own list. `value` is the URL param; no value is `Semua` (the default `all`). */
export const OWN_CHIP_FILTERS: ReadonlyArray<{ value: Exclude<OvertimeOwnChipDTO, "all"> | undefined; label: string }> = [
    { value: undefined, label: "Semua" },
    { value: "to_accept", label: "Perlu Diterima" },
    { value: "active", label: "Aktif" },
    { value: "done", label: "Selesai" },
];

export const ORDER_STATUS_LABELS: Record<OvertimeOrderStatusDTO, string> = {
    PENDING: "Menunggu",
    APPROVED: "Disetujui",
    ACTIVE: "Aktif",
    REJECTED: "Ditolak",
    DECLINED: "Ditolak Karyawan",
    CANCELLED: "Dibatalkan",
    EXPIRED: "Kedaluwarsa",
};

export const ORDER_STATUS_CLASSES: Record<OvertimeOrderStatusDTO, string> = {
    PENDING: "border-warning/40 bg-warning/10 text-warning",
    APPROVED: "border-success/40 bg-success/10 text-success",
    ACTIVE: "border-success/40 bg-success/10 text-success",
    REJECTED: "border-destructive/40 bg-destructive/10 text-destructive",
    DECLINED: "border-destructive/40 bg-destructive/10 text-destructive",
    CANCELLED: "border-border bg-muted text-muted-foreground",
    EXPIRED: "border-border bg-muted text-muted-foreground",
};

export const DAY_TYPE_LABELS: Record<OvertimeDayTypeDTO, string> = {
    WORKDAY: "Hari Kerja",
    WEEKLY_REST: "Hari Istirahat Mingguan",
    PUBLIC_HOLIDAY: "Hari Libur Resmi",
};

export const COMPENSATION_LABELS: Record<OvertimeCompensationDTO, string> = {
    PAY: "Uang Lembur",
    COMP_LEAVE: "Cuti Pengganti",
};

export const STEP_STATUS_LABELS: Record<OvertimeStepStatusDTO, string> = {
    WAITING: "Menunggu",
    PENDING: "Menunggu Keputusan",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    SKIPPED: "Dilewati",
};
