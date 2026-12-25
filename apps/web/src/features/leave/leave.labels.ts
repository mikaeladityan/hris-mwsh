// Indonesian labels of the leave enums (leave ui.md → Names, FU07). `Record<Enum, string>` makes a new contract value a type
// error here.
import type {
    LeaveAdjustmentRunStateDTO,
    LeaveBucketDTO,
    LeaveCountBasisDTO,
    LeaveDeductsDTO,
    LeaveDocumentRuleDTO,
    LeaveEligibleGenderDTO,
    LeaveEntryKindDTO,
} from "@/lib/contract-types";

/** The state of an upload run (`leave_adjustment_runs`) and the pill style of the history (DS-C08). */
export const RUN_STATE_LABELS: Record<LeaveAdjustmentRunStateDTO, string> = {
    QUEUED: "Menunggu",
    ACTIVE: "Berjalan",
    COMPLETED: "Selesai",
    FAILED: "Gagal",
};

export const RUN_STATE_STYLES: Record<LeaveAdjustmentRunStateDTO, string> = {
    QUEUED: "border-border bg-muted text-muted-foreground",
    ACTIVE: "border-primary/25 bg-primary/10 text-primary",
    COMPLETED: "border-success/25 bg-success/10 text-success",
    FAILED: "border-destructive/25 bg-destructive/10 text-destructive",
};

export const BUCKET_LABELS: Record<LeaveBucketDTO, string> = {
    ANNUAL: "Cuti Tahunan",
    COMPENSATORY: "Cuti Pengganti",
};

/** The balance that a leave type deducts (BR11). */
export const DEDUCTS_LABELS: Record<LeaveDeductsDTO, string> = {
    NONE: "Tidak Mengurangi",
    ANNUAL: "Cuti Tahunan",
    COMPENSATORY: "Cuti Pengganti",
};

export const DOCUMENT_RULE_LABELS: Record<LeaveDocumentRuleDTO, string> = {
    NEVER: "Tidak Perlu",
    FROM_NTH_DAY: "Mulai Hari Tertentu",
    ALWAYS: "Selalu Perlu",
};

export const COUNT_BASIS_LABELS: Record<LeaveCountBasisDTO, string> = {
    WORK_DAYS: "Hari Kerja",
    CALENDAR_DAYS: "Hari Kalender",
};

export const ELIGIBLE_GENDER_LABELS: Record<LeaveEligibleGenderDTO | "ALL", string> = {
    ALL: "Semua",
    FEMALE: "Perempuan",
};

export const ENTRY_KIND_LABELS: Record<LeaveEntryKindDTO, string> = {
    GRANT: "Pemberian",
    HOLD: "Ditahan",
    USE: "Dipakai",
    RELEASE: "Dilepas",
    EXPIRE: "Hangus",
    ADJUST: "Penyesuaian",
    COMP_CREDIT: "Kredit Cuti Pengganti",
    CARRY: "Dibawa",
    REVERSAL: "Pembalikan",
};
