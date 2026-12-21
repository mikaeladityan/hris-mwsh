/** @vitest-environment jsdom */
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useDebouncedUrlInput } from "@/shared/hooks";

beforeEach(() => { vi.useFakeTimers(); });
afterEach(() => { vi.useRealTimers(); });

function render(initialUrl: string) {
    const commit = vi.fn();
    const hook = renderHook(({ url }) => useDebouncedUrlInput(url, commit), { initialProps: { url: initialUrl } });
    return { commit, ...hook };
}

describe("useDebouncedUrlInput", () => {
    test("does not commit on mount", async () => {
        const { commit, result } = render("abc");
        expect(result.current.value).toBe("abc");
        await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
        expect(commit).not.toHaveBeenCalled();
    });

    test("an external URL change (back/forward) updates the input without a commit", async () => {
        const { commit, result, rerender } = render("abc");
        rerender({ url: "xyz" });
        expect(result.current.value).toBe("xyz");
        await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
        expect(result.current.value).toBe("xyz");
        expect(commit).not.toHaveBeenCalled();
    });

    test("typing commits once after the debounce", async () => {
        const { commit, result, rerender } = render("");
        act(() => { result.current.setValue("p"); });
        act(() => { result.current.setValue("po"); });
        act(() => { result.current.setValue("pos"); });
        await act(async () => { await vi.advanceTimersByTimeAsync(499); });
        expect(commit).not.toHaveBeenCalled();
        await act(async () => { await vi.advanceTimersByTimeAsync(1); });
        expect(commit).toHaveBeenCalledTimes(1);
        expect(commit).toHaveBeenCalledWith("pos");

        // The URL then follows the commit; this must not cause a second commit.
        rerender({ url: "pos" });
        await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
        expect(commit).toHaveBeenCalledTimes(1);
        expect(result.current.value).toBe("pos");
    });
});
