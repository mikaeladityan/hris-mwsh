/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/employee/import/import.service", () => ({
    config: vi.fn(),
    listBatches: vi.fn(),
    detail: vi.fn(),
    rows: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import { EMPLOYEE_KEY } from "@/features/employee/employee.queries";
import { EMPLOYEE_IMPORT_KEY } from "@/features/employee/import/import.queries";
import * as importService from "@/features/employee/import/import.service";
import { useImportBatch, useImportBatchList, useImportConfig, useImportRows } from "@/features/employee/import/use.import";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";

function makeWrapper(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor",
        email: "hr@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        is_system: false,
        profile: { first_name: "HR", last_name: null, photo: null },
    });
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </Provider>
    );
    return { qc, invalidate, wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("READ hooks wait for their permission key (L073)", () => {
    it("the config needs employee:import and not the approver key alone", () => {
        const approver = makeWrapper([PERMISSIONS.employee.importApprove]);
        renderHook(() => useImportConfig(), { wrapper: approver.wrapper });
        expect(importService.config).not.toHaveBeenCalled();

        const uploader = makeWrapper([PERMISSIONS.employee.import]);
        renderHook(() => useImportConfig(), { wrapper: uploader.wrapper });
        expect(importService.config).toHaveBeenCalledTimes(1);
    });

    it.each([[PERMISSIONS.employee.import], [PERMISSIONS.employee.importApprove]])("the list, the detail, and the rows open for %s", async (key) => {
        vi.mocked(importService.listBatches).mockResolvedValue({ items: [], total: 0 } as never);
        vi.mocked(importService.detail).mockResolvedValue({ id: ID, status: "STAGED" } as never);
        vi.mocked(importService.rows).mockResolvedValue({ items: [], total: 0 } as never);
        const { wrapper } = makeWrapper([key]);
        renderHook(() => useImportBatchList({ page: 1 }), { wrapper });
        renderHook(() => useImportBatch(ID), { wrapper });
        renderHook(() => useImportRows(ID, { state: "all" }, false), { wrapper });
        await waitFor(() => expect(importService.rows).toHaveBeenCalledTimes(1));
        expect(importService.listBatches).toHaveBeenCalledWith({ page: 1 });
        expect(importService.detail).toHaveBeenCalledWith(ID);
        expect(importService.rows).toHaveBeenCalledWith(ID, { state: "all" });
    });

    it("an account without an import key reads nothing", () => {
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        renderHook(() => useImportBatchList({}), { wrapper });
        renderHook(() => useImportBatch(ID), { wrapper });
        renderHook(() => useImportRows(ID, {}, false), { wrapper });
        expect(importService.listBatches).not.toHaveBeenCalled();
        expect(importService.detail).not.toHaveBeenCalled();
        expect(importService.rows).not.toHaveBeenCalled();
    });

    it("the detail and the rows never fetch without an id", () => {
        const { wrapper } = makeWrapper([PERMISSIONS.employee.import]);
        renderHook(() => useImportBatch(undefined), { wrapper });
        renderHook(() => useImportRows(undefined, {}, false), { wrapper });
        expect(importService.detail).not.toHaveBeenCalled();
        expect(importService.rows).not.toHaveBeenCalled();
    });
});

describe("useImportBatch refreshes what the publish changed, once (FD05)", () => {
    const rootCalls = (invalidate: { mock: { calls: unknown[][] } }) => invalidate.mock.calls.map((call) => (call[0] as { queryKey: unknown }).queryKey);

    it("invalidates the employee, user, and import roots when a batch it saw PUBLISHING becomes PUBLISHED", async () => {
        vi.mocked(importService.detail).mockResolvedValueOnce({ id: ID, status: "PUBLISHING" } as never).mockResolvedValue({ id: ID, status: "PUBLISHED" } as never);
        const { qc, invalidate, wrapper } = makeWrapper([PERMISSIONS.employee.import]);
        const { result } = renderHook(() => useImportBatch(ID), { wrapper });
        await waitFor(() => expect(result.current.data?.status).toBe("PUBLISHING"));
        expect(rootCalls(invalidate)).not.toContainEqual(EMPLOYEE_KEY);

        await qc.refetchQueries({ queryKey: EMPLOYEE_IMPORT_KEY });
        await waitFor(() => expect(rootCalls(invalidate)).toContainEqual(EMPLOYEE_KEY));
        expect(rootCalls(invalidate)).toContainEqual(USER_LIST_KEY);
        expect(rootCalls(invalidate)).toContainEqual(EMPLOYEE_IMPORT_KEY);
        expect(invalidate.mock.calls.every((call) => (call[0] as { type?: string }).type === "all")).toBe(true);
    });

    it("does not invalidate when it opens a batch that is already PUBLISHED", async () => {
        vi.mocked(importService.detail).mockResolvedValue({ id: ID, status: "PUBLISHED" } as never);
        const { invalidate, wrapper } = makeWrapper([PERMISSIONS.employee.import]);
        const { result } = renderHook(() => useImportBatch(ID), { wrapper });
        await waitFor(() => expect(result.current.data?.status).toBe("PUBLISHED"));
        expect(rootCalls(invalidate)).toEqual([]);
    });
});
