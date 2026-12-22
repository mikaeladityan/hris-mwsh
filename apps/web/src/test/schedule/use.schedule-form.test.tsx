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
}));

import { ApiClientError } from "@/lib/api-error";
import { SCHEDULE_KEY } from "@/features/schedule/schedule.queries";
import * as scheduleService from "@/features/schedule/schedule.service";
import { useSchedulePatternTableState } from "@/features/schedule/use.schedule";
import { useActionSchedulePattern } from "@/features/schedule/use.schedule-form";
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
