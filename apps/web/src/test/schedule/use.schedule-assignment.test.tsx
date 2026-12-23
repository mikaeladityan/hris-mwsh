/** @vitest-environment jsdom */
// T32, AC56 and FD04: the write actions and the URL list state of "Penetapan Pola". The real hooks; fakes only for the
// service and the router.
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
vi.mock("@/features/schedule/schedule.service", () => ({
    listAssignments: vi.fn(),
    createAssignment: vi.fn(),
    endAssignment: vi.fn(),
    cancelAssignment: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import { SCHEDULE_KEY } from "@/features/schedule/schedule.queries";
import * as scheduleService from "@/features/schedule/schedule.service";
import { useScheduleAssignmentTableState } from "@/features/schedule/use.schedule";
import { useActionScheduleAssignment } from "@/features/schedule/use.schedule-form";
import { errorAtom, notificationAtom } from "@/shared/store";

function makeWrapper() {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </Provider>
    );
    return { store, qc, wrapper };
}

afterEach(() => {
    vi.resetAllMocks();
    router.search = {};
});

describe("useActionScheduleAssignment (AC56)", () => {
    it("ends an assignment on a date, shows the toast, and invalidates the schedule root with type all", async () => {
        vi.mocked(scheduleService.endAssignment).mockResolvedValue({ id: "a1" } as never);
        const { qc, store, wrapper } = makeWrapper();
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionScheduleAssignment(), { wrapper });
        act(() => result.current.end.mutate({ id: "a1", valid_until: "2027-06-01" }));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: SCHEDULE_KEY, type: "all" }));
        expect(vi.mocked(scheduleService.endAssignment).mock.calls).toEqual([["a1", { valid_until: "2027-06-01" }]]);
        expect(store.get(notificationAtom)).toMatchObject({ title: "Akhiri Penetapan" });
    });

    it("shows the message of a refused end (422 for a date that has begun)", async () => {
        vi.mocked(scheduleService.endAssignment).mockRejectedValue(new ApiClientError(422, "Tanggal akhir sudah berjalan.", undefined));
        const { store, wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionScheduleAssignment(), { wrapper });
        act(() => result.current.end.mutate({ id: "a1", valid_until: "2027-01-01" }));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Tanggal akhir sudah berjalan." }));
    });

    it("cancels an assignment with its reason, shows the toast, and invalidates the schedule root with type all", async () => {
        vi.mocked(scheduleService.cancelAssignment).mockResolvedValue({ id: "a1" } as never);
        const { qc, store, wrapper } = makeWrapper();
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionScheduleAssignment(), { wrapper });
        act(() => result.current.cancel.mutate({ id: "a1", reason: "Salah target" }));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: SCHEDULE_KEY, type: "all" }));
        expect(vi.mocked(scheduleService.cancelAssignment).mock.calls).toEqual([["a1", { reason: "Salah target" }]]);
        expect(store.get(notificationAtom)).toMatchObject({ title: "Batalkan Penetapan" });
    });

    it("shows the message of a refused cancel (422 for an assignment that has begun)", async () => {
        vi.mocked(scheduleService.cancelAssignment).mockRejectedValue(new ApiClientError(422, "Penetapan sudah berjalan, tidak bisa dibatalkan.", undefined));
        const { store, wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionScheduleAssignment(), { wrapper });
        act(() => result.current.cancel.mutate({ id: "a1", reason: "x" }));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Penetapan sudah berjalan, tidak bisa dibatalkan." }));
    });
});

describe("useScheduleAssignmentTableState keeps the list state in the URL (FD04; page size 25)", () => {
    it("defaults to page 1 and take 25, and reads the filters of the URL", () => {
        const { wrapper } = makeWrapper();
        const plain = renderHook(() => useScheduleAssignmentTableState(), { wrapper });
        expect(plain.result.current.queryParams).toMatchObject({ page: 1, take: 25 });

        router.search = { target_level: "LOCATION", status: "ACTIVE", pattern_id: "p1", page: 3 };
        const filtered = renderHook(() => useScheduleAssignmentTableState(), { wrapper });
        expect(filtered.result.current.queryParams).toMatchObject({ target_level: "LOCATION", status: "ACTIVE", pattern_id: "p1", page: 3, take: 25 });
    });

    it("a filter change goes to the URL and resets the page to 1; setPage changes only the page", () => {
        router.search = { page: 4 };
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => useScheduleAssignmentTableState(), { wrapper });
        act(() => void result.current.setLevel("DIVISION"));
        act(() => void result.current.setPage(2));
        const first = router.navigate.mock.calls[0]?.[0] as { search: (prev: Record<string, unknown>) => unknown };
        const second = router.navigate.mock.calls[1]?.[0] as { search: (prev: Record<string, unknown>) => unknown };
        expect(first.search({ page: 4, search: "x" })).toEqual({ page: 1, search: "x", target_level: "DIVISION" });
        expect(second.search({ target_level: "DIVISION" })).toEqual({ target_level: "DIVISION", page: 2 });
    });
});
