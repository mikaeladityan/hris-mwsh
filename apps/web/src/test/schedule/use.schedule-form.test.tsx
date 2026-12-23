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
vi.mock("@/features/schedule/schedule.service", () => ({
    listPatterns: vi.fn(),
    updatePattern: vi.fn(),
    createPattern: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import { SCHEDULE_KEY } from "@/features/schedule/schedule.queries";
import * as scheduleService from "@/features/schedule/schedule.service";
import { useSchedulePatternTableState } from "@/features/schedule/use.schedule";
import { useActionSchedulePattern, useActionScheduleVersion, useFormScheduleVersionUpdate } from "@/features/schedule/use.schedule-form";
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

describe("useActionSchedulePattern (AC1)", () => {
    it("turns a pattern off, shows the toast, and invalidates the schedule root with type all", async () => {
        vi.mocked(scheduleService.updatePattern).mockResolvedValue({ id: "p1" } as never);
        const { qc, store, wrapper } = makeWrapper();
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionSchedulePattern(), { wrapper });
        act(() => result.current.setActive.mutate({ id: "p1", active: false }));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: SCHEDULE_KEY, type: "all" }));
        expect(vi.mocked(scheduleService.updatePattern).mock.calls).toEqual([["p1", { active: false }]]);
        expect(store.get(notificationAtom)).toMatchObject({ title: "Nonaktifkan Pola" });
    });

    it("sets the error toast when the API refuses", async () => {
        vi.mocked(scheduleService.updatePattern).mockRejectedValue(new ApiClientError(403, "Tidak punya izin", undefined));
        const { store, wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionSchedulePattern(), { wrapper });
        act(() => result.current.setActive.mutate({ id: "p1", active: true }));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Tidak punya izin" }));
    });
});

describe("useActionScheduleVersion (AC54, AC55)", () => {
    it("cancels a version with its reason, shows the toast, and invalidates the schedule root with type all", async () => {
        vi.mocked(scheduleService.cancelVersion).mockResolvedValue({ id: "p1" } as never);
        const { qc, store, wrapper } = makeWrapper();
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionScheduleVersion("p1"), { wrapper });
        act(() => result.current.cancel.mutate({ versionId: "v2", reason: "Salah tanggal" }));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: SCHEDULE_KEY, type: "all" }));
        expect(vi.mocked(scheduleService.cancelVersion).mock.calls).toEqual([["p1", "v2", { reason: "Salah tanggal" }]]);
        expect(store.get(notificationAtom)).toMatchObject({ title: "Batalkan Versi" });
    });

    it("AC55: shows the message of a refused cancel (VERSION_BEGUN)", async () => {
        vi.mocked(scheduleService.cancelVersion).mockRejectedValue(new ApiClientError(422, "Versi sudah berjalan, tidak bisa dibatalkan.", { code: "VERSION_BEGUN" }));
        const { store, wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionScheduleVersion("p1"), { wrapper });
        act(() => result.current.cancel.mutate({ versionId: "v1", reason: "x" }));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Versi sudah berjalan, tidak bisa dibatalkan." }));
    });
});

describe("useFormScheduleVersionUpdate (AC74, AC79)", () => {
    it("sends the request with its row_version, shows the toast, and invalidates the root", async () => {
        vi.mocked(scheduleService.updateVersion).mockResolvedValue({ id: "p1" } as never);
        const { qc, store, wrapper } = makeWrapper();
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useFormScheduleVersionUpdate("p1", "v2"), { wrapper });
        act(() => result.current.update.mutate({ row_version: 4, valid_from: "2027-03-01" } as never));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: SCHEDULE_KEY, type: "all" }));
        expect(vi.mocked(scheduleService.updateVersion).mock.calls).toEqual([["p1", "v2", { row_version: 4, valid_from: "2027-03-01" }]]);
        expect(store.get(notificationAtom)).toMatchObject({ title: "Ubah Versi" });
    });

    it("toasts an answer without field issues (STALE_VERSION) and stays silent for field issues", async () => {
        vi.mocked(scheduleService.updateVersion).mockRejectedValueOnce(new ApiClientError(409, "Versi sudah berubah.", { code: "STALE_VERSION" }));
        const { store, wrapper } = makeWrapper();
        const { result } = renderHook(() => useFormScheduleVersionUpdate("p1", "v2"), { wrapper });
        act(() => result.current.update.mutate({ row_version: 1 } as never));
        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Versi sudah berubah." }));

        store.set(errorAtom, null as never);
        vi.mocked(scheduleService.updateVersion).mockRejectedValueOnce(
            new ApiClientError(422, "Data tidak valid", { details: [{ path: "shifts.0.code", message: "SHIFT_IN_USE" }] }),
        );
        act(() => result.current.update.mutate({ row_version: 1 } as never));
        await waitFor(() => expect(result.current.update.isError).toBe(true));
        expect(store.get(errorAtom)).toBeNull();
    });
});

describe("useSchedulePatternTableState keeps the list state in the URL (FD04; page size 25)", () => {
    it("defaults to page 1 and take 25, and reads the filters of the URL", () => {
        const { wrapper } = makeWrapper();
        const plain = renderHook(() => useSchedulePatternTableState(), { wrapper });
        expect(plain.result.current.queryParams).toMatchObject({ page: 1, take: 25 });

        router.search = { pattern_type: "SHIFT", active: true, page: 3 };
        const filtered = renderHook(() => useSchedulePatternTableState(), { wrapper });
        expect(filtered.result.current.queryParams).toMatchObject({ pattern_type: "SHIFT", active: true, page: 3, take: 25 });
    });

    it("a filter change goes to the URL and resets the page to 1; setPage changes only the page", () => {
        router.search = { page: 4 };
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => useSchedulePatternTableState(), { wrapper });
        act(() => void result.current.setType("FIXED"));
        act(() => void result.current.setPage(2));
        const first = router.navigate.mock.calls[0]?.[0] as { search: (prev: Record<string, unknown>) => unknown };
        const second = router.navigate.mock.calls[1]?.[0] as { search: (prev: Record<string, unknown>) => unknown };
        expect(first.search({ page: 4, search: "x" })).toEqual({ page: 1, search: "x", pattern_type: "FIXED" });
        expect(second.search({ pattern_type: "FIXED" })).toEqual({ pattern_type: "FIXED", page: 2 });
    });
});
