// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AnchorHTMLAttributes } from "react";
import { SidebarNav } from "@/components/layout/sidebar-nav";
import type { SidebarGroupConfig } from "@/components/layout/sidebar.config";

// QA Q5 (main PR #857, L545): two sibling menus may share a title, so the sidebar key must not be the title alone.
const groups = vi.hoisted(() => ({ value: [] as SidebarGroupConfig[] }));
vi.mock("@/components/layout/use.navigation", () => ({ useNavigation: () => ({ sidebarGroups: groups.value }) }));
// The anomaly count is a read of the Query cache (attendance); this case tests the keys, so the read is off.
vi.mock("@/features/attendance/use.attendance", () => ({ useAnomalySidebarBadge: (list: unknown) => list }));
vi.mock("@tanstack/react-router", () => ({
    useRouterState: ({ select }: { select: (router: { location: { pathname: string; search: object } }) => unknown }) =>
        select({ location: { pathname: "/", search: {} } }),
    Link: ({ to, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) => <a href={to} {...props} />,
}));
afterEach(cleanup);

describe("sidebar keys", () => {
    it("QA Q5 renders sibling leaves and branches with one title without a duplicate React key", () => {
        groups.value = [{
            label: "Uji",
            items: [
                { title: "Rekomendasi", url: "/a" },
                { title: "Rekomendasi", url: "/b" },
                { title: "Induk", items: [{ title: "Anak A", url: "/c" }] },
                { title: "Induk", items: [{ title: "Anak B", url: "/d" }] },
            ],
        }];
        const consoleError = vi.spyOn(console, "error").mockImplementation(() => undefined);
        try {
            render(<SidebarNav />);
            expect(screen.getAllByText("Rekomendasi")).toHaveLength(2);
            expect(screen.getAllByText("Induk")).toHaveLength(2);
            const duplicateKeys = consoleError.mock.calls.filter((call) => String(call[0]).includes("two children with the same key"));
            expect(duplicateKeys).toEqual([]);
        } finally {
            consoleError.mockRestore();
        }
    });
});
