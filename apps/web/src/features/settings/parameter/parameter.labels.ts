import type { ResponseSettingsHistoryDTO, ResponseSettingsParameterDTO, ResponseSettingsVersionDTO } from "@/lib/contract-types";
import type { ScopeLevel } from "./parameter-value";

export const SCOPE_LEVEL_LABELS: Record<ScopeLevel, string> = {
    global: "Global",
    company: "Perusahaan",
    location: "Lokasi",
    division: "Divisi",
    position: "Posisi",
    employee_type: "Tipe Karyawan",
    leave_type: "Jenis Cuti/Izin",
    employee: "Karyawan",
};

/** A scope as a cell shows it: "Global", or the level and the target name. Used by history and approvals. */
export function formatScope(scope: { level: ScopeLevel; name: string | null }): string {
    return scope.level === "global" ? "Global" : `${SCOPE_LEVEL_LABELS[scope.level]} · ${scope.name ?? "—"}`;
}

export const VALUE_TYPE_LABELS: Record<ResponseSettingsParameterDTO["value_type"], string> = {
    integer: "Bilangan bulat",
    decimal: "Desimal",
    boolean: "Ya/Tidak",
    text: "Teks",
    enum: "Pilihan",
    object: "Objek",
};

export const VERSION_STATUS_LABELS: Record<ResponseSettingsVersionDTO["status"], string> = {
    scheduled: "Terjadwal",
    effective: "Berlaku",
    ended: "Berakhir",
    cancelled: "Dibatalkan",
};

/** Semantic token classes of the status pill (DS-C08). */
export const VERSION_STATUS_STYLES: Record<ResponseSettingsVersionDTO["status"], string> = {
    scheduled: "border-primary/25 bg-primary/10 text-primary",
    effective: "border-success/25 bg-success/10 text-success",
    ended: "border-border bg-muted text-muted-foreground",
    cancelled: "border-border bg-muted text-muted-foreground",
};

export const CHANGE_ACTION_LABELS: Record<ResponseSettingsHistoryDTO["action"], string> = {
    create: "Buat",
    correct: "Koreksi",
    cancel: "Batalkan",
};
