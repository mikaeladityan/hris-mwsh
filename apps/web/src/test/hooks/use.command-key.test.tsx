/** @vitest-environment jsdom */
import { describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { ApiClientError } from "@/lib/api-error";
import { useCommandKey } from "@/hooks/use-command-key";

describe("useCommandKey", () => {
  it("reuses a key for the same payload after a rejected request and rotates it for changed input", async () => {
    const { result } = renderHook(() => useCommandKey());
    const keys: string[] = [];
    const run = vi.fn(async (key: string) => {
      keys.push(key);
      if (keys.length === 1) throw new Error("lost answer");
      return "saved";
    });

    await act(async () => {
      await result.current.send({ quantity: 2 }, run).catch(() => undefined);
      await result.current.send({ quantity: 2 }, run);
      await result.current.send({ quantity: 3 }, run);
    });

    expect(keys[0]).toBe(keys[1]);
    expect(keys[2]).not.toBe(keys[1]);
  });

  it("releases successful commands and only releases a key still active", async () => {
    const { result } = renderHook(() => useCommandKey());
    let resolveFirst: (value: string) => void = () => undefined;
    const first = result.current.send({ quantity: 1 }, () => new Promise<string>((resolve) => { resolveFirst = resolve; }));
    const secondKeys: string[] = [];
    const second = result.current.send({ quantity: 2 }, async (key) => {
      secondKeys.push(key);
      return new Promise<string>(() => undefined);
    });

    await act(async () => {
      resolveFirst("first");
      await first;
      await result.current.send({ quantity: 2 }, async (key) => {
        secondKeys.push(key);
        return "third";
      });
    });

    expect(secondKeys[0]).toBe(secondKeys[1]);
    expect(second).toBeInstanceOf(Promise);
  });

  it("releases only listed 409 codes and accepts command-specific release codes", async () => {
    const { result } = renderHook(() => useCommandKey());
    const defaultKeys: string[] = [];
    const conflict = new ApiClientError(409, "Conflict", { code: "IDEMPOTENCY_CONFLICT" });
    const stale = new ApiClientError(409, "Stale", { code: "STALE_VERSION" });

    await act(async () => {
      await result.current.send({ quantity: 1 }, async (key) => {
        defaultKeys.push(key);
        throw conflict;
      }).catch(() => undefined);
      await result.current.send({ quantity: 1 }, async (key) => {
        defaultKeys.push(key);
        throw stale;
      }).catch(() => undefined);
      await result.current.send({ quantity: 1 }, async (key) => {
        defaultKeys.push(key);
        return "saved";
      });
    });

    expect(defaultKeys[0]).not.toBe(defaultKeys[1]);
    expect(defaultKeys[1]).toBe(defaultKeys[2]);

    const custom = renderHook(() => useCommandKey(["STALE_VERSION"]));
    const customKeys: string[] = [];
    await act(async () => {
      await custom.result.current.send({ quantity: 1 }, async (key) => {
        customKeys.push(key);
        throw stale;
      }).catch(() => undefined);
      await custom.result.current.send({ quantity: 1 }, async (key) => {
        customKeys.push(key);
        return "saved";
      });
    });

    expect(customKeys[0]).not.toBe(customKeys[1]);
  });
});
