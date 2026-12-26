import type { ResponsePermissionItemDTO } from "@/lib/contract-types";

export type PermissionScope = {
    id: string;
    module: string;
    family?: string;
    label: string;
    breadcrumb: readonly string[];
    description?: string;
    writeDescription?: string;
    items: ResponsePermissionItemDTO[];
};

type ScopeDefinition = Omit<PermissionScope, "items"> & { prefixes?: readonly string[]; exact?: readonly string[] };

const SCOPE_DEFINITIONS: readonly ScopeDefinition[] = [
    { id: "master-user", module: "master", family: "user", label: "Master — User", breadcrumb: ["Master", "User"], prefixes: ["master:user:"] },
    { id: "activity-log", module: "activityLog", family: "management", label: "Activity Log", breadcrumb: ["Activity Log", "Management"], prefixes: ["activity_log:"] },
    { id: "user", module: "user", family: "management", label: "User", breadcrumb: ["User", "Management"], prefixes: ["user:"] },
    {
        id: "settings", module: "settings", label: "Pengaturan", breadcrumb: ["Pengaturan", "Parameter"], prefixes: ["settings:"],
        description: "Melihat, mengajukan, dan menyetujui perubahan parameter, workflow, dan template.",
    },
    {
        id: "master-data", module: "masterData", label: "Data Master", breadcrumb: ["Data Master"], prefixes: ["master-data:"],
        description: "Mengelola perusahaan, lokasi, dan daftar referensi.",
    },
    {
        id: "company-access", module: "company", label: "Pengaturan — Akses Perusahaan", breadcrumb: ["Pengaturan", "Akses Perusahaan"], exact: ["company:access:all"],
        description: "Mengakses data semua perusahaan, termasuk perusahaan yang ditambahkan kemudian.",
    },
    {
        id: "employee", module: "employee", family: "management", label: "Karyawan", breadcrumb: ["Karyawan", "Data Karyawan"], prefixes: ["employee:"],
        description: "Melihat, mengelola data, dan mengubah status karyawan beserta penempatan dan kontraknya. Juga mengunggah dan menyetujui impor karyawan, serta melihat dan mengubah NIK dan alamat karyawan (data sensitif).",
    },
    {
        id: "announcement", module: "announcement", label: "Pengumuman", breadcrumb: ["Karyawan", "Pengumuman"], prefixes: ["announcement:"],
        description: "Melihat, menulis, dan menerbitkan pengumuman untuk karyawan beserta konfirmasi bacanya.",
    },
    {
        id: "calendar", module: "calendar", label: "Kalender", breadcrumb: ["Kalender", "Kalender Kerja"], prefixes: ["calendar:"],
        description: "Melihat kalender, mengajukan perubahan, dan menyetujui perubahan hari libur.",
    },
    {
        id: "privacy-notice", module: "privacyNotice", label: "Pemberitahuan Privasi", breadcrumb: ["Pemberitahuan Privasi", "Versi"], prefixes: ["privacy-notice:"],
        description: "Menyusun, meninjau, dan menerbitkan versi pemberitahuan privasi.",
    },
    {
        id: "schedule", module: "schedule", family: "management", label: "Jadwal Kerja", breadcrumb: ["Jadwal Kerja", "Pola dan Roster"], prefixes: ["schedule:"],
        description: "Melihat dan mengelola pola kerja, penetapan pola, serta menyusun, menyetujui, dan mengunci roster toko.",
    },
    {
        id: "attendance", module: "attendance", label: "Absensi", breadcrumb: ["Absensi", "Riwayat dan Titik Absen"], prefixes: ["attendance:"],
        description: "Melihat riwayat dan anomali absensi, membuka bukti, mengoreksi waktu, mengelola Titik Absen, menarik data, dan melihat laporan koreksi.",
    },
    {
        id: "permohonan", module: "permohonan", label: "Permohonan", breadcrumb: ["Permohonan", "Antrean dan Daftar"], prefixes: ["permohonan:"],
        description: "Melihat daftar permohonan, memutuskan langkah Atasan Langsung dan langkah HR, serta membuat permohonan atas nama karyawan.",
    },
    {
        id: "leave", module: "leave", label: "Cuti", breadcrumb: ["Cuti", "Saldo"], prefixes: ["leave:"],
        description: "Melihat saldo dan buku besar cuti karyawan, serta menyesuaikan saldo satu per satu atau lewat impor CSV.",
    },
    {
        id: "overtime", module: "overtime", label: "Lembur", breadcrumb: ["Lembur", "Perintah dan Verifikasi"], prefixes: ["overtime:"],
        description: "Melihat, membuat, dan memutuskan perintah lembur, memverifikasi realisasi, dan memvalidasi kerja pada hari libur.",
    },
    { id: "system-management", module: "system", family: "management", label: "System — Management", breadcrumb: ["System", "Management"], prefixes: ["system:"] },
];

const matches = (definition: ScopeDefinition, key: string): boolean =>
    definition.exact?.includes(key) === true || definition.prefixes?.some((prefix) => key.startsWith(prefix)) === true;

export function classifyPermission(item: ResponsePermissionItemDTO): PermissionScope {
    const definition = SCOPE_DEFINITIONS.find((candidate) => matches(candidate, item.key));
    if (definition) return { ...definition, items: [] };
    return {
        id: "unknown",
        module: item.module || "unknown",
        label: "Lainnya",
        breadcrumb: [item.module || "Lainnya", "Lainnya"],
        items: [],
    };
}

export function getPermissionScopes(items: ResponsePermissionItemDTO[]): PermissionScope[] {
    const map = new Map<string, PermissionScope>();
    for (const item of items) {
        const scope = classifyPermission(item);
        const existing = map.get(scope.id);
        if (existing) existing.items.push(item);
        else map.set(scope.id, { ...scope, items: [item] });
    }
    return [...map.values()];
}

export function searchPermissionScopes(scopes: PermissionScope[], search: string): PermissionScope[] {
    const term = search.trim().toLocaleLowerCase();
    if (!term) return scopes;
    return scopes.flatMap((scope) => {
        const items = scope.items.filter((item) => [item.key, item.description].some((value) => value.toLocaleLowerCase().includes(term)));
        return items.length > 0 || scope.label.toLocaleLowerCase().includes(term)
            ? [{ ...scope, items: items.length > 0 ? items : scope.items }]
            : [];
    });
}
