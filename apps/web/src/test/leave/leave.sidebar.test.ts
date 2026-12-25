// The sidebar group "Cuti dan Lembur" (leave ui.md → Screen flow: HR opens the items `Saldo Cuti` and `Riwayat Unggah`).
// Hiding is UX only; the API `RequirePerm` stays the authority (FS01).
import { describe, expect, it } from "vitest";
import { filterSidebarGroups, SIDEBAR_GROUPS, type PermPredicate } from "@/components/layout/sidebar.config";
import { PERMISSIONS } from "@/shared/permissions";

const canFrom =
    (perms: string[]): PermPredicate =>
    (perm) =>
        (Array.isArray(perm) ? perm : [perm]).some((key) => perms.includes(key));

const itemsFor = (perms: string[]) =>
    filterSidebarGroups(SIDEBAR_GROUPS, canFrom(perms))
        .find((group) => group.label === "Cuti dan Lembur")
        ?.items.map((item) => [item.title, item.url]);

describe("sidebar group Cuti dan Lembur", () => {
    it("shows `Saldo Cuti` for leave:balance:read only", () => {
        expect(itemsFor([PERMISSIONS.leave.balanceRead])).toEqual([["Saldo Cuti", "/cuti/saldo"]]);
    });

    it("shows `Riwayat Unggah` for leave:balance:adjust only", () => {
        expect(itemsFor([PERMISSIONS.leave.balanceAdjust])).toEqual([["Riwayat Unggah", "/cuti/penyesuaian"]]);
    });

    it("shows both items for HR and no group for another user", () => {
        expect(itemsFor([PERMISSIONS.leave.balanceRead, PERMISSIONS.leave.balanceAdjust])).toEqual([
            ["Saldo Cuti", "/cuti/saldo"],
            ["Riwayat Unggah", "/cuti/penyesuaian"],
        ]);
        expect(itemsFor([PERMISSIONS.employee.read])).toBeUndefined();
    });
});
