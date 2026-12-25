/** @vitest-environment jsdom */
// AC2, AC36, AC37 (permohonan ui.md → Queue): the real screen, tabs, table, and pager; fakes only for the data hook, the
// permission hook, the router link, and the page title. The server counts and the cursor are the server's: the screen only shows them.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PermohonanInboxItemDTO, ResponsePermohonanInboxDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    inbox: { data: undefined as unknown, isError: false, isFetching: false, refetch: vi.fn() },
    inboxCalls: [] as unknown[],
    can: new Set<string>(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { href: Object.entries(params ?? {}).reduce((path, [key, value]) => path.replace(`$${key}`, value), to) }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/auth/use.permissions", () => ({ usePermissions: () => ({ has: (key: string) => mocks.can.has(key) }) }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    usePermohonanInbox: (query: unknown) => {
        mocks.inboxCalls.push(query);
        return mocks.inbox;
    },
}));

import { PermohonanQueue } from "@/features/permohonan/components/permohonan-queue";
import { PERMISSIONS } from "@/shared/permissions";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const ITEM = (over: Partial<PermohonanInboxItemDTO> = {}): PermohonanInboxItemDTO =>
    ({
        source: "permohonan",
        id: "11111111-1111-4111-8111-111111111111",
        kind: "TIME_OFF",
        reference: "PMH-0001",
        employee_id: "22222222-2222-4222-8222-222222222222",
        employee_name: "Reffy Pratama",
        type_name: "Cuti Tahunan",
        start_date: "2027-01-11",
        end_date: "2027-01-13",
        submitted_at: "2027-01-05T02:00:00.000Z",
        due_at: "2027-01-08T02:00:00.000Z",
        status: null,
        level: null,
        ...over,
    }) as PermohonanInboxItemDTO;
const RESPONSE = (over: Partial<ResponsePermohonanInboxDTO> = {}): ResponsePermohonanInboxDTO =>
    ({
        items: [ITEM()],
        tab: "waiting",
        page: 1,
        take: 25,
        total: 3,
        waiting_count: 3,
        team_count: 7,
        partial: false,
        failed_sources: [],
        next_cursor: null,
        query: {},
        ...over,
    }) as ResponsePermohonanInboxDTO;

beforeEach(() => {
    mocks.inbox.data = RESPONSE();
    mocks.inbox.isError = false;
    mocks.inbox.isFetching = false;
    mocks.inboxCalls.length = 0;
    mocks.can = new Set([PERMISSIONS.permohonan.approve]);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("PermohonanQueue", () => {
    it("QueueTabsCounts_AC2: shows both counts from the one response and the rows of the waiting tab", () => {
        render(<PermohonanQueue search={{ tab: "waiting", page: 1 }} onSearch={vi.fn()} />);
        expect(screen.getByRole("tab", { name: "Menunggu Saya (3)" })).toBeTruthy();
        expect(screen.getByRole("tab", { name: "Tim Saya (7)" })).toBeTruthy();
        expect(screen.getByText("PMH-0001")).toBeTruthy();
        expect(screen.getByText("Reffy Pratama")).toBeTruthy();
    });

    it("QueueHRStepOnly_AC37: a caller with the HR step key alone sees no `Tim Saya` tab and sends no team call", () => {
        mocks.can = new Set([PERMISSIONS.permohonan.hrStepApprove]);
        render(<PermohonanQueue search={{ tab: "team", page: 1 }} onSearch={vi.fn()} />);
        expect(screen.queryByRole("tab", { name: /Tim Saya/ })).toBeNull();
        expect(screen.getByRole("tab", { name: /Menunggu Saya/ })).toBeTruthy();
        expect(mocks.inboxCalls.every((query) => (query as { tab: string }).tab === "waiting")).toBe(true);
    });

    it("QueuePartialRetry_AC36: a partial answer shows no waiting count and `Coba lagi` loads again", () => {
        mocks.inbox.data = RESPONSE({ partial: true, waiting_count: null, total: null, failed_sources: ["overtime"] });
        render(<PermohonanQueue search={{ tab: "waiting", page: 1 }} onSearch={vi.fn()} />);
        expect(screen.getByRole("tab", { name: "Menunggu Saya" })).toBeTruthy();
        expect(screen.getByText("Sebagian tugas belum dapat dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba lagi" }));
        expect(mocks.inbox.refetch).toHaveBeenCalledTimes(1);
    });

    it("QueueCursorNext_AC36: `Berikutnya` sends the cursor of the response after the last page of the window", () => {
        mocks.inbox.data = RESPONSE({ total: 5000, page: 40, next_cursor: "cursor-1" });
        const onSearch = vi.fn();
        render(<PermohonanQueue search={{ tab: "waiting", page: 40 }} onSearch={onSearch} />);
        fireEvent.click(screen.getByRole("button", { name: "Berikutnya" }));
        expect(onSearch).toHaveBeenCalledWith({ tab: "waiting", page: 1, cursor: "cursor-1" });
    });

    it("QueueCursorNext_AC36: sends a cursor query without a page, and shows no `Berikutnya` at the end of the queue", () => {
        mocks.inbox.data = RESPONSE({ total: 5000, page: null, next_cursor: null });
        render(<PermohonanQueue search={{ tab: "waiting", page: 1, cursor: "cursor-1" }} onSearch={vi.fn()} />);
        expect(mocks.inboxCalls[0]).toEqual({ tab: "waiting", take: 25, cursor: "cursor-1" });
        expect(screen.queryByRole("button", { name: "Berikutnya" })).toBeNull();
        expect(screen.getByRole("button", { name: "Kembali ke Awal" })).toBeTruthy();
    });

    it("shows the empty text of the waiting tab", () => {
        mocks.inbox.data = RESPONSE({ items: [], total: 0, waiting_count: 0 });
        render(<PermohonanQueue search={{ tab: "waiting", page: 1 }} onSearch={vi.fn()} />);
        expect(screen.getByText("Tidak ada permohonan yang menunggu kamu")).toBeTruthy();
    });

    it("opens an overtime order row in the overtime decision page", () => {
        mocks.inbox.data = RESPONSE({ items: [ITEM({ kind: "OVERTIME_ORDER", source: "overtime", reference: "LBR-0001", type_name: null })] });
        render(<PermohonanQueue search={{ tab: "waiting", page: 1 }} onSearch={vi.fn()} />);
        expect(screen.getByRole("link", { name: "LBR-0001" }).getAttribute("href")).toBe("/permohonan/persetujuan/lembur/11111111-1111-4111-8111-111111111111");
    });
});
