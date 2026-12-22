import type { ResponseEmployeeListItemDTO } from "@/lib/contract-types";

// A new status in the contract fails `typecheck` here (FU07). Wording follows `employee/ui.md`.
export const EMPLOYEE_STATUS_LABELS: Record<ResponseEmployeeListItemDTO["status"], string> = {
    DRAFT: "Draf",
    PRE_ONBOARDING: "Pra-Onboarding",
    ACTIVE: "Aktif",
    SUSPENDED: "Ditangguhkan",
    OFFBOARDING: "Offboarding",
    INACTIVE: "Nonaktif",
    CANCELLED: "Dibatalkan",
};

/** The state of the login account of an employee (`account.status`). */
export const EMPLOYEE_ACCOUNT_STATUS_LABELS: Record<"PENDING" | "ACTIVE" | "SUSPENDED", string> = {
    PENDING: "Menunggu",
    ACTIVE: "Aktif",
    SUSPENDED: "Ditangguhkan",
};

export const EMPLOYEE_GENDER_LABELS: Record<"MALE" | "FEMALE", string> = {
    MALE: "Laki-laki",
    FEMALE: "Perempuan",
};

// Semantic tokens only (DS palette gate). The text always carries the meaning, never the color alone (DS-A05).
export const EMPLOYEE_STATUS_STYLES: Record<ResponseEmployeeListItemDTO["status"], string> = {
    DRAFT: "border-border bg-muted text-muted-foreground",
    PRE_ONBOARDING: "border-info/25 bg-info/10 text-info",
    ACTIVE: "border-success/25 bg-success/10 text-success",
    SUSPENDED: "border-warning/25 bg-warning/10 text-warning",
    OFFBOARDING: "border-warning/25 bg-warning/10 text-warning",
    INACTIVE: "border-border bg-muted text-muted-foreground",
    CANCELLED: "border-destructive/25 bg-destructive/10 text-destructive",
};
