// UI words of the overtime screens (overtime ui.md → Names). The enum types come from the contract (FU07).
import type {
    OvertimeCompensationDTO,
    OvertimeDayTypeDTO,
    OvertimeHolidaySourceDTO,
    OvertimeHolidayStatusDTO,
    OvertimeListTabDTO,
    OvertimeOrderStatusDTO,
    OvertimeOwnChipDTO,
    OvertimeRealizationStatusDTO,
    OvertimeStepStatusDTO,
} from "@/lib/contract-types";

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

/** The tabs of `/lembur/verifikasi` and `/lembur/hari-libur`. The two lists share the tab keys of the contract. */
export const VERIFY_TABS: ReadonlyArray<{ value: OvertimeListTabDTO; label: string }> = [
    { value: "pending", label: "Perlu Verifikasi" },
    { value: "done", label: "Selesai" },
];
export const HOLIDAY_TABS: ReadonlyArray<{ value: OvertimeListTabDTO; label: string }> = [
    { value: "pending", label: "Perlu Divalidasi" },
    { value: "done", label: "Selesai" },
];

export const REALIZATION_STATUS_LABELS: Record<OvertimeRealizationStatusDTO, string> = {
    PROPOSED: "Perlu Verifikasi",
    VERIFIED: "Terverifikasi",
};
export const REALIZATION_STATUS_CLASSES: Record<OvertimeRealizationStatusDTO, string> = {
    PROPOSED: "border-warning/40 bg-warning/10 text-warning",
    VERIFIED: "border-success/40 bg-success/10 text-success",
};

export const HOLIDAY_SOURCE_LABELS: Record<OvertimeHolidaySourceDTO, string> = {
    ROSTER: "Jadwal",
    ORDER: "Perintah Lembur",
};

export const HOLIDAY_STATUS_LABELS: Record<OvertimeHolidayStatusDTO, string> = {
    PROPOSED: "Perlu Divalidasi",
    APPROVED: "Disetujui",
    REFUSED: "Ditolak",
};
export const HOLIDAY_STATUS_CLASSES: Record<OvertimeHolidayStatusDTO, string> = {
    PROPOSED: "border-warning/40 bg-warning/10 text-warning",
    APPROVED: "border-success/40 bg-success/10 text-success",
    REFUSED: "border-destructive/40 bg-destructive/10 text-destructive",
};

export const STEP_STATUS_LABELS: Record<OvertimeStepStatusDTO, string> = {
    WAITING: "Menunggu",
    PENDING: "Menunggu Keputusan",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    SKIPPED: "Dilewati",
};
