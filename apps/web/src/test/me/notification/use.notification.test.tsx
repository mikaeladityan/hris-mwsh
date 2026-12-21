/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/notification/notification.service", () => ({
    list: vi.fn(),
    unreadCount: vi.fn(),
    markRead: vi.fn(),
}));

import * as notificationService from "@/features/me/notification/notification.service";
import { NOTIFICATION_KEY, notificationQueries } from "@/features/me/notification/notification.queries";
import {
    useActionNotificationRead,
    useNotificationCount,
    useNotificationList,
} from "@/features/me/notification/use.notification";

function makeWrapper() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    );
    return { qc, wrapper };
}

const row = (slug: string) => ({
    slug,
    type: "GENERAL" as const,
    title: "Pengajuan cuti disetujui",
    message: "Pengajuan cuti Anda sudah disetujui.",
    link: "/me",
    created_at: "2026-12-11T08:00:00.000Z",
    read_at: null,
});

afterEach(() => vi.clearAllMocks());

describe("notification query options", () => {
    it("polls the count every 60 s and refetches on window focus", () => {
        const opts = notificationQueries.count();
        expect(opts.refetchInterval).toBe(60_000);
        expect(opts.refetchOnWindowFocus).toBe(true);
        expect(opts.queryKey).toEqual([NOTIFICATION_KEY, "count"]);
    });

    it("pages the list with nextListPage and a 30 s staleTime", () => {
        const opts = notificationQueries.list();
        expect(opts.staleTime).toBe(30_000);
        expect(opts.initialPageParam).toBe(1);
        const getNext = opts.getNextPageParam as (last: { page: number; take: number; total: number }) => number | undefined;
        expect(getNext({ page: 1, take: 50, total: 120 })).toBe(2);
        expect(getNext({ page: 3, take: 50, total: 120 })).toBeUndefined();
    });
});

describe("notification READ hooks", () => {
    it("reads the unread count", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(notificationService.unreadCount).mockResolvedValueOnce({ unread_count: 4 });
        const { result } = renderHook(() => useNotificationCount(), { wrapper });
        await waitFor(() => expect(result.current.data?.unread_count).toBe(4));
    });

    it("loads page 1 with take 50 and page 2 on fetchNextPage", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(notificationService.list)
            .mockResolvedValueOnce({ items: [row("a")], total: 51, page: 1, take: 50 })
            .mockResolvedValueOnce({ items: [row("b")], total: 51, page: 2, take: 50 });
        const { result } = renderHook(() => useNotificationList(), { wrapper });
        await waitFor(() => expect(result.current.data?.pages).toHaveLength(1));
        expect(result.current.hasNextPage).toBe(true);
        await act(async () => {
            await result.current.fetchNextPage();
        });
        expect(vi.mocked(notificationService.list).mock.calls).toEqual([
            [{ page: 1, take: 50 }],
            [{ page: 2, take: 50 }],
        ]);
        await waitFor(() => expect(result.current.hasNextPage).toBe(false));
    });
});

describe("useActionNotificationRead", () => {
    it("marks one row read and invalidates the count and the list", async () => {
        const { qc, wrapper } = makeWrapper();
        vi.mocked(notificationService.markRead).mockResolvedValueOnce({ ...row("n-1"), read_at: new Date().toISOString() });
        const { result } = renderHook(() => useActionNotificationRead(), { wrapper });
        await act(async () => {
            await result.current.mutateAsync("n-1");
        });
        expect(notificationService.markRead).toHaveBeenCalledWith("n-1");
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: [NOTIFICATION_KEY], type: "all" });
    });
});
