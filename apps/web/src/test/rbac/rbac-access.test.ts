import { describe, expect, it } from "vitest";
import { PERMISSIONS } from "@/shared/permissions";
import { RBAC_READ_PERMISSIONS, rbacAccess } from "@/features/rbac/rbac-access";

const { divisionManage, positionManage, roleManage, accountAssign } = PERMISSIONS.system;

describe("rbacAccess", () => {
    it("shows an account-assign-only holder a read-only chart with the assign controls and no rank tab", () => {
        expect(rbacAccess([accountAssign], false)).toEqual({
            canView: true,
            showRankTab: false,
            canManageDivision: false,
            canManagePosition: false,
            canCreatePosition: false,
            canManageRole: false,
            canAssignAccount: true,
            chartReadOnly: true,
        });
    });

    it("lets a role:manage holder edit Roles, create Positions and see the rank tab without reordering", () => {
        expect(rbacAccess([roleManage], false)).toEqual({
            canView: true,
            showRankTab: true,
            canManageDivision: false,
            canManagePosition: false,
            canCreatePosition: true,
            canManageRole: true,
            canAssignAccount: false,
            chartReadOnly: false,
        });
    });

    it("lets a position:manage holder reorder ranks and shows the chart read-only", () => {
        const access = rbacAccess([positionManage], false);
        expect(access.showRankTab).toBe(true);
        expect(access.canManagePosition).toBe(true);
        expect(access.canCreatePosition).toBe(true);
        expect(access.chartReadOnly).toBe(true);
    });

    it("lets a division:manage holder edit the chart without the rank tab", () => {
        const access = rbacAccess([divisionManage], false);
        expect(access.canView).toBe(true);
        expect(access.showRankTab).toBe(false);
        expect(access.canManageDivision).toBe(true);
        expect(access.chartReadOnly).toBe(false);
    });

    it("gives nothing to a user without RBAC keys", () => {
        const access = rbacAccess(["item:fg:read"], false);
        expect(access.canView).toBe(false);
        expect(access.showRankTab).toBe(false);
        expect(access.canAssignAccount).toBe(false);
        expect(access.chartReadOnly).toBe(true);
    });

    it("passes every check for a system account", () => {
        expect(rbacAccess([], true)).toEqual({
            canView: true,
            showRankTab: true,
            canManageDivision: true,
            canManagePosition: true,
            canCreatePosition: true,
            canManageRole: true,
            canAssignAccount: true,
            chartReadOnly: false,
        });
    });

    it("lists exactly the four READ_ANY keys", () => {
        expect([...RBAC_READ_PERMISSIONS].sort()).toEqual([accountAssign, divisionManage, positionManage, roleManage].sort());
    });
});
