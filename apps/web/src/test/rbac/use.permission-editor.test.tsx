// @vitest-environment jsdom
import { beforeEach, describe, expect, test, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";

const catalogMock = vi.fn();
const detailMock = vi.fn();
const mutateMock = vi.fn();
vi.mock("@/features/rbac/permission/permission.service", () => ({ list: (...args: unknown[]) => catalogMock(...args) }));
vi.mock("@/features/rbac/role/role.service", () => ({ detail: (...args: unknown[]) => detailMock(...args) }));
vi.mock("@/features/rbac/role/use.role", () => ({
    useFormRole: () => ({ updatePermissions: { mutate: mutateMock, isPending: false } }),
}));

import { usePermissionEditor } from "@/features/rbac/role/use.permission-editor";

const NOW = new Date("2026-10-16T00:00:00.000Z");
const makeRole = (id: string, permissions: string[], isSystem = false): ResponseRoleDTO => ({
    id, slug: id, name: `Produksi · ${id}`,
    division: { id: "d1", name: "Produksi", slug: "produksi" },
    position: { id: `p-${id}`, name: id, slug: id, rank: isSystem ? null : 2, is_system: isSystem, is_cross_division: false },
    permissions, account_count: 0, created_at: NOW, updated_at: NOW,
});
const role = makeRole("r1", ["a"]);

function makeWrapper() {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

describe("usePermissionEditor", () => {
    beforeEach(() => {
        catalogMock.mockReset().mockResolvedValue([
            { key: "a", description: "A", module: "system" },
            { key: "b", description: "B", module: "system" },
            { key: "c", description: "C", module: "system" },
        ]);
        detailMock.mockReset().mockImplementation(async (id: string) => (id === "r1" ? role : makeRole(id, ["b", "c"])));
        mutateMock.mockReset();
    });

    test("initializes once from the Role detail and enables save only for a real diff", async () => {
        const { result } = renderHook(() => usePermissionEditor({ open: true, role }), { wrapper: makeWrapper() });
        await waitFor(() => expect(result.current.isInitialized).toBe(true));
        expect(result.current.canSave).toBe(false);
        act(() => result.current.toggleScope(["a", "b"]));
        expect(result.current.selected).toEqual(new Set(["a", "b"]));
        expect(result.current.canSave).toBe(true);
    });

    test("saves the full Role key list through useFormRole", async () => {
        const { result } = renderHook(() => usePermissionEditor({ open: true, role }), { wrapper: makeWrapper() });
        await waitFor(() => expect(result.current.isInitialized).toBe(true));
        act(() => result.current.toggleScope(["b"]));
        act(() => result.current.save());
        expect(mutateMock).toHaveBeenCalledWith({ id: "r1", body: { permissions: ["a", "b"] } }, expect.any(Object));
    });

    test("an added key the actor cannot delegate blocks the save; a saved one does not (QA Q8)", async () => {
        const delegable = (key: string) => key !== "a" && key !== "c";
        const { result } = renderHook(() => usePermissionEditor({ open: true, role, delegable }), { wrapper: makeWrapper() });
        await waitFor(() => expect(result.current.isInitialized).toBe(true));
        act(() => result.current.toggleScope(["b"]));
        expect(result.current.undelegableAdded).toEqual([]);
        expect(result.current.canSave).toBe(true);
        act(() => result.current.toggleScope(["c"]));
        expect(result.current.undelegableAdded).toEqual(["c"]);
        expect(result.current.canSave).toBe(false);
        act(() => result.current.save());
        expect(mutateMock).not.toHaveBeenCalled();
    });

    test("does not call any query when closed", async () => {
        const { result } = renderHook(() => usePermissionEditor({ open: false, role }), { wrapper: makeWrapper() });
        await act(async () => { result.current.retry(); });
        expect(catalogMock).not.toHaveBeenCalled();
        expect(detailMock).not.toHaveBeenCalled();
    });

    test("copyFrom replaces the selection with the source Role keys and records the source", async () => {
        const { result } = renderHook(() => usePermissionEditor({ open: true, role }), { wrapper: makeWrapper() });
        await waitFor(() => expect(result.current.isInitialized).toBe(true));

        await act(async () => { await result.current.copyFrom("r2"); });

        expect(detailMock).toHaveBeenCalledWith("r2");
        expect(result.current.selected).toEqual(new Set(["b", "c"]));
        expect(result.current.diff).toEqual({ added: ["b", "c"], removed: ["a"] });
        expect(result.current.copiedFrom?.id).toBe("r2");
        expect(result.current.isCopying).toBe(false);
        expect(result.current.canSave).toBe(true);
        expect(mutateMock).not.toHaveBeenCalled();
    });

    test("copyFrom ignores a system Role and the Role itself", async () => {
        detailMock.mockImplementation(async (id: string) => (id === "r1" ? role : makeRole(id, [], true)));
        const { result } = renderHook(() => usePermissionEditor({ open: true, role }), { wrapper: makeWrapper() });
        await waitFor(() => expect(result.current.isInitialized).toBe(true));

        await act(async () => { await result.current.copyFrom("developer"); });
        expect(result.current.selected).toEqual(new Set(["a"]));
        expect(result.current.copiedFrom).toBeNull();

        await act(async () => { await result.current.copyFrom("r1"); });
        expect(detailMock.mock.calls.filter(([id]) => id === "r1")).toHaveLength(1);
        expect(result.current.selected).toEqual(new Set(["a"]));
    });

    test("closing the editor clears the copy source", async () => {
        const wrapper = makeWrapper();
        const { result, rerender } = renderHook(({ open }) => usePermissionEditor({ open, role }), { wrapper, initialProps: { open: true } });
        await waitFor(() => expect(result.current.isInitialized).toBe(true));
        await act(async () => { await result.current.copyFrom("r2"); });
        expect(result.current.copiedFrom?.id).toBe("r2");
        rerender({ open: false });
        await waitFor(() => expect(result.current.copiedFrom).toBeNull());
    });
});

describe("usePermissionEditor levels and prerequisites (#111)", () => {
    const keys = ["user:read", "user:create", "user:update", "user:delete", "activity_log:read", "activity_log:clean"];
    beforeEach(() => {
        catalogMock.mockReset().mockResolvedValue(keys.map((key) => ({ key, description: key, module: key.split(":")[0] })));
        detailMock.mockReset().mockResolvedValue(makeRole("r1", ["user:read"]));
        mutateMock.mockReset();
    });
    const ready = async () => {
        const hook = renderHook(() => usePermissionEditor({ open: true, role: makeRole("r1", ["user:read"]) }), { wrapper: makeWrapper() });
        await waitFor(() => expect(hook.result.current.isInitialized).toBe(true));
        return hook.result;
    };

    test("setScopeLevel applies a level to the scope keys", async () => {
        const result = await ready();
        act(() => result.current.setScopeLevel(["user:read", "user:create", "user:update", "user:delete"], "manage"));
        expect([...result.current.selected].sort()).toEqual(["user:create", "user:read", "user:update"]);
    });

    test("toggleKey on an unselected key adds its prerequisites and reports them", async () => {
        const result = await ready();
        act(() => result.current.toggleKey("activity_log:clean"));
        expect(result.current.selected.has("activity_log:read")).toBe(true);
        expect(result.current.autoAdded).toEqual(["activity_log:read"]);
    });

    test("toggleKey on a needed key asks to confirm, then clears the dependents", async () => {
        const result = await ready();
        act(() => result.current.toggleKey("activity_log:clean"));
        act(() => result.current.toggleKey("activity_log:read"));
        expect(result.current.pendingClear).toEqual({ key: "activity_log:read", dependents: ["activity_log:clean"] });
        expect(result.current.selected.has("activity_log:read")).toBe(true);
        act(() => result.current.confirmClear());
        expect(result.current.selected.has("activity_log:read")).toBe(false);
        expect(result.current.selected.has("activity_log:clean")).toBe(false);
        expect(result.current.pendingClear).toBeNull();
    });

    test("cancelClear keeps the selection", async () => {
        const result = await ready();
        act(() => result.current.toggleKey("activity_log:clean"));
        act(() => result.current.toggleKey("activity_log:read"));
        act(() => result.current.cancelClear());
        expect(result.current.selected.has("activity_log:read")).toBe(true);
        expect(result.current.pendingClear).toBeNull();
    });

    test("a level and select-all add the prerequisites of the keys they add and report them (code review §B r1 F1)", async () => {
        const result = await ready();
        act(() => result.current.setScopeLevel(["activity_log:clean"], "full"));
        expect(result.current.selected.has("activity_log:read")).toBe(true);
        expect(result.current.autoAdded).toEqual(["activity_log:read"]);
        act(() => result.current.setScopeLevel(["activity_log:read", "activity_log:clean"], "none"));
        act(() => result.current.toggleScope(["activity_log:clean"]));
        expect(result.current.selected.has("activity_log:read")).toBe(true);
    });

    test("a key without dependents clears at once", async () => {
        const result = await ready();
        act(() => result.current.toggleKey("user:read"));
        expect(result.current.pendingClear).toBeNull();
        expect(result.current.selected.has("user:read")).toBe(false);
    });
});

describe("usePermissionEditor with level and depends_on from the item metadata", () => {
    const appRole = makeRole("r9", ["payroll:old:read"]);

    beforeEach(() => {
        catalogMock.mockReset().mockResolvedValue([
            { key: "payroll:slip:read", description: "Lihat slip", module: "payroll", level: "view", depends_on: [] },
            { key: "payroll:slip:approve", description: "Setujui slip", module: "payroll", level: "full", depends_on: ["payroll:slip:read"] },
            { key: "payroll:old:read", description: "Lama", module: "payroll", level: "view", depends_on: [], retired: true },
            { key: "payroll:legacy:read", description: "Warisan", module: "payroll", level: "view", depends_on: [], retired: true },
        ]);
        detailMock.mockReset().mockResolvedValue(appRole);
        mutateMock.mockReset();
    });

    async function ready() {
        const hook = renderHook(() => usePermissionEditor({ open: true, role: appRole }), { wrapper: makeWrapper() });
        await waitFor(() => expect(hook.result.current.isInitialized).toBe(true));
        return hook.result;
    }

    test("ticking a catalog key adds its prerequisite from the item metadata (AC52)", async () => {
        const result = await ready();
        act(() => result.current.toggleKey("payroll:slip:approve"));
        expect(result.current.selected).toEqual(new Set(["payroll:old:read", "payroll:slip:approve", "payroll:slip:read"]));
        expect(result.current.autoAdded).toEqual(["payroll:slip:read"]);
    });

    test("unticking the read key asks to confirm and lists the approve key (AC52)", async () => {
        const result = await ready();
        act(() => result.current.toggleKey("payroll:slip:approve"));
        act(() => result.current.toggleKey("payroll:slip:read"));
        expect(result.current.pendingClear).toEqual({ key: "payroll:slip:read", dependents: ["payroll:slip:approve"] });
    });

    test("select-all and a scope level never tick the retired key, and the held retired key can be unticked (AC45)", async () => {
        const result = await ready();
        const keys = ["payroll:slip:read", "payroll:slip:approve", "payroll:old:read"];
        // The held retired key is cleared by "Batalkan pilihan" only when the scope is fully on; here it stays held and nothing new retired appears.
        act(() => result.current.setScopeLevel(keys, "full"));
        expect(result.current.selected.has("payroll:old:read")).toBe(true);
        act(() => result.current.toggleKey("payroll:old:read"));
        expect(result.current.selected.has("payroll:old:read")).toBe(false);
        act(() => result.current.toggleScope(keys));
        expect(result.current.selected.has("payroll:old:read")).toBe(false);
        act(() => result.current.toggleKey("payroll:old:read"));
        expect(result.current.selected.has("payroll:old:read")).toBe(false);
    });

    test("copyFrom leaves a retired key the target lacks unselected and keeps one the target holds (BR29)", async () => {
        detailMock.mockImplementation(async (id: string) => (id === "r9" ? appRole : makeRole(id, ["payroll:slip:read", "payroll:old:read", "payroll:legacy:read"])));
        const result = await ready();

        await act(async () => { await result.current.copyFrom("r2"); });

        expect(result.current.selected).toEqual(new Set(["payroll:slip:read", "payroll:old:read"]));
        expect(result.current.selected.has("payroll:legacy:read")).toBe(false);
        expect(result.current.copiedFrom?.id).toBe("r2");
    });
});
