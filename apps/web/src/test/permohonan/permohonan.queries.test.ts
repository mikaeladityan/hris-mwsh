import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/permohonan/permohonan.service", () => ({
    meFormOptions: vi.fn(),
    meList: vi.fn(),
    meDetail: vi.fn(),
    inbox: vi.fn(),
    overtimeOrderDetail: vi.fn(),
    listRequests: vi.fn(),
    detail: vi.fn(),
    formOptions: vi.fn(),
    lookupEmployees: vi.fn(),
}));

import {
    PERMOHONAN_INBOX_STALE_TIME,
    PERMOHONAN_INBOX_WINDOW,
    PERMOHONAN_KEY,
    PERMOHONAN_LIST_STALE_TIME,
    PERMOHONAN_ME_MAX_PAGES,
    PERMOHONAN_ME_TAKE,
    isInsideInboxWindow,
    permohonanQueries,
} from "@/features/permohonan/permohonan.queries";
import * as permohonanService from "@/features/permohonan/permohonan.service";

const ID = "11111111-1111-4111-8111-111111111111";

describe("permohonanQueries keys (FD05, FS02)", () => {
    it("nest every key under the permohonan root and carry the account scope", () => {
        const keys = [
            permohonanQueries.meFormOptions("a1", {}).queryKey,
            permohonanQueries.meRequests("a1", {}).queryKey,
            permohonanQueries.meRequest("a1", ID).queryKey,
            permohonanQueries.inbox("a1", {}).queryKey,
            permohonanQueries.overtimeOrder("a1", ID).queryKey,
            permohonanQueries.requests("a1", {}).queryKey,
            permohonanQueries.request("a1", ID).queryKey,
            permohonanQueries.formOptions("a1", { employee_id: ID }).queryKey,
            permohonanQueries.employeeLookup("a1", {}).queryKey,
        ];
        for (const key of keys) expect(key.slice(0, 2)).toEqual([...PERMOHONAN_KEY, "a1"]);
    });

    it("split the form options key by work date, so the zone of one date never serves another (A2)", () => {
        expect(permohonanQueries.meFormOptions("a1", { work_date: "2027-01-05" }).queryKey).not.toEqual(permohonanQueries.meFormOptions("a1", {}).queryKey);
        expect(permohonanQueries.meFormOptions("a1", { work_date: "2027-01-05" }).queryKey).not.toEqual(
            permohonanQueries.meFormOptions("a1", { work_date: "2027-02-05" }).queryKey,
        );
        expect(permohonanQueries.formOptions("a1", { employee_id: ID, work_date: "2027-01-05" }).queryKey).not.toEqual(
            permohonanQueries.formOptions("a1", { employee_id: ID }).queryKey,
        );
    });

    it("split the HR form options key between two work dates of one employee, so a zone never serves another date (A2, tofe-r1-s59-F1)", () => {
        const first = permohonanQueries.formOptions("a1", { employee_id: ID, work_date: "2027-01-05" }).queryKey;
        const second = permohonanQueries.formOptions("a1", { employee_id: ID, work_date: "2027-02-05" }).queryKey;
        expect(first).not.toEqual(second);
        expect(permohonanQueries.formOptions("a1", { employee_id: ID, work_date: "2027-01-05" }).queryKey).toEqual(first);
    });

    it("split the key by account, by tab, and by page, so cached pages never mix", () => {
        expect(permohonanQueries.inbox("a1", {}).queryKey).not.toEqual(permohonanQueries.inbox("a2", {}).queryKey);
        expect(permohonanQueries.inbox("a1", { tab: "waiting" }).queryKey).not.toEqual(
            permohonanQueries.inbox("a1", { tab: "team" }).queryKey,
        );
        expect(permohonanQueries.inbox("a1", { page: 1 }).queryKey).not.toEqual(permohonanQueries.inbox("a1", { page: 2 }).queryKey);
        expect(permohonanQueries.inbox("a1", { cursor: "c1" }).queryKey).not.toEqual(
            permohonanQueries.inbox("a1", { cursor: "c2" }).queryKey,
        );
        expect(permohonanQueries.requests("a1", { page: 1 }).queryKey).not.toEqual(permohonanQueries.requests("a1", { page: 2 }).queryKey);
    });
});

describe("permohonanQueries staleTime (permohonan/ui.md → List mode)", () => {
    it("uses 15 s for the queue and 30 s for the HR list and the own list", () => {
        expect(PERMOHONAN_INBOX_STALE_TIME).toBe(15_000);
        expect(PERMOHONAN_LIST_STALE_TIME).toBe(30_000);
        expect(permohonanQueries.inbox("a1", {}).staleTime).toBe(PERMOHONAN_INBOX_STALE_TIME);
        expect(permohonanQueries.requests("a1", {}).staleTime).toBe(PERMOHONAN_LIST_STALE_TIME);
        expect(permohonanQueries.meRequests("a1", {}).staleTime).toBe(PERMOHONAN_LIST_STALE_TIME);
    });

    it("calls the service with the params of the key", async () => {
        vi.mocked(permohonanService.inbox).mockResolvedValue({ items: [] } as never);
        vi.mocked(permohonanService.listRequests).mockResolvedValue({ items: [] } as never);
        await (permohonanQueries.inbox("a1", { tab: "team", page: 2, take: 25 }).queryFn as () => Promise<unknown>)();
        await (permohonanQueries.requests("a1", { page: 3 }).queryFn as () => Promise<unknown>)();
        expect(vi.mocked(permohonanService.inbox).mock.calls).toEqual([[{ tab: "team", page: 2, take: 25 }]]);
        expect(vi.mocked(permohonanService.listRequests).mock.calls).toEqual([[{ page: 3 }]]);
    });
});

describe("permohonanQueries.meRequests (infinite scroll by page number, at most 100 rows)", () => {
    const options = permohonanQueries.meRequests("a1", {});
    const fetchPage = options.queryFn as (c: { pageParam: number }) => Promise<unknown>;

    it("loads each page with the take and the status filter", async () => {
        vi.mocked(permohonanService.meList).mockResolvedValue({ items: [], total: 0, page: 1, take: 25 } as never);
        expect(options.initialPageParam).toBe(1);
        await fetchPage({ pageParam: 1 });
        await (permohonanQueries.meRequests("a1", { status: "PENDING" }).queryFn as typeof fetchPage)({ pageParam: 2 });
        expect(vi.mocked(permohonanService.meList).mock.calls).toEqual([
            // 25 rows per page, the number of ui.md → List mode (tofe-r1-s59-F2).
            [{ page: 1, take: 25 }],
            [{ status: "PENDING", page: 2, take: 25 }],
        ]);
    });

    it("asks for the next page only while rows remain, and never loads more than 100 rows", () => {
        const next = options.getNextPageParam as (last: { page: number; take: number; total: number }) => number | undefined;
        expect(next({ page: 1, take: 25, total: 26 })).toBe(2);
        expect(next({ page: 2, take: 25, total: 26 })).toBeUndefined();
        expect(next({ page: 1, take: 25, total: 25 })).toBeUndefined();
        expect(next({ page: 1, take: 25, total: 0 })).toBeUndefined();
        // ui.md → List mode: 25 rows per page and four stored pages.
        expect(PERMOHONAN_ME_TAKE).toBe(25);
        expect(PERMOHONAN_ME_MAX_PAGES).toBe(4);
        expect(options.maxPages).toBe(4);
    });

    it("asks for the previous page while the loaded window starts after page 1 (tofe-r1-s30-F2)", () => {
        const previous = options.getPreviousPageParam as (first: { page: number }) => number | undefined;
        expect(previous({ page: 2 })).toBe(1);
        expect(previous({ page: 5 })).toBe(4);
        expect(previous({ page: 1 })).toBeUndefined();
    });

    it("splits the key by status", () => {
        expect(permohonanQueries.meRequests("a1", { status: "PENDING" }).queryKey).not.toEqual(
            permohonanQueries.meRequests("a1", { status: "APPROVED" }).queryKey,
        );
    });
});

describe("keys without personal data (FS11, tofe-r1-s30-F1)", () => {
    const EMPLOYEE = "11111111-1111-4111-8111-111111111111";

    it("keep the preview body and the lookup text out of the key, and still split them per input", () => {
        const body = { kind: "TIME_OFF", leave_type_id: EMPLOYEE, start_date: "2027-01-11" } as const;
        const own = permohonanQueries.mePreview("a1", body).queryKey;
        expect(JSON.stringify(own)).not.toContain("2027-01-11");
        expect(permohonanQueries.mePreview("a1", body).queryKey).toEqual(own);
        expect(permohonanQueries.mePreview("a1", { ...body, start_date: "2027-01-12" }).queryKey).not.toEqual(own);

        const hr = permohonanQueries.previewOnBehalf("a1", { ...body, employee_id: EMPLOYEE }).queryKey;
        expect(JSON.stringify(hr)).not.toContain(EMPLOYEE);

        const one = permohonanQueries.employeeLookup("a1", { search: "Budi Santoso" }).queryKey;
        expect(JSON.stringify(one)).not.toContain("Budi");
        expect(permohonanQueries.employeeLookup("a1", { search: "Sari" }).queryKey).not.toEqual(one);
    });
});

describe("isInsideInboxWindow (BR20: page × take ≤ 1000, else the cursor)", () => {
    it("accepts a page number up to the window and refuses one beyond it", () => {
        expect(PERMOHONAN_INBOX_WINDOW).toBe(1000);
        expect(isInsideInboxWindow(10, 100)).toBe(true);
        expect(isInsideInboxWindow(40, 25)).toBe(true);
        expect(isInsideInboxWindow(41, 25)).toBe(false);
        expect(isInsideInboxWindow(11, 100)).toBe(false);
    });
});
