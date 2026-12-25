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
    usePermohonanEmployeeLookup: () => ({ data: { items: [] }, isLoading: false, isError: false, refetch: vi.fn() }),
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
        // `every` is true for an empty list: the screen must ask for the waiting tab at least once (tofe-r1-s58-F4).
        expect(mocks.inboxCalls.length).toBeGreaterThan(0);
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

    it("keeps the page and the cursor of the waiting tab for a caller without the team key (tofe-r1-s27-F1)", () => {
        mocks.can = new Set([PERMISSIONS.permohonan.hrStepApprove]);
        render(<PermohonanQueue search={{ tab: "waiting", page: 3 }} onSearch={vi.fn()} />);
        expect(mocks.inboxCalls[0]).toEqual({ tab: "waiting", take: 25, page: 3 });
        cleanup();
        mocks.inboxCalls.length = 0;
        render(<PermohonanQueue search={{ tab: "waiting", page: 1, cursor: "cursor-9" }} onSearch={vi.fn()} />);
        expect(mocks.inboxCalls[0]).toEqual({ tab: "waiting", take: 25, cursor: "cursor-9" });
    });

    it("shows the team filters Status, Jenis, Karyawan, and Periode, and sends the period (tofe-r1-s27-F2)", () => {
        mocks.can = new Set([PERMISSIONS.permohonan.approve, PERMISSIONS.permohonan.createOnbehalf]);
        render(<PermohonanQueue search={{ tab: "team", page: 1, from: "2027-01-01", to: "2027-01-31" }} onSearch={vi.fn()} />);
        for (const name of ["Status", "Jenis", "Karyawan"]) expect(screen.getByRole("combobox", { name })).toBeTruthy();
        expect(screen.getByText(/1 Jan 2027/)).toBeTruthy();
        expect(mocks.inboxCalls[0]).toEqual({ tab: "team", take: 25, page: 1, from: "2027-01-01", to: "2027-01-31" });
    });

    it("Reset Filter clears the employee and the period too (tofe-r1-s27-F2)", () => {
        mocks.inbox.data = RESPONSE({ items: [], total: 0, tab: "team" });
        const onSearch = vi.fn();
        render(<PermohonanQueue search={{ tab: "team", page: 1, employee_id: "22222222-2222-4222-8222-222222222222", from: "2027-01-01" }} onSearch={onSearch} />);
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearch).toHaveBeenCalledWith({ tab: "team", page: 1 });
    });

    it("keeps `Kembali ke Awal` when a later page or a cursor page turns empty (tofe-r1-s27-F3)", () => {
        mocks.inbox.data = RESPONSE({ items: [], total: 30, page: 2 });
        const onSearch = vi.fn();
        render(<PermohonanQueue search={{ tab: "waiting", page: 2 }} onSearch={onSearch} />);
        expect(screen.queryByText("Tidak ada permohonan yang menunggu kamu")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Kembali ke Awal" }));
        expect(onSearch).toHaveBeenCalledWith({ tab: "waiting", page: 1, cursor: undefined });
    });

    it("keeps `Kembali ke Awal` for an empty cursor page on page 1, keeps the tab and the filter, and drops the cursor (AC36, tofe-r2-r2-s20-F4)", () => {
        mocks.inbox.data = RESPONSE({ items: [], total: 30, page: null, tab: "team" });
        const onSearch = vi.fn();
        render(<PermohonanQueue search={{ tab: "team", page: 1, cursor: "cursor-9", status: "PENDING" }} onSearch={onSearch} />);
        expect(screen.queryByText("Tidak ada permohonan untuk filter ini")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Kembali ke Awal" }));
        expect(onSearch).toHaveBeenCalledTimes(1);
        const next = onSearch.mock.calls[0]![0] as Record<string, unknown>;
        expect(next).toMatchObject({ tab: "team", page: 1, status: "PENDING" });
        expect(next.cursor).toBeUndefined();
    });

    it("shows the active employee filter of a shared URL to an approver without the picker, and removes it with the page and the cursor reset (FD04, tofe-r2-r2-s8-F1)", () => {
        const EMPLOYEE = "22222222-2222-4222-8222-222222222222";
        const onSearch = vi.fn();
        render(<PermohonanQueue search={{ tab: "team", page: 3, cursor: "cursor-9", status: "PENDING", employee_id: EMPLOYEE }} onSearch={onSearch} />);
        expect(screen.queryByRole("combobox", { name: "Karyawan" })).toBeNull();
        expect(screen.getByText("Filter karyawan aktif")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Hapus filter karyawan" }));
        const next = onSearch.mock.calls[0]![0] as Record<string, unknown>;
        expect(next).toMatchObject({ tab: "team", page: 1, status: "PENDING" });
        expect(next.employee_id).toBeUndefined();
        expect(next.cursor).toBeUndefined();
    });

    it("shows no employee filter note when none is active, or when the picker is there (FD04, tofe-r2-r2-s8-F1)", () => {
        render(<PermohonanQueue search={{ tab: "team", page: 1 }} onSearch={vi.fn()} />);
        expect(screen.queryByText("Filter karyawan aktif")).toBeNull();
        cleanup();
        mocks.can = new Set([PERMISSIONS.permohonan.approve, PERMISSIONS.permohonan.createOnbehalf]);
        render(<PermohonanQueue search={{ tab: "team", page: 1, employee_id: "22222222-2222-4222-8222-222222222222" }} onSearch={vi.fn()} />);
        expect(screen.queryByText("Filter karyawan aktif")).toBeNull();
        expect(screen.getByRole("combobox", { name: "Karyawan" })).toBeTruthy();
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
