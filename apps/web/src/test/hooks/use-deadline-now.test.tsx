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

    it("moves on to the next instant after the first one", () => {
        const { result } = renderHook(() => useDeadlineNow(["2027-03-08T02:00:00.000Z", "2027-03-08T03:00:00.000Z"]));
        act(() => void vi.advanceTimersByTime(60 * 60 * 1000 + 5));
        const first = result.current.getTime();
        act(() => void vi.advanceTimersByTime(60 * 60 * 1000));
        expect(result.current.getTime()).toBeGreaterThan(first);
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
