export {
  PERMISSIONS,
  type PermissionKey,
  getAllPermissionKeys,
} from "@hris/shared/rbac/permissions";

export const WILDCARD_PERMISSION = "*";

/**
 * Role slugs granted a frontend-wide bypass in addition to the `is_system`
 * account flag (see `isSuperAdminAtom`). Kept as a fallback for sessions
 * cached before the BE exposed `is_system` on login/me responses.
 */
export const SUPER_ADMIN_ROLES: readonly string[] = ["developer"];
