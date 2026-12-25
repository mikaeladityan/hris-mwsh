import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/leave/leave.service", () => ({
    myBalances: vi.fn(),
    myLedger: vi.fn(),
    listBalances: vi.fn(),
    balanceDetail: vi.fn(),
    balanceLedger: vi.fn(),
    lookupEmployees: vi.fn(),
    importStatus: vi.fn(),
    listImports: vi.fn(),
    listTypes: vi.fn(),
    typeDetail: vi.fn(),
}));

import {
    LEAVE_KEY,
    LEAVE_LEDGER_LIMIT,
    LEAVE_LEDGER_MAX_PAGES,
    LEAVE_LIST_STALE_TIME,
    leaveQueries,
} from "@/features/leave/leave.queries";
import * as leaveService from "@/features/leave/leave.service";
import { ApiClientError } from "@/lib/api-error";

const ID = "11111111-1111-4111-8111-111111111111";

describe("leaveQueries keys (FD05, FS02)", () => {
    it("nest every key under the leave root and carry the account scope", () => {
        const keys = [
            leaveQueries.myBalances("a1").queryKey,
            leaveQueries.myLedger("a1").queryKey,
            leaveQueries.balances("a1", {}).queryKey,
            leaveQueries.balance("a1", ID).queryKey,
            leaveQueries.balanceLedger("a1", ID, {}).queryKey,
            leaveQueries.employeeLookup("a1", {}).queryKey,
            leaveQueries.imports("a1", {}).queryKey,
            leaveQueries.importStatus("a1", ID).queryKey,
            leaveQueries.types("a1", {}).queryKey,
            leaveQueries.type("a1", ID).queryKey,
        ];
        for (const key of keys) expect(key.slice(0, 2)).toEqual([...LEAVE_KEY, "a1"]);
    });

    it("split the key by account and by filter, so cached pages never mix", () => {
        expect(leaveQueries.balances("a1", {}).queryKey).not.toEqual(leaveQueries.balances("a2", {}).queryKey);
        expect(leaveQueries.balances("a1", { page: 1 }).queryKey).not.toEqual(leaveQueries.balances("a1", { page: 2 }).queryKey);
        expect(leaveQueries.balanceLedger("a1", ID, {}).queryKey).not.toEqual(
            leaveQueries.balanceLedger("a1", "33333333-3333-4333-8333-333333333333", {}).queryKey,
        );
    });

    it("calls the service with the params and sets the list staleTime", async () => {
        vi.mocked(leaveService.listBalances).mockResolvedValue({ items: [] } as never);
        const options = leaveQueries.balances("a1", { page: 2, take: 25 });
        expect(options.staleTime).toBe(LEAVE_LIST_STALE_TIME);
        await (options.queryFn as () => Promise<unknown>)();
        expect(vi.mocked(leaveService.listBalances).mock.calls).toEqual([[{ page: 2, take: 25 }]]);
    });
});

describe("leaveQueries.myLedger (infinite scroll, keyset, at most 100 rows)", () => {
    it("loads one page of the limit with the cursor of the previous page", async () => {
        vi.mocked(leaveService.myLedger).mockResolvedValue({ items: [], next_cursor: null } as never);
        const options = leaveQueries.myLedger("a1");
        expect(options.initialPageParam).toBeUndefined();
        await (options.queryFn as (c: { pageParam: string | undefined }) => Promise<unknown>)({ pageParam: "cur-1" });
        await (options.queryFn as (c: { pageParam: string | undefined }) => Promise<unknown>)({ pageParam: undefined });
        expect(vi.mocked(leaveService.myLedger).mock.calls).toEqual([
            [{ cursor: "cur-1", limit: LEAVE_LEDGER_LIMIT }],
            [{ limit: LEAVE_LEDGER_LIMIT }],
        ]);
    });

    it("stops at the last page and never loads more than 100 rows", () => {
        const options = leaveQueries.myLedger("a1");
        const next = options.getNextPageParam as (last: { next_cursor: string | null }, all: unknown[]) => string | undefined;
        expect(next({ next_cursor: "cur-2" }, [{}])).toBe("cur-2");
        expect(next({ next_cursor: null }, [{}])).toBeUndefined();
        expect(LEAVE_LEDGER_LIMIT * LEAVE_LEDGER_MAX_PAGES).toBeLessThanOrEqual(100);
        expect(options.maxPages).toBe(LEAVE_LEDGER_MAX_PAGES);
    });

    it("offers no page after the loaded pages reach the cap, so the first page is never dropped (tofe-r1-s10-F1)", () => {
        const options = leaveQueries.myLedger("a1");
        const next = options.getNextPageParam as (last: { next_cursor: string | null }, all: unknown[]) => string | undefined;
        const full = Array.from({ length: LEAVE_LEDGER_MAX_PAGES }, () => ({}));
        expect(next({ next_cursor: "cur-5" }, full)).toBeUndefined();
        expect(next({ next_cursor: "cur-4" }, full.slice(1))).toBe("cur-4");
    });
});

describe("leaveQueries.importStatus", () => {
    it("never counts as fresh and polls while the run is queued", () => {
        const options = leaveQueries.importStatus("a1", ID);
        const interval = options.refetchInterval as (q: { state: { data?: { state: string }; error: unknown } }) => number | false;
        expect(options.staleTime).toBe(0);
        expect(interval({ state: { data: { state: "queued" }, error: null } })).toBe(1000);
        expect(interval({ state: { data: { state: "completed" }, error: null } })).toBe(false);
        expect(interval({ state: { error: new ApiClientError(403, "x") } })).toBe(false);
    });

    it("stops polling when a refetch answers 403 after a `queued` answer (tofe-r1-s35-F2)", () => {
        const options = leaveQueries.importStatus("a1", ID);
        const interval = options.refetchInterval as (q: { state: { data?: { state: string }; error: unknown } }) => number | false;
        expect(interval({ state: { data: { state: "queued" }, error: new ApiClientError(403, "x") } })).toBe(false);
        expect(interval({ state: { data: { state: "queued" }, error: new ApiClientError(500, "x") } })).toBe(1000);
    });

    it("does not retry a 404 (an unknown or a foreign run)", () => {
        const retry = leaveQueries.importStatus("a1", ID).retry as (count: number, error: unknown) => boolean;
        expect(retry(0, new ApiClientError(404, "x"))).toBe(false);
        expect(retry(0, new ApiClientError(500, "x"))).toBe(true);
    });
});
