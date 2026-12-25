/** @vitest-environment jsdom */
// tofe-r1-s14-F2, s15-F2: a screen that hides a control by the clock must change when the instant passes, with no click.
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useDeadlineNow } from "@/hooks/use-deadline-now";

const START = new Date("2027-03-08T01:00:00.000Z");

beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
});
afterEach(() => vi.useRealTimers());

describe("useDeadlineNow", () => {
    it("renews the time once the next instant has passed", () => {
        const { result } = renderHook(() => useDeadlineNow(["2027-03-08T02:00:00.000Z"]));
        expect(result.current.getTime()).toBe(START.getTime());
        act(() => void vi.advanceTimersByTime(60 * 60 * 1000 - 1));
        expect(result.current.getTime()).toBe(START.getTime());
        act(() => void vi.advanceTimersByTime(2));
        expect(result.current.getTime()).toBeGreaterThanOrEqual(Date.parse("2027-03-08T02:00:00.000Z"));
    });

    it("moves on to the next instant after the first one, and renews at each instant (tofe-r2-r2-s11-F1)", () => {
        const second = Date.parse("2027-03-08T03:00:00.000Z");
        const { result } = renderHook(() => useDeadlineNow(["2027-03-08T02:00:00.000Z", "2027-03-08T03:00:00.000Z"]));
        act(() => void vi.advanceTimersByTime(60 * 60 * 1000 + 5));
        // The first update came at 02:00, not later: the time reached the first instant and stays before the second.
        expect(result.current.getTime()).toBeGreaterThanOrEqual(Date.parse("2027-03-08T02:00:00.000Z"));
        expect(result.current.getTime()).toBeLessThan(second);
        act(() => void vi.advanceTimersByTime(60 * 60 * 1000));
        expect(result.current.getTime()).toBeGreaterThanOrEqual(second);
    });

    it("reads the actual time when the instants arrive late, after the instant has passed (tofe-r2-r2-s10-F1)", () => {
        const { result, rerender } = renderHook(({ instants }) => useDeadlineNow(instants), { initialProps: { instants: [] as string[] } });
        expect(result.current.getTime()).toBe(START.getTime());
        // The order arrives at 02:01; its `window_start` was 02:00.
        vi.setSystemTime(Date.parse("2027-03-08T02:01:00.000Z"));
        rerender({ instants: ["2027-03-08T02:00:00.000Z"] });
        expect(result.current.getTime()).toBeGreaterThanOrEqual(Date.parse("2027-03-08T02:01:00.000Z"));
    });

    it("renders again when an instant passes between the render and the effect (tofe-r2-r2-s10-F1)", () => {
        let moved = false;
        const { result } = renderHook(() => {
            const value = useDeadlineNow(["2027-03-08T01:00:00.500Z"]);
            if (!moved) {
                moved = true;
                // The clock passes the instant after the render read it and before the effect runs.
                vi.setSystemTime(Date.parse("2027-03-08T01:00:01.000Z"));
            }
            return value;
        });
        expect(result.current.getTime()).toBe(START.getTime());
        act(() => void vi.advanceTimersByTime(0));
        expect(result.current.getTime()).toBeGreaterThanOrEqual(Date.parse("2027-03-08T01:00:01.000Z"));
    });

    it("keeps one Date between two renders that no instant separates", () => {
        const { result, rerender } = renderHook(() => useDeadlineNow(["2027-03-08T02:00:00.000Z"]));
        const first = result.current;
        rerender();
        expect(result.current).toBe(first);
    });

    it("sets no timer for a past instant, a null, or a bad text", () => {
        const spy = vi.spyOn(globalThis, "setTimeout");
        renderHook(() => useDeadlineNow(["2027-03-08T00:00:00.000Z", null, "not a date"]));
        expect(spy).not.toHaveBeenCalled();
    });

    it("keeps one timer when a new array holds the same instants", () => {
        const spy = vi.spyOn(globalThis, "setTimeout");
        const { rerender } = renderHook(() => useDeadlineNow(["2027-03-08T02:00:00.000Z"]));
        rerender();
        expect(spy).toHaveBeenCalledTimes(1);
    });
});
