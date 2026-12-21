// Generated from permissions.yaml by scripts/generate.ts. Do not edit by hand (BR15, ADR 0032 §4).

export const PERMISSION_KEYS = [
  "system:settings:manage",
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
    key: "system:settings:manage",
    group: "system",
    description: "Kelola pengaturan sistem",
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
  system: {
    settingsManage: "system:settings:manage",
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
