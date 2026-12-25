/** @vitest-environment jsdom */
import { render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMISSIONS } from "@/shared/permissions";

const hooks = vi.hoisted(() => ({
    pathname: "/system-settings/parameters",
    count: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    // The rest props carry the role and handlers that a Radix `asChild` parent injects.
    Link: ({ children, to, ...rest }: { children: React.ReactNode; to: string }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
    Outlet: () => <div data-testid="outlet" />,
    useLocation: () => ({ pathname: hooks.pathname }),
}));
vi.mock("@/features/settings/approval/use.approval", () => ({
    useApprovalCount: (filters: unknown, enabled?: boolean) => hooks.count(filters, enabled),
}));

import { SettingsShell } from "@/features/settings/components/settings-shell";

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

function renderShell(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    render(
        <JotaiProvider store={store}>
            <SettingsShell />
        </JotaiProvider>,
    );
}
const tabNames = () => screen.getAllByRole("tab").map((tab) => tab.textContent);

beforeEach(() => {
    hooks.pathname = "/system-settings/parameters";
    hooks.count.mockReset();
    hooks.count.mockReturnValue({ data: undefined });
});
afterEach(() => vi.clearAllMocks());

describe("Pengaturan shell: tab bar by permission (ui.md Shell)", () => {
    it("shows the title and the six tabs, without Data Master, to a holder of both keys (AC58, AC169)", () => {
        renderShell([PERMISSIONS.settings.read, PERMISSIONS.masterData.manage]);

        expect(screen.getByRole("heading", { name: "Pengaturan" })).toBeTruthy();
        expect(tabNames()).toEqual(["Parameter", "Persetujuan", "Workflow", "Template", "Jam Tenang", "Perapian Nama"]);
        expect(screen.getByTestId("outlet")).toBeTruthy();
    });

    it("shows the tab Perapian Nama to an account with settings:read only, and marks it on its own path (AC169)", () => {
        hooks.pathname = "/system-settings/name-tidy";
        renderShell([PERMISSIONS.settings.read]);

        expect(tabNames()).toContain("Perapian Nama");
        expect(screen.getByRole("tab", { name: "Perapian Nama" }).getAttribute("aria-selected")).toBe("true");
    });

    it("marks the tab Jam Tenang as selected on its own path", () => {
        hooks.pathname = "/system-settings/quiet-hours";
        renderShell([PERMISSIONS.settings.read]);

        expect(screen.getByRole("tab", { name: "Jam Tenang" }).getAttribute("aria-selected")).toBe("true");
    });

    it("hides Parameter, Persetujuan, Workflow, Template, Jam Tenang, and Perapian Nama without settings:read", () => {
        renderShell([PERMISSIONS.masterData.manage]);

        expect(screen.queryAllByRole("tab")).toEqual([]);
    });

    it("marks the tab of the current path as selected", () => {
        hooks.pathname = "/system-settings/templates/settings.change_submitted";
        renderShell([PERMISSIONS.settings.read, PERMISSIONS.masterData.manage]);

        expect(screen.getByRole("tab", { name: "Template" }).getAttribute("aria-selected")).toBe("true");
        expect(screen.getByRole("tab", { name: "Parameter" }).getAttribute("aria-selected")).toBe("false");
    });

    it("counts the approvals of the actor on the Persetujuan tab only with settings:read", () => {
        hooks.count.mockReturnValue({ data: 4 });
        renderShell([PERMISSIONS.settings.read]);

        expect(screen.getByRole("tab", { name: /Persetujuan/ }).textContent).toBe("Persetujuan4");
        expect(hooks.count).toHaveBeenCalledWith({ status: "pending", assigned_to_me: true }, true);
    });
});
