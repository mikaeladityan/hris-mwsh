// The sidebar item `Daftar Permohonan` of the group "Cuti dan Lembur" (permohonan ui.md → Screen flow: HR opens `Daftar Permohonan`).
// Hiding is UX only; the API `RequirePerm` stays the authority (FS01).
import { describe, expect, it } from "vitest";
import { filterSidebarGroups, isSidebarLeafActive, SIDEBAR_GROUPS, type PermPredicate } from "@/components/layout/sidebar.config";
import { PERMISSIONS } from "@/shared/permissions";

const canFrom =
    (perms: string[]): PermPredicate =>
    (perm) =>
        (Array.isArray(perm) ? perm : [perm]).some((key) => perms.includes(key));

const itemsFor = (perms: string[]) =>
    filterSidebarGroups(SIDEBAR_GROUPS, canFrom(perms))
        .find((group) => group.label === "Cuti dan Lembur")
        ?.items.map((item) => [item.title, item.url]);

describe("sidebar item Daftar Permohonan", () => {
    it("shows the item for permohonan:read only", () => {
        expect(itemsFor([PERMISSIONS.permohonan.read])).toEqual([["Daftar Permohonan", "/permohonan"]]);
    });

    it("hides the item without permohonan:read, and keeps `Persetujuan` for an approver", () => {
        expect(itemsFor([PERMISSIONS.permohonan.approve])).toEqual([["Persetujuan", "/permohonan/persetujuan"]]);
        expect(itemsFor([PERMISSIONS.permohonan.createOnbehalf])).toBeUndefined();
    });

    it("shows both items, `Persetujuan` first, for an HR that holds both keys", () => {
        expect(itemsFor([PERMISSIONS.permohonan.read, PERMISSIONS.permohonan.approve])).toEqual([
            ["Persetujuan", "/permohonan/persetujuan"],
            ["Daftar Permohonan", "/permohonan"],
        ]);
    });

    it("is active on the list, the detail, and the create page, but not on the queue", () => {
        const item = SIDEBAR_GROUPS.flatMap((group) => group.items).find((entry) => entry.title === "Daftar Permohonan");
        expect(item).toBeDefined();
        if (!item) return;
        expect(isSidebarLeafActive(item, "/permohonan", {})).toBe(true);
        expect(isSidebarLeafActive(item, "/permohonan/buat", {})).toBe(true);
        expect(isSidebarLeafActive(item, "/permohonan/11111111-1111-4111-8111-111111111111", {})).toBe(true);
        expect(isSidebarLeafActive(item, "/permohonan/persetujuan", {})).toBe(false);
        expect(isSidebarLeafActive(item, "/permohonan/persetujuan/lembur/abc", {})).toBe(false);
    });
});
