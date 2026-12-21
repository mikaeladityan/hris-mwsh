// #111 BR3: the keys each registry key needs, as data. A non-read key needs the read key
// of its own scope when that scope has one. Edit by hand when the registry changes.
import type { PermissionKey } from "./permissions.js";

export const PERMISSION_PREREQUISITES = {
  "system:settings:manage": [],
  "system:division:manage": [],
  "system:position:manage": [],
  "system:role:manage": [],
  "system:account:assign": [],
  "master:user:read": [],
  "activity_log:read": [],
  "activity_log:clean": ["activity_log:read"],
  "user:read": [],
  "user:create": ["user:read"],
  "user:update": ["user:read"],
  "user:delete": ["user:read"],
} as const satisfies Record<PermissionKey, readonly PermissionKey[]>;

const PREREQUISITES: Record<string, readonly string[]> = PERMISSION_PREREQUISITES;

/** Direct prerequisites of a key (empty for an unknown key). */
export function permissionPrerequisites(key: string): readonly string[] {
  return PREREQUISITES[key] ?? [];
}

/** True when `held` contains `prerequisite`. */
export function isPrerequisiteMet(prerequisite: string, held: Iterable<string>): boolean {
  for (const key of held) {
    if (key === prerequisite) return true;
  }
  return false;
}

/**
 * Direct prerequisites of `key` that `held` does not meet. `prerequisitesOf` lets the editor pass
 * the prerequisites of the API list; the default is the static map.
 */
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
  return Object.entries(PREREQUISITES).filter(([, needs]) => needs.includes(key)).map(([dependent]) => dependent);
}
