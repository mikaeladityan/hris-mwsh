/** @vitest-environment jsdom */
// T25: the selection of the list: ids across pages, at most 200, cleared when the view changes (AA-AC38).
import { act, renderHook } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { useAccountLinkSelection } from "@/features/employee/use.employee-account-link-selection";
import { errorAtom } from "@/shared/store";

const ids = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => `id-${from + i}`);
const asState = (list: string[]) => Object.fromEntries(list.map((id) => [id, true]));

function setup(initialKey = "k1") {
  const store = createStore();
  const wrapper = ({ children }: { children: ReactNode }) => <Provider store={store}>{children}</Provider>;
  const view = renderHook(({ key }) => useAccountLinkSelection(key), { wrapper, initialProps: { key: initialKey } });
  return { store, ...view };
}

describe("useAccountLinkSelection", () => {
  it("keeps the ids of page 1 when page 2 adds its own (cross-page)", () => {
    const { result } = setup();
    act(() => result.current.onRowSelectionChange(asState(["a", "b"])));
    act(() => result.current.onRowSelectionChange((old) => ({ ...old, c: true })));
    expect(result.current.ids).toEqual(["a", "b", "c"]);
    expect(result.current.rowSelection).toEqual({ a: true, b: true, c: true });
  });

  it("removes an id when its checkbox is cleared", () => {
    const { result } = setup();
    act(() => result.current.onRowSelectionChange(asState(["a", "b"])));
    act(() => result.current.onRowSelectionChange((old) => ({ ...old, a: false })));
    expect(result.current.ids).toEqual(["b"]);
  });

  it("refuses the 201st id, keeps the 200 and shows the toast text", () => {
    const { result, store } = setup();
    act(() => result.current.onRowSelectionChange(asState(ids(1, 200))));
    expect(result.current.count).toBe(200);
    act(() => result.current.onRowSelectionChange((old) => ({ ...old, "id-201": true })));
    expect(result.current.count).toBe(200);
    expect(result.current.ids).not.toContain("id-201");
    expect(store.get(errorAtom).message).toBe("Maksimal 200 karyawan per proses.");
  });

  it("clears the selection when the fingerprint changes (filter or sort change)", () => {
    const { result, rerender } = setup("k1");
    act(() => result.current.onRowSelectionChange(asState(["a"])));
    rerender({ key: "k2" });
    expect(result.current.ids).toEqual([]);
    rerender({ key: "k1" });
    expect(result.current.ids).toEqual([]);
  });

  it("selectMany replaces the selection and keeps the capped total for the note", () => {
    const { result } = setup();
    act(() => result.current.onRowSelectionChange(asState(["old"])));
    const ticket = result.current.startPick();
    act(() => result.current.selectMany(ids(1, 200), 340, ticket));
    expect(result.current.count).toBe(200);
    expect(result.current.ids).not.toContain("old");
    expect(result.current.cappedTotal).toBe(340);
    act(() => result.current.onRowSelectionChange((old) => ({ ...old, "id-1": false })));
    expect(result.current.cappedTotal).toBeNull();
  });

  it("drops a late answer of the old view after a filter change, also when the user returns to that view (AA-AC19)", () => {
    const { result, rerender } = setup("A");
    const ticket = result.current.startPick();
    rerender({ key: "B" });
    act(() => result.current.onRowSelectionChange(asState(["b1"])));
    act(() => result.current.selectMany(ids(1, 3), undefined, ticket));
    expect(result.current.ids).toEqual(["b1"]);
    rerender({ key: "A" });
    act(() => result.current.selectMany(ids(1, 3), undefined, ticket));
    expect(result.current.ids).toEqual([]);
  });

  it("drops a late answer of view A after A→B with no edit in B (AA-AC19)", () => {
    const { result, rerender } = setup("A");
    const ticket = result.current.startPick();
    rerender({ key: "B" });
    act(() => result.current.selectMany(ids(1, 3), undefined, ticket));
    expect(result.current.ids).toEqual([]);
    expect(result.current.count).toBe(0);
    // Back in A, the dropped answer left nothing behind.
    rerender({ key: "A" });
    expect(result.current.ids).toEqual([]);
  });

  it("drops a late answer of view A after A→B→A, the first call of the answer being the one in A (AA-AC19)", () => {
    const { result, rerender } = setup("A");
    const ticket = result.current.startPick();
    rerender({ key: "B" });
    rerender({ key: "A" });
    act(() => result.current.selectMany(ids(1, 3), 3, ticket));
    expect(result.current.ids).toEqual([]);
    expect(result.current.cappedTotal).toBeNull();
    // A new request in the view A that is on screen now works.
    const fresh = result.current.startPick();
    act(() => result.current.selectMany(ids(1, 2), undefined, fresh));
    expect(result.current.ids).toEqual(ids(1, 2));
  });

  it("drops a late answer after the user edited the selection in the same view", () => {
    const { result } = setup("A");
    const ticket = result.current.startPick();
    act(() => result.current.onRowSelectionChange(asState(["a1"])));
    act(() => result.current.selectMany(ids(1, 3), 9, ticket));
    expect(result.current.ids).toEqual(["a1"]);
    expect(result.current.cappedTotal).toBeNull();
  });

  it("applies the answer of the same view with no edit in between", () => {
    const { result } = setup("A");
    const ticket = result.current.startPick();
    act(() => result.current.selectMany(ids(1, 3), undefined, ticket));
    expect(result.current.ids).toEqual(ids(1, 3));
  });

  it("clear empties the selection", () => {
    const { result } = setup();
    act(() => result.current.onRowSelectionChange(asState(["a"])));
    act(() => result.current.clear());
    expect(result.current.count).toBe(0);
  });
});
