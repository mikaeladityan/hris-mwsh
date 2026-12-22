// Generated from permissions.yaml by scripts/generate.ts. Do not edit by hand (BR15, ADR 0032 §4).

export const PERMISSION_KEYS = [
  "settings:read",
  "settings:manage",
  "settings:approve",
  "schedule:read",
  "schedule:manage",
  "schedule:roster:manage",
  "schedule:roster:approve",
  "schedule:roster:lock",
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
    key: "schedule:read",
    group: "schedule",
    description: "Lihat pola kerja, penetapan pola, jadwal mingguan, dan siklus",
    level: "view",
    dependsOn: [],
  },
  {
    key: "schedule:manage",
    group: "schedule",
    description: "Kelola pola kerja dan penetapan pola",
    level: "manage",
    dependsOn: ["schedule:read"],
  },
  {
    key: "schedule:roster:manage",
    group: "schedule",
    description: "Susun, ubah, dan ajukan jadwal mingguan lokasi sendiri, serta kelola siklus",
    level: "manage",
    dependsOn: ["schedule:read"],
  },
  {
    key: "schedule:roster:approve",
    group: "schedule",
    description: "Setujui atau kembalikan jadwal mingguan",
    level: "full",
    dependsOn: ["schedule:read"],
  },
  {
    key: "schedule:roster:lock",
    group: "schedule",
    description: "Kunci jadwal mingguan, buat revisi, dan ubah satu hari pada jadwal terkunci",
    level: "full",
    dependsOn: ["schedule:read"],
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
];

export const PERMISSIONS = {
  settings: {
    read: "settings:read",
    manage: "settings:manage",
    approve: "settings:approve",
  },
  schedule: {
    read: "schedule:read",
    manage: "schedule:manage",
    rosterManage: "schedule:roster:manage",
    rosterApprove: "schedule:roster:approve",
    rosterLock: "schedule:roster:lock",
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
} as const;
