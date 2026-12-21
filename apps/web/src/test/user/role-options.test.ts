// @vitest-environment jsdom
import React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

vi.mock("@/features/user/user.functions", () => ({ userRoleOptionsFn: vi.fn() }));

import { userRoleOptionsFn } from "@/features/user/user.functions";
import { listRoleOptions } from "@/features/user/user.service";
import { roleOptionQueries } from "@/features/user/user.queries";
import { toRoleSelectOptions, useRoleOptions } from "@/features/user/use.user";
import { USER_ROLE_OPTIONS_KEY } from "@/features/rbac/rbac-keys";

const roleOptionsMock = vi.mocked(userRoleOptionsFn);
const reply = (data: unknown) => roleOptionsMock.mockResolvedValueOnce({ ok: true, data } as never);
afterEach(() => {
    cleanup();
    roleOptionsMock.mockReset();
});

const ROLE_ID = "11111111-1111-4111-8111-111111111111";
const SYSTEM_ROLE_ID = "99999999-9999-4999-8999-999999999999";
const option = { id: ROLE_ID, slug: "produksi-staff", name: "Produksi · Staff", is_system: false };
const systemOption = { id: SYSTEM_ROLE_ID, slug: "developer", name: "Developer", is_system: true };

describe("user Role options", () => {
    it("calls userRoleOptionsFn and parses the options", async () => {
        reply([option]);
        await expect(listRoleOptions()).resolves.toEqual([option]);
        expect(roleOptionsMock.mock.calls).toEqual([[{ data: {} }]]);
    });

    it("rejects a response in the old Position shape", async () => {
        reply([{ id: ROLE_ID, name: "Staff", slug: "staff" }]);
        await expect(listRoleOptions()).rejects.toThrow();
    });

    it("labels each option with the Role display name", () => {
        expect(toRoleSelectOptions([option])).toEqual([{ value: ROLE_ID, label: "Produksi · Staff" }]);
    });

    it("keeps all Roles by default for the user-list filter", () => {
        expect(toRoleSelectOptions([option, systemOption])).toEqual([
            { value: ROLE_ID, label: "Produksi · Staff" },
            { value: SYSTEM_ROLE_ID, label: "Developer" },
        ]);
    });

    it("excludes system Roles when excludeSystem is true for user dialogs", () => {
        expect(toRoleSelectOptions([option, systemOption], { excludeSystem: true })).toEqual([
            { value: ROLE_ID, label: "Produksi · Staff" },
        ]);
    });

    it("uses the one Role options key that the RBAC hooks invalidate", () => {
        expect(roleOptionQueries.options().queryKey).toEqual(["user.role-options"]);
        expect(roleOptionQueries.options().queryKey).toBe(USER_ROLE_OPTIONS_KEY);
    });

    it("offers all Roles by default via useRoleOptions for the user-list filter", async () => {
        reply([option, systemOption]);
        const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
        const wrapper = ({ children }: { children: React.ReactNode }) =>
            React.createElement(QueryClientProvider, { client }, children);

        const { result } = renderHook(() => useRoleOptions(), { wrapper });
        await waitFor(() => expect(result.current.isLoading).toBe(false));

        expect(result.current.options).toEqual([
            { value: ROLE_ID, label: "Produksi · Staff" },
            { value: SYSTEM_ROLE_ID, label: "Developer" },
        ]);
    });

    it("excludes system Roles via useRoleOptions({ excludeSystem: true }) for create and change-Role dialogs", async () => {
        reply([option, systemOption]);
        const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
        const wrapper = ({ children }: { children: React.ReactNode }) =>
            React.createElement(QueryClientProvider, { client }, children);

        const { result } = renderHook(() => useRoleOptions({ excludeSystem: true }), { wrapper });
        await waitFor(() => expect(result.current.isLoading).toBe(false));

        expect(result.current.options).toEqual([
            { value: ROLE_ID, label: "Produksi · Staff" },
        ]);
    });
});
