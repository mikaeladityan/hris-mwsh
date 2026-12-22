/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

const router = vi.hoisted(() => ({ search: {} as Record<string, unknown>, navigate: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => router.navigate,
    useSearch: () => router.search,
}));
vi.mock("@/features/organization/organization.service", () => ({
    assignments: vi.fn(),
    contracts: vi.fn(),
    expiring: vi.fn(),
    divisions: vi.fn(),
    positions: vi.fn(),
    contractTypes: vi.fn(),
    createAssignment: vi.fn(),
    cancelAssignment: vi.fn(),
    createContract: vi.fn(),
    cancelContract: vi.fn(),
    createContractType: vi.fn(),
    updateContractType: vi.fn(),
    deleteContractType: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import { EMPLOYEE_KEY } from "@/features/employee/employee.queries";
import { ORGANIZATION_KEY } from "@/features/organization/organization.queries";
import * as organizationService from "@/features/organization/organization.service";
import {
    useActionOrganization,
    useAssignmentCreateSlot,
    useAssignments,
    useContractCreateSlot,
    useContractTypeLookup,
    useContracts,
    useDivisionLookup,
    useExpiringContracts,
    useExpiringTableState,
    useFormAssignmentCreate,
    useFormContractCreate,
    useFormContractType,
    usePositionLookup,
} from "@/features/organization/use.organization";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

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
    return { store, qc, invalidate, wrapper };
}

afterEach(() => {
    vi.resetAllMocks();
    router.search = {};
});

describe("READ hooks wait for employee:read (L073; the API RequirePerm decides)", () => {
    it("useAssignments loads the full history with employee:read and passes as_of (O-AC14, O-AC44)", async () => {
        vi.mocked(organizationService.assignments).mockResolvedValue({ items: [] } as never);
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        const { result } = renderHook(() => useAssignments(ID, "2026-12-01"), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ items: [] }));
        expect(vi.mocked(organizationService.assignments).mock.calls).toEqual([[ID, "2026-12-01"]]);
    });

    it("useAssignments, useContracts, and useExpiringContracts never fetch without employee:read", () => {
        const { wrapper } = makeWrapper([PERMISSIONS.employee.manage]);
        renderHook(() => useAssignments(ID), { wrapper });
        renderHook(() => useContracts(ID), { wrapper });
        renderHook(() => useExpiringContracts({}), { wrapper });
        expect(organizationService.assignments).not.toHaveBeenCalled();
        expect(organizationService.contracts).not.toHaveBeenCalled();
        expect(organizationService.expiring).not.toHaveBeenCalled();
    });

    it("useContracts waits for an id (O-AC24)", async () => {
        vi.mocked(organizationService.contracts).mockResolvedValue({ items: [] } as never);
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        renderHook(() => useContracts(undefined), { wrapper });
        expect(organizationService.contracts).not.toHaveBeenCalled();
        const { result } = renderHook(() => useContracts(ID), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ items: [] }));
    });

    it("useExpiringContracts loads the worklist page (O-AC30)", async () => {
        const page = { items: [], total: 0, page: 1, take: 25, query: {} };
        vi.mocked(organizationService.expiring).mockResolvedValue(page);
        const { wrapper } = makeWrapper([PERMISSIONS.employee.read]);
        const { result } = renderHook(() => useExpiringContracts({ within_days: 30 }), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual(page));
        expect(vi.mocked(organizationService.expiring).mock.calls).toEqual([[{ within_days: 30 }]]);
    });

    it("the lookups need no permission key (O-AC35, O-AC43)", async () => {
        vi.mocked(organizationService.divisions).mockResolvedValue({ items: [] } as never);
        vi.mocked(organizationService.positions).mockResolvedValue({ items: [] } as never);
        vi.mocked(organizationService.contractTypes).mockResolvedValue({ items: [] } as never);
        const { wrapper } = makeWrapper([]);
        const divisions = renderHook(() => useDivisionLookup({ search: "a" }), { wrapper });
        const positions = renderHook(() => usePositionLookup({}), { wrapper });
        const types = renderHook(() => useContractTypeLookup({}), { wrapper });
        await waitFor(() => expect(divisions.result.current.data).toEqual({ items: [] }));
        await waitFor(() => expect(positions.result.current.data).toEqual({ items: [] }));
        await waitFor(() => expect(types.result.current.data).toEqual({ items: [] }));
        expect(vi.mocked(organizationService.divisions).mock.calls).toEqual([[{ search: "a" }]]);
    });
});

describe("useExpiringTableState keeps the worklist state in the URL (FD04, O-AC32)", () => {
    const patchOf = () => (router.navigate.mock.calls[0]?.[0] as { search: (prev: Record<string, unknown>) => unknown }).search;

    it("defaults to page 1 and leaves the window to Settings", () => {
        const { result } = renderHook(() => useExpiringTableState());
        expect(result.current.queryParams).toEqual({ page: 1, within_days: undefined, company_id: undefined });
    });

    it("reads the filters of the URL", () => {
        router.search = { within_days: 45, company_id: ID, page: 2 };
        const { result } = renderHook(() => useExpiringTableState());
        expect(result.current.queryParams).toEqual({ page: 2, within_days: 45, company_id: ID });
    });

    it("a filter change resets the page to 1, a page change keeps the filters", () => {
        const { result } = renderHook(() => useExpiringTableState());
        act(() => void result.current.setWithinDays(60));
        expect(patchOf()({ page: 3, company_id: ID })).toEqual({ page: 1, company_id: ID, within_days: 60 });
        router.navigate.mockClear();
        act(() => void result.current.setPage(4));
        expect(patchOf()({ within_days: 60 })).toEqual({ within_days: 60, page: 4 });
    });
});

const assignmentCommand = {
    assignment_type_id: ID,
    division_id: ID,
    position_id: ID,
    location_id: ID,
    employee_type_id: ID,
    work_arrangement_id: ID,
    start_date: "2026-12-22",
};
const contractCommand = { contract_type_id: ID, contract_number: "K-1", start_date: "2026-12-22" };

describe("useFormAssignmentCreate (O-AC1, FS10, FS12)", () => {
    function setup() {
        const ctx = makeWrapper([PERMISSIONS.employee.manage]);
        const hook = renderHook(() => useFormAssignmentCreate(useAssignmentCreateSlot(), ID), { wrapper: ctx.wrapper });
        return { ...ctx, ...hook };
    }
    const create = () => vi.mocked(organizationService.createAssignment);

    it("sends the id and a valid UUID idempotency_key, then marks organization and employee reads stale", async () => {
        create().mockResolvedValueOnce({ id: ID } as never);
        const { result, invalidate, store } = setup();

        await act(async () => {
            expect((await result.current.submit(assignmentCommand)).sent).toBe(true);
        });

        expect(create().mock.calls[0]?.[0]).toBe(ID);
        expect(create().mock.calls[0]?.[1].idempotency_key).toMatch(UUID);
        expect(create().mock.calls[0]?.[1]).toMatchObject(assignmentCommand);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ORGANIZATION_KEY, type: "all", refetchType: "none" });
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY, type: "all", refetchType: "none" });
        expect(store.get(notificationAtom).title).toBe("Tambah Penempatan");
    });

    it("resends the same key and payload after a lost answer", async () => {
        create().mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline"))).mockResolvedValueOnce({ id: ID } as never);
        const { result } = setup();
        await act(async () => {
            await result.current.submit(assignmentCommand).catch(() => undefined);
        });
        expect(result.current.status).toBe("uncertain");
        await act(async () => {
            expect((await result.current.resend()).sent).toBe(true);
        });
        expect(create().mock.calls[1]).toEqual(create().mock.calls[0]);
    });

    it("unlocks the form after a 409 overlap (O-AC2)", async () => {
        create().mockRejectedValueOnce(new ApiClientError(409, "Tumpang tindih", { code: "CONFLICT" }));
        const { result } = setup();
        await act(async () => {
            await expect(result.current.submit(assignmentCommand)).rejects.toBeInstanceOf(ApiClientError);
        });
        expect(result.current.status).toBe("failure");
    });
});

describe("useFormContractCreate (O-AC24, FS10, FS12)", () => {
    it("sends the id and a valid UUID idempotency_key", async () => {
        vi.mocked(organizationService.createContract).mockResolvedValueOnce({ id: ID } as never);
        const { wrapper, store } = makeWrapper([PERMISSIONS.employee.manage]);
        const { result } = renderHook(() => useFormContractCreate(useContractCreateSlot(), ID), { wrapper });

        await act(async () => {
            expect((await result.current.submit(contractCommand)).sent).toBe(true);
        });

        const call = vi.mocked(organizationService.createContract).mock.calls[0];
        expect(call?.[0]).toBe(ID);
        expect(call?.[1].idempotency_key).toMatch(UUID);
        expect(call?.[1]).toMatchObject(contractCommand);
        expect(store.get(notificationAtom).title).toBe("Tambah Kontrak");
    });
});

describe("useActionOrganization cancel (O-AC13)", () => {
    it("cancelAssignment sends the reason and invalidates the roots with type all", async () => {
        vi.mocked(organizationService.cancelAssignment).mockResolvedValueOnce({ id: ID } as never);
        const { wrapper, invalidate } = makeWrapper([PERMISSIONS.employee.manage]);
        const { result } = renderHook(() => useActionOrganization(), { wrapper });

        await act(async () => {
            await result.current.cancelAssignment.mutateAsync({ id: ID, body: { reason: "Salah input" } });
        });

        expect(vi.mocked(organizationService.cancelAssignment).mock.calls).toEqual([[ID, { reason: "Salah input" }]]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ORGANIZATION_KEY, type: "all" });
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY, type: "all" });
    });

    it("cancelContract sends the reason", async () => {
        vi.mocked(organizationService.cancelContract).mockResolvedValueOnce({ id: ID } as never);
        const { wrapper } = makeWrapper([PERMISSIONS.employee.manage]);
        const { result } = renderHook(() => useActionOrganization(), { wrapper });
        await act(async () => {
            await result.current.cancelContract.mutateAsync({ id: ID, body: { reason: "Salah input" } });
        });
        expect(vi.mocked(organizationService.cancelContract).mock.calls).toEqual([[ID, { reason: "Salah input" }]]);
    });

    it("sets the error toast with the API message", async () => {
        vi.mocked(organizationService.cancelContract).mockRejectedValueOnce(new ApiClientError(409, "Sudah dibatalkan"));
        const { wrapper, store } = makeWrapper([PERMISSIONS.employee.manage]);
        const { result } = renderHook(() => useActionOrganization(), { wrapper });
        await act(async () => {
            await result.current.cancelContract.mutateAsync({ id: ID, body: { reason: "x" } }).catch(() => undefined);
        });
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Sudah dibatalkan"));
    });

    it("deleteContractType maps to the delete call and refreshes the lookups (O-AC23)", async () => {
        vi.mocked(organizationService.deleteContractType).mockResolvedValueOnce(undefined as never);
        const { wrapper, invalidate } = makeWrapper([PERMISSIONS.masterData.manage]);
        const { result } = renderHook(() => useActionOrganization(), { wrapper });
        await act(async () => {
            await result.current.deleteContractType.mutateAsync(ID);
        });
        expect(vi.mocked(organizationService.deleteContractType).mock.calls).toEqual([[ID]]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ORGANIZATION_KEY, type: "all" });
    });
});

describe("useFormContractType (O-AC22, O-AC23)", () => {
    it("create sends the body and update sends the id and the body", async () => {
        vi.mocked(organizationService.createContractType).mockResolvedValueOnce({ id: ID } as never);
        vi.mocked(organizationService.updateContractType).mockResolvedValueOnce({ id: ID } as never);
        const { wrapper, invalidate } = makeWrapper([PERMISSIONS.masterData.manage]);
        const { result } = renderHook(() => useFormContractType(), { wrapper });

        await act(async () => {
            await result.current.create.mutateAsync({ name: "PKWT", category: "FIXED_TERM" } as never);
            await result.current.update.mutateAsync({ id: ID, body: { active: false } });
        });

        expect(vi.mocked(organizationService.createContractType).mock.calls).toEqual([[{ name: "PKWT", category: "FIXED_TERM" }]]);
        expect(vi.mocked(organizationService.updateContractType).mock.calls).toEqual([[ID, { active: false }]]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ORGANIZATION_KEY, type: "all" });
    });

    it("keeps the API message of a 409 duplicate name for the form (O-AC22)", async () => {
        vi.mocked(organizationService.createContractType).mockRejectedValueOnce(new ApiClientError(409, "Nama sudah ada", { code: "CONFLICT" }));
        const { wrapper } = makeWrapper([PERMISSIONS.masterData.manage]);
        const { result } = renderHook(() => useFormContractType(), { wrapper });
        await act(async () => {
            await expect(result.current.create.mutateAsync({ name: "PKWT" } as never)).rejects.toBeInstanceOf(ApiClientError);
        });
    });
});
