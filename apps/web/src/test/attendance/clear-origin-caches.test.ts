// BR49, AC72: a logout clears every cache of the origin, so a shared phone shows nothing of the earlier account.
import { afterEach, describe, expect, it, vi } from "vitest";
import { clearOriginCaches } from "@/lib/clear-origin-caches";

afterEach(() => vi.unstubAllGlobals());

const stubCaches = (keys: string[], deleteImpl: (key: string) => Promise<boolean> = async () => true) => {
  const del = vi.fn(deleteImpl);
  vi.stubGlobal("caches", { keys: vi.fn(async () => keys), delete: del });
  return del;
};

describe("clearOriginCaches", () => {
  it("deletes every cache key of the origin, not only the keys of this app", async () => {
    const del = stubCaches(["shell-v1", "workbox-precache", "other"]);
    await clearOriginCaches();
    expect(del.mock.calls).toEqual([["shell-v1"], ["workbox-precache"], ["other"]]);
  });

  it("does nothing and does not throw when Cache Storage is not available", async () => {
    vi.stubGlobal("caches", undefined);
    await expect(clearOriginCaches()).resolves.toBeUndefined();
  });

  it("does nothing for an empty origin", async () => {
    const del = stubCaches([]);
    await clearOriginCaches();
    expect(del).not.toHaveBeenCalled();
  });

  it("still tries every key when one delete fails, and never throws (a cache failure never blocks the logout)", async () => {
    const del = stubCaches(["a", "b", "c"], async (key) => {
      if (key === "b") throw new Error("storage busy");
      return true;
    });
    await expect(clearOriginCaches()).resolves.toBeUndefined();
    expect(del.mock.calls.map(([key]) => key)).toEqual(["a", "b", "c"]);
  });

  it("does not throw when listing the keys fails", async () => {
    vi.stubGlobal("caches", { keys: vi.fn(async () => { throw new Error("denied"); }), delete: vi.fn() });
    await expect(clearOriginCaches()).resolves.toBeUndefined();
  });
});
