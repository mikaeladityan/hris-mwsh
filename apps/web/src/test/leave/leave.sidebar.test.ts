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

const dataMasterItems = (perms: string[]) =>
    filterSidebarGroups(SIDEBAR_GROUPS, canFrom(perms))
        .flatMap((group) => group.items)
        .find((item) => item.title === "Data Master")
        ?.items?.map((item) => [item.title, item.url]);

describe("sidebar item Jenis Cuti/Izin (leave ui.md → Screen flow: a Data Master manager opens Data Master)", () => {
    it("shows the item in the Data Master submenu for master-data:manage", () => {
        expect(dataMasterItems([PERMISSIONS.masterData.manage])).toContainEqual(["Jenis Cuti/Izin", "/master-data/jenis-cuti"]);
    });

    it("hides Data Master and the item without master-data:manage", () => {
        expect(dataMasterItems([PERMISSIONS.leave.balanceRead])).toBeUndefined();
    });
});

describe("sidebar group Cuti dan Lembur", () => {
    it("shows `Saldo Cuti` for leave:balance:read only", () => {
        expect(itemsFor([PERMISSIONS.leave.balanceRead])).toEqual([["Saldo Cuti", "/cuti/saldo"]]);
    });

    it("shows `Riwayat Unggah` for leave:balance:adjust only", () => {
        expect(itemsFor([PERMISSIONS.leave.balanceAdjust])).toEqual([["Riwayat Unggah", "/cuti/penyesuaian"]]);
    });

    it("shows `Perintah Lembur` for the order keys (create, approve, read) and for no other overtime key (overtime ui.md → Entry points)", () => {
        for (const key of [PERMISSIONS.overtime.orderCreate, PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.read]) {
            expect(itemsFor([key])).toContainEqual(["Perintah Lembur", "/lembur/perintah"]);
        }
        expect(itemsFor([PERMISSIONS.overtime.verify])?.map(([title]) => title) ?? []).not.toContain("Perintah Lembur");
    });

    it("shows `Verifikasi Lembur` for overtime:verify or overtime:read, and `Kerja Hari Libur` for overtime:holiday-work:validate or overtime:read (overtime ui.md → Entry points)", () => {
        for (const key of [PERMISSIONS.overtime.verify, PERMISSIONS.overtime.read]) {
            expect(itemsFor([key])).toContainEqual(["Verifikasi Lembur", "/lembur/verifikasi"]);
        }
        for (const key of [PERMISSIONS.overtime.holidayWorkValidate, PERMISSIONS.overtime.read]) {
            expect(itemsFor([key])).toContainEqual(["Kerja Hari Libur", "/lembur/hari-libur"]);
        }
        expect(itemsFor([PERMISSIONS.overtime.verify])?.map(([title]) => title)).not.toContain("Kerja Hari Libur");
        expect(itemsFor([PERMISSIONS.overtime.holidayWorkValidate])?.map(([title]) => title)).not.toContain("Verifikasi Lembur");
        expect(itemsFor([PERMISSIONS.overtime.orderCreate])?.map(([title]) => title)).not.toContain("Verifikasi Lembur");
    });

    it("shows both items for HR and no group for another user", () => {
        expect(itemsFor([PERMISSIONS.leave.balanceRead, PERMISSIONS.leave.balanceAdjust])).toEqual([
            ["Saldo Cuti", "/cuti/saldo"],
            ["Riwayat Unggah", "/cuti/penyesuaian"],
        ]);
        expect(itemsFor([PERMISSIONS.employee.read])).toBeUndefined();
    });
});
