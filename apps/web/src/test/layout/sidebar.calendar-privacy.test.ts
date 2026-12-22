// T41: the sidebar entries of the calendar and privacy-notice modules (calendar/ui.md → Menu;
// privacy-notice/ui.md → Entry points). The sidebar is UX only (FS01): the route guard and the API stay the authority.
import { describe, expect, it } from "vitest";
import {
    SIDEBAR_GROUPS,
    filterSidebarGroups,
    isSidebarLeafActive,
    type PermPredicate,
    type SidebarItemConfig,
} from "@/components/layout/sidebar.config";
import { PERMISSIONS } from "@/shared/permissions";

const routeSources = import.meta.glob<string>("/src/app/**/*.tsx", { query: "?raw", import: "default", eager: true });

function canFrom(perms: string[]): PermPredicate {
    const set = new Set(perms);
    return (perm) => (Array.isArray(perm) ? perm : [perm]).some((key) => set.has(key));
}

function visible(perms: string[]): Array<[string | undefined, string[]]> {
    return filterSidebarGroups(SIDEBAR_GROUPS, canFrom(perms)).map((group) => [group.label, group.items.map((item) => item.title ?? "")]);
}

function leaf(title: string): SidebarItemConfig {
    const found = SIDEBAR_GROUPS.flatMap((group) => group.items).find((item) => item.title === title);
    if (!found) throw new Error(`no sidebar item ${title}`);
    return found;
}

describe("sidebar group Kalender (calendar ui.md Menu)", () => {
    it("shows the three items, in the documented order, to a holder of calendar:read", () => {
        const group = visible([PERMISSIONS.calendar.read]).find(([label]) => label === "Kalender");
        expect(group?.[1]).toEqual(["Kalender", "Perubahan Kalender", "Sumber Hari Libur"]);
    });

    it("hides the whole group, label included, without calendar:read", () => {
        expect(visible([PERMISSIONS.calendar.manage, PERMISSIONS.calendar.approve]).some(([label]) => label === "Kalender")).toBe(false);
    });

    it("links each item to the route that has the same read key as its guard", () => {
        for (const title of ["Kalender", "Perubahan Kalender", "Sumber Hari Libur"]) {
            const item = leaf(title);
            expect(item.perm).toBe(PERMISSIONS.calendar.read);
            const file = [`/src/app/(application)${item.url}/index.tsx`, `/src/app/(application)${item.url}.tsx`].find((f) => f in routeSources);
            expect(file, `route file of ${item.url}`).toBeDefined();
            expect(routeSources[file ?? ""]).toContain("requirePermission(context.store, PERMISSIONS.calendar.read)");
        }
    });

    it("keeps Kalender active on its own detail path only, not on the two sibling screens", () => {
        const calendar = leaf("Kalender");
        expect(isSidebarLeafActive(calendar, "/calendar", {})).toBe(true);
        expect(isSidebarLeafActive(calendar, "/calendar/3f2c", {})).toBe(true);
        expect(isSidebarLeafActive(calendar, "/calendar/changes", {})).toBe(false);
        expect(isSidebarLeafActive(calendar, "/calendar/changes/new", {})).toBe(false);
        expect(isSidebarLeafActive(calendar, "/calendar/source", {})).toBe(false);
    });

    it("marks Perubahan Kalender and Sumber Hari Libur active on their own paths, with their sub-paths", () => {
        expect(isSidebarLeafActive(leaf("Perubahan Kalender"), "/calendar/changes", {})).toBe(true);
        expect(isSidebarLeafActive(leaf("Perubahan Kalender"), "/calendar/changes/new", {})).toBe(true);
        expect(isSidebarLeafActive(leaf("Perubahan Kalender"), "/calendar/changes/9a1b", {})).toBe(true);
        expect(isSidebarLeafActive(leaf("Perubahan Kalender"), "/calendar", {})).toBe(false);
        expect(isSidebarLeafActive(leaf("Sumber Hari Libur"), "/calendar/source", {})).toBe(true);
        expect(isSidebarLeafActive(leaf("Sumber Hari Libur"), "/calendar", {})).toBe(false);
    });
});

describe("sidebar item Pemberitahuan Privasi (privacy-notice ui.md Entry points)", () => {
    it("shows the item only to a holder of privacy-notice:read", () => {
        expect(visible([PERMISSIONS.privacyNotice.read]).flatMap(([, titles]) => titles)).toContain("Pemberitahuan Privasi");
        expect(visible([PERMISSIONS.privacyNotice.manage]).flatMap(([, titles]) => titles)).not.toContain("Pemberitahuan Privasi");
        expect(visible([]).flatMap(([, titles]) => titles)).not.toContain("Pemberitahuan Privasi");
    });

    it("links to the list route, which has the same read key as its guard", () => {
        const item = leaf("Pemberitahuan Privasi");
        expect(item.url).toBe("/privacy-notice");
        expect(item.perm).toBe(PERMISSIONS.privacyNotice.read);
        expect(routeSources["/src/app/(application)/privacy-notice/index.tsx"]).toContain(
            "requirePermission(context.store, PERMISSIONS.privacyNotice.read)",
        );
    });

    it("stays active on the form and the detail screens of the module", () => {
        const item = leaf("Pemberitahuan Privasi");
        expect(isSidebarLeafActive(item, "/privacy-notice/new", {})).toBe(true);
        expect(isSidebarLeafActive(item, "/privacy-notice/5d0e", {})).toBe(true);
        expect(isSidebarLeafActive(item, "/calendar", {})).toBe(false);
    });

    it("adds no employee-shell entry: the sidebar has no /me/privacy-notice link (the shell owns it)", () => {
        const urls = SIDEBAR_GROUPS.flatMap((group) => group.items).map((item) => item.url);
        expect(urls).not.toContain("/me/privacy-notice");
    });
});
