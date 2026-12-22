import type { ResponseSettingsChangeDTO, ResponseSettingsChangeDetailDTO } from "@/lib/contract-types";

type StepStatus = ResponseSettingsChangeDetailDTO["steps"][number]["status"];

export const TARGET_TYPE_LABELS: Record<ResponseSettingsChangeDTO["target_type"], string> = {
    parameter: "Parameter",
    workflow: "Workflow",
    template: "Template",
};

export const CHANGE_STATUS_LABELS: Record<ResponseSettingsChangeDTO["status"], string> = {
    pending: "Menunggu",
    approved: "Disetujui",
    rejected: "Ditolak",
    expired: "Kedaluwarsa",
};

/** Semantic token classes of the status pill (DS-C08). */
export const CHANGE_STATUS_STYLES: Record<ResponseSettingsChangeDTO["status"], string> = {
    pending: "border-warning/25 bg-warning/10 text-warning",
    approved: "border-success/25 bg-success/10 text-success",
    rejected: "border-destructive/25 bg-destructive/10 text-destructive",
    expired: "border-border bg-muted text-muted-foreground",
};

export const STEP_STATUS_LABELS: Record<StepStatus, string> = {
    waiting: "Menunggu",
    approved: "Disetujui",
    rejected: "Ditolak",
    skipped: "Dilewati",
};
