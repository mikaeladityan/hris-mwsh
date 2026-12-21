// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useSingleFlight } from "@/hooks/use-single-flight";

describe("useSingleFlight", () => {
  it("runs the action once for two calls made while it still runs (F-1)", async () => {
    let release: () => void = () => undefined;
    const action = vi.fn(() => new Promise<void>((resolve) => {
      release = resolve;
    }));
    const { result } = renderHook(() => useSingleFlight(action));

    const first = result.current();
    const second = result.current();
    expect(action).toHaveBeenCalledTimes(1);

    release();
    await act(async () => {
      await Promise.all([first, second]);
    });
    expect(action).toHaveBeenCalledTimes(1);
  });

  it("runs again after a failed call, so a retry works", async () => {
    const action = vi.fn()
      .mockRejectedValueOnce(new Error("gagal"))
      .mockResolvedValueOnce(undefined);
    const { result } = renderHook(() => useSingleFlight(action));

    await act(async () => {
      await expect(result.current()).rejects.toThrow("gagal");
    });
    await act(async () => {
      await result.current();
    });
    expect(action).toHaveBeenCalledTimes(2);
  });
});
