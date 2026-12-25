/** @vitest-environment jsdom */
// AC1, AC2, AC13 (permohonan ui.md → Own list, Own detail): the real list and detail; fakes only for the read hooks, the router, and
// the action bar.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({
    list: {
        data: undefined as unknown,
        isLoading: false,
        isError: false,
        isFetchNextPageError: false,
        hasNextPage: false,
        isFetchingNextPage: false,
        hasPreviousPage: false,
        isFetchingPreviousPage: false,
        refetch: vi.fn(),
        fetchNextPage: vi.fn(),
        fetchPreviousPage: vi.fn(),
    },
    detail: { data: undefined as unknown, error: null as unknown, isLoading: false, refetch: vi.fn() },
    openUrl: { mutate: vi.fn(), isPending: false, isError: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children, params, "data-testid": testId }: { to: string; children: ReactNode; params?: { id: string }; "data-testid"?: string }) =>
        createElement("a", { href: params ? to.replace("$id", params.id) : to, "data-testid": testId }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/permohonan/use.permohonan", () => ({
    useMyPermohonanRequests: () => mocks.list,
    useMyPermohonanRequest: () => mocks.detail,
    useActionPermohonanAttachmentUrl: () => mocks.openUrl,
}));
vi.mock("@/features/permohonan/components/permohonan-detail-actions", () => ({
    PermohonanDetailActions: () => createElement("span", null, "AKSI"),
}));

import { PermohonanDetail } from "@/features/permohonan/components/permohonan-detail";
import { PermohonanMeList } from "@/features/permohonan/components/permohonan-me-list";

const ID = "11111111-1111-4111-8111-111111111111";
const row = (over: Record<string, unknown> = {}) => ({
    id: ID,
    reference: "PMH-0000000A",
    kind: "TIME_OFF",
    status: "PENDING",
    employee_id: "e1",
    employee_name: "Mika",
    type_name: "Cuti Tahunan",
    start_date: "2027-01-11",
    end_date: "2027-01-15",
    units: 10,
    submitted_at: "2027-01-05T02:00:00Z",
    current_step: null,
    ...over,
});
const pages = (items: unknown[]) => ({ pages: [{ items, page: 1, take: 25, total: items.length }] });

// The real sentinel hook runs. The fake observer records what the list passes to `observe`, and `intersect` reports only those
// elements, so a list that never observes its sentinel loads nothing (tofe-r1-s56-F2).
type FakeObserver = { callback: (entries: { isIntersecting: boolean; target: Element }[]) => void; observed: Element[] };
let observers: FakeObserver[] = [];
const observedElements = () => observers.flatMap((observer) => observer.observed);
const intersect = () => {
    for (const observer of observers) observer.callback(observer.observed.map((target) => ({ isIntersecting: true, target })));
};

beforeEach(() => {
    observers = [];
    vi.stubGlobal(
        "IntersectionObserver",
        class {
            private readonly record: FakeObserver;
            constructor(callback: FakeObserver["callback"]) {
                this.record = { callback, observed: [] };
                observers.push(this.record);
            }
            observe(target: Element) {
                this.record.observed.push(target);
            }
            disconnect() {
                this.record.observed = [];
            }
        },
    );
    Object.assign(mocks.list, { data: pages([row()]), isLoading: false, isError: false, hasNextPage: false, hasPreviousPage: false });
    Object.assign(mocks.detail, { data: undefined, error: null, isLoading: false });
});
afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.clearAllMocks();
});

describe("PermohonanMeList", () => {
    it("shows one card per request with the type, the dates, and the status text (AC1)", () => {
        render(<PermohonanMeList status={undefined} />);
        expect(screen.getAllByTestId("permohonan-card")).toHaveLength(1);
        expect(screen.getByText("Cuti Tahunan")).toBeTruthy();
        expect(screen.getByText("11-15 Jan 2027")).toBeTruthy();
        expect(screen.getByText("Menunggu", { selector: "span" })).toBeTruthy();
    });

    it("shows the tabs Pengajuan, Saldo Cuti, and Lembur (the overtime route exists)", () => {
        render(<PermohonanMeList status={undefined} />);
        expect(screen.getByRole("link", { name: "Pengajuan" })).toBeTruthy();
        expect(screen.getByRole("link", { name: "Saldo Cuti" })).toBeTruthy();
        expect(screen.getByRole("link", { name: "Lembur" }).getAttribute("href")).toBe("/me/permohonan/lembur");
    });

    it("shows the one primary action `Buat Permohonan` once, with rows", () => {
        render(<PermohonanMeList status={undefined} />);
        expect(screen.getAllByRole("link", { name: "Buat Permohonan" })).toHaveLength(1);
    });

    it("shows the empty state with `Buat Permohonan` when there is no request", () => {
        mocks.list.data = pages([]);
        render(<PermohonanMeList status={undefined} />);
        expect(screen.getByText("Belum ada permohonan")).toBeTruthy();
        expect(screen.getAllByRole("link", { name: "Buat Permohonan" })).toHaveLength(1);
    });

    it("shows the filter empty state with `Reset Filter` under a status chip", () => {
        mocks.list.data = pages([]);
        render(<PermohonanMeList status="APPROVED" />);
        expect(screen.getByText("Tidak ada permohonan untuk filter ini")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Reset Filter" })).toBeTruthy();
    });

    it("shows `Muat Ulang` after a load error and refetches on click", () => {
        Object.assign(mocks.list, { data: undefined, isError: true });
        render(<PermohonanMeList status={undefined} />);
        fireEvent.click(screen.getByRole("button", { name: "Muat Ulang" }));
        expect(mocks.list.refetch).toHaveBeenCalled();
    });

    it("offers `Muat Sebelumnya` above the rows when the first loaded page is not page 1 (tofe-r1-s30-F2)", () => {
        Object.assign(mocks.list, { hasPreviousPage: true });
        render(<PermohonanMeList status={undefined} />);
        fireEvent.click(screen.getByRole("button", { name: "Muat Sebelumnya" }));
        expect(mocks.list.fetchPreviousPage).toHaveBeenCalled();
    });

    it("keeps `Buat Permohonan` above the chips after a failed first load and under a status chip (tofe-r1-s26-F2)", () => {
        Object.assign(mocks.list, { data: undefined, isError: true });
        const { unmount } = render(<PermohonanMeList status={undefined} />);
        expect(screen.getAllByRole("link", { name: "Buat Permohonan" })).toHaveLength(1);
        unmount();
        Object.assign(mocks.list, { data: pages([]), isError: false });
        render(<PermohonanMeList status="APPROVED" />);
        expect(screen.getAllByRole("link", { name: "Buat Permohonan" })).toHaveLength(1);
    });

    it("offers `Muat Lagi` while a next page exists", () => {
        mocks.list.hasNextPage = true;
        render(<PermohonanMeList status={undefined} />);
        fireEvent.click(screen.getByRole("button", { name: "Muat Lagi" }));
        expect(mocks.list.fetchNextPage).toHaveBeenCalled();
    });

    it("loads the next page when the sentinel enters the view, without a click, and watches nothing after the last page (tofe-r1-s56-F2)", () => {
        mocks.list.hasNextPage = true;
        const { unmount } = render(<PermohonanMeList status={undefined} />);
        expect(observedElements()).toHaveLength(1);
        expect(document.body.contains(observedElements()[0] as Element)).toBe(true);
        intersect();
        expect(mocks.list.fetchNextPage).toHaveBeenCalledTimes(1);
        unmount();

        observers = [];
        mocks.list.fetchNextPage.mockClear();
        mocks.list.hasNextPage = false;
        render(<PermohonanMeList status={undefined} />);
        expect(observedElements()).toHaveLength(0);
        intersect();
        expect(mocks.list.fetchNextPage).not.toHaveBeenCalled();
    });
});

const request = (over: Partial<ResponsePermohonanRequestDTO> = {}) =>
    ({
        id: ID,
        reference: "PMH-0000000A",
        kind: "TIME_OFF",
        status: "PENDING",
        reason: "Keperluan keluarga",
        steps: [{ step_order: 1, approver_kind: "ATASAN", approver_name: "Budi", status: "WAITING", decided_at: null, note: null, due_at: null }],
        attachments: [{ id: "a1", name: "surat.pdf", mime: "application/pdf", size_bytes: 100 }],
        time_off: { leave_type_id: ID, type_name: "Cuti Tahunan", deducts: "ANNUAL", start_date: "2027-01-11", end_date: "2027-01-15", day_part: "FULL", units: 10 },
        day_change: null,
        attendance: null,
        cancellation: null,
        balance: { balance_units: 36, available_units: 26 },
        can_decide: false,
        can_cancel: true,
        can_resubmit: false,
        cancellable_days: [],
        ...over,
    }) as ResponsePermohonanRequestDTO;

describe("PermohonanDetail", () => {
    it("shows the key facts, the steps, the attachment, and the action bar (AC1, AC2)", () => {
        mocks.detail.data = request();
        render(<PermohonanDetail id={ID} />);
        expect(screen.getByText("Hari")).toBeTruthy();
        expect(screen.getByText("5 hari")).toBeTruthy();
        expect(screen.getByText("Sisa 13 hari")).toBeTruthy();
        expect(screen.getByText("Budi")).toBeTruthy();
        expect(screen.getByRole("button", { name: /surat\.pdf/ })).toBeTruthy();
        expect(screen.getByText("AKSI")).toBeTruthy();
    });

    it("names every day of a cancellation, and shows the file size to the employee (tofe-r1-s24-F1, s24-F2)", () => {
        mocks.detail.data = request({
            kind: "CANCELLATION",
            time_off: null,
            cancellation: { target_reference: "PMH-0000000B", days: [{ work_date: "2027-01-12", day_part: "FULL" }, { work_date: "2027-01-14", day_part: "FULL" }] },
        } as unknown as Partial<ResponsePermohonanRequestDTO>);
        render(<PermohonanDetail id={ID} />);
        expect(screen.getByText("Tanggal Pembatalan")).toBeTruthy();
        expect(screen.getByText("12 Jan 2027, 14 Jan 2027")).toBeTruthy();
        expect(screen.getByText("(1 KB)")).toBeTruthy();
    });

    it("announces a failed load in an Alert (tofe-r1-s24-F3)", () => {
        mocks.detail.error = new Error("boom");
        render(<PermohonanDetail id={ID} />);
        expect(screen.getByRole("alert").textContent).toContain("Permohonan tidak dapat dimuat. Coba lagi.");
    });

    it("opens a window in the click and hands that same window to the action, with the 60-second URL left to the action (AC13, tofe-r2-r2-s20-F1)", () => {
        mocks.detail.data = request();
        const popup = { location: { href: "" }, close: vi.fn() };
        const open = vi.spyOn(window, "open").mockReturnValue(popup as unknown as Window);
        render(<PermohonanDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: /surat\.pdf/ }));
        expect(open).toHaveBeenCalledTimes(1);
        expect(mocks.openUrl.mutate).toHaveBeenCalledTimes(1);
        const [variables] = mocks.openUrl.mutate.mock.calls[0] as [{ attachmentId: string; popup: unknown }];
        expect(variables.attachmentId).toBe("a1");
        expect(variables.popup).toBe(popup);
        // The click never writes a URL into the window: the action does that after the answer.
        expect(popup.location.href).toBe("");
    });

    it("hands `null` to the action when a popup blocker stops the window (AC13)", () => {
        mocks.detail.data = request();
        vi.spyOn(window, "open").mockReturnValue(null);
        render(<PermohonanDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: /surat\.pdf/ }));
        expect(mocks.openUrl.mutate.mock.calls[0][0]).toEqual({ attachmentId: "a1", popup: null });
    });

    it("shows the standard not-found text for a 404, never a 403 text", () => {
        mocks.detail.error = new ApiClientError(404, "Tidak ditemukan", { code: "NOT_FOUND" });
        render(<PermohonanDetail id={ID} />);
        expect(screen.getByText("Halaman tidak ditemukan.")).toBeTruthy();
    });

    it("shows `Muat Ulang` after another error", () => {
        mocks.detail.error = new ApiClientError(500, "Gagal", {});
        render(<PermohonanDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Muat Ulang" }));
        expect(mocks.detail.refetch).toHaveBeenCalled();
    });
});
