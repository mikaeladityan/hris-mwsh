// Generated from permissions.yaml by scripts/generate.ts. Do not edit by hand (BR15, ADR 0032 §4).

export const PERMISSION_KEYS = [
  "settings:read",
  "settings:manage",
  "settings:approve",
  "employee:read",
  "employee:manage",
  "employee:status:change",
  "master-data:manage",
  "company:access:all",
  "system:division:manage",
  "system:position:manage",
  "system:role:manage",
  "system:account:assign",
  "master:user:read",
  "activity_log:read",
  "activity_log:clean",
  "user:read",
  "user:create",
  "user:update",
  "user:delete",
  "announcement:read",
  "announcement:manage",
  "announcement:publish",
  "calendar:read",
  "calendar:manage",
  "calendar:approve",
  "privacy-notice:read",
  "privacy-notice:manage",
  "privacy-notice:review:security",
  "privacy-notice:review:legal",
  "privacy-notice:approve",
] as const;

export type PermissionKey = (typeof PERMISSION_KEYS)[number];

export type PermissionLevel = "view" | "manage" | "full";

export interface PermissionCatalogEntry {
  readonly key: PermissionKey;
  readonly group: string;
  readonly description: string;
  readonly level: PermissionLevel;
  readonly dependsOn: readonly PermissionKey[];
}

export const PERMISSION_CATALOG: readonly PermissionCatalogEntry[] = [
  {
    key: "settings:read",
    group: "settings",
    description: "Lihat parameter, workflow, template, dan riwayat perubahan pengaturan",
    level: "view",
    dependsOn: [],
  },
  {
    key: "settings:manage",
    group: "settings",
    description: "Ajukan, koreksi, dan batalkan versi nilai, workflow, dan template pengaturan",
    level: "manage",
    dependsOn: ["settings:read"],
  },
  {
    key: "settings:approve",
    group: "settings",
    description: "Setujui atau tolak perubahan pengaturan",
    level: "full",
    dependsOn: ["settings:read"],
  },
  {
    key: "employee:read",
    group: "employee",
    description: "Lihat daftar, detail, penempatan, dan kontrak karyawan",
    level: "view",
    dependsOn: [],
  },
  {
    key: "employee:manage",
    group: "employee",
    description: "Tambah karyawan, ubah data pribadi, kelola penempatan dan kontrak",
    level: "manage",
    dependsOn: ["employee:read"],
  },
  {
    key: "employee:status:change",
    group: "employee",
    description: "Ubah status kepegawaian karyawan",
    level: "manage",
    dependsOn: ["employee:read"],
  },
  {
    key: "master-data:manage",
    group: "masterData",
    description: "Kelola data master: perusahaan, lokasi, dan daftar referensi",
    level: "full",
    dependsOn: [],
  },
  {
    key: "company:access:all",
    group: "company",
    description: "Akses semua perusahaan",
    level: "full",
    dependsOn: [],
  },
  {
    key: "system:division:manage",
    group: "system",
    description: "Kelola divisi",
    level: "full",
    dependsOn: [],
  },
  {
    key: "system:position:manage",
    group: "system",
    description: "Kelola posisi & urutan rank",
    level: "full",
    dependsOn: [],
  },
  {
    key: "system:role:manage",
    group: "system",
    description: "Kelola jabatan & hak akses",
    level: "full",
    dependsOn: [],
  },
  {
    key: "system:account:assign",
    group: "system",
    description: "Assign akun ke jabatan",
    level: "full",
    dependsOn: [],
  },
  {
    key: "master:user:read",
    group: "master",
    description: "Lihat daftar user (thin selector untuk form)",
    level: "view",
    dependsOn: [],
  },
  {
    key: "activity_log:read",
    group: "activityLog",
    description: "Lihat log aktivitas",
    level: "view",
    dependsOn: [],
  },
  {
    key: "activity_log:clean",
    group: "activityLog",
    description: "Bersihkan / hapus log aktivitas",
    level: "full",
    dependsOn: ["activity_log:read"],
  },
  {
    key: "user:read",
    group: "user",
    description: "Lihat daftar & detail user",
    level: "view",
    dependsOn: [],
  },
  {
    key: "user:create",
    group: "user",
    description: "Tambah user baru",
    level: "manage",
    dependsOn: ["user:read"],
  },
  {
    key: "user:update",
    group: "user",
    description: "Edit profil, posisi, status, reset password, suspend user",
    level: "manage",
    dependsOn: ["user:read"],
  },
  {
    key: "user:delete",
    group: "user",
    description: "Hapus permanen user",
    level: "full",
    dependsOn: ["user:read"],
  },
  {
    key: "announcement:read",
    group: "announcement",
    description: "Lihat pengumuman, versi, penerima, dan status konfirmasi baca",
    level: "view",
    dependsOn: [],
  },
  {
    key: "announcement:manage",
    group: "announcement",
    description: "Buat dan ubah draf pengumuman, buat koreksi, dan hapus draf",
    level: "manage",
    dependsOn: ["announcement:read"],
  },
  {
    key: "announcement:publish",
    group: "announcement",
    description: "Terbitkan, jadwalkan, batalkan jadwal, akhiri, dan arsipkan pengumuman",
    level: "full",
    dependsOn: ["announcement:manage"],
  },
  {
    key: "calendar:read",
    group: "calendar",
    description: "Lihat kalender, hari libur, penautan lokasi, dan permintaan perubahan",
    level: "view",
    dependsOn: [],
  },
  {
    key: "calendar:manage",
    group: "calendar",
    description: "Kelola kalender, ajukan perubahan, tautkan lokasi, dan jalankan sinkronisasi libur",
    level: "manage",
    dependsOn: ["calendar:read"],
  },
  {
    key: "calendar:approve",
    group: "calendar",
    description: "Setujui atau tolak permintaan perubahan kalender",
    level: "full",
    dependsOn: ["calendar:read"],
  },
  {
    key: "privacy-notice:read",
    group: "privacyNotice",
    description: "Lihat versi pemberitahuan privasi dan status pengakuannya",
    level: "view",
    dependsOn: [],
  },
  {
    key: "privacy-notice:manage",
    group: "privacyNotice",
    description: "Buat, ubah, hapus draf, dan ajukan versi pemberitahuan privasi",
    level: "manage",
    dependsOn: ["privacy-notice:read"],
  },
  {
    key: "privacy-notice:review:security",
    group: "privacyNotice",
    description: "Tinjau keamanan versi pemberitahuan privasi sebagai langkah persetujuan",
    level: "manage",
    dependsOn: ["privacy-notice:read"],
  },
  {
    key: "privacy-notice:review:legal",
    group: "privacyNotice",
    description: "Tinjau aspek hukum versi pemberitahuan privasi sebagai langkah persetujuan",
    level: "manage",
    dependsOn: ["privacy-notice:read"],
  },
  {
    key: "privacy-notice:approve",
    group: "privacyNotice",
    description: "Setujui terbit versi pemberitahuan privasi pada langkah akhir",
    level: "full",
    dependsOn: ["privacy-notice:read"],
  },
];

export const PERMISSIONS = {
  settings: {
    read: "settings:read",
    manage: "settings:manage",
    approve: "settings:approve",
  },
  employee: {
    read: "employee:read",
    manage: "employee:manage",
    statusChange: "employee:status:change",
  },
  masterData: {
    manage: "master-data:manage",
  },
  company: {
    accessAll: "company:access:all",
  },
  system: {
    divisionManage: "system:division:manage",
    positionManage: "system:position:manage",
    roleManage: "system:role:manage",
    accountAssign: "system:account:assign",
  },
  master: {
    userRead: "master:user:read",
  },
  activityLog: {
    read: "activity_log:read",
    clean: "activity_log:clean",
  },
  user: {
    read: "user:read",
    create: "user:create",
    update: "user:update",
    delete: "user:delete",
  },
  announcement: {
    read: "announcement:read",
    manage: "announcement:manage",
    publish: "announcement:publish",
  },
  calendar: {
    read: "calendar:read",
    manage: "calendar:manage",
    approve: "calendar:approve",
  },
  privacyNotice: {
    read: "privacy-notice:read",
    manage: "privacy-notice:manage",
    reviewSecurity: "privacy-notice:review:security",
    reviewLegal: "privacy-notice:review:legal",
    approve: "privacy-notice:approve",
  },
} as const;
