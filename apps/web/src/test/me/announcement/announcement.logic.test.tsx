/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { errorAtom } from "@/shared/store";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/me/announcement/announcement.functions", () => ({
    ownAnnouncementListFn: vi.fn(),
    ownAnnouncementDetailFn: vi.fn(),
    ownAnnouncementAcknowledgeFn: vi.fn(),
}));

import * as fns from "@/features/me/announcement/announcement.functions";
import * as announcementService from "@/features/me/announcement/announcement.service";
import { OWN_ANNOUNCEMENT_KEY, ownAnnouncementQueries } from "@/features/me/announcement/announcement.queries";
import {
    useActionAcknowledgeAnnouncement,
    useOwnAnnouncementFeed,
    useRequiredAnnouncements,
} from "@/features/me/announcement/use.announcement";

const ok = (data: unknown) => ({ ok: true, data }) as never;

function makeWrapper() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    vi.spyOn(qc, "resetQueries");
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
    return { qc, wrapper };
}

const item = (id: string) => ({
    id,
    version_id: `v-${id}`,
    version_number: 1,
    title: `Judul ${id}`,
    status: "PUBLISHED" as const,
    published_at: "2026-12-20T08:00:00.000Z",
    ack_required: true,
    due_date: null,
    pending: true,
    overdue: false,
    acknowledged_at: null,
});

afterEach(() => vi.clearAllMocks());

describe("own announcement service transport", () => {
    it("sends the list query as typed fields and the ids as params", async () => {
        vi.mocked(fns.ownAnnouncementListFn).mockResolvedValue(ok({ items: [], next_cursor: null }));
        vi.mocked(fns.ownAnnouncementDetailFn).mockResolvedValue(ok({}));
        vi.mocked(fns.ownAnnouncementAcknowledgeFn).mockResolvedValue(ok({}));

        await announcementService.list({ filter: "pending", take: 5 });
        await announcementService.list({ cursor: "c1", take: 10 });
        await announcementService.detail("a-1");
        await announcementService.acknowledge("a-1", { version_id: "v-1", content_hash: "h".repeat(64) });

        expect(vi.mocked(fns.ownAnnouncementListFn).mock.calls).toEqual([
            [{ data: { query: { filter: "pending", take: 5 } } }],
            [{ data: { query: { cursor: "c1", take: 10 } } }],
        ]);
        expect(vi.mocked(fns.ownAnnouncementDetailFn).mock.calls).toEqual([[{ data: { params: { id: "a-1" } } }]]);
        // The body carries the two fields only: no employee id (BR17).
        expect(vi.mocked(fns.ownAnnouncementAcknowledgeFn).mock.calls).toEqual([
            [{ data: { params: { id: "a-1" }, body: { version_id: "v-1", content_hash: "h".repeat(64) } } }],
        ]);
    });
});

describe("own announcement query options", () => {
    it("keeps the feed on a 30 s staleTime and follows next_cursor (null ends the list)", () => {
        const opts = ownAnnouncementQueries.feed();
        expect(opts.staleTime).toBe(30_000);
        expect(opts.initialPageParam).toBeUndefined();
        const getNext = opts.getNextPageParam as unknown as (last: { items: never[]; next_cursor: string | null }) => string | undefined;
        expect(getNext({ items: [], next_cursor: "abc" })).toBe("abc");
        expect(getNext({ items: [], next_cursor: null })).toBeUndefined();
    });

    it("sends exactly filter=pending and take=5 for the home card, with a 30 s staleTime", async () => {
        vi.mocked(fns.ownAnnouncementListFn).mockResolvedValueOnce(ok({ items: [], next_cursor: null }));
        const opts = ownAnnouncementQueries.pending();
        expect(opts.staleTime).toBe(30_000);
        await (opts.queryFn as () => Promise<unknown>)();
        expect(vi.mocked(fns.ownAnnouncementListFn).mock.calls).toEqual([[{ data: { query: { filter: "pending", take: 5 } } }]]);
    });
});

describe("own announcement hooks", () => {
    it("fetches the first page with no cursor and the next page with next_cursor, never page", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(fns.ownAnnouncementListFn)
            .mockResolvedValueOnce(ok({ items: [item("a")], next_cursor: "cur-1" }))
            .mockResolvedValueOnce(ok({ items: [item("b")], next_cursor: null }));
        const { result } = renderHook(() => useOwnAnnouncementFeed(), { wrapper });
        await waitFor(() => expect(result.current.data?.pages).toHaveLength(1));
        expect(result.current.hasNextPage).toBe(true);
        await act(async () => {
            await result.current.fetchNextPage();
        });
        expect(vi.mocked(fns.ownAnnouncementListFn).mock.calls).toEqual([
            [{ data: { query: { cursor: undefined, take: 10 } } }],
            [{ data: { query: { cursor: "cur-1", take: 10 } } }],
        ]);
        await waitFor(() => expect(result.current.data?.pages).toHaveLength(2));
        expect(result.current.hasNextPage).toBe(false);
    });

    it("reads the home card with one fetch", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(fns.ownAnnouncementListFn).mockResolvedValueOnce(ok({ items: [item("a")], next_cursor: null }));
        const { result } = renderHook(() => useRequiredAnnouncements(), { wrapper });
        await waitFor(() => expect(result.current.data?.items).toHaveLength(1));
        expect(vi.mocked(fns.ownAnnouncementListFn)).toHaveBeenCalledTimes(1);
    });

    it("toasts an unexpected error, and stays silent for VERSION_NOT_CURRENT (the page has its own notice)", async () => {
        const store = createStore();
        const { wrapper: base } = makeWrapper();
        const wrapper = ({ children }: { children: ReactNode }) => <JotaiProvider store={store}>{base({ children })}</JotaiProvider>;
        vi.mocked(fns.ownAnnouncementAcknowledgeFn)
            .mockResolvedValueOnce({ ok: false, status: 409, message: "Versi lama", body: { code: "VERSION_NOT_CURRENT" } } as never)
            .mockResolvedValueOnce({ ok: false, status: 500, message: "Gagal", body: {} } as never);
        const { result } = renderHook(() => useActionAcknowledgeAnnouncement(), { wrapper });
        await act(async () => {
            await result.current.mutateAsync({ id: "a-1", version_id: "v-1", content_hash: "h" }).catch(() => undefined);
        });
        expect(store.get(errorAtom)?.message).toBe("");
        await act(async () => {
            await result.current.mutateAsync({ id: "a-1", version_id: "v-1", content_hash: "h" }).catch(() => undefined);
        });
        expect(store.get(errorAtom)?.message).toBe("Gagal");
    });

    // AC50: after an acknowledgement the feed resets to its first fetch, so no old cursor is reused.
    it("invalidates the whole feature key (feed, detail, card) after an acknowledgement", async () => {
        const { qc, wrapper } = makeWrapper();
        vi.mocked(fns.ownAnnouncementAcknowledgeFn).mockResolvedValueOnce(
            ok({ id: "k", announcement_id: "a-1", version_id: "v-1", content_hash: "h", acknowledged_at: "2026-12-23T01:00:00.000Z" }),
        );
        const { result } = renderHook(() => useActionAcknowledgeAnnouncement(), { wrapper });
        await act(async () => {
            await result.current.mutateAsync({ id: "a-1", version_id: "v-1", content_hash: "h" });
        });
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: [OWN_ANNOUNCEMENT_KEY], type: "all" });
        // q1-F1: the feed is reset, not only marked stale, so the next visit starts at the first fetch with no cursor.
        expect(qc.resetQueries).toHaveBeenCalledWith({ queryKey: [OWN_ANNOUNCEMENT_KEY, "feed"] });
        expect(vi.mocked(fns.ownAnnouncementAcknowledgeFn).mock.calls[0]?.[0]).toEqual({
            data: { params: { id: "a-1" }, body: { version_id: "v-1", content_hash: "h" } },
        });
    });
});
