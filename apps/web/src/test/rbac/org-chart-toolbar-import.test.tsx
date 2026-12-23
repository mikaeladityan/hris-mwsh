/** @vitest-environment jsdom */
// T25: the "Impor CSV" menu of the org chart toolbar (rbac/ui.md → Import, AC17). It shows with `company:access:all` and at
// least one manage key; each item needs its own key. The permission gates and `<Can>` are the real ones.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { createElement, type ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { OrgChartToolbar } from "@/features/rbac/division/components/org-chart-toolbar";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    // The rest props carry the role and handlers that a Radix `asChild` parent injects.
    // `params` fill the `$name` segments of `to`, as the real Link does.
    Link: ({ to, params, children, ...rest }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { ...rest, href: to.replace(/\$(\w+)/g, (_match, name: string) => params?.[name] ?? "") }, children),
}));

const { divisionManage, positionManage, roleManage } = PERMISSIONS.system;
const allKey = PERMISSIONS.company.accessAll;

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

function renderToolbar(permissions: PermissionKey[]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor",
        email: "admin@example.test",
        status: "ACTIVE",
        role: "operasional-staff",
        permissions,
        is_system: false,
        profile: { first_name: "Admin", last_name: null, photo: null },
    });
    return render(
        <JotaiProvider store={store}>
            <OrgChartToolbar
                search=""
                onSearchChange={() => undefined}
                canSearchAccounts={false}
                allCollapsed={false}
                collapseDisabled={false}
                onToggleCollapseAll={() => undefined}
                onCreateRoot={() => undefined}
            />
        </JotaiProvider>,
    );
}

const trigger = () => screen.queryByRole("button", { name: "Impor CSV" });
const openMenu = () => fireEvent.keyDown(trigger()!, { key: "Enter" });

afterEach(() => cleanup());

describe("OrgChartToolbar: the 'Impor CSV' menu (AC17)", () => {
    it("shows both items for a holder of both manage keys and the all-key", () => {
        renderToolbar([divisionManage, positionManage, allKey]);
        openMenu();
        expect(screen.getByRole("menuitem", { name: "Impor Divisi" }).getAttribute("href")).toBe("/settings/import/divisions");
        expect(screen.getByRole("menuitem", { name: "Impor Posisi" }).getAttribute("href")).toBe("/settings/import/positions");
    });

    it("shows only 'Impor Divisi' for a division:manage holder", () => {
        renderToolbar([divisionManage, allKey]);
        openMenu();
        expect(screen.getByRole("menuitem", { name: "Impor Divisi" })).toBeTruthy();
        expect(screen.queryByRole("menuitem", { name: "Impor Posisi" })).toBeNull();
    });

    it("shows only 'Impor Posisi' for a position:manage holder", () => {
        renderToolbar([positionManage, allKey]);
        openMenu();
        expect(screen.getByRole("menuitem", { name: "Impor Posisi" })).toBeTruthy();
        expect(screen.queryByRole("menuitem", { name: "Impor Divisi" })).toBeNull();
    });

    it("hides the button without company:access:all, even with both manage keys", () => {
        renderToolbar([divisionManage, positionManage]);
        expect(trigger()).toBeNull();
    });

    it("hides the button with the all-key alone, and with a manage key of another list", () => {
        renderToolbar([allKey]);
        expect(trigger()).toBeNull();
        cleanup();
        renderToolbar([roleManage, allKey]);
        expect(trigger()).toBeNull();
    });

    it("keeps 'Divisi puncak' as the one primary button, left of nothing else primary", () => {
        renderToolbar([divisionManage, allKey]);
        expect(screen.getByRole("button", { name: /Divisi puncak/ }).className).toContain("bg-primary");
        expect(trigger()?.className).not.toContain("bg-primary");
    });
});
