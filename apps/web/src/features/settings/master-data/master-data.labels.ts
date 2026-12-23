import type { MasterDataList } from "../settings-access";

/** The reference list kinds of the API (`/reference-lists/:kind/items`). */
// The kind names of the API use underscores; the `$list` values use hyphens (`settings-access.ts`).
export type ReferenceKind = "location_type" | "employee_type" | "work_arrangement" | "wfa_area" | "assignment_type" | "status_change_reason"
    | "day_type" | "privacy_change_category";

interface ListConfig {
    /** Text of the tab. */
    label: string;
    /** The object name that messages and titles use ("<Objek>" in `ui.md`). */
    object: string;
    /** Set for a reference list. */
    kind?: ReferenceKind;
}

/** One entry per `$list` of `/master-data/$list` (`ui.md` → List). The tab order is in `master-data.groups.ts`. */
export const MASTER_DATA_CONFIG: Record<MasterDataList, ListConfig> = {
    companies: { label: "Perusahaan", object: "Perusahaan" },
    locations: { label: "Lokasi", object: "Lokasi" },
    "location-types": { label: "Tipe Lokasi", object: "Tipe Lokasi", kind: "location_type" },
    "employee-types": { label: "Tipe Karyawan", object: "Tipe Karyawan", kind: "employee_type" },
    "work-arrangements": { label: "Mode Kerja", object: "Mode Kerja", kind: "work_arrangement" },
    "wfa-areas": { label: "Area WFA", object: "Area WFA", kind: "wfa_area" },
    "assignment-types": { label: "Tipe Penempatan", object: "Tipe Penempatan", kind: "assignment_type" },
    "status-change-reasons": { label: "Alasan Perubahan Status", object: "Alasan Perubahan Status", kind: "status_change_reason" },
    "day-types": { label: "Jenis Hari", object: "Jenis Hari", kind: "day_type" },
    "privacy-change-categories": { label: "Kategori Perubahan Privasi", object: "Kategori Perubahan Privasi", kind: "privacy_change_category" },
};

const REFERENCE_KIND_OBJECTS: Record<string, string> = {
    location_type: "Tipe Lokasi",
    employee_type: "Tipe Karyawan",
    work_arrangement: "Mode Kerja",
    wfa_area: "Area WFA",
    assignment_type: "Tipe Penempatan",
    status_change_reason: "Alasan Perubahan Status",
    day_type: "Jenis Hari",
    privacy_change_category: "Kategori Perubahan Privasi",
} satisfies Record<ReferenceKind, string>;

/** The object name of a reference list kind. A kind that this screen does not list reads "Data". */
export const referenceObject = (kind: string): string => REFERENCE_KIND_OBJECTS[kind] ?? "Data";

export const ACTIVE_STYLES: Record<"active" | "inactive", string> = {
    active: "border-success/25 bg-success/10 text-success",
    inactive: "border-border bg-muted text-muted-foreground",
};

/** Message after a delete is refused because a version or another record uses the item (BR31, AC37). */
export const inUseMessage = (object: string) => `${object} masih dipakai. Nonaktifkan saja.`;

/** The three results of a PATCH, told by its `active` field (`ui.md` → States: Success toasts). */
export function savedMessage(object: string, active: boolean | undefined): string {
    if (active === undefined) return `${object} disimpan`;
    return active ? `${object} diaktifkan` : `${object} dinonaktifkan`;
}

export const DUPLICATE_CODE_MESSAGE = "Kode sudah dipakai. Gunakan kode lain.";
