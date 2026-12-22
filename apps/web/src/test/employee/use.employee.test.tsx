/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({ search: {} as Record<string, unknown>, navigate: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => router.navigate,
    useSearch: () => router.search,
}));
vi.mock("@/features/employee/employee.service", () => ({
    list: vi.fn(),
    detail: vi.fn(),
    statusHistory: vi.fn(),
    formConfig: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    changeStatus: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import * as employeeService from "@/features/employee/employee.service";
import {
    useEmployeeDetail,
    useEmployeeFormConfig,
    useEmployeeList,
    useEmployeeQuery,
    useEmployeeStatusHistory,
    useEmployeeTableState,
} from "@/features/employee/use.employee";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "11111111-1111-4111-8111-111111111111";
const emptyPage = { items: [], total: 0, page: 1, take: 25, query: {} };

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
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </Provider>
    );
    return { qc, wrapper };
}

afterEach(() => {
    vi.resetAllMocks();
    router.search = {};
});

describe("READ hooks are gated by the permission key (FD10, L073; the API RequirePerm decides)", () => {
    it("useEmployeeList loads the page with employee:read (E-AC24)", async () => {
        vi.mocked(employeeService.list).mockResolvedValue(emptyPage);
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        const { result } = renderHook(() => useEmployeeList({ page: 1, take: 25 }), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual(emptyPage));
        expect(vi.mocked(employeeService.list).mock.calls).toEqual([[{ page: 1, take: 25 }]]);
    });

    it("useEmployeeList never fetches without employee:read", () => {
        const { wrapper } = makeWrapper([PERMISSIONS.employee.manage]);
        renderHook(() => useEmployeeList({}), { wrapper });
        expect(employeeService.list).not.toHaveBeenCalled();
    });

    it("useEmployeeDetail and useEmployeeStatusHistory wait for an id (E-AC1, E-AC9)", async () => {
        vi.mocked(employeeService.detail).mockResolvedValue({ id: ID } as never);
        vi.mocked(employeeService.statusHistory).mockResolvedValue({ items: [] } as never);
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        renderHook(() => useEmployeeDetail(undefined), { wrapper });
        renderHook(() => useEmployeeStatusHistory(undefined), { wrapper });
        expect(employeeService.detail).not.toHaveBeenCalled();
        expect(employeeService.statusHistory).not.toHaveBeenCalled();

        const detail = renderHook(() => useEmployeeDetail(ID), { wrapper });
        const history = renderHook(() => useEmployeeStatusHistory(ID), { wrapper });
        await waitFor(() => expect(detail.result.current.data).toEqual({ id: ID }));
        await waitFor(() => expect(history.result.current.data).toEqual({ items: [] }));
        expect(vi.mocked(employeeService.detail).mock.calls).toEqual([[ID]]);
        expect(vi.mocked(employeeService.statusHistory).mock.calls).toEqual([[ID]]);
    });

    it("useEmployeeDetail never fetches without employee:read", () => {
        const { wrapper } = makeWrapper([]);
        renderHook(() => useEmployeeDetail(ID), { wrapper });
        expect(employeeService.detail).not.toHaveBeenCalled();
    });

    it("useEmployeeFormConfig needs employee:manage (E-AC14)", async () => {
        vi.mocked(employeeService.formConfig).mockResolvedValue({ required_fields: ["full_name"] } as never);
        const reader = makeWrapper([PERMISSIONS.employee.read]);
        renderHook(() => useEmployeeFormConfig(), { wrapper: reader.wrapper });
        expect(employeeService.formConfig).not.toHaveBeenCalled();

        const manager = makeWrapper([PERMISSIONS.employee.manage]);
        const { result } = renderHook(() => useEmployeeFormConfig(), { wrapper: manager.wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ required_fields: ["full_name"] }));
    });

    it("useEmployeeQuery returns items and total of the page", async () => {
        vi.mocked(employeeService.list).mockResolvedValue({ ...emptyPage, total: 7 });
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        const { result } = renderHook(() => useEmployeeQuery({}), { wrapper });
        await waitFor(() => expect(result.current.total).toBe(7));
        expect(result.current.items).toEqual([]);
    });
});

describe("useEmployeeTableState keeps the list state in the URL (FD04, E-AC34; page size 25)", () => {
    it("defaults to page 1 and take 25", () => {
        const { result } = renderHook(() => useEmployeeTableState());
        expect(result.current.queryParams).toMatchObject({ page: 1, take: 25 });
    });

    it("reads the filters of the URL into the query params", () => {
        router.search = { status: "ACTIVE", company_id: ID, page: 3, search: "budi" };
        const { result } = renderHook(() => useEmployeeTableState());
        expect(result.current.queryParams).toMatchObject({ status: "ACTIVE", company_id: ID, page: 3, take: 25, search: "budi" });
    });

    it("a filter change goes to the URL and resets the page to 1", () => {
        router.search = { page: 4 };
        const { result } = renderHook(() => useEmployeeTableState());
        act(() => void result.current.setStatus("SUSPENDED"));

        const call = router.navigate.mock.calls[0]?.[0] as { search: (prev: Record<string, unknown>) => unknown };
        expect(call.search({ page: 4, search: "x" })).toEqual({ page: 1, search: "x", status: "SUSPENDED" });
    });

    it("setPage changes only the page", () => {
        const { result } = renderHook(() => useEmployeeTableState());
        act(() => void result.current.setPage(2));
        const call = router.navigate.mock.calls[0]?.[0] as { search: (prev: Record<string, unknown>) => unknown };
        expect(call.search({ status: "ACTIVE" })).toEqual({ status: "ACTIVE", page: 2 });
    });
});
