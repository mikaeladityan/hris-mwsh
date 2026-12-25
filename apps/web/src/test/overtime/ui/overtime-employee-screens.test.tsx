/** @vitest-environment jsdom */
// AC6, AC7 (overtime ui.md → Own orders, Own order detail): the real list, detail, and answer actions; fakes only for the data and
// write hooks, the router link, the page title, and the browser zone. The clock is pinned, because the buttons follow the window start.
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    list: {
        data: undefined as unknown,
        isLoading: false,
        isError: false,
        isFetchNextPageError: false,
        hasNextPage: false,
        isFetchingNextPage: false,
        refetch: vi.fn(),
        fetchNextPage: vi.fn(),
    },
    detail: { data: undefined as unknown, error: null as unknown, isLoading: false, refetch: vi.fn() },
    accept: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
    decline: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({
        to,
        children,
        params,
        search,
        "data-testid": testId,
        "aria-current": current,
    }: {
        to: string;
        children: ReactNode;
        params?: { id: string };
        search?: { chip?: string };
        "data-testid"?: string;
        "aria-current"?: "true";
    }) =>
        createElement(
            "a",
            { href: `${params ? to.replace("$id", params.id) : to}${search?.chip ? `?chip=${search.chip}` : ""}`, "data-testid": testId, "aria-current": current },
            children,
        ),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/overtime/use.overtime", () => ({
    useMyOvertimeOrders: () => mocks.list,
    useMyOvertimeOrder: () => mocks.detail,
    useOvertimeAcceptSlot: () => ({}),
    useOvertimeDeclineSlot: () => ({}),
    useFormOvertimeAccept: () => mocks.accept,
    useFormOvertimeDecline: () => mocks.decline,
}));

import { OvertimeMeDetail } from "@/features/overtime/components/overtime-me-detail";
import { OvertimeMeList } from "@/features/overtime/components/overtime-me-list";

const ID = "11111111-1111-4111-8111-111111111111";
// 18.00 to 20.00 WIB on 8 March 2027.
const WINDOW = { window_start: "2027-03-08T11:00:00.000Z", window_end: "2027-03-08T13:00:00.000Z" };
const row = (over: Record<string, unknown> = {}) => ({
    id: ID,
    reference: "LMB-0000000A",
    work_date: "2027-03-08",
    time_zone: "Asia/Jakarta",
    ...WINDOW,
    day_type: "WORKDAY",
    status: "APPROVED",
    ...over,
});
const order = (over: Record<string, unknown> = {}) => ({
    ...row(),
    window_minutes: 120,
    compensation: "PAY",
    reason: "Menyelesaikan laporan akhir bulan",
    steps: [{ step_order: 1, approver_kind: "ATASAN", approver_name: "Siti", status: "APPROVED", decided_at: "2027-03-05T02:00:00.000Z", note: null, due_at: null }],
    row_version: 3,
    ...over,
});
const pages = (items: unknown[]) => ({ pages: [{ items, next_cursor: null }] });

let store = createStore();
const renderWith = (node: ReactNode) => render(<JotaiProvider store={store}>{node}</JotaiProvider>);

// The real sentinel hook runs. The fake observer records what the list passes to `observe`, and `intersect` reports only those
// elements, so a list that never observes its sentinel loads nothing (tofe-r1-s47-F1).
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
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2027-03-07T03:00:00.000Z"));
    store = createStore();
    Object.assign(mocks.list, { data: pages([row()]), isLoading: false, isError: false, isFetchNextPageError: false, hasNextPage: false });
    Object.assign(mocks.detail, { data: order(), error: null, isLoading: false });
    mocks.accept.submit.mockResolvedValue({ sent: true, response: order({ status: "ACTIVE" }) });
    mocks.decline.submit.mockResolvedValue({ sent: true, response: order({ status: "DECLINED" }) });
    for (const write of [mocks.accept, mocks.decline]) Object.assign(write, { uncertain: false, lockedByOther: false, isSaving: false });
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.clearAllMocks();
});

describe("OvertimeEmployeeOrders", () => {
    it("shows one card per order with the window in the zone, and the warning chip `Perlu Diterima` for an approved order before its start (AC6)", () => {
        Object.assign(mocks.list, {
            data: pages([row(), row({ id: "22222222-2222-4222-8222-222222222222", reference: "LMB-0000000B", status: "ACTIVE" })]),
        });
        renderWith(<OvertimeMeList chip={undefined} />);
        const cards = screen.getAllByTestId("overtime-card");
        expect(cards).toHaveLength(2);
        expect(within(cards[0]!).getByText("8 Mar 2027, 18.00 sampai 20.00 WIB")).toBeTruthy();
        expect(within(cards[0]!).getByText("Perlu Diterima")).toBeTruthy();
        expect(within(cards[1]!).getByText("Aktif")).toBeTruthy();
        expect(cards[0]!.getAttribute("href")).toBe(`/me/permohonan/lembur/${ID}`);
    });

    it("shows the window in the `time_zone` of the order, not the zone of the browser (A2)", () => {
        Object.assign(mocks.list, { data: pages([row({ time_zone: "Asia/Makassar" })]) });
        renderWith(<OvertimeMeList chip={undefined} />);
        expect(within(screen.getByTestId("overtime-card")).getByText("8 Mar 2027, 19.00 sampai 21.00 WITA")).toBeTruthy();
    });

    it("loads the next page when the sentinel enters the view, shows its cards, and releases the sentinel at the 100-row cap of the same list (Q1, tofe-r1-s47-F1, tofe-r2-r2-s16-F2)", () => {
        const rowsOf = (count: number, from: number) =>
            Array.from({ length: count }, (_, index) => row({ id: `${String(from + index).padStart(8, "0")}-1111-4111-8111-111111111111`, reference: `LMB-${from + index}` }));
        const growTo = (pageCount: number, hasNextPage: boolean) =>
            Object.assign(mocks.list, {
                data: { pages: Array.from({ length: pageCount }, (_, page) => ({ items: rowsOf(25, page * 25), next_cursor: `c${page}` })) },
                hasNextPage,
            });
        growTo(1, true);
        const view = renderWith(<OvertimeMeList chip={undefined} />);
        expect(observedElements()).toHaveLength(1);
        expect(screen.getAllByTestId("overtime-card").map((card) => card as Element)).not.toContain(observedElements()[0]);
        // The watched sentinel is still in the document (tofe-r3-r3-s3-F1).
        expect(document.body.contains(observedElements()[0] as Element)).toBe(true);
        intersect();
        expect(mocks.list.fetchNextPage).toHaveBeenCalledTimes(1);

        // The next pages arrive in the same list: the cards grow and the sentinel is watched again.
        growTo(3, true);
        view.rerender(<JotaiProvider store={store}><OvertimeMeList chip={undefined} /></JotaiProvider>);
        expect(screen.getAllByTestId("overtime-card")).toHaveLength(75);
        expect(observedElements()).toHaveLength(1);

        // At 100 rows the query offers no next page: the same list releases the sentinel and nothing loads.
        growTo(4, false);
        view.rerender(<JotaiProvider store={store}><OvertimeMeList chip={undefined} /></JotaiProvider>);
        expect(screen.getAllByTestId("overtime-card")).toHaveLength(100);
        expect(observedElements()).toHaveLength(0);
        mocks.list.fetchNextPage.mockClear();
        intersect();
        expect(mocks.list.fetchNextPage).not.toHaveBeenCalled();
    });

    it("shows the day type on the card (tofe-r1-s15-F3)", () => {
        renderWith(<OvertimeMeList chip={undefined} />);
        expect(within(screen.getByTestId("overtime-card")).getByText("LMB-0000000A · Hari Kerja")).toBeTruthy();
    });

    it("keeps the cards and shows an alert with `Coba Lagi` when the next page fails (tofe-r1-s15-F1)", () => {
        // TanStack Query sets both flags when a next page fails; the first page stays in `data` (tofe-r2-r2-s16-F3).
        Object.assign(mocks.list, { data: pages([row()]), hasNextPage: true, isError: true, isFetchNextPageError: true });
        renderWith(<OvertimeMeList chip={undefined} />);
        expect(screen.getAllByTestId("overtime-card")).toHaveLength(1);
        expect(screen.getByText("Perintah berikutnya gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.list.fetchNextPage).toHaveBeenCalledTimes(1);
    });

    it("drops `Perlu Diterima` and reads the list again when the window starts (tofe-r1-s15-F2)", () => {
        vi.useFakeTimers();
        vi.setSystemTime(new Date("2027-03-08T10:59:00.000Z"));
        renderWith(<OvertimeMeList chip={undefined} />);
        const card = screen.getByTestId("overtime-card");
        expect(within(card).getByText("Perlu Diterima")).toBeTruthy();
        expect(mocks.list.refetch).not.toHaveBeenCalled();
        act(() => void vi.advanceTimersByTime(61_000));
        expect(within(card).queryByText("Perlu Diterima")).toBeNull();
        expect(mocks.list.refetch).toHaveBeenCalledTimes(1);
    });

    it("reads the list again when the window of an active order ends, so the card leaves `Aktif` (DS-C08, tofe-r2-r2-s4-F2)", () => {
        vi.useFakeTimers();
        // The window started at 11.00 and ends at 13.00.
        vi.setSystemTime(new Date("2027-03-08T12:59:00.000Z"));
        Object.assign(mocks.list, { data: pages([row({ status: "ACTIVE" })]) });
        renderWith(<OvertimeMeList chip="active" />);
        expect(mocks.list.refetch).not.toHaveBeenCalled();
        act(() => void vi.advanceTimersByTime(30_000));
        expect(mocks.list.refetch).not.toHaveBeenCalled();
        act(() => void vi.advanceTimersByTime(31_000));
        expect(mocks.list.refetch).toHaveBeenCalledTimes(1);
    });

    it("shows a plain status for an approved order whose window has started", () => {
        vi.setSystemTime(new Date("2027-03-08T12:00:00.000Z"));
        renderWith(<OvertimeMeList chip={undefined} />);
        const card = screen.getByTestId("overtime-card");
        expect(within(card).queryByText("Perlu Diterima")).toBeNull();
        expect(within(card).getByText("Disetujui")).toBeTruthy();
    });

    it("shows the tabs with `Lembur` and the four chips, and no primary action (the employee creates no order)", () => {
        renderWith(<OvertimeMeList chip="to_accept" />);
        expect(screen.getByRole("link", { name: "Lembur" }).getAttribute("href")).toBe("/me/permohonan/lembur");
        for (const name of ["Semua", "Perlu Diterima", "Aktif", "Selesai"]) expect(screen.getAllByRole("link", { name })[0]).toBeTruthy();
        expect(screen.getByRole("link", { name: "Aktif" }).getAttribute("href")).toBe("/me/permohonan/lembur?chip=active");
        expect(screen.getByRole("link", { name: "Perlu Diterima" }).getAttribute("aria-current")).toBe("true");
        expect(screen.queryByRole("link", { name: /Buat/ })).toBeNull();
    });

    it("shows the empty state without a filter, and with `Reset Filter` for a chip", () => {
        Object.assign(mocks.list, { data: pages([]) });
        const { unmount } = renderWith(<OvertimeMeList chip={undefined} />);
        expect(screen.getByText("Belum ada perintah lembur")).toBeTruthy();
        expect(screen.queryByRole("link", { name: "Reset Filter" })).toBeNull();
        unmount();
        renderWith(<OvertimeMeList chip="done" />);
        expect(screen.getByText("Tidak ada perintah untuk filter ini")).toBeTruthy();
        expect(screen.getByRole("link", { name: "Reset Filter" })).toBeTruthy();
    });

    it("shows a skeleton while it loads, and an Alert with `Coba Lagi` on an error", () => {
        Object.assign(mocks.list, { data: undefined, isLoading: true });
        const { unmount } = renderWith(<OvertimeMeList chip={undefined} />);
        expect(screen.getByTestId("overtime-skeleton")).toBeTruthy();
        unmount();
        Object.assign(mocks.list, { isLoading: false, isError: true });
        renderWith(<OvertimeMeList chip={undefined} />);
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.list.refetch).toHaveBeenCalledTimes(1);
    });
});

describe("OvertimeMeDetail", () => {
    it("shows the key facts, the reason, and the steps (AC6)", () => {
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.getByText("LMB-0000000A")).toBeTruthy();
        expect(screen.getByText("8 Mar 2027, 18.00 sampai 20.00 WIB")).toBeTruthy();
        expect(screen.getByText("2 jam")).toBeTruthy();
        expect(screen.getByText("Hari Kerja")).toBeTruthy();
        expect(screen.getByText("Uang Lembur")).toBeTruthy();
        expect(screen.getByText("Menyelesaikan laporan akhir bulan")).toBeTruthy();
        expect(screen.getByText("Siti")).toBeTruthy();
    });

    it("shows the detail window in the `time_zone` of the order (A2)", () => {
        Object.assign(mocks.detail, { data: order({ time_zone: "Asia/Jayapura" }) });
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.getByText("8 Mar 2027, 20.00 sampai 22.00 WIT")).toBeTruthy();
    });

    it("shows `Terima` and `Tolak` for an approved order before its start, and no button after the start (AC7)", () => {
        const { unmount } = renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.getByRole("button", { name: "Terima" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tolak" })).toBeTruthy();
        unmount();
        vi.setSystemTime(new Date("2027-03-08T12:00:00.000Z"));
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.queryByRole("button", { name: "Terima" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("shows no button for an order that is not approved", () => {
        Object.assign(mocks.detail, { data: order({ status: "PENDING" }) });
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.queryByRole("button", { name: "Terima" })).toBeNull();
    });

    it("accepts after the confirmation, and sends the loaded row_version as expected_version (AC6)", async () => {
        renderWith(<OvertimeMeDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Terima" }));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("Terima perintah lembur 8 Maret 2027?")).toBeTruthy();
        // The click that opened the dialog sent nothing (AC6, tofe-r1-s47-F2).
        expect(mocks.accept.submit).not.toHaveBeenCalled();
        fireEvent.click(within(dialog).getByRole("button", { name: "Kembali" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        expect(mocks.accept.submit).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole("button", { name: "Terima" }));
        const again = await screen.findByRole("dialog");
        expect(mocks.accept.submit).not.toHaveBeenCalled();
        fireEvent.click(within(again).getByRole("button", { name: "Terima" }));
        await waitFor(() => expect(mocks.accept.submit).toHaveBeenCalledTimes(1));
        expect(mocks.accept.submit).toHaveBeenCalledWith({ id: ID, body: { expected_version: 3 } });
    });

    it("declines with a note, and omits an empty note", async () => {
        renderWith(<OvertimeMeDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        fireEvent.change(await screen.findByLabelText(/Catatan/), { target: { value: "Ada acara keluarga" } });
        fireEvent.click(screen.getByRole("button", { name: "Tolak Perintah" }));
        await waitFor(() => expect(mocks.decline.submit).toHaveBeenCalledTimes(1));
        expect(mocks.decline.submit).toHaveBeenCalledWith({ id: ID, body: { expected_version: 3, note: "Ada acara keluarga" } });

        mocks.decline.submit.mockClear();
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        fireEvent.click(await screen.findByRole("button", { name: "Tolak Perintah" }));
        await waitFor(() => expect(mocks.decline.submit).toHaveBeenCalledTimes(1));
        expect(mocks.decline.submit).toHaveBeenCalledWith({ id: ID, body: { expected_version: 3 } });
    });

    it("shows the started message and loads the order again when the answer meets ORDER_STARTED (409)", async () => {
        mocks.accept.submit.mockRejectedValue(new ApiClientError(409, "x", { code: "ORDER_STARTED" }));
        renderWith(<OvertimeMeDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Terima" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Terima" }));
        await waitFor(() => expect(mocks.detail.refetch).toHaveBeenCalledTimes(1));
        expect(store.get(errorAtom)).toMatchObject({ message: "Perintah sudah dimulai. Terima atau tolak tidak lagi tersedia." });
        expect(mocks.accept.settle).toHaveBeenCalled();
    });

    it("shows `Kirim Ulang` instead of the pair after a lost answer, and resends the stored attempt (DS-M07)", async () => {
        mocks.accept.uncertain = true;
        mocks.accept.resend.mockResolvedValue({ sent: true, response: order({ status: "ACTIVE" }) });
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.accept.resend).toHaveBeenCalledTimes(1));
        expect(mocks.accept.submit).not.toHaveBeenCalled();
    });

    it("keeps the page and `Kirim Ulang` when a reload fails after a lost answer (tofe-r1-s14-F1)", async () => {
        mocks.accept.uncertain = true;
        Object.assign(mocks.detail, { error: new ApiClientError(500, "x") });
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.getByText("Data terbaru gagal dimuat.")).toBeTruthy();
        mocks.accept.resend.mockResolvedValue({ sent: true, response: order({ status: "ACTIVE" }) });
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.accept.resend).toHaveBeenCalledTimes(1));
    });

    it("removes `Terima` and `Tolak` when the window starts, with no click or reload (tofe-r1-s14-F2)", () => {
        vi.useFakeTimers();
        vi.setSystemTime(new Date("2027-03-08T10:59:00.000Z"));
        renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.getByRole("button", { name: "Terima" })).toBeTruthy();
        act(() => void vi.advanceTimersByTime(61_000));
        expect(screen.queryByRole("button", { name: "Terima" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
    });

    it("keeps an open dialog when the window starts, and the answer ends with the 409 message and a reload (DS-F03, tofe-r2-r2-s4-F1)", async () => {
        vi.useFakeTimers();
        vi.setSystemTime(new Date("2027-03-08T10:59:00.000Z"));
        mocks.accept.submit.mockRejectedValue(new ApiClientError(409, "x", { code: "ORDER_STARTED" }));
        renderWith(<OvertimeMeDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Terima" }));
        expect(screen.getByRole("dialog")).toBeTruthy();

        act(() => void vi.advanceTimersByTime(61_000));
        // The bar buttons are gone, but the dialog stays.
        expect(screen.queryByRole("button", { name: "Tolak" })).toBeNull();
        const dialog = screen.getByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Terima" }));

        await vi.waitFor(() => expect(mocks.detail.refetch).toHaveBeenCalledTimes(1));
        expect(mocks.accept.submit).toHaveBeenCalledWith({ id: ID, body: { expected_version: 3 } });
        expect(store.get(errorAtom)).toMatchObject({ message: "Perintah sudah dimulai. Terima atau tolak tidak lagi tersedia." });
    });

    it("keeps an open decline dialog when the window starts, then closes it on the 409 (DS-F03, tofe-r2-r2-s4-F1)", async () => {
        vi.useFakeTimers();
        vi.setSystemTime(new Date("2027-03-08T10:59:00.000Z"));
        mocks.decline.submit.mockRejectedValue(new ApiClientError(409, "x", { code: "ORDER_STARTED" }));
        renderWith(<OvertimeMeDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Tolak" }));
        expect(screen.getByRole("dialog")).toBeTruthy();
        act(() => void vi.advanceTimersByTime(61_000));
        expect(screen.getByRole("dialog")).toBeTruthy();
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Tolak Perintah" }));
        await vi.waitFor(() => expect(mocks.detail.refetch).toHaveBeenCalledTimes(1));
        await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("shows `Perintah tidak ditemukan` for a 404 and a retry for another error", () => {
        Object.assign(mocks.detail, { data: undefined, error: new ApiClientError(404, "x") });
        const { unmount } = renderWith(<OvertimeMeDetail id={ID} />);
        expect(screen.getByText("Perintah tidak ditemukan.")).toBeTruthy();
        unmount();
        Object.assign(mocks.detail, { error: new ApiClientError(500, "x") });
        renderWith(<OvertimeMeDetail id={ID} />);
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.detail.refetch).toHaveBeenCalledTimes(1);
    });
});
