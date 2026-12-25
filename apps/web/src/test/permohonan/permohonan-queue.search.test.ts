// URL state and wire query of the approval queue (permohonan ui.md → List state in the URL, BR20). Pure logic.
import { describe, expect, it } from "vitest";
import {
    QUEUE_TAKE,
    queueCounts,
    queuePager,
    toInboxQuery,
    validateQueueSearch,
    visibleQueueTabs,
} from "@/features/permohonan/permohonan-queue.search";
import type { ResponsePermohonanInboxDTO } from "@/lib/contract-types";

const GUID = "11111111-1111-4111-8111-111111111111";
const inbox = (over: Partial<ResponsePermohonanInboxDTO> = {}): ResponsePermohonanInboxDTO => ({
    items: [],
    tab: "waiting",
    page: 1,
    take: QUEUE_TAKE,
    total: 3,
    waiting_count: 3,
    team_count: 7,
    partial: false,
    failed_sources: [],
    next_cursor: null,
    query: {},
    ...over,
} as ResponsePermohonanInboxDTO);

describe("validateQueueSearch (FD04: a bad URL never throws)", () => {
    it("defaults to the waiting tab, page 1", () => {
        expect(validateQueueSearch({})).toEqual({ tab: "waiting", page: 1 });
    });

    it("keeps a valid team search and drops what does not fit", () => {
        expect(validateQueueSearch({ tab: "team", page: "2", status: "APPROVED", kind: "TIME_OFF", employee_id: GUID })).toEqual({
            tab: "team",
            page: 2,
            status: "APPROVED",
            kind: "TIME_OFF",
            employee_id: GUID,
        });
        expect(validateQueueSearch({ tab: "x", page: "-1", status: "NOPE", kind: "OVERTIME_ORDER", employee_id: "abc" })).toEqual({ tab: "waiting", page: 1 });
    });

    it("keeps a cursor and drops the page with it (`cursor` and `page` together give 422)", () => {
        expect(validateQueueSearch({ cursor: "abc", page: "3" })).toEqual({ tab: "waiting", page: 1, cursor: "abc" });
        expect(validateQueueSearch({ cursor: "x".repeat(513) })).toEqual({ tab: "waiting", page: 1 });
    });

    it("keeps a real period on the team tab, drops it elsewhere, and never reads an array as a page (tofe-r1-s27-F2, s28-F2)", () => {
        expect(validateQueueSearch({ tab: "team", from: "2027-01-01", to: "2027-01-31" })).toEqual({ tab: "team", page: 1, from: "2027-01-01", to: "2027-01-31" });
        expect(validateQueueSearch({ tab: "waiting", from: "2027-01-01" })).toEqual({ tab: "waiting", page: 1 });
        expect(validateQueueSearch({ tab: "team", from: "2027-02-30" })).toEqual({ tab: "team", page: 1 });
        expect(validateQueueSearch({ page: [3] })).toEqual({ tab: "waiting", page: 1 });
    });

    it("sends the period in the wire query (tofe-r1-s27-F2)", () => {
        expect(toInboxQuery({ tab: "team", page: 1, from: "2027-01-01", to: "2027-01-31" })).toEqual({ tab: "team", page: 1, take: QUEUE_TAKE, from: "2027-01-01", to: "2027-01-31" });
    });

    it("keeps the team filters on the team tab only", () => {
        expect(validateQueueSearch({ tab: "waiting", status: "APPROVED" })).toEqual({ tab: "waiting", page: 1 });
    });
});

describe("toInboxQuery", () => {
    it("sends the page inside the window", () => {
        expect(toInboxQuery({ tab: "waiting", page: 2 })).toEqual({ tab: "waiting", page: 2, take: QUEUE_TAKE });
    });

    it("sends the cursor and no page for a cursor search (BR20)", () => {
        expect(toInboxQuery({ tab: "waiting", page: 1, cursor: "abc" })).toEqual({ tab: "waiting", take: QUEUE_TAKE, cursor: "abc" });
    });

    it("sends the team filters", () => {
        expect(toInboxQuery({ tab: "team", page: 1, status: "PENDING", kind: "ATTENDANCE" })).toEqual({
            tab: "team",
            page: 1,
            take: QUEUE_TAKE,
            status: "PENDING",
            kind: "ATTENDANCE",
        });
    });
});

describe("visibleQueueTabs (AC37)", () => {
    it("shows no `Tim Saya` tab without `permohonan:approve`", () => {
        expect(visibleQueueTabs(false).map((tab) => tab.value)).toEqual(["waiting"]);
        expect(visibleQueueTabs(true).map((tab) => tab.value)).toEqual(["waiting", "team"]);
    });
});

describe("queueCounts (AC2, AC36)", () => {
    it("reads both counts of the one response", () => {
        expect(queueCounts(inbox())).toEqual({ waiting: 3, team: 7 });
    });

    it("shows no number while the answer is partial, and none for a caller without the team key", () => {
        expect(queueCounts(inbox({ partial: true, waiting_count: null, failed_sources: ["overtime"] }))).toEqual({ waiting: null, team: 7 });
        expect(queueCounts(inbox({ team_count: null }))).toEqual({ waiting: 3, team: null });
        expect(queueCounts(undefined)).toEqual({ waiting: null, team: null });
    });
});

describe("queuePager (AC36)", () => {
    it("pages by number inside the window and shows no `Berikutnya`", () => {
        expect(queuePager(inbox({ total: 60 }), { tab: "waiting", page: 1 })).toEqual({ total: 60, showNext: false, onCursor: false });
    });

    it("caps the page numbers at the window and shows `Berikutnya` on its last page", () => {
        const last = queuePager(inbox({ total: 5000, page: 40, next_cursor: "c1" }), { tab: "waiting", page: 40 });
        expect(last).toEqual({ total: 1000, showNext: true, onCursor: false });
        expect(queuePager(inbox({ total: 5000, page: 3, next_cursor: "c1" }), { tab: "waiting", page: 3 }).showNext).toBe(false);
    });

    it("shows `Berikutnya` on a cursor page while the response holds a cursor, and none at the end", () => {
        expect(queuePager(inbox({ page: null, total: 5000, next_cursor: "c2" }), { tab: "waiting", page: 1, cursor: "c1" })).toMatchObject({ showNext: true, onCursor: true });
        expect(queuePager(inbox({ page: null, total: 5000, next_cursor: null }), { tab: "waiting", page: 1, cursor: "c2" })).toMatchObject({ showNext: false, onCursor: true });
    });

    it("has no total for a partial answer", () => {
        expect(queuePager(inbox({ partial: true, total: null, waiting_count: null }), { tab: "waiting", page: 1 }).total).toBe(0);
    });
});
