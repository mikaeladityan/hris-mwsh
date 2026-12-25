import { InfiniteQueryObserver, QueryClient } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/overtime/overtime.service", () => ({
    myOrders: vi.fn(),
    myOrder: vi.fn(),
    listOrders: vi.fn(),
    orderDetail: vi.fn(),
    lookupEmployees: vi.fn(),
    previewOrder: vi.fn(),
    listRealizations: vi.fn(),
    realizationDetail: vi.fn(),
    listHolidayWork: vi.fn(),
}));

import {
    OVERTIME_KEY,
    OVERTIME_LIST_STALE_TIME,
    OVERTIME_ME_LIMIT,
    OVERTIME_ME_MAX_PAGES,
    holidayRowNeedsReload,
    overtimeQueries,
} from "@/features/overtime/overtime.queries";
import * as overtimeService from "@/features/overtime/overtime.service";
import { ApiClientError } from "@/lib/api-error";

const ID = "11111111-1111-4111-8111-111111111111";

describe("overtimeQueries keys (FD05, FS02)", () => {
    it("nest every key under the overtime root and carry the account scope", () => {
        const keys = [
            overtimeQueries.myOrders("a1", { chip: "all" }).queryKey,
            overtimeQueries.myOrder("a1", ID).queryKey,
            overtimeQueries.orders("a1", {}).queryKey,
            overtimeQueries.order("a1", ID).queryKey,
            overtimeQueries.employeeLookup("a1", { work_date: "2027-03-08" }).queryKey,
            overtimeQueries.realizations("a1", {}).queryKey,
            overtimeQueries.realization("a1", ID).queryKey,
            overtimeQueries.holidayWork("a1", {}).queryKey,
        ];
        for (const key of keys) expect(key.slice(0, 2)).toEqual([...OVERTIME_KEY, "a1"]);
    });

    it("split the key by account, by filter, and by tab, so cached pages never mix", () => {
        expect(overtimeQueries.orders("a1", {}).queryKey).not.toEqual(overtimeQueries.orders("a2", {}).queryKey);
        expect(overtimeQueries.orders("a1", { page: 1 }).queryKey).not.toEqual(overtimeQueries.orders("a1", { page: 2 }).queryKey);
        expect(overtimeQueries.holidayWork("a1", { tab: "pending" }).queryKey).not.toEqual(
            overtimeQueries.holidayWork("a1", { tab: "done" }).queryKey,
        );
        expect(overtimeQueries.myOrders("a1", { chip: "all" }).queryKey).not.toEqual(
            overtimeQueries.myOrders("a1", { chip: "active" }).queryKey,
        );
    });

    it("keys the preview by the window and never reuses an answer (a rule answer is live, no retry)", async () => {
        const body = { employee_id: ID, window_start: "2027-03-08T11:00:00.000Z", window_end: "2027-03-08T13:00:00.000Z" };
        const options = overtimeQueries.orderPreview("a1", body);
        expect(options.queryKey.slice(0, 2)).toEqual([...OVERTIME_KEY, "a1"]);
        expect(options.queryKey).not.toEqual(overtimeQueries.orderPreview("a1", { ...body, window_end: "2027-03-08T14:00:00.000Z" }).queryKey);
        expect(options.staleTime).toBe(0);
        expect(options.retry).toBe(false);
        vi.mocked(overtimeService.previewOrder).mockResolvedValue({ day_type: "WORKDAY" } as never);
        await (options.queryFn as () => Promise<unknown>)();
        expect(vi.mocked(overtimeService.previewOrder).mock.calls).toEqual([[body]]);
    });

    it("keeps personal data out of the preview and lookup keys, but still splits them per input (tofe-r1-s20-F1, s20-F2)", () => {
        const body = { employee_id: ID, window_start: "2027-03-08T11:00:00.000Z", window_end: "2027-03-08T13:00:00.000Z" };
        const preview = JSON.stringify(overtimeQueries.orderPreview("a1", body).queryKey);
        expect(preview).not.toContain(ID);
        expect(preview).not.toContain("2027-03-08T11");
        // The end of the window is not in the key either; it changes the key only through the opaque id (tofe-r2-r2-s15-F3).
        expect(preview).not.toContain("2027-03-08T13");
        const later = JSON.stringify(overtimeQueries.orderPreview("a1", { ...body, window_end: "2027-03-08T14:00:00.000Z" }).queryKey);
        expect(later).not.toContain("2027-03-08T14");
        expect(later).not.toEqual(preview);
        const one = overtimeQueries.employeeLookup("a1", { work_date: "2027-03-08", search: "Budi Santoso" }).queryKey;
        const two = overtimeQueries.employeeLookup("a1", { work_date: "2027-03-08", search: "Sari" }).queryKey;
        expect(JSON.stringify(one)).not.toContain("Budi");
        expect(one).not.toEqual(two);
        expect(overtimeQueries.employeeLookup("a1", { work_date: "2027-03-08", search: "Budi Santoso" }).queryKey).toEqual(one);
    });

    it("calls the service with the params and sets the list staleTime", async () => {
        vi.mocked(overtimeService.listOrders).mockResolvedValue({ items: [] } as never);
        const options = overtimeQueries.orders("a1", { page: 2, take: 25, search: "Budi" });
        expect(options.staleTime).toBe(OVERTIME_LIST_STALE_TIME);
        await (options.queryFn as () => Promise<unknown>)();
        expect(vi.mocked(overtimeService.listOrders).mock.calls).toEqual([[{ page: 2, take: 25, search: "Budi" }]]);
    });

    it("reads the holiday work list with the tab, and the row carries its own revision", async () => {
        vi.mocked(overtimeService.listHolidayWork).mockResolvedValue({ items: [{ id: ID, proposal_revision: 2, ready: false }] } as never);
        const options = overtimeQueries.holidayWork("a1", { tab: "pending", page: 1, take: 25 });
        // The page type is inferred from the query options (the contract DTO), so a rename of a field fails the type check (FT02).
        const page = await new QueryClient().query(options);
        expect(page.items[0]?.proposal_revision).toBe(2);
        expect(page.items[0]?.ready).toBe(false);
        expect(vi.mocked(overtimeService.listHolidayWork).mock.calls).toEqual([[{ tab: "pending", page: 1, take: 25 }]]);
    });
});

describe("overtimeQueries.myOrders (infinite scroll, keyset, at most 100 rows)", () => {
    it("loads one page of the limit with the chip and the cursor of the previous page", async () => {
        vi.mocked(overtimeService.myOrders).mockResolvedValue({ items: [], next_cursor: null } as never);
        const options = overtimeQueries.myOrders("a1", { chip: "to_accept" });
        expect(options.initialPageParam).toBeUndefined();
        const run = options.queryFn as (c: { pageParam: string | undefined }) => Promise<unknown>;
        await run({ pageParam: "cur-1" });
        await run({ pageParam: undefined });
        expect(vi.mocked(overtimeService.myOrders).mock.calls).toEqual([
            [{ chip: "to_accept", cursor: "cur-1", limit: OVERTIME_ME_LIMIT }],
            [{ chip: "to_accept", limit: OVERTIME_ME_LIMIT }],
        ]);
    });

    it("stops at the last page and never loads more than 100 rows", () => {
        const options = overtimeQueries.myOrders("a1", { chip: "all" });
        const next = options.getNextPageParam as (last: { next_cursor: string | null }, all: unknown[]) => string | undefined;
        expect(next({ next_cursor: "cur-2" }, [{}])).toBe("cur-2");
        expect(next({ next_cursor: null }, [{}])).toBeUndefined();
        expect(OVERTIME_ME_LIMIT * OVERTIME_ME_MAX_PAGES).toBeLessThanOrEqual(100);
        expect(options.maxPages).toBe(OVERTIME_ME_MAX_PAGES);
    });

    it("offers no next page at the cap even when the last row still has a cursor, so the first page stays (tofe-r1-s44-F1)", async () => {
        let call = 0;
        vi.mocked(overtimeService.myOrders).mockReset();
        vi.mocked(overtimeService.myOrders).mockImplementation(async () => {
            call += 1;
            return { items: [{ id: `order-${call}` }], next_cursor: `cur-${call}` } as never;
        });
        const qc = new QueryClient();
        const observer = new InfiniteQueryObserver(qc, overtimeQueries.myOrders("a1", { chip: "all" }));
        await observer.refetch();
        for (let step = 0; step < OVERTIME_ME_MAX_PAGES + 2; step += 1) {
            if (!observer.getCurrentResult().hasNextPage) break;
            await observer.fetchNextPage();
        }
        const result = observer.getCurrentResult();
        expect(result.hasNextPage).toBe(false);
        expect(vi.mocked(overtimeService.myOrders)).toHaveBeenCalledTimes(OVERTIME_ME_MAX_PAGES);
        expect(result.data?.pages).toHaveLength(OVERTIME_ME_MAX_PAGES);
        expect(result.data?.pages[0]?.items[0]).toMatchObject({ id: "order-1" });
        await observer.fetchNextPage();
        expect(vi.mocked(overtimeService.myOrders)).toHaveBeenCalledTimes(OVERTIME_ME_MAX_PAGES);
    });

    it("offers a next page below the cap from the cursor of the last page", () => {
        const next = overtimeQueries.myOrders("a1", { chip: "all" }).getNextPageParam as (last: { next_cursor: string | null }, all: unknown[]) => string | undefined;
        expect(next({ next_cursor: "cur-2" }, [{}])).toBe("cur-2");
        expect(next({ next_cursor: "cur-5" }, Array.from({ length: OVERTIME_ME_MAX_PAGES }, () => ({})))).toBeUndefined();
    });
});

describe("holidayRowNeedsReload (a stale proposal or a pending realization reloads the list row)", () => {
    const conflict = (code: string) => new ApiClientError(409, "x", { success: false, code, message: "x" });

    it("is true for STALE_PROPOSAL and REALIZATION_PENDING", () => {
        expect(holidayRowNeedsReload(conflict("STALE_PROPOSAL"))).toBe(true);
        expect(holidayRowNeedsReload(conflict("REALIZATION_PENDING"))).toBe(true);
    });

    it("is false for other codes and for an error that is not an API error", () => {
        expect(holidayRowNeedsReload(conflict("ALREADY_DECIDED"))).toBe(false);
        expect(holidayRowNeedsReload(new ApiClientError(500, "x"))).toBe(false);
        expect(holidayRowNeedsReload(new Error("network"))).toBe(false);
    });
});
