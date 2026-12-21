/** @vitest-environment jsdom */
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { useColumnPinning, usePinnedColumnLayout } from "@/components/ui/table/use-column-pinning";

describe("pin preferences", () => {
    beforeEach(() => localStorage.clear());
    test("saves per table, reloads saved pins and resets", () => {
        const first = renderHook(() => useColumnPinning("pin-a", true));
        act(() => first.result.current.setPinning({ left: ["code"], right: ["actions"] }));
        expect(JSON.parse(localStorage.getItem("pin-a-pinning")!)).toEqual({ left: ["code"], right: ["actions"] });
        first.unmount();
        const next = renderHook(() => useColumnPinning("pin-a", true));
        expect(next.result.current.pinning.left).toEqual(["code"]);
        const other = renderHook(() => useColumnPinning("pin-b", true));
        expect(other.result.current.pinning).toEqual({ left: [], right: [] });
        act(() => next.result.current.reset());
        expect(JSON.parse(localStorage.getItem("pin-a-pinning")!)).toEqual({ left: [], right: [] });
    });
    test("invalid saved state falls back safely", () => {
        localStorage.setItem("invalid-pinning", '{"left":[2],"right":[]}');
        const { result } = renderHook(() => useColumnPinning("invalid", true));
        expect(result.current.pinning).toEqual({ left: [], right: [] });
    });
    test("disabled persistence does not read or write saved state", () => {
        localStorage.setItem("session-pinning", '{"left":["old"],"right":[]}');
        const { result } = renderHook(() => useColumnPinning("session", false));
        expect(result.current.pinning.left).toEqual([]);
        act(() => result.current.setPinning({ left: ["name"], right: [] }));
        expect(JSON.parse(localStorage.getItem("session-pinning")!).left).toEqual(["old"]);
    });
    test("changing tableId loads its preferences without overwriting either table", () => {
        localStorage.setItem("second-pinning", '{"left":[],"right":["actions"]}');
        const hook = renderHook(({ id }) => useColumnPinning(id, true), { initialProps: { id: "first" } });
        act(() => hook.result.current.setPinning({ left: ["code"], right: [] }));
        hook.rerender({ id: "second" });
        expect(hook.result.current.pinning.right).toEqual(["actions"]);
        expect(JSON.parse(localStorage.getItem("first-pinning")!).left).toEqual(["code"]);
    });
});

describe("table default pins", () => {
    const defaults = { left: ["code", "name"], right: [] };
    const none = { left: [], right: [] };
    /** A viewport that starts wide or narrow and fires the `change` event on resize. */
    function stubViewport(wide: boolean) {
        let matches = wide;
        const listeners = new Set<() => void>();
        vi.stubGlobal("matchMedia", () => ({
            get matches() { return matches; },
            addEventListener: (_type: string, listener: () => void) => listeners.add(listener),
            removeEventListener: (_type: string, listener: () => void) => listeners.delete(listener),
        }));
        return (next: boolean) => act(() => { matches = next; listeners.forEach((listener) => listener()); });
    }
    beforeEach(() => localStorage.clear());
    afterEach(() => vi.unstubAllGlobals());
    test("apply when the browser has no saved pins", () => {
        const { result } = renderHook(() => useColumnPinning("fresh", true, defaults));
        expect(result.current.pinning).toEqual(defaults);
        expect(JSON.parse(localStorage.getItem("fresh-pinning")!)).toEqual(defaults);
    });
    test("merge once into pins saved before the table had a default", () => {
        localStorage.setItem("legacy-pinning", '{"left":[],"right":["actions"]}');
        const first = renderHook(() => useColumnPinning("legacy", true, defaults));
        expect(first.result.current.pinning).toEqual({ left: ["code", "name"], right: ["actions"] });
        act(() => first.result.current.setPinning({ left: [], right: [] }));
        first.unmount();
        const next = renderHook(() => useColumnPinning("legacy", true, defaults));
        expect(next.result.current.pinning).toEqual(none);
    });
    test("reset returns to the table default", () => {
        const { result } = renderHook(() => useColumnPinning("reset", true, defaults));
        act(() => result.current.setPinning({ left: [], right: ["actions"] }));
        act(() => result.current.reset());
        expect(result.current.pinning).toEqual(defaults);
    });
    test("apply without persistence", () => {
        const { result } = renderHook(() => useColumnPinning("session", false, defaults));
        expect(result.current.pinning).toEqual(defaults);
        expect(localStorage.getItem("session-pinning")).toBeNull();
    });
    test("hide the default pins on a narrow viewport, also after they were saved on a wide one", () => {
        const resize = stubViewport(true);
        const { result } = renderHook(() => useColumnPinning("rotate", true, defaults));
        expect(result.current.pinning).toEqual(defaults);
        resize(false);
        expect(result.current.pinning).toEqual(none);
        resize(true);
        expect(result.current.pinning).toEqual(defaults);
    });
    test("show the default pins later on a wide viewport when the first visit was narrow", () => {
        stubViewport(false);
        const narrow = renderHook(() => useColumnPinning("phone", true, defaults));
        expect(narrow.result.current.pinning).toEqual(none);
        act(() => narrow.result.current.reset());
        expect(narrow.result.current.pinning).toEqual(none);
        narrow.unmount();
        vi.unstubAllGlobals();
        const wide = renderHook(() => useColumnPinning("phone", true, defaults));
        expect(wide.result.current.pinning).toEqual(defaults);
    });
    test("keep hidden default pins when the table writes its normalized pins on a narrow viewport", () => {
        const resize = stubViewport(false);
        const { result } = renderHook(() => useColumnPinning("normalize", true, defaults));
        act(() => result.current.setPinning((saved) => ({ left: [...(saved.left ?? [])], right: [...(saved.right ?? []), "actions"] })));
        expect(result.current.pinning).toEqual({ left: [], right: ["actions"] });
        resize(true);
        expect(result.current.pinning).toEqual({ left: ["code", "name"], right: ["actions"] });
    });
    test("show a default column on a narrow viewport after the user pins it there", () => {
        const resize = stubViewport(false);
        const first = renderHook(() => useColumnPinning("chosen", true, defaults));
        act(() => first.result.current.setPinning((saved) => ({ left: [...(saved.left ?? []), "code"], right: saved.right })));
        expect(first.result.current.pinning).toEqual({ left: ["code"], right: [] });
        first.unmount();
        const next = renderHook(() => useColumnPinning("chosen", true, defaults));
        expect(next.result.current.pinning).toEqual({ left: ["code"], right: [] });
        resize(true);
        expect(next.result.current.pinning).toEqual({ left: ["name", "code"], right: [] });
    });
    test("show a default column on a narrow viewport after the user unpins and pins it again", () => {
        const resize = stubViewport(true);
        const { result } = renderHook(() => useColumnPinning("repin", true, defaults));
        act(() => result.current.setPinning((saved) => ({ left: (saved.left ?? []).filter((id) => id !== "code"), right: saved.right })));
        act(() => result.current.setPinning((saved) => ({ left: [...(saved.left ?? []), "code"], right: saved.right })));
        resize(false);
        expect(result.current.pinning).toEqual({ left: ["code"], right: [] });
    });
});

describe("pin layout measurement", () => {
    test("uses rendered widths, refreshes offsets on resize and disconnects", () => {
        let resize: () => void = () => {};
        const disconnect = vi.fn();
        vi.stubGlobal("ResizeObserver", class {
            constructor(callback: () => void) { resize = callback; }
            observe() {}
            disconnect = disconnect;
        });
        const container = document.createElement("div");
        container.innerHTML = '<table><thead><tr><th data-column-id="code" data-pin-side="left"></th><th data-column-id="name" data-pin-side="left"></th></tr></thead><tbody><tr><td data-column-id="name" data-pin-side="left"></td></tr></tbody></table>';
        document.body.append(container);
        let width = 110;
        container.querySelectorAll("th").forEach((cell) => {
            vi.spyOn(cell, "getBoundingClientRect").mockImplementation(() => new DOMRect(0, 0, cell.dataset.columnId === "code" ? width : 250, 30));
        });
        const ref = { current: container };
        const hook = renderHook(() => usePinnedColumnLayout(ref, { left: ["code", "name"], right: [] }, "initial"));
        expect(container.querySelector("td")?.style.getPropertyValue("--column-pin-offset")).toBe("110px");
        width = 160;
        act(() => resize());
        expect(container.querySelector("td")?.style.getPropertyValue("--column-pin-offset")).toBe("160px");
        expect(container.querySelector("td")?.style.getPropertyValue("--column-pin-tint")).not.toBe("");
        hook.unmount();
        expect(disconnect).toHaveBeenCalled();
        container.remove();
        vi.unstubAllGlobals();
    });
    test("reads every cell color before it writes any pin property", () => {
        const container = document.createElement("div");
        container.innerHTML = '<table><thead><tr><th data-column-id="code"></th><th data-column-id="name"></th></tr></thead><tbody><tr><td data-column-id="code"></td><td data-column-id="name"></td></tr><tr><td data-column-id="code"></td><td data-column-id="name"></td></tr></tbody></table>';
        document.body.append(container);
        container.querySelectorAll("th").forEach((cell) => {
            vi.spyOn(cell, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, 100, 30));
        });
        const events: string[] = [];
        const original = window.getComputedStyle.bind(window);
        vi.spyOn(window, "getComputedStyle").mockImplementation((element, pseudo) => {
            if (element instanceof HTMLTableCellElement) events.push("read");
            return original(element, pseudo);
        });
        const setProperty = CSSStyleDeclaration.prototype.setProperty;
        vi.spyOn(CSSStyleDeclaration.prototype, "setProperty").mockImplementation(function (this: CSSStyleDeclaration, ...args: Parameters<typeof setProperty>) {
            if (args[0].startsWith("--column-pin")) events.push("write");
            return setProperty.apply(this, args);
        });
        const hook = renderHook(() => usePinnedColumnLayout({ current: container }, { left: ["code", "name"], right: [] }, "batch"));
        expect(events.filter((event) => event === "read").length).toBeGreaterThan(1);
        expect(events.lastIndexOf("read")).toBeLessThan(events.indexOf("write"));
        hook.unmount();
        container.remove();
        vi.restoreAllMocks();
    });
    test("a group header cell takes the offset of its anchor leaf", () => {
        const container = document.createElement("div");
        container.innerHTML = '<table><thead><tr><th data-column-id="code" data-pin-side="left"></th><th data-column-id="wo" data-pin-side="left" data-pin-anchor="qty"></th></tr><tr><th data-column-id="qty" data-pin-side="left"></th></tr></thead></table>';
        document.body.append(container);
        container.querySelectorAll("th").forEach((cell) => {
            vi.spyOn(cell, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, cell.dataset.columnId === "code" ? 120 : 300, 30));
        });
        const hook = renderHook(() => usePinnedColumnLayout({ current: container }, { left: ["code", "qty"], right: [] }, "group"));
        expect(container.querySelector<HTMLElement>('[data-column-id="wo"]')?.style.getPropertyValue("--column-pin-offset")).toBe("120px");
        hook.unmount();
        container.remove();
    });
    test("does not measure or overwrite a nested table inside an expanded row", () => {
        const container = document.createElement("div");
        container.innerHTML = '<table><thead><tr><th data-column-id="code"></th><th data-column-id="name"></th></tr></thead><tbody><tr><td data-column-id="name" data-pin-side="left"><table><thead><tr><th data-column-id="code"></th></tr></thead><tbody><tr><td data-column-id="code" data-pin-side="left" style="--column-pin-offset:77px"></td></tr></tbody></table></td></tr></tbody></table>';
        document.body.append(container);
        container.querySelectorAll("th").forEach((cell, index) => {
            vi.spyOn(cell, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, index === 0 ? 110 : index === 1 ? 250 : 900, 30));
        });
        const hook = renderHook(() => usePinnedColumnLayout({ current: container }, { left: ["code", "name"], right: [] }, "nested"));
        expect(container.querySelector<HTMLTableCellElement>("tbody > tr > td")?.style.getPropertyValue("--column-pin-offset")).toBe("110px");
        expect(container.querySelector<HTMLTableCellElement>("td td")?.style.getPropertyValue("--column-pin-offset")).toBe("77px");
        hook.unmount();
        container.remove();
    });

});
