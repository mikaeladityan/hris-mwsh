import { notFound } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import type { jotaiStore } from "@/lib/store";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { isRbacImportTarget, type RbacImportTarget } from "./import.rules";

const MANAGE_KEY: Record<RbacImportTarget, PermissionKey> = {
  divisions: PERMISSIONS.system.divisionManage,
  positions: PERMISSIONS.system.positionManage,
};

/**
 * The guard of `/settings/import/$target` (`rbac/ui.md` → Import, BR12). Each target needs its own manage key and
 * `company:access:all`; one key never opens the other target. UX only; the API decides. An unknown target is not found.
 */
export function requireRbacImportAccess(store: typeof jotaiStore, target: string): RbacImportTarget {
  if (isRbacImportTarget(target)) {
    requirePermission(store, MANAGE_KEY[target]);
    requirePermission(store, PERMISSIONS.company.accessAll);
    return target;
  }
  // An account without any import key is sent away before the not-found page shows.
  requirePermission(store, [PERMISSIONS.system.divisionManage, PERMISSIONS.system.positionManage]);
  throw notFound();
}
