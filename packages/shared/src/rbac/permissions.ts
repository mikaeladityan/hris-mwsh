const CATALOG = {
  system: {
    settingsManage: { key: "system:settings:manage", description: "Kelola pengaturan sistem" },
    divisionManage: { key: "system:division:manage", description: "Kelola divisi" },
    positionManage: { key: "system:position:manage", description: "Kelola posisi & urutan rank" },
    roleManage: { key: "system:role:manage", description: "Kelola jabatan & hak akses" },
    accountAssign: { key: "system:account:assign", description: "Assign akun ke jabatan" },
  },
  master: {
    userRead: {
      key: "master:user:read",
      description: "Lihat daftar user (thin selector untuk form)",
    },
  },
  activityLog: {
    read: { key: "activity_log:read", description: "Lihat log aktivitas" },
    clean: { key: "activity_log:clean", description: "Bersihkan / hapus log aktivitas" },
  },
  user: {
    read: { key: "user:read", description: "Lihat daftar & detail user" },
    create: { key: "user:create", description: "Tambah user baru" },
    update: {
      key: "user:update",
      description: "Edit profil, posisi, status, reset password, suspend user",
    },
    delete: { key: "user:delete", description: "Hapus permanen user" },
  },
} as const;

type Catalog = typeof CATALOG;

type FlattenGroup<G> = { [L in keyof G]: G[L] extends { key: infer K } ? K : never };
type Flatten<C> = { [M in keyof C]: FlattenGroup<C[M]> };

function flattenCatalog<C extends Record<string, Record<string, { key: string; group?: string }>>>(
  catalog: C,
): Flatten<C> {
  return Object.fromEntries(
    Object.entries(catalog).map(([group, leaves]) => [
      group,
      Object.fromEntries(Object.entries(leaves).map(([leaf, v]) => [leaf, (v as { key: string }).key])),
    ]),
  ) as Flatten<C>;
}

export const PERMISSIONS: Flatten<Catalog> = flattenCatalog(CATALOG);

export type PermissionKey = {
  [M in keyof Catalog]: {
    [L in keyof Catalog[M]]: Catalog[M][L] extends { key: infer K } ? K : never;
  }[keyof Catalog[M]];
}[keyof Catalog];

export function getAllPermissions(): Array<{ key: string; description: string; module: string; group?: string }> {
  return Object.entries(CATALOG).flatMap(([module, leaves]) =>
    Object.values(leaves).map((v) => ({
      key: v.key,
      description: v.description,
      module,
      ...("group" in v ? { group: v.group } : {}),
    })),
  );
}

export function isValidPermissionKey(key: string): key is PermissionKey {
  return getAllPermissions().some((p) => p.key === key);
}

export function getAllPermissionKeys(): PermissionKey[] {
  return getAllPermissions().map((p) => p.key as PermissionKey);
}

/** Longest permission key the Role request and the permission item accept. */
export const PERMISSION_KEY_MAX_LENGTH = 255;
