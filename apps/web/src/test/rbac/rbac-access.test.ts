import { describe, expect, it } from "vitest";
import { PERMISSIONS } from "@/shared/permissions";
import { RBAC_READ_PERMISSIONS, rbacAccess } from "@/features/rbac/rbac-access";

const { divisionManage, positionManage, roleManage, accountAssign } = PERMISSIONS.system;
const allKey = PERMISSIONS.company.accessAll;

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
            needsCompanyAll: false,
        });
    });

    it("AC-R5: lets a role:manage holder with the all-key edit Roles, create Positions and see the rank tab without reordering", () => {
        expect(rbacAccess([roleManage, allKey], false)).toEqual({
            canView: true,
            showRankTab: true,
            canManageDivision: false,
            canManagePosition: false,
            canCreatePosition: true,
            canManageRole: true,
            canAssignAccount: false,
            chartReadOnly: false,
            needsCompanyAll: false,
        });
    });

    it("AC-R5: hides every Jabatan write control from a role:manage holder without the all-key and keeps the read tabs", () => {
        expect(rbacAccess([roleManage], false)).toEqual({
            canView: true,
            showRankTab: true,
            canManageDivision: false,
            canManagePosition: false,
            canCreatePosition: false,
            canManageRole: false,
            canAssignAccount: false,
            chartReadOnly: true,
            needsCompanyAll: true,
        });
    });

    it("AC-R6: lets a position:manage holder with the all-key reorder ranks and shows the chart read-only", () => {
        const access = rbacAccess([positionManage, allKey], false);
        expect(access.showRankTab).toBe(true);
        expect(access.canManagePosition).toBe(true);
        expect(access.canCreatePosition).toBe(true);
        expect(access.chartReadOnly).toBe(true);
    });

    it("AC-R6: denies position and division writes to manage-key holders without the all-key", () => {
        const access = rbacAccess([positionManage, divisionManage], false);
        expect(access.canManagePosition).toBe(false);
        expect(access.canCreatePosition).toBe(false);
        expect(access.canManageDivision).toBe(false);
        expect(access.chartReadOnly).toBe(true);
        expect(access.needsCompanyAll).toBe(true);
    });

    it("lets a division:manage holder with the all-key edit the chart without the rank tab", () => {
        const access = rbacAccess([divisionManage, allKey], false);
        expect(access.canView).toBe(true);
        expect(access.showRankTab).toBe(false);
        expect(access.canManageDivision).toBe(true);
        expect(access.chartReadOnly).toBe(false);
        expect(access.needsCompanyAll).toBe(false);
    });

    it("AC-R7: keeps the account assign controls for a holder without the all-key", () => {
        const access = rbacAccess([accountAssign, roleManage], false);
        expect(access.canAssignAccount).toBe(true);
        expect(access.canManageRole).toBe(false);
    });

    it("shows no notice to an account-assign-only holder, because it holds no manage key", () => {
        expect(rbacAccess([accountAssign], false).needsCompanyAll).toBe(false);
    });

    it("gives nothing to a user without RBAC keys", () => {
        const access = rbacAccess(["leave:read"], false);
        expect(access.canView).toBe(false);
        expect(access.showRankTab).toBe(false);
        expect(access.canAssignAccount).toBe(false);
        expect(access.chartReadOnly).toBe(true);
        expect(access.needsCompanyAll).toBe(false);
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
            needsCompanyAll: false,
        });
    });

    it("lists exactly the four READ_ANY keys", () => {
        expect([...RBAC_READ_PERMISSIONS].sort()).toEqual([accountAssign, divisionManage, positionManage, roleManage].sort());
    });
});
