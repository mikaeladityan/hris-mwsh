import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

/** Same keys as BE `READ_ANY` (spec §8). Holding one opens /settings and the Bagan tab. */
export const RBAC_READ_PERMISSIONS: readonly PermissionKey[] = [
    PERMISSIONS.system.divisionManage,
    PERMISSIONS.system.positionManage,
    PERMISSIONS.system.roleManage,
    PERMISSIONS.system.accountAssign,
];

export type RbacAccess = {
    /** Any READ_ANY key: the page and the Bagan tab show. */
    canView: boolean;
    /** "Posisi & Rank" tab: position:manage or role:manage. */
    showRankTab: boolean;
    canManageDivision: boolean;
    /** Reorder ranks, rename, toggle cross-division, delete Positions. */
    canManagePosition: boolean;
    /** POST /rbac/positions accepts position:manage or role:manage. */
    canCreatePosition: boolean;
    canManageRole: boolean;
    canAssignAccount: boolean;
    /** No Division or Role edit control on the chart and its sheets. */
    chartReadOnly: boolean;
};

/**
 * Tab and control visibility for the RBAC page. UX only: the BE gate is the boundary.
 * `isSuperAdmin` comes from `isSuperAdminAtom` (is_system, wildcard, or super-admin role).
 */
export function rbacAccess(perms: readonly string[], isSuperAdmin: boolean): RbacAccess {
    const has = (key: PermissionKey) => isSuperAdmin || perms.includes(key);
    const division = has(PERMISSIONS.system.divisionManage);
    const position = has(PERMISSIONS.system.positionManage);
    const role = has(PERMISSIONS.system.roleManage);
    const assign = has(PERMISSIONS.system.accountAssign);
    return {
        canView: division || position || role || assign,
        showRankTab: position || role,
        canManageDivision: division,
        canManagePosition: position,
        canCreatePosition: position || role,
        canManageRole: role,
        canAssignAccount: assign,
        chartReadOnly: !division && !role,
    };
}
