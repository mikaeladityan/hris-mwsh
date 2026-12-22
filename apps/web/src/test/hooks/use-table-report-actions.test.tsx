// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useActionTableReport } from "@/hooks/use-table-report-actions";
import { errorAtom } from "@/shared/store";
import type { printTableReport } from "@/lib/utils/table-report";
const data = { title: "Master", columns: [{ key: "name", label: "Name" }], rows: [{ name: "Example" }], total: 1 };
afterEach(() => vi.restoreAllMocks());
function setup() {
    const store = createStore();
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    const wrapper = ({ children }: { children: React.ReactNode }) => <Provider store={store}><QueryClientProvider client={client}>{children}</QueryClientProvider></Provider>;
    return { store, wrapper };
}
describe("shared report actions", () => {
    it("opens a safe popup synchronously and uses the specialized renderer", async () => {
        const popup = { opener: window, closed: false, close: vi.fn(), focus: vi.fn(), document: { write: vi.fn(), close: vi.fn() } };
        const open = vi.spyOn(window, "open").mockReturnValue(popup as unknown as Window);
        const load = vi.fn(async (_body: { id: string }) => data);
        const render = vi.fn(() => "specialized");
        const { wrapper } = setup();
        const { result } = renderHook(() => useActionTableReport({ csv: vi.fn(), report: load, filename: "master.csv", render }), { wrapper });
        let promise = Promise.resolve();
        act(() => { promise = result.current.printPdf({ id: "first" }); expect(open).toHaveBeenCalledOnce(); });
        await act(async () => { await promise; });
        expect(popup.opener).toBeNull();
        expect(render).toHaveBeenCalledWith(data, undefined);
        expect(popup.document.write).toHaveBeenCalledWith("specialized");
    });
    it("prints through a given printer with the loader, the preparer, and the renderer", async () => {
        const open = vi.spyOn(window, "open");
        const print = vi.fn<typeof printTableReport>(async (load) => { await load(); });
        const report = vi.fn(async (_body: { id: string }) => data);
        const render = vi.fn(() => "specialized");
        const preparedBy = { fullName: "Budi Santoso", position: "Staf HR", division: "Human Resources" };
        const { wrapper } = setup();
        const { result } = renderHook(() => useActionTableReport({ csv: vi.fn(), report, filename: "master.csv", render, print }), { wrapper });
        await act(async () => { await result.current.printPdf({ id: "first" }, preparedBy); });
        expect(print).toHaveBeenCalledOnce();
        expect(print.mock.calls[0]?.slice(1)).toEqual([preparedBy, render]);
        expect(report.mock.calls.map((call) => call[0])).toEqual([{ id: "first" }]);
        expect(open).not.toHaveBeenCalled();
    });
    it("serializes CSV and print and exposes errors", async () => {
        let fail = (_error: Error) => {};
        const csv = vi.fn((_body: { id: string }) => new Promise<Blob>((_resolve, reject) => { fail = reject; }));
        const report = vi.fn(async (_body: { id: string }) => data);
        const { wrapper, store } = setup();
        const { result } = renderHook(() => useActionTableReport({ csv, report, filename: "master.csv" }), { wrapper });
        let promise = Promise.resolve();
        act(() => { promise = result.current.exportCsv({ id: "first" }); void result.current.printPdf({ id: "second" }); });
        await act(async () => { await Promise.resolve(); });
        expect(csv).toHaveBeenCalledOnce(); expect(report).not.toHaveBeenCalled();
        await act(async () => { fail(new Error("denied")); await promise; });
        expect(store.get(errorAtom)?.message).toBe("denied"); expect(result.current.isPending).toBe(false);
    });
    it("closes an empty report popup and reports the failure", async () => {
        const popup = { opener: window, closed: false, close: vi.fn(), document: { write: vi.fn(), close: vi.fn() } };
        vi.spyOn(window, "open").mockReturnValue(popup as unknown as Window);
        const { wrapper, store } = setup();
        const { result } = renderHook(() => useActionTableReport({ csv: vi.fn(), report: async (_body: { id: string }) => ({ ...data, rows: [], total: 0 }), filename: "master.csv" }), { wrapper });
        await act(async () => { await result.current.printPdf({ id: "first" }); });
        expect(popup.close).toHaveBeenCalledOnce(); expect(popup.document.write).not.toHaveBeenCalled();
        expect(store.get(errorAtom)?.message).toMatch(/Tidak ada data/);
    });
});
