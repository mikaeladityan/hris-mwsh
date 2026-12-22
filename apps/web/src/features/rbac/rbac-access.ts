import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

/** Same keys as BE `READ_ANY` (spec §8). Holding one opens /settings and the Bagan tab. */
export const RBAC_READ_PERMISSIONS: readonly PermissionKey[] = [
    PERMISSIONS.system.divisionManage,
    PERMISSIONS.system.positionManage,
    PERMISSIONS.system.roleManage,
    PERMISSIONS.system.accountAssign,
];

/**
 * A write to a division, position, Jabatan, or its permissions needs the all-companies key on top of the manage key:
 * a Jabatan is global and a change affects every company (BR-R4, `rbac/ui.md`). Use it as `<Can allOf>`.
 */
export const requireCompanyAll = (manageKey: PermissionKey): PermissionKey[] => [manageKey, PERMISSIONS.company.accessAll];

export type RbacAccess = {
    /** Any READ_ANY key: the page and the Bagan tab show. */
    canView: boolean;
    /** "Posisi & Rank" tab: position:manage or role:manage (a read view without the all-key). */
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
    /** A manage key without `company:access:all`: the page shows the notice that explains the hidden controls. */
    needsCompanyAll: boolean;
};

/**
 * Tab and control visibility for the RBAC page. UX only: the BE gate is the boundary.
 * `isSuperAdmin` comes from `isSuperAdminAtom` (is_system, wildcard, or super-admin role).
 */
export function rbacAccess(perms: readonly string[], isSuperAdmin: boolean): RbacAccess {
    const has = (key: PermissionKey) => isSuperAdmin || perms.includes(key);
    const all = has(PERMISSIONS.company.accessAll);
    const division = has(PERMISSIONS.system.divisionManage);
    const position = has(PERMISSIONS.system.positionManage);
    const role = has(PERMISSIONS.system.roleManage);
    const assign = has(PERMISSIONS.system.accountAssign);
    return {
        canView: division || position || role || assign,
        showRankTab: position || role,
        canManageDivision: division && all,
        canManagePosition: position && all,
        canCreatePosition: (position || role) && all,
        canManageRole: role && all,
        canAssignAccount: assign,
        chartReadOnly: !(division && all) && !(role && all),
        needsCompanyAll: (division || position || role) && !all,
    };
}
