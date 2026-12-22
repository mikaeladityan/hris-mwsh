import type {
  AnnouncementVersionStatus,
  ResponseAnnouncementAudienceSummaryDTO,
  ResponseAnnouncementRecipientDTO,
} from "@/lib/contract-types";

// A new status in the contract fails `typecheck` here (FU07). Wording follows `announcement/ui.md`.
export const ANNOUNCEMENT_STATUS_LABELS: Record<AnnouncementVersionStatus, string> = {
  DRAFT: "Draf",
  SCHEDULED: "Terjadwal",
  PUBLISHED: "Diterbitkan",
  SUPERSEDED: "Digantikan",
  EXPIRED: "Berakhir",
  ARCHIVED: "Diarsipkan",
};

// Semantic tokens only (DS palette gate). The text always carries the meaning, never the color alone (DS-A05).
export const ANNOUNCEMENT_STATUS_STYLES: Record<AnnouncementVersionStatus, string> = {
  DRAFT: "border-border bg-muted text-muted-foreground",
  SCHEDULED: "border-info/25 bg-info/10 text-info",
  PUBLISHED: "border-success/25 bg-success/10 text-success",
  SUPERSEDED: "border-border bg-muted text-muted-foreground",
  EXPIRED: "border-warning/25 bg-warning/10 text-warning",
  ARCHIVED: "border-border bg-muted text-muted-foreground",
};

/** The statuses of the list filter: the status of the shown version. SUPERSEDED is never the shown one (`api.md` #1). */
export const ANNOUNCEMENT_LIST_STATUSES = ["DRAFT", "SCHEDULED", "PUBLISHED", "EXPIRED", "ARCHIVED"] as const satisfies readonly AnnouncementVersionStatus[];

export const ALL_COMPANIES_LABEL = "Semua Perusahaan";

/** The employee status in the recipient table. The wording follows `employee/ui.md`; the feature keeps its own copy (no cross-feature import). */
export const RECIPIENT_EMPLOYEE_STATUS_LABELS: Record<ResponseAnnouncementRecipientDTO["employee_status"], string> = {
  DRAFT: "Draf",
  PRE_ONBOARDING: "Pra-Onboarding",
  ACTIVE: "Aktif",
  SUSPENDED: "Ditangguhkan",
  OFFBOARDING: "Offboarding",
  INACTIVE: "Nonaktif",
  CANCELLED: "Dibatalkan",
};

/** The audience in two short lines for the list: the scope (companies) and the detail (filters or listed employees). */
export function summarizeAudience(audience: ResponseAnnouncementAudienceSummaryDTO): { scope: string; detail: string } {
  if (audience.audience_mode === "employees") {
    return { scope: audience.companies.map((c) => c.name).join(", "), detail: `${audience.employee_count} karyawan tertentu` };
  }
  const scope = audience.all_companies ? ALL_COMPANIES_LABEL : audience.companies.map((c) => c.name).join(", ");
  const parts = [
    audience.employee_type_count > 0 ? `${audience.employee_type_count} tipe` : null,
    audience.division_count > 0 ? `${audience.division_count} divisi` : null,
    audience.position_count > 0 ? `${audience.position_count} posisi` : null,
    audience.location_count > 0 ? `${audience.location_count} lokasi` : null,
  ].filter((part): part is string => part !== null);
  return { scope, detail: parts.length > 0 ? parts.join(" · ") : "Semua karyawan" };
}
