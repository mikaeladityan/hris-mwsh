// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import type { ResponseDivisionDTO } from "@hris/shared/rbac/division/division.schema";
import type { ResponsePositionDTO } from "@hris/shared/rbac/position/position.schema";
import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";

vi.mock("@/features/rbac/division/division.service", () => ({
    list: vi.fn(), tree: vi.fn(), create: vi.fn(), update: vi.fn(), changeVisibility: vi.fn(), hardDelete: vi.fn(),
}));
vi.mock("@/features/rbac/position/position.service", () => ({
    list: vi.fn(), create: vi.fn(), update: vi.fn(), saveOrder: vi.fn(), remove: vi.fn(),
}));
vi.mock("@/features/rbac/role/role.service", () => ({
    list: vi.fn(), detail: vi.fn(), create: vi.fn(), updatePermissions: vi.fn(), remove: vi.fn(),
}));
vi.mock("@/features/rbac/account/account.service", () => ({ list: vi.fn(), assignRole: vi.fn() }));

import { ApiClientError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";
import { PERMISSIONS } from "@/shared/permissions";
import { currentUserAtom } from "@/features/auth/auth.store";
import { roleOptionQueries } from "@/features/user/user.queries";

const ROLE_OPTIONS_QUERY_KEY = roleOptionQueries.options().queryKey;
import * as divisionService from "@/features/rbac/division/division.service";
import * as positionService from "@/features/rbac/position/position.service";
import * as roleService from "@/features/rbac/role/role.service";
import * as accountService from "@/features/rbac/account/account.service";
import { useActionDivision, useFormDivision, useHiddenDivisions } from "@/features/rbac/division/use.division";
import { useActionPositionOrder, useFormPosition } from "@/features/rbac/position/use.position";
import { useActionRole, useFormRole } from "@/features/rbac/role/use.role";
import { useActionRbacAccount, useRbacAccounts } from "@/features/rbac/account/use.account";

const A = "11111111-1111-4111-8111-111111111111";
const B = "22222222-2222-4222-8222-222222222222";
const C = "33333333-3333-4333-8333-333333333333";
const NOW = new Date("2026-10-16T00:00:00.000Z");
const division: ResponseDivisionDTO = { id: A, name: "Produksi", slug: "produksi", parent_id: null, created_at: NOW, updated_at: NOW, deleted_at: null };
const position: ResponsePositionDTO = { id: B, name: "Staff", slug: "staff", rank: 4, is_cross_division: false, is_system: false, role_count: 0, created_at: NOW, updated_at: NOW };
const role: ResponseRoleDTO = {
    id: C, slug: "produksi-staff", name: "Produksi · Staff",
    division: { id: A, name: "Produksi", slug: "produksi" },
    position: { id: B, name: "Staff", slug: "staff", rank: 4, is_system: false, is_cross_division: false },
    permissions: [], account_count: 0, created_at: NOW, updated_at: NOW,
};

const clients: QueryClient[] = [];
function setup(permissions: string[] = []) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor", email: "admin@example.test", status: "ACTIVE", role: "produksi-manager",
        permissions, is_system: false, profile: { first_name: "Admin", last_name: null, photo: null },
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    clients.push(client);
    const invalidate = vi.spyOn(client, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}><QueryClientProvider client={client}>{children}</QueryClientProvider></Provider>
    );
    return { store, invalidate, wrapper };
}
const keysOf = (spy: ReturnType<typeof setup>["invalidate"]) => spy.mock.calls.map(([filters]) => filters?.queryKey);

afterEach(() => {
    cleanup();
    clients.splice(0).forEach((client) => client.clear());
    vi.resetAllMocks();
});

describe("Division mutations", () => {
    it("update refreshes the tree, Roles, accounts and the user Role options", async () => {
        vi.mocked(divisionService.update).mockResolvedValue(division);
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useFormDivision(), { wrapper });
        await act(async () => { await result.current.update.mutateAsync({ id: A, body: { parent_id: null } }); });
        expect(divisionService.update).toHaveBeenCalledWith(A, { parent_id: null });
        expect(keysOf(invalidate)).toEqual([["rbac.division"], ["rbac.role"], ["rbac.account"], [...ROLE_OPTIONS_QUERY_KEY]]);
    });

    it("hide sends action=hide and uses the same dependents", async () => {
        vi.mocked(divisionService.changeVisibility).mockResolvedValue({ message: "ok" });
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useActionDivision(), { wrapper });
        await act(async () => { await result.current.hide.mutateAsync(A); });
        expect(divisionService.changeVisibility).toHaveBeenCalledWith(A, "hide");
        expect(keysOf(invalidate)).toEqual([["rbac.division"], ["rbac.role"], ["rbac.account"], [...ROLE_OPTIONS_QUERY_KEY]]);
    });
});

describe("Hidden Divisions (#114)", () => {
    it("show sends action=show and refreshes the same dependents", async () => {
        vi.mocked(divisionService.changeVisibility).mockResolvedValue({ message: "ok" });
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useActionDivision(), { wrapper });
        await act(async () => { await result.current.show.mutateAsync(A); });
        expect(vi.mocked(divisionService.changeVisibility).mock.calls).toEqual([[A, "show"]]);
        expect(keysOf(invalidate)).toEqual([["rbac.division"], ["rbac.role"], ["rbac.account"], [...ROLE_OPTIONS_QUERY_KEY]]);
    });

    it("useHiddenDivisions lists hidden Divisions only when enabled", async () => {
        vi.mocked(divisionService.list).mockResolvedValue({ items: [{ ...division, deleted_at: new Date() }], total: 1, page: 1, take: 100, query: {} });
        const { wrapper } = setup();
        const off = renderHook(() => useHiddenDivisions(false), { wrapper });
        expect(off.result.current.items).toEqual([]);
        expect(divisionService.list).not.toHaveBeenCalled();
        const on = renderHook(() => useHiddenDivisions(true), { wrapper });
        await waitFor(() => expect(on.result.current.items).toHaveLength(1));
        expect(vi.mocked(divisionService.list).mock.calls).toEqual([[{ visibility: "hidden", take: 100 }]]);
    });
});

describe("Position mutations", () => {
    it("create refreshes only the Position list", async () => {
        vi.mocked(positionService.create).mockResolvedValue(position);
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useFormPosition(), { wrapper });
        await act(async () => { await result.current.create.mutateAsync({ name: "Staff" }); });
        expect(keysOf(invalidate)).toEqual([["rbac.position"]]);
    });

    it("update refreshes every view that shows the Position", async () => {
        vi.mocked(positionService.update).mockResolvedValue({ ...position, is_cross_division: true });
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useFormPosition(), { wrapper });
        await act(async () => { await result.current.update.mutateAsync({ id: B, body: { is_cross_division: true } }); });
        expect(keysOf(invalidate)).toEqual([["rbac.position"], ["rbac.division"], ["rbac.role"], ["rbac.account"], [...ROLE_OPTIONS_QUERY_KEY]]);
    });

    it("saving the rank order sends the ids and refreshes Positions, tree and Roles", async () => {
        vi.mocked(positionService.saveOrder).mockResolvedValue(undefined);
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useActionPositionOrder(), { wrapper });
        await act(async () => { await result.current.saveOrder.mutateAsync({ ids: [B, A] }); });
        expect(positionService.saveOrder).toHaveBeenCalledWith({ ids: [B, A] });
        expect(keysOf(invalidate)).toEqual([["rbac.position"], ["rbac.division"], ["rbac.role"]]);
    });

    it("a stale rank order shows a toast and reloads the Positions", async () => {
        vi.mocked(positionService.saveOrder).mockRejectedValue(new ApiClientError(409, "Urutan berubah", { code: "POSITION_ORDER_STALE" }));
        const { store, invalidate, wrapper } = setup();
        const { result } = renderHook(() => useActionPositionOrder(), { wrapper });
        await act(async () => {
            await expect(result.current.saveOrder.mutateAsync({ ids: [B] })).rejects.toBeInstanceOf(ApiClientError);
        });
        expect(store.get(errorAtom).message).toBe("Daftar posisi sudah berubah. Urutan dimuat ulang, silakan atur lagi.");
        expect(keysOf(invalidate)).toEqual([["rbac.position"]]);
    });

    it("another order error shows the API message and does not reload", async () => {
        vi.mocked(positionService.saveOrder).mockRejectedValue(new ApiClientError(403, "Forbidden"));
        const { store, invalidate, wrapper } = setup();
        const { result } = renderHook(() => useActionPositionOrder(), { wrapper });
        await act(async () => {
            await expect(result.current.saveOrder.mutateAsync({ ids: [B] })).rejects.toBeInstanceOf(ApiClientError);
        });
        expect(store.get(errorAtom).message).toBe("Forbidden");
        expect(keysOf(invalidate)).toEqual([]);
    });
});

describe("Role mutations", () => {
    it("create refreshes Roles, tree, Positions and the user Role options", async () => {
        vi.mocked(roleService.create).mockResolvedValue(role);
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useFormRole(), { wrapper });
        await act(async () => { await result.current.create.mutateAsync({ division_id: A, position_id: B }); });
        expect(keysOf(invalidate)).toEqual([["rbac.role"], ["rbac.division"], ["rbac.position"], [...ROLE_OPTIONS_QUERY_KEY]]);
    });

    it("updatePermissions refreshes only Roles", async () => {
        vi.mocked(roleService.updatePermissions).mockResolvedValue({ ...role, permissions: ["item:fg:read"] });
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useFormRole(), { wrapper });
        await act(async () => { await result.current.updatePermissions.mutateAsync({ id: C, body: { permissions: ["item:fg:read"] } }); });
        expect(roleService.updatePermissions).toHaveBeenCalledWith(C, { permissions: ["item:fg:read"] });
        expect(keysOf(invalidate)).toEqual([["rbac.role"]]);
    });

    it("remove refreshes Roles, tree, Positions and the user Role options", async () => {
        vi.mocked(roleService.remove).mockResolvedValue({ message: "ok" });
        const { invalidate, wrapper } = setup();
        const { result } = renderHook(() => useActionRole(), { wrapper });
        await act(async () => { await result.current.remove.mutateAsync(C); });
        expect(keysOf(invalidate)).toEqual([["rbac.role"], ["rbac.division"], ["rbac.position"], [...ROLE_OPTIONS_QUERY_KEY]]);
    });
});

describe("Account assignment", () => {
    it("assignRole refreshes accounts, tree, Roles and the user list", async () => {
        vi.mocked(accountService.assignRole).mockResolvedValue(undefined);
        const { invalidate, wrapper } = setup([PERMISSIONS.system.accountAssign]);
        const { result } = renderHook(() => useActionRbacAccount(), { wrapper });
        await act(async () => { await result.current.assignRole.mutateAsync({ id: A, body: { role_id: C } }); });
        expect(accountService.assignRole).toHaveBeenCalledWith(A, { role_id: C });
        expect(keysOf(invalidate)).toEqual([["rbac.account"], ["rbac.division"], ["rbac.role"], ["user.list"]]);
    });

    it("a 403 from assignRole shows the API message as a toast", async () => {
        vi.mocked(accountService.assignRole).mockRejectedValue(new ApiClientError(403, "Akses jabatan tujuan melebihi akses Anda"));
        const { store, wrapper } = setup([PERMISSIONS.system.accountAssign]);
        const { result } = renderHook(() => useActionRbacAccount(), { wrapper });
        await act(async () => {
            await expect(result.current.assignRole.mutateAsync({ id: A, body: { role_id: C } })).rejects.toBeInstanceOf(ApiClientError);
        });
        expect(store.get(errorAtom).message).toBe("Akses jabatan tujuan melebihi akses Anda");
    });

    it("useRbacAccounts does not fetch without system:account:assign", async () => {
        const { wrapper } = setup([PERMISSIONS.system.roleManage]);
        const hook = renderHook(() => useRbacAccounts({ role_id: C, page: 1, take: 100 }, true), { wrapper });
        await act(async () => { await hook.result.current.refetch(); });
        expect(accountService.list).not.toHaveBeenCalled();
    });

    it("useRbacAccounts respects the enabled flag", async () => {
        const { wrapper } = setup([PERMISSIONS.system.accountAssign]);
        const hook = renderHook(() => useRbacAccounts({ role_id: C, page: 1, take: 100 }, false), { wrapper });
        await act(async () => { await hook.result.current.refetch(); });
        expect(accountService.list).not.toHaveBeenCalled();
    });

    it("useRbacAccounts fetches with system:account:assign", async () => {
        vi.mocked(accountService.list).mockResolvedValue({ items: [], total: 0, page: 1, take: 100, query: {} });
        const { wrapper } = setup([PERMISSIONS.system.accountAssign]);
        renderHook(() => useRbacAccounts({ role_id: C, page: 1, take: 100 }, true), { wrapper });
        await waitFor(() => expect(accountService.list).toHaveBeenCalledWith({ role_id: C, page: 1, take: 100 }));
    });
});
