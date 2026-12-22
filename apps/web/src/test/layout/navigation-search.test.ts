import { describe, expect, it } from "vitest";
import { buildNavigationCatalog, searchNavigation } from "@/components/layout/navigation-search";
import { ACCOUNT_MENU_ITEMS } from "@/components/layout/account-menu.config";
import { filterSidebarGroups, filterSidebarItems, SIDEBAR_GROUPS, type SidebarGroupConfig } from "@/components/layout/sidebar.config";
import { PERMISSIONS } from "@/shared/permissions";

const catalog = () => buildNavigationCatalog(filterSidebarGroups(SIDEBAR_GROUPS, () => true), ACCOUNT_MENU_ITEMS);

describe("navigation catalog", () => {
    it("keeps source order, skips headings, and includes account links last", () => {
        const groups: SidebarGroupConfig[] = [{ label: "Master", items: [
            { label: "Heading" }, { title: "Parent", items: [{ title: "Child", url: "/child" }] },
            { title: "Other", url: "/other" }, { title: "External", url: "https://example.com" },
        ] }];
        const entries = buildNavigationCatalog(groups, [{ title: "Profile", url: "/me" }]);
        expect(entries.map(entry => entry.title)).toEqual(["Child", "Other", "Profile"]);
        expect(entries[0]?.context).toBe("Master › Parent");
        expect(entries.at(-1)?.group).toBe("Akun Saya");
    });

    it("merges account aliases into the canonical settings destination", () => {
        const entries = catalog().filter(entry => entry.item.url === "/settings");
        expect(entries).toHaveLength(1);
        expect(entries[0]?.title).toBe("Struktur Organisasi");
        expect(searchNavigation(entries, "struktur akun")).toEqual(entries);
    });

    it("gives no two menu entries one label across the sidebar and the account menu", () => {
        const urlsByTitle = new Map<string, Set<string>>();
        const collect = (items: SidebarGroupConfig["items"]) => {
            for (const item of items) {
                if (item.title && item.url) urlsByTitle.set(item.title, (urlsByTitle.get(item.title) ?? new Set()).add(item.url));
                if (item.items) collect(item.items);
            }
        };
        for (const group of SIDEBAR_GROUPS) collect(group.items);
        collect(ACCOUNT_MENU_ITEMS);
        const clashes = [...urlsByTitle].filter(([, urls]) => urls.size > 1).map(([title]) => title);
        expect(clashes).toEqual([]);
        expect(urlsByTitle.get("Pengaturan")).toEqual(new Set(["/system-settings"]));
    });

    it("builds only from permission-filtered inputs", () => {
        const can = (keys: string | string[]) => (Array.isArray(keys) ? keys : [keys]).includes(PERMISSIONS.activityLog.read);
        const entries = buildNavigationCatalog(filterSidebarGroups(SIDEBAR_GROUPS, can), filterSidebarItems(ACCOUNT_MENU_ITEMS, can));
        expect(searchNavigation(entries, "log aktivitas").map(entry => entry.item.url)).toEqual(["/activity-log"]);
        expect(searchNavigation(entries, "manajemen user")).toEqual([]);
        expect(entries.some(entry => entry.item.url === "/settings")).toBe(false);
    });
});

describe("local navigation matching", () => {
    it("normalizes case, whitespace, punctuation, and word prefixes across parents", () => {
        const results = searchNavigation(catalog(), "  ADMIN--   manaj,  USE. ");
        expect(results.map(entry => entry.item.url)).toEqual(["/user"]);
    });

    it("treats blank input as the full catalog and rejects unmatched or URL input", () => {
        const entries = catalog();
        for (const query of ["", " \n ", "---"]) expect(searchNavigation(entries, query)).toEqual(entries);
        for (const query of ["zzzz", "https://evil.example", "<script>alert(1)</script>"]) expect(searchNavigation(entries, query)).toEqual([]);
    });

    it.each([
        ["mode kerja", "/master-data/assignment-types"],
        ["tipe lokasi", "/master-data/companies"],
        ["jenis kontrak", "/master-data/contract-types"],
        ["alasan perubahan", "/master-data/contract-types"],
    ])("finds the submenu of Data Master through the list name %s (BR39)", (query, url) => {
        expect(searchNavigation(catalog(), query).map(entry => entry.item.url)).toEqual([url]);
    });

    it("finds Pengaturan System through its keyword", () => {
        expect(searchNavigation(catalog(), "system").map(entry => entry.item.url)).toEqual(["/system-settings"]);
    });
});
