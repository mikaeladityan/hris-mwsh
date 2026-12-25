/** @vitest-environment jsdom */
// AC160 (BR27): the bottom navigation with a real router. `Link` marks a prefix match by itself, so `/me` needs the real check.
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { EMPLOYEE_NAV_ITEMS, EmployeeBottomNav } from "@/components/employee-shell/bottom-nav";

afterEach(cleanup);

async function currentItems(path: string) {
    const root = createRootRoute({ component: () => <EmployeeBottomNav /> });
    const paths = [...EMPLOYEE_NAV_ITEMS.map((item) => String(item.to)), "/me/attendance/history", "/me/address"];
    const router = createRouter({
        routeTree: root.addChildren(paths.map((to) => createRoute({ getParentRoute: () => root, path: to }))),
        history: createMemoryHistory({ initialEntries: [path] }),
    });
    render(<RouterProvider router={router as never} />);
    const nav = await screen.findByRole("navigation", { name: "Navigasi utama" });
    return within(nav)
        .getAllByRole("link")
        .filter((link) => link.getAttribute("aria-current") === "page")
        .map((link) => link.textContent);
}

describe("the current item", () => {
    it.each([
        ["/me/home", "Beranda"],
        ["/me/attendance", "Absensi"],
        ["/me/attendance/history", "Absensi"],
        ["/me", "Akun"],
        ["/me/address", "Akun"],
    ])("on %s it is only %s", async (path, label) => {
        expect(await currentItems(path)).toEqual([label]);
    });
});
