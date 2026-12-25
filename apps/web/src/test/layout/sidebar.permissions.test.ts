import { describe, expect, it } from "vitest";
import {
    SIDEBAR_GROUPS,
    SYSTEM_ADMIN_PERMS,
    filterSidebarGroups,
    filterSidebarItems,
    type SidebarGroupConfig,
    type SidebarItemConfig,
    type PermPredicate,
} from "@/components/layout/sidebar.config";
import { PERMISSIONS } from "@/shared/permissions";

/**
 * Build the same predicate `use.navigation.ts` feeds `filterSidebarGroups`:
 * a super-admin passes everything; otherwise the user must hold at least one
 * of the required keys (`hasAny` semantics). `perm` may be a single key or array.
 */
function canFrom(perms: string[], isSuperAdmin = false): PermPredicate {
    const set = new Set(perms);
    return (perm) => {
        if (isSuperAdmin) return true;
        const keys = Array.isArray(perm) ? perm : [perm];
        return keys.some((k) => set.has(k));
    };
}

/** Collect every leaf/branch title present in the filtered tree. */
function titlesOf(groups: SidebarGroupConfig[]): Set<string> {
    const titles = new Set<string>();
    const walk = (items: SidebarItemConfig[]) => {
        for (const item of items) {
            if (item.title) titles.add(item.title);
            if (item.items) walk(item.items);
        }
    };
    groups.forEach((g) => walk(g.items));
    return titles;
}

const GATED = ["Manajemen User", "Struktur Organisasi", "Data Master", "Pengaturan", "Log Aktivitas"] as const;

describe("SIDEBAR_GROUPS permission gating", () => {
    it("shows only the ungated Dashboard to a user without keys", () => {
        const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([]));
        expect([...titlesOf(groups)]).toEqual(["Dashboard"]);
        expect(groups.map((group) => group.label)).toEqual([undefined]);
    });

    it("shows every item to a super-admin", () => {
        const titles = titlesOf(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([], true)));
        for (const title of ["Dashboard", ...GATED]) expect(titles.has(title)).toBe(true);
    });

    it.each([
        ["Manajemen User", [PERMISSIONS.user.read]],
        ["Struktur Organisasi", [PERMISSIONS.system.roleManage]],
        ["Struktur Organisasi", [PERMISSIONS.system.divisionManage]],
        ["Pengaturan", [PERMISSIONS.settings.read]],
        ["Data Master", [PERMISSIONS.masterData.manage]],
        ["Log Aktivitas", [PERMISSIONS.activityLog.read]],
    ])("shows %s for its read key", (title, perms) => {
        const titles = titlesOf(filterSidebarGroups(SIDEBAR_GROUPS, canFrom(perms)));
        expect(titles.has(title)).toBe(true);
        for (const other of GATED.filter((candidate) => candidate !== title)) {
            if (other === "Struktur Organisasi" && SYSTEM_ADMIN_PERMS.some((key) => (perms as string[]).includes(key))) continue;
            expect(titles.has(other)).toBe(false);
        }
    });

    it("shows Pengumuman for announcement:read only, and to a super-admin (T27)", () => {
        expect(titlesOf(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.announcement.read]))).has("Pengumuman")).toBe(true);
        expect(titlesOf(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.announcement.manage]))).has("Pengumuman")).toBe(false);
        expect(titlesOf(filterSidebarGroups(SIDEBAR_GROUPS, canFrom([], true))).has("Pengumuman")).toBe(true);
    });

    it("puts Data Master with its five groups and the leave types above Pengaturan (BR38, BR39, AC52)", () => {
        const items = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([], true)).find((group) => group.label === "Administrasi")?.items ?? [];
        const index = items.findIndex((item) => item.title === "Data Master");
        expect(items[index + 1]?.title).toBe("Pengaturan");
        expect(items[index]?.items?.map((item) => [item.title, item.url])).toEqual([
            ["Perusahaan & Lokasi", "/master-data/companies"],
            ["Penempatan", "/master-data/assignment-types"],
            ["Kontrak & Status", "/master-data/contract-types"],
            ["Kalender & Jadwal", "/master-data/day-types"],
            ["Privasi", "/master-data/privacy-change-categories"],
            ["Jenis Cuti/Izin", "/data-master/jenis-cuti"],
        ]);
    });

    it("shows the Jadwal Kerja group between Karyawan and Administrasi for schedule:read (AC49)", () => {
        const all = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([], true)).map((group) => group.label);
        expect(all).toEqual([undefined, "Karyawan", "Kalender", "Privasi", "Jadwal Kerja", "Absensi", "Cuti dan Lembur", "Administrasi"]);
        const reader = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.schedule.read]));
        expect(reader.map((group) => group.label)).toEqual([undefined, "Jadwal Kerja"]);
        expect(reader[1]?.items.map((item) => [item.title, item.url])).toEqual([
            ["Pola Kerja", "/schedule/patterns"],
            ["Penetapan Pola", "/schedule/assignments"],
            ["Jadwal Mingguan", "/schedule/rosters/entry"],
            ["Siklus", "/schedule/cycles"],
        ]);
    });

    it("hides the Jadwal Kerja group from a user without schedule:read", () => {
        const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.employee.read]));
        expect(groups.map((group) => group.label)).not.toContain("Jadwal Kerja");
    });

    it("keeps the Administrasi label only while one of its items is visible", () => {
        const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.activityLog.read]));
        expect(groups.map((group) => group.label)).toEqual([undefined, "Administrasi"]);
    });

});

describe("filterSidebarItems", () => {
    const tree: SidebarItemConfig[] = [
        { label: "Section A" },
        { title: "Open", url: "/open" },
        { label: "Section B" },
        { title: "Gated", url: "/gated", perm: PERMISSIONS.user.read },
        {
            title: "Branch",
            items: [
                { title: "Child", url: "/branch/child", perm: PERMISSIONS.user.update },
            ],
        },
    ];

    it("drops gated leaves, collapses empty branches, and prunes orphan labels", () => {
        const kept = filterSidebarItems(tree, canFrom([]));
        expect(kept.map((item) => item.label ?? item.title)).toEqual(["Section A", "Open"]);
    });

    it("keeps a branch with a visible child", () => {
        const kept = filterSidebarItems(tree, canFrom([PERMISSIONS.user.update]));
        expect(kept.map((item) => item.label ?? item.title)).toEqual(["Section A", "Open", "Section B", "Branch"]);
    });

    it("requires every allOf key in addition to perm", () => {
        const items: SidebarItemConfig[] = [{ title: "Both", url: "/both", perm: PERMISSIONS.user.read, allOf: [PERMISSIONS.user.update] }];
        expect(filterSidebarItems(items, canFrom([PERMISSIONS.user.read]))).toEqual([]);
        expect(filterSidebarItems(items, canFrom([PERMISSIONS.user.read, PERMISSIONS.user.update]))).toHaveLength(1);
    });

    it("returns an unannotated tree unchanged", () => {
        const items: SidebarItemConfig[] = [{ title: "A", url: "/a" }, { title: "B", url: "/b" }];
        expect(filterSidebarItems(items, canFrom([]))).toEqual(items);
    });
});
