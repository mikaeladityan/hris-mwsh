/** @vitest-environment jsdom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The Dashboard user counts query the user list only for a holder of `user:read`.
const state = vi.hoisted(() => ({ perms: new Set<string>(), useQuery: vi.fn() }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/auth/use.permissions", () => ({ usePermissions: () => ({ has: (key: string) => state.perms.has(key) }) }));
vi.mock("@tanstack/react-query", async (importOriginal) => ({ ...(await importOriginal<typeof import("@tanstack/react-query")>()), useQuery: state.useQuery }));

import { PERMISSIONS } from "@/shared/permissions";
import { DashboardPage } from "@/features/dashboard/components/dashboard-page";

beforeEach(() => {
    state.perms = new Set();
    state.useQuery.mockReset();
    state.useQuery.mockReturnValue({ data: { total: 7 }, isLoading: false });
});
afterEach(cleanup);

describe("DashboardPage KPI gating", () => {
    it("shows no access and disables every query without user:read", () => {
        render(<DashboardPage />);
        expect(screen.getAllByText("Anda tidak punya akses")).toHaveLength(3);
        expect(state.useQuery.mock.calls.map(([options]) => options.enabled)).toEqual([false, false, false]);
    });

    it("enables every query and shows the counts for a holder of user:read", () => {
        state.perms = new Set([PERMISSIONS.user.read]);
        render(<DashboardPage />);
        expect(state.useQuery.mock.calls.map(([options]) => options.enabled)).toEqual([true, true, true]);
        expect(screen.getByText("Akun terdaftar")).toBeTruthy();
        expect(screen.queryByText("Anda tidak punya akses")).toBeNull();
    });

    it("reads the user list with take 1 per status", () => {
        state.perms = new Set([PERMISSIONS.user.read]);
        render(<DashboardPage />);
        const params = state.useQuery.mock.calls.map(([options]) => options.queryKey.at(-1));
        expect(params).toEqual([{ take: 1 }, { take: 1, status: "ACTIVE" }, { take: 1, status: "SUSPENDED" }]);
    });
});
