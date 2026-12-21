// The permission catalog comes from `@hris/contract` (ADR 0032 §4); the helpers below only read it.
import {
  PERMISSION_CATALOG,
  PERMISSION_KEYS,
  PERMISSIONS,
  type PermissionKey,
  type PermissionLevel,
} from "@hris/contract/permissions.gen";

export { PERMISSIONS, type PermissionKey, type PermissionLevel };

export const WILDCARD_PERMISSION = "*";

/**
 * Role slugs granted a frontend-wide bypass in addition to the `is_system`
 * account flag (see `isSuperAdminAtom`). Kept as a fallback for sessions
 * cached before the BE exposed `is_system` on login/me responses.
 */
export const SUPER_ADMIN_ROLES: readonly string[] = ["developer"];

const CATALOG_BY_KEY: ReadonlyMap<string, (typeof PERMISSION_CATALOG)[number]> = new Map(
  PERMISSION_CATALOG.map((entry) => [entry.key, entry]),
);

export function getAllPermissionKeys(): PermissionKey[] {
  return [...PERMISSION_KEYS];
}

export function isValidPermissionKey(key: string): key is PermissionKey {
  return CATALOG_BY_KEY.has(key);
}

/** Catalog entries as the permission list shows them: `module` is the catalog group. */
export function getAllPermissions(): Array<{ key: string; description: string; module: string }> {
  return PERMISSION_CATALOG.map((entry) => ({ key: entry.key, description: entry.description, module: entry.group }));
}

const MANAGE_SEGMENTS = new Set(["create", "update", "write", "order", "adjust", "import", "upload", "refresh", "submit", "receive"]);

/** Level of a key that the catalog does not list: by the last key segment, read keys view, daily writes manage, others full. */
function defaultPermissionLevel(key: string): PermissionLevel {
  const last = key.split(":").at(-1) ?? "";
  if (last === "read" || last.endsWith("-read")) return "view";
  if (MANAGE_SEGMENTS.has(last) || last.endsWith("-write")) return "manage";
  return "full";
}

export function permissionLevel(key: string): PermissionLevel {
  return CATALOG_BY_KEY.get(key)?.level ?? defaultPermissionLevel(key);
}

/** Direct prerequisites of a key (empty for an unknown key). */
export function permissionPrerequisites(key: string): readonly string[] {
  return CATALOG_BY_KEY.get(key)?.dependsOn ?? [];
}

/** True when `held` contains `prerequisite`. */
export function isPrerequisiteMet(prerequisite: string, held: Iterable<string>): boolean {
  for (const key of held) {
    if (key === prerequisite) return true;
  }
  return false;
}

/** Direct prerequisites of `key` that `held` does not meet. `prerequisitesOf` lets the editor pass the API list. */
export function missingPrerequisites(
  key: string,
  held: Iterable<string>,
  prerequisitesOf: (key: string) => readonly string[] = permissionPrerequisites,
): string[] {
  const heldKeys = [...held];
  return prerequisitesOf(key).filter((needed) => !isPrerequisiteMet(needed, heldKeys));
}

/** Keys that list this key as a direct prerequisite. */
export function permissionDependents(key: string): string[] {
  return PERMISSION_CATALOG.filter((entry) => (entry.dependsOn as readonly string[]).includes(key)).map((entry) => entry.key);
}
