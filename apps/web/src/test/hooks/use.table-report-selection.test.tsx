// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useTableReportSelection } from "@/hooks/use-table-report-selection";
describe("report selection hook", () => {
 it("retains cross-page IDs and resets before context consumers render", () => {
  const initial={actor:"a",dataset:"unit",query:{page:1,search:"gram"}};
  const {result,rerender}=renderHook((context)=>useTableReportSelection(context),{initialProps:initial});
  act(()=>result.current.onRowSelectionChange({"7":true,"8":false}));
  rerender({...initial,query:{page:2,search:"gram"}});
  act(()=>result.current.onRowSelectionChange(prev=>({...prev,"9":true})));
  expect(result.current.selectedIds).toEqual(["7","9"]);
  expect(result.current.selectedCount).toBe(2);
  rerender({...initial,actor:"b"});
  expect(result.current.selectedCount).toBe(0);
  expect(result.current.rowSelection).toEqual({});
 });

    it("clears only the selection snapshot submitted by the current action", () => {
        const context = { actor: "a", dataset: "unit", query: { page: 1 } };
        const { result } = renderHook(() => useTableReportSelection(context));
        act(() => result.current.onRowSelectionChange({ first: true }));
        const submitted = result.current.rowSelection;

        act(() => result.current.onRowSelectionChange({ second: true }));
        act(() => result.current.clearSelectionIfCurrent(submitted));
        expect(result.current.selectedIds).toEqual(["second"]);

        act(() => result.current.clearSelectionIfCurrent(result.current.rowSelection));
        expect(result.current.selectedCount).toBe(0);
    });

    it("keeps a newer context even if it selects the same ID", () => {
        const initial = { actor: "a", dataset: "unit", query: { search: "gram" } };
        const { result, rerender } = renderHook(useTableReportSelection, { initialProps: initial });
        act(() => result.current.onRowSelectionChange({ first: true }));
        const submitted = result.current.rowSelection;
        const clearAfterSubmit = result.current.clearSelectionIfCurrent;

        rerender({ ...initial, query: { search: "pcs" } });
        act(() => result.current.onRowSelectionChange({ first: true }));
        act(() => clearAfterSubmit(submitted));

        expect(result.current.selectedIds).toEqual(["first"]);
    });
});
