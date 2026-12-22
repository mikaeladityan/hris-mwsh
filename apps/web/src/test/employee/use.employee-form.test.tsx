/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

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
import { EMPLOYEE_KEY } from "@/features/employee/employee.queries";
import * as employeeService from "@/features/employee/employee.service";
import { useActionEmployee, useEmployeeCreateSlot, useFormEmployee, useFormEmployeeCreate } from "@/features/employee/use.employee-form";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";

const ID = "11111111-1111-4111-8111-111111111111";
const REASON = "22222222-2222-4222-8222-222222222222";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function makeWrapper() {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor",
        email: "hr@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions: [],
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

afterEach(() => vi.resetAllMocks());

const command = {
    company_id: ID,
    full_name: "Budi",
    join_date: "2026-12-22",
    email: "budi@example.test",
    division_id: ID,
    position_id: ID,
    location_id: ID,
    employee_type_id: ID,
    work_arrangement_id: ID,
};
const created = { id: ID, employee_number: "MDL202612220042" } as never;
const create = () => vi.mocked(employeeService.create);

describe("useFormEmployeeCreate (E-AC11, E-AC43, FS10, FS12)", () => {
    function setup() {
        const ctx = makeWrapper();
        const hook = renderHook(() => useFormEmployeeCreate(useEmployeeCreateSlot()), { wrapper: ctx.wrapper });
        return { ...ctx, ...hook };
    }

    it("sends one valid UUID idempotency_key in the body (E-AC11)", async () => {
        create().mockResolvedValueOnce(created);
        const { result, store } = setup();

        await act(async () => {
            expect((await result.current.submit(command)).sent).toBe(true);
        });

        expect(create()).toHaveBeenCalledTimes(1);
        const body = create().mock.calls[0]?.[0];
        expect(body?.idempotency_key).toMatch(UUID);
        expect(body).toMatchObject(command);
        expect(store.get(notificationAtom).title).toBe("Tambah Karyawan");
    });

    it("sends the same key and payload on Kirim Ulang after a lost answer; the replayed 201 is a success (E-AC43)", async () => {
        create()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce(created);
        const { result } = setup();

        await act(async () => {
            await expect(result.current.submit(command)).rejects.toBeInstanceOf(ApiOutcomeUnknownError);
        });
        expect(result.current.status).toBe("uncertain");
        await act(async () => {
            expect((await result.current.resend()).sent).toBe(true);
        });

        expect(create().mock.calls[1]).toEqual(create().mock.calls[0]);
        expect(result.current.status).toBe("success");
    });

    it("a rejection of the first send unlocks the form and shows the API error to the caller (E-AC12)", async () => {
        create().mockRejectedValueOnce(new ApiClientError(409, "Email sudah dipakai", { code: "CONFLICT" }));
        const { result } = setup();

        await act(async () => {
            await expect(result.current.submit(command)).rejects.toBeInstanceOf(ApiClientError);
        });

        expect(result.current.status).toBe("failure");
        expect(result.current.canResend).toBe(false);
    });

    it("a rejected resend keeps the outcome uncertain: no code proves the replay check ran first", async () => {
        create()
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockRejectedValueOnce(new ApiClientError(422, "Gagal", { code: "VALIDATION_ERROR" }));
        const { result } = setup();
        await act(async () => {
            await result.current.submit(command).catch(() => undefined);
        });

        await act(async () => {
            await result.current.resend().catch(() => undefined);
        });

        expect(result.current.status).toBe("uncertain");
    });

    it("a confirmed save marks the employee and user lists stale (the account shows in /users)", async () => {
        create().mockResolvedValueOnce(created);
        const { result, invalidate } = setup();

        await act(async () => {
            await result.current.submit(command);
        });

        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY, type: "all", refetchType: "none" });
        expect(invalidate).toHaveBeenCalledWith({ queryKey: USER_LIST_KEY, type: "all", refetchType: "none" });
    });
});

describe("useFormEmployee update (E-AC33)", () => {
    it("sends the id and the body, then invalidates the employee root with type all", async () => {
        vi.mocked(employeeService.update).mockResolvedValueOnce(created);
        const { wrapper, invalidate, store } = makeWrapper();
        const { result } = renderHook(() => useFormEmployee(ID), { wrapper });

        await act(async () => {
            await result.current.update.mutateAsync({ phone: "0812" });
        });

        expect(vi.mocked(employeeService.update).mock.calls).toEqual([[ID, { phone: "0812" }]]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY, type: "all" });
        expect(store.get(notificationAtom).title).toBe("Ubah Data Karyawan");
    });

    it("sets the error toast on a failure", async () => {
        vi.mocked(employeeService.update).mockRejectedValueOnce(new ApiClientError(409, "Karyawan sudah final"));
        const { wrapper, store } = makeWrapper();
        const { result } = renderHook(() => useFormEmployee(ID), { wrapper });

        await act(async () => {
            await result.current.update.mutateAsync({ phone: "0812" }).catch(() => undefined);
        });

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Karyawan sudah final"));
    });
});

describe("useActionEmployee changeStatus (E-AC8, E-AC9)", () => {
    it("sends the state change and invalidates the employee and user roots (the account state moves too)", async () => {
        vi.mocked(employeeService.changeStatus).mockResolvedValueOnce(created);
        const { wrapper, invalidate, store } = makeWrapper();
        const { result } = renderHook(() => useActionEmployee(ID), { wrapper });

        await act(async () => {
            await result.current.changeStatus.mutateAsync({ to_status: "SUSPENDED", reason_id: REASON, note: null });
        });

        expect(vi.mocked(employeeService.changeStatus).mock.calls).toEqual([
            [ID, { to_status: "SUSPENDED", reason_id: REASON, note: null }],
        ]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_KEY, type: "all" });
        expect(invalidate).toHaveBeenCalledWith({ queryKey: USER_LIST_KEY, type: "all" });
        expect(store.get(notificationAtom).title).toBe("Ubah Status Karyawan");
    });

    it("keeps the API message for a conflict so the dialog can reload (409)", async () => {
        vi.mocked(employeeService.changeStatus).mockRejectedValueOnce(new ApiClientError(409, "Status sudah berubah"));
        const { wrapper, store } = makeWrapper();
        const { result } = renderHook(() => useActionEmployee(ID), { wrapper });

        await act(async () => {
            await result.current.changeStatus.mutateAsync({ to_status: "ACTIVE", reason_id: REASON }).catch(() => undefined);
        });

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Status sudah berubah"));
    });
});
