/** @vitest-environment jsdom */
// AC161 (BR27): the back link of the page head, with a real router.
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { EMPLOYEE_NAV_ITEMS } from "@/components/employee-shell/bottom-nav";
import { EmployeeTopBar } from "@/components/employee-shell/top-bar";

afterEach(cleanup);

async function open(entries: string[]) {
  const root = createRootRoute({ component: () => <EmployeeTopBar title="Judul" /> });
  const paths = [...EMPLOYEE_NAV_ITEMS.map((item) => String(item.to)), "/me/attendance/history", "/me/address", "/me/notifications", "/me/announcements"];
  const router = createRouter({
    routeTree: root.addChildren(paths.map((to) => createRoute({ getParentRoute: () => root, path: to }))),
    history: createMemoryHistory({ initialEntries: entries, initialIndex: entries.length - 1 }),
  });
  render(<RouterProvider router={router as never} />);
  await screen.findByRole("banner");
  return router;
}

describe("the back link", () => {
  it.each(EMPLOYEE_NAV_ITEMS.map((item) => String(item.to)))("a page of a menu item has none: %s", async (path) => {
    await open([path]);
    expect(screen.queryByRole("link", { name: "Kembali" })).toBeNull();
  });

  it.each([
    ["/me/address", "/me"],
    ["/me/attendance/history", "/me/attendance"],
    ["/me/notifications", "/me/home"],
    ["/me/announcements", "/me/home"],
  ])("a page that opens first goes up: %s to %s", async (path, parent) => {
    const router = await open([path]);
    const link = screen.getByRole("link", { name: "Kembali" });
    expect(link.getAttribute("href")).toBe(parent);
    fireEvent.click(link);
    await waitFor(() => expect(router.state.location.pathname).toBe(parent));
  });

  it("returns to the page before it, not to the menu item", async () => {
    const router = await open(["/me/home"]);
    await router.navigate({ to: "/me/address" as never });
    fireEvent.click(await screen.findByRole("link", { name: "Kembali" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/me/home"));
  });
});
