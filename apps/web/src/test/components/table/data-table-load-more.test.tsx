/** @vitest-environment jsdom */
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ColumnDef } from "@tanstack/react-table";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { DataTable } from "@/components/ui/table/data";

type Row = { code: string };
const columns: ColumnDef<Row>[] = [{ accessorKey: "code", header: "Kode", cell: ({ row }) => row.original.code }];
const rowsOf = (count: number): Row[] => Array.from({ length: count }, (_, index) => ({ code: `R${index}` }));

type LoadMore = { total: number; hasNextPage: boolean; isFetchingNextPage: boolean; onLoadMore: () => void };

class FakeObserver {
    static instances: FakeObserver[] = [];
    observed: Element[] = [];
    disconnected = false;
    constructor(public callback: IntersectionObserverCallback, public options?: IntersectionObserverInit) {
        FakeObserver.instances.push(this);
    }
    observe(element: Element) { this.observed.push(element); }
    unobserve() {}
    disconnect() { this.disconnected = true; }
    takeRecords(): IntersectionObserverEntry[] { return []; }
    fire(isIntersecting = true) {
        this.callback([{ isIntersecting } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
    }
}
const liveObserver = () => FakeObserver.instances.filter((instance) => !instance.disconnected).at(-1);

function renderTable(count: number, loadMore?: LoadMore) {
    const ui = (rows: number, state?: LoadMore) => (
        <DataTable tableId="load-more" columns={columns} data={rowsOf(rows)} page={1} pageSize={rows} total={rows}
            onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} persistState={false}
            showPagination={false} virtualize={false} loadMore={state} />
    );
    const view = render(ui(count, loadMore));
    return { ...view, rerenderWith: (rows: number, state?: LoadMore) => view.rerender(ui(rows, state)) };
}
const scrollBox = () => screen.getByRole("table").closest<HTMLElement>(".overflow-auto")!;

beforeEach(() => {
    FakeObserver.instances = [];
    vi.stubGlobal("IntersectionObserver", FakeObserver);
});
afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
});

describe("DataTable loadMore", () => {
    test("renders no counter without the prop", () => {
        renderTable(3);
        expect(screen.queryByText(/Menampilkan/)).toBeNull();
    });

    test("renders the counter and the fallback button inside the scroll container", () => {
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore: vi.fn() });
        const counter = screen.getByText((_, element) => element?.textContent === "Menampilkan 3 dari 10", { selector: "p" });
        expect(counter.getAttribute("aria-live")).toBe("polite");
        expect(scrollBox().contains(counter)).toBe(true);
        expect(scrollBox().contains(screen.getByRole("button", { name: "Muat lagi" }))).toBe(true);
    });

    test("the fallback button calls onLoadMore", () => {
        const onLoadMore = vi.fn();
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore });
        fireEvent.click(screen.getByRole("button", { name: "Muat lagi" }));
        expect(onLoadMore).toHaveBeenCalledTimes(1);
    });

    test("shows Memuat... and disables the button while fetching", () => {
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: true, onLoadMore: vi.fn() });
        const button = screen.getByRole("button", { name: "Memuat..." });
        expect((button as HTMLButtonElement).disabled).toBe(true);
    });

    test("hides the button when no page is left", () => {
        renderTable(10, { total: 10, hasNextPage: false, isFetchingNextPage: false, onLoadMore: vi.fn() });
        expect(screen.queryByRole("button", { name: /muat/i })).toBeNull();
        expect(screen.getByText(/Menampilkan/)).toBeDefined();
    });

    test("an intersection of the sentinel calls onLoadMore once, with the scroll box as root", () => {
        const onLoadMore = vi.fn();
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore });
        const observer = liveObserver()!;
        expect(observer.options?.root).toBe(scrollBox());
        expect(observer.options?.rootMargin).toBe("200px");
        expect(scrollBox().contains(observer.observed[0]!)).toBe(true);
        observer.fire();
        expect(onLoadMore).toHaveBeenCalledTimes(1);
    });

    test("several intersecting entries before a rerender call onLoadMore once (no double fetch)", () => {
        const onLoadMore = vi.fn();
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore });
        const observer = liveObserver()!;
        observer.fire();
        observer.fire();
        observer.fire();
        expect(onLoadMore).toHaveBeenCalledTimes(1);
    });

    test("the sentinel leaving and entering again calls onLoadMore again", () => {
        const onLoadMore = vi.fn();
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore });
        const observer = liveObserver()!;
        observer.fire();
        observer.fire(false);
        observer.fire();
        expect(onLoadMore).toHaveBeenCalledTimes(2);
    });

    test("a non-intersecting entry does not call onLoadMore", () => {
        const onLoadMore = vi.fn();
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore });
        liveObserver()!.fire(false);
        expect(onLoadMore).not.toHaveBeenCalled();
    });

    test("no call while a page is fetching", () => {
        const onLoadMore = vi.fn();
        renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: true, onLoadMore });
        liveObserver()?.fire();
        expect(onLoadMore).not.toHaveBeenCalled();
    });

    test("no call when no page is left", () => {
        const onLoadMore = vi.fn();
        renderTable(10, { total: 10, hasNextPage: false, isFetchingNextPage: false, onLoadMore });
        liveObserver()?.fire();
        expect(onLoadMore).not.toHaveBeenCalled();
    });

    test("observes again when the loaded row count changes, so a short page keeps filling the box", () => {
        const onLoadMore = vi.fn();
        const state = { total: 50, hasNextPage: true, isFetchingNextPage: false, onLoadMore };
        const { rerenderWith } = renderTable(3, state);
        const first = liveObserver()!;
        act(() => rerenderWith(6, state));
        const second = liveObserver()!;
        expect(second).not.toBe(first);
        expect(first.disconnected).toBe(true);
        second.fire();
        expect(onLoadMore).toHaveBeenCalledTimes(1);
    });

    test("does not throw where IntersectionObserver is undefined", () => {
        vi.stubGlobal("IntersectionObserver", undefined);
        expect(() => renderTable(3, { total: 10, hasNextPage: true, isFetchingNextPage: false, onLoadMore: vi.fn() })).not.toThrow();
        expect(screen.getByRole("button", { name: "Muat lagi" })).toBeDefined();
    });
});

describe("DataTable loadMore when the table starts hidden and becomes visible", () => {
    // A `hidden lg:block` wrapper gives the scroll box no height until the viewport widens.
    test("keeps one live observer on the same sentinel while the virtualizer switches to windowed rows", () => {
        let boxHeight = 0;
        const resizeCallbacks: Array<(entries: unknown[]) => void> = [];
        // The virtualizer reads `ResizeObserver` from the element's window, so stub it there too.
        class FakeResizeObserver {
            constructor(callback: (entries: unknown[]) => void) { resizeCallbacks.push(callback); }
            observe() {}
            unobserve() {}
            disconnect() {}
        }
        vi.stubGlobal("ResizeObserver", FakeResizeObserver);
        vi.stubGlobal("window", Object.assign(window, { ResizeObserver: FakeResizeObserver }));
        const resize = () => resizeCallbacks.forEach((callback) => callback([]));
        vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockImplementation(() => boxHeight);
        vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockImplementation(() => (boxHeight ? 900 : 0));
        const onLoadMore = vi.fn();
        const state = { total: 200, hasNextPage: true, isFetchingNextPage: false, onLoadMore };
        const view = render(
            <DataTable tableId="hidden-start" columns={columns} data={rowsOf(100)} page={1} pageSize={100} total={100}
                onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} persistState={false}
                showPagination={false} loadMore={state} />,
        );
        const sentinel = scrollBox().querySelector('div[aria-hidden="true"]');
        const first = liveObserver()!;
        boxHeight = 600;
        act(() => resize());
        view.rerender(
            <DataTable tableId="hidden-start" columns={columns} data={rowsOf(100)} page={1} pageSize={100} total={100}
                onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} persistState={false}
                showPagination={false} loadMore={{ ...state }} />,
        );
        expect(first.disconnected).toBe(false);
        expect(liveObserver()).toBe(first);
        expect(first.observed[0]).toBe(sentinel);
        expect(sentinel?.isConnected).toBe(true);
        first.fire();
        expect(onLoadMore).toHaveBeenCalledTimes(1);
        vi.restoreAllMocks();
    });
});
