/** @vitest-environment jsdom */
import { describe, expect, it } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";

const useSlot = () => useCommandAttemptSlot<{ value: number }, string, { slug?: string }>();
const base = (key: string) => ({ key, payload: { value: 1 }, identity: "account-a", target: {}, postReplayCodes: [] as string[] });

describe("useCommandAttemptSlot", () => {
  it("claims once, reads the attempt at once, and rejects a second claim", () => {
    const { result } = renderHook(useSlot);
    const claim = result.current.claim;
    const get = result.current.get;

    let first = false;
    let second = true;
    act(() => { first = claim(base("K1")); second = claim(base("K2")); });

    expect(first).toBe(true);
    expect(second).toBe(false);
    // A callback captured before the claim reads the live state.
    expect(get()?.key).toBe("K1");
    expect(result.current.attempt?.key).toBe("K1");
  });

  it("the same key can be claimed again without a change", () => {
    const { result } = renderHook(useSlot);
    act(() => { result.current.claim(base("K1")); });
    let again = false;
    act(() => { again = result.current.claim(base("K1")); });
    expect(again).toBe(true);
  });

  it("a stale continuation cannot touch another attempt, and a confirmed release records its key", () => {
    const { result } = renderHook(useSlot);
    const old = result.current;
    act(() => { old.claim(base("OLD")); old.release("OLD"); result.current.claim(base("NEW")); });

    act(() => { expect(old.release("OLD", true)).toBe(false); expect(old.markUncertain("OLD", new Error("late"))).toBe(false); });
    expect(result.current.attempt).toMatchObject({ key: "NEW", phase: "sending" });
    expect(result.current.committedKey).toBeNull();

    act(() => { result.current.release("NEW", true); });
    expect(result.current.attempt).toBeNull();
    expect(result.current.committedKey).toBe("NEW");
  });
});
