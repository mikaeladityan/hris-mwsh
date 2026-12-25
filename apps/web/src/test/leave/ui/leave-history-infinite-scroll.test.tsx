// @vitest-environment jsdom
// T111, AC24, AC26: the own ledger history of the employee tab, infinite scroll with a keyset cursor.
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LeaveHistoryInfiniteScroll } from "@/features/leave/components/leave-history-infinite-scroll";
import type { LeaveLedgerEntryDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
    ledger: {} as Record<string, unknown>,
    fetchNextPage: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@/features/leave/use.leave", () => ({
    useMyLeaveLedger: () => state.ledger,
}));

const row = (over: Partial<LeaveLedgerEntryDTO> = {}): LeaveLedgerEntryDTO => ({
    id: "5f0c2a4e-3b1d-4c8e-9a47-0d6e1f2b3c4d",
    occurred_on: "2026-03-10",
    kind: "GRANT",
    bucket: "ANNUAL",
    balance_units: 24,
    held_units: 0,
    reference_type: "SYSTEM",
    reference_label: null,
    reference_date: null,
    reason: null,
    ...over,
});

const loaded = (pages: LeaveLedgerEntryDTO[][], extra: Record<string, unknown> = {}) => ({
    data: { pages: pages.map((items, i) => ({ items, next_cursor: i < pages.length - 1 ? `c${i}` : null })) },
    isLoading: false,
    isError: false,
    isFetchNextPageError: false,
    hasNextPage: false,
    isFetchingNextPage: false,
    fetchNextPage: state.fetchNextPage,
    refetch: state.refetch,
    ...extra,
});

// The fake records the elements that the component passes to `observe`. `intersect` reports only a registered element, so a
// component that never observes its sentinel loads nothing (tofe-r1-s39-F1).
type FakeObserver = { callback: (entries: { isIntersecting: boolean; target: Element }[]) => void; observed: Element[] };
let observers: FakeObserver[] = [];
const intersect = () => {
    for (const observer of observers) observer.callback(observer.observed.map((target) => ({ isIntersecting: true, target })));
};

beforeEach(() => {
    state.fetchNextPage.mockReset();
    state.refetch.mockReset();
    state.ledger = loaded([[row()]]);
    observers = [];
    vi.stubGlobal(
        "IntersectionObserver",
        class {
            private readonly record: FakeObserver;
            constructor(cb: FakeObserver["callback"]) {
                this.record = { callback: cb, observed: [] };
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
});
afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
});

describe("AC24: the rows", () => {
    it("shows date, kind, and the signed days", () => {
        state.ledger = loaded([
            [
                row({ id: "a", occurred_on: "2027-01-11", kind: "HOLD", balance_units: 0, held_units: 6, reference_label: "PMH-0001" }),
                row({ id: "b", kind: "GRANT", balance_units: 24 }),
            ],
        ]);
        render(<LeaveHistoryInfiniteScroll />);
        const rows = screen.getAllByTestId("leave-history-row");
        expect(rows[0].textContent).toContain("11 Jan 2027");
        expect(rows[0].textContent).toContain("Ditahan");
        expect(rows[0].textContent).toContain("PMH-0001");
        expect(rows[0].textContent).toContain("-3 hari");
        expect(rows[1].textContent).toContain("10 Mar 2026");
        expect(rows[1].textContent).toContain("Pemberian");
        expect(rows[1].textContent).toContain("+12 hari");
    });

    it("shows the reason of an adjustment", () => {
        state.ledger = loaded([[row({ kind: "ADJUST", balance_units: -2, reason: "Koreksi saldo awal tahun" })]]);
        render(<LeaveHistoryInfiniteScroll />);
        expect(screen.getByText("Koreksi saldo awal tahun")).toBeTruthy();
    });

    it("keeps the order of the API across pages and shows the loaded count", () => {
        state.ledger = loaded([[row({ id: "a", kind: "GRANT" })], [row({ id: "b", kind: "EXPIRE", balance_units: -2 })]], {
            hasNextPage: true,
        });
        render(<LeaveHistoryInfiniteScroll />);
        const rows = screen.getAllByTestId("leave-history-row");
        expect(rows).toHaveLength(2);
        expect(rows[1].textContent).toContain("Hangus");
        expect(screen.getByText("2 riwayat dimuat")).toBeTruthy();
    });
});

describe("infinite scroll", () => {
    it("loads the next page when the sentinel enters the view", () => {
        state.ledger = loaded([[row()], [row({ id: "b" })]], { hasNextPage: true });
        render(<LeaveHistoryInfiniteScroll />);
        const observed = observers.flatMap((observer) => observer.observed);
        expect(observed).toHaveLength(1);
        // The sentinel is the hidden marker after the last row, not a row (tofe-r2-r2-s13-F2).
        const sentinel = observed[0] as Element;
        const rows = screen.getAllByTestId("leave-history-row");
        expect(rows).not.toContain(sentinel);
        expect(sentinel.getAttribute("aria-hidden")).toBe("true");
        expect(sentinel.textContent).toBe("");
        // The sentinel is in the document, follows the last row, and is not inside it (tofe-r3-r3-s1-F3).
        const last = rows[rows.length - 1] as Element;
        expect(document.body.contains(sentinel)).toBe(true);
        expect(last.contains(sentinel)).toBe(false);
        expect(rows.every((item) => item.compareDocumentPosition(sentinel) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
        intersect();
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);
    });

    it("observes nothing on the last page, so nothing loads", () => {
        render(<LeaveHistoryInfiniteScroll />);
        expect(observers.flatMap((observer) => observer.observed)).toHaveLength(0);
        intersect();
        expect(state.fetchNextPage).not.toHaveBeenCalled();
    });

    it("loads the next page with the Muat Lagi button", () => {
        state.ledger = loaded([[row()], [row({ id: "b" })]], { hasNextPage: true });
        render(<LeaveHistoryInfiniteScroll />);
        fireEvent.click(screen.getByRole("button", { name: "Muat Lagi" }));
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);
    });

    it("shows no button on the last page", () => {
        render(<LeaveHistoryInfiniteScroll />);
        expect(screen.queryByRole("button", { name: "Muat Lagi" })).toBeNull();
    });

    it("stops the auto-load after a failed next page, keeps the rows, and shows an alert with `Coba Lagi` (tofe-r1-s6-F1)", () => {
        state.ledger = loaded([[row()], [row({ id: "b" })]], { hasNextPage: true, isFetchNextPageError: true });
        render(<LeaveHistoryInfiniteScroll />);
        expect(observers).toHaveLength(0);
        expect(screen.getAllByTestId("leave-history-row")).toHaveLength(2);
        expect(screen.getByText("Riwayat berikutnya gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(state.fetchNextPage).toHaveBeenCalledTimes(1);
    });

    it("shows the reference and the reason as two lines when both exist (tofe-r1-s6-F3)", () => {
        state.ledger = loaded([[row({ kind: "HOLD", balance_units: 0, held_units: 2, reference_label: "PMH-0001", reason: "Cuti tahunan" })]]);
        render(<LeaveHistoryInfiniteScroll />);
        expect(screen.getByText("PMH-0001")).toBeTruthy();
        expect(screen.getByText("Cuti tahunan")).toBeTruthy();
    });
});

describe("empty and error states", () => {
    it("shows the empty state", () => {
        state.ledger = loaded([[]]);
        render(<LeaveHistoryInfiniteScroll />);
        expect(screen.getByText("Belum ada riwayat saldo")).toBeTruthy();
    });

    it("shows a skeleton while it loads", () => {
        state.ledger = loaded([[]], { isLoading: true, data: undefined });
        render(<LeaveHistoryInfiniteScroll />);
        expect(screen.getByTestId("leave-history-skeleton")).toBeTruthy();
    });

    it("shows an alert with Coba Lagi on a failed first load and retries", () => {
        state.ledger = loaded([[]], { isError: true, data: undefined });
        render(<LeaveHistoryInfiniteScroll />);
        expect(screen.getByText("Riwayat saldo gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(state.refetch).toHaveBeenCalledTimes(1);
    });
});
