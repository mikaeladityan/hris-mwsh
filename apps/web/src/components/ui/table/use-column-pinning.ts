import { useCallback, useEffect, useLayoutEffect, useState, type RefObject } from "react";
import type { ColumnPinningState, Updater } from "@tanstack/react-table";
import { getPinOffsets, isPinPreference, type PinPreference } from "./column-pinning";

const NO_PINS: PinPreference = { left: [], right: [] };
const WIDE_VIEWPORT = "(min-width: 768px)";

/** Pinned columns need room: default pins show from the `md` breakpoint up. */
function isWideViewport(): boolean {
    return typeof window === "undefined" || typeof window.matchMedia !== "function" || window.matchMedia(WIDE_VIEWPORT).matches;
}

/** Saved pins plus `hidden`: table default ids the user has not chosen, hidden on a narrow viewport. */
type PinState = { value: PinPreference; hidden: string[] };

const pinnedIds = (pins: ColumnPinningState): Set<string> => new Set([...(pins.left ?? []), ...(pins.right ?? [])]);

function visiblePins({ value, hidden }: PinState, wide: boolean): PinPreference {
    if (wide || hidden.length === 0) return value;
    return { left: value.left.filter((id) => !hidden.includes(id)), right: value.right.filter((id) => !hidden.includes(id)) };
}

function defaultState(defaults: PinPreference | undefined): PinState {
    return defaults ? { value: defaults, hidden: [...defaults.left, ...defaults.right] } : { value: NO_PINS, hidden: [] };
}

/**
 * Saved pins, with the table default merged in once per browser. The `${key}-default` marker
 * holds the `hidden` ids; once it exists, the saved pins win.
 */
function readPreference(key: string | undefined, defaults?: PinPreference): PinState {
    let saved = NO_PINS;
    let marker: unknown = null;
    if (key && typeof window !== "undefined") {
        try {
            const raw = window.localStorage.getItem(key);
            const parsed: unknown = raw ? JSON.parse(raw) : null;
            if (isPinPreference(parsed)) saved = parsed;
            const rawMarker = window.localStorage.getItem(`${key}-default`);
            marker = rawMarker === null ? null : JSON.parse(rawMarker);
        } catch (error) {
            console.warn("Unable to read column pinning", error);
        }
    }
    if (marker !== null || !defaults) {
        const hidden = Array.isArray(marker) ? marker.filter((id): id is string => typeof id === "string") : [];
        return { value: saved, hidden };
    }
    const savedIds = pinnedIds(saved);
    return {
        value: {
            left: [...defaults.left.filter((id) => !savedIds.has(id)), ...saved.left],
            right: [...defaults.right.filter((id) => !savedIds.has(id)), ...saved.right],
        },
        hidden: [...defaults.left, ...defaults.right].filter((id) => !savedIds.has(id)),
    };
}

/**
 * Apply a pin change to what the user sees. On a narrow viewport, hidden default pins the change
 * does not name stay saved; a hidden id that the change pins becomes the user's choice.
 */
function applyPinChange(previous: PinState, next: ColumnPinningState, wide: boolean): PinState {
    const nextIds = pinnedIds(next);
    const keep = wide ? [] : previous.hidden.filter((id) => !nextIds.has(id));
    const left = [...previous.value.left.filter((id) => keep.includes(id)), ...(next.left ?? [])];
    const right = [...previous.value.right.filter((id) => keep.includes(id)), ...(next.right ?? [])];
    const value = {
        left: [...new Set(left)].filter((id) => id !== "select"),
        right: [...new Set(right)].filter((id) => id !== "select" && !left.includes(id)),
    };
    const savedIds = pinnedIds(value);
    // A default id the user unpins is no longer a default: pinned again later, it is their choice.
    const hidden = wide ? previous.hidden.filter((id) => nextIds.has(id)) : keep.filter((id) => savedIds.has(id));
    return { value, hidden };
}

/** `defaultPinning` must be a stable reference (a module constant). */
export function useColumnPinning(tableId: string | undefined, persistState: boolean, defaultPinning?: PinPreference) {
    const key = persistState && tableId ? `${tableId}-pinning` : undefined;
    // Read after hydration; server and first client render have the same order.
    const [stored, setStored] = useState<PinState & { key: string | undefined; ready: boolean }>(() => ({ key: undefined, ...defaultState(undefined), ready: false }));
    const [wide, setWide] = useState(isWideViewport);
    const isReady = stored.ready && stored.key === key;
    useEffect(() => {
        if (typeof window === "undefined" || typeof window.matchMedia !== "function") return;
        const query = window.matchMedia(WIDE_VIEWPORT);
        const update = () => setWide(query.matches);
        update();
        query.addEventListener?.("change", update);
        return () => query.removeEventListener?.("change", update);
    }, []);
    useEffect(() => {
        setStored((current) => current.ready && current.key === key ? current : { key, ...readPreference(key, defaultPinning), ready: true });
    }, [key, defaultPinning]);
    useEffect(() => {
        if (!key || !isReady) return;
        try {
            window.localStorage.setItem(key, JSON.stringify(stored.value));
            if (defaultPinning) window.localStorage.setItem(`${key}-default`, JSON.stringify(stored.hidden));
        } catch (error) {
            console.warn("Unable to save column pinning", error);
        }
    }, [key, stored, isReady, defaultPinning]);
    const setPinning = useCallback((updater: Updater<ColumnPinningState>) => {
        setStored((current) => {
            const previous = current.ready && current.key === key ? current : readPreference(key, defaultPinning);
            const shown = visiblePins(previous, wide);
            const next = applyPinChange(previous, typeof updater === "function" ? updater(shown) : updater, wide);
            if (current.ready && current.key === key && JSON.stringify([current.value, current.hidden]) === JSON.stringify([next.value, next.hidden])) return current;
            return { key, ...next, ready: true };
        });
    }, [key, defaultPinning, wide]);
    const reset = useCallback(() => setStored({ key, ...defaultState(defaultPinning), ready: true }), [key, defaultPinning]);
    return { pinning: isReady ? visiblePins(stored, wide) : NO_PINS, isReady, setPinning, reset };
}

export function usePinnedColumnLayout<TData>(containerRef: RefObject<HTMLDivElement | null>, pins: PinPreference, revision: string, data?: TData[]): void {
    const left = pins.left.join("\u0000");
    const right = pins.right.join("\u0000");
    useLayoutEffect(() => {
        const container = containerRef.current;
        if (!container) return;
        const grid = container.querySelector("table");
        if (!grid) return;
        const measure = () => {
            const widths = new Map<string, number>();
            const headers = grid.querySelectorAll<HTMLElement>(":scope > thead [data-column-id]");
            headers.forEach((cell) => {
                const id = cell.dataset.columnId;
                if (id) widths.set(id, cell.getBoundingClientRect().width);
            });
            const offsets = getPinOffsets({ left: left ? left.split("\u0000") : [], right: right ? right.split("\u0000") : [] }, [...widths.keys()], widths);
            const cells = [...grid.querySelectorAll<HTMLElement>(":scope > thead [data-column-id], :scope > tbody > tr > [data-column-id]")];
            // A pinned group header cell takes the offset of the leaf it starts from (data-pin-anchor).
            const pinned = cells.map((cell) => ({ cell, offset: offsets.get(cell.dataset.pinAnchor ?? cell.dataset.columnId ?? "") }));
            // Read every color first: a write between two reads forces one style recalculation per cell.
            const tints = pinned.map(({ cell, offset }) => (offset ? window.getComputedStyle(cell).backgroundColor : ""));
            pinned.forEach(({ cell, offset }, index) => {
                if (offset) {
                    cell.style.setProperty("--column-pin-offset", `${offset.offset}px`);
                    // The opaque card layer sits behind the existing semantic row tint.
                    cell.style.setProperty("--column-pin-tint", tints[index]!);
                } else {
                    cell.style.removeProperty("--column-pin-offset");
                    cell.style.removeProperty("--column-pin-tint");
                }
            });
        };
        measure();
        const observer = typeof ResizeObserver !== "undefined" ? new ResizeObserver(measure) : undefined;
        grid.querySelectorAll(":scope > thead [data-column-id]").forEach((cell) => observer?.observe(cell));
        observer?.observe(container);
        window.addEventListener("resize", measure);
        return () => {
            observer?.disconnect();
            window.removeEventListener("resize", measure);
        };
    }, [containerRef, left, right, revision, data]);
}
