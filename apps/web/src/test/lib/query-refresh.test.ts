import { afterEach, describe, expect, it, vi } from "vitest";
import { QueryClient, QueryObserver, onlineManager } from "@tanstack/react-query";
import { refetchQueryTargetsFresh } from "@/lib/query-refresh";

const makeClient = () => new QueryClient({ defaultOptions: { queries: { retry: false } } });

describe("refetchQueryTargetsFresh", () => {
  it("is fresh when no target is named", async () => {
    expect(await refetchQueryTargetsFresh(makeClient(), [])).toBe(true);
  });

  it("refetches every target and is fresh when each one updated", async () => {
    const client = makeClient();
    const a = vi.fn(async () => "a");
    const b = vi.fn(async () => "b");
    await client.query({ queryKey: ["a"], queryFn: a });
    await client.query({ queryKey: ["b"], queryFn: b });

    expect(await refetchQueryTargetsFresh(client, [["a"], ["b"]])).toBe(true);
    expect([a.mock.calls.length, b.mock.calls.length]).toEqual([2, 2]);
  });

  it("refetches the available targets when another one is missing, and reports not fresh (M2)", async () => {
    const client = makeClient();
    const detail = vi.fn(async () => "detail");
    await client.query({ queryKey: ["detail"], queryFn: detail });

    expect(await refetchQueryTargetsFresh(client, [["missing"], ["detail"]])).toBe(false);
    expect(detail).toHaveBeenCalledTimes(2);
  });

  it("refetches the available targets when another one is disabled, and reports not fresh (M2)", async () => {
    const client = makeClient();
    const detail = vi.fn(async () => "detail");
    await client.query({ queryKey: ["detail"], queryFn: detail });
    // Built but never fetched and without an observer: a disabled entry, like the empty shipment key of a new shipment.
    client.getQueryCache().build(client, { queryKey: ["empty"] });

    expect(await refetchQueryTargetsFresh(client, [["empty"], ["detail"]])).toBe(false);
    expect(detail).toHaveBeenCalledTimes(2);
  });

  it("reports not fresh when a target read fails, and still refetches the others", async () => {
    const client = makeClient();
    let fails = false;
    const ok = vi.fn(async () => "ok");
    await client.query({ queryKey: ["bad"], queryFn: async () => { if (fails) throw new Error("read failed"); return "old"; } });
    await client.query({ queryKey: ["ok"], queryFn: ok });
    fails = true;

    expect(await refetchQueryTargetsFresh(client, [["bad"], ["ok"]])).toBe(false);
    expect(ok).toHaveBeenCalledTimes(2);
  });

  it("never reuses a fetch that started before the refresh (M4)", async () => {
    const client = makeClient();
    const resolvers: Array<(value: string) => void> = [];
    const read = vi.fn(() => new Promise<string>((resolve) => { resolvers.push(resolve); }));
    // A mounted screen starts its first read; it has no cached data yet, so a plain refetch would join its promise.
    const stop = new QueryObserver(client, { queryKey: ["history"], queryFn: read }).subscribe(() => undefined);
    expect(read).toHaveBeenCalledTimes(1);
    expect(client.getQueryData(["history"])).toBeUndefined();

    const refreshed = refetchQueryTargetsFresh(client, [["history"]], "all");
    await vi.waitFor(() => expect(read).toHaveBeenCalledTimes(2));
    resolvers[0]?.("before the save");
    resolvers[1]?.("after the save");

    expect(await refreshed).toBe(true);
    expect(client.getQueryData(["history"])).toBe("after the save");
    stop();
  });

  it("a target whose fetch a later refresh replaced does not count as fresh for the original refresh (R4-M3)", async () => {
    const client = makeClient();
    const resolvers: Record<string, Array<(value: string) => void>> = { a: [], b: [] };
    const read = (name: "a" | "b") => vi.fn(() => new Promise<string>((resolve) => { resolvers[name]?.push(resolve); }));
    const readA = read("a");
    const readB = read("b");
    const stopA = new QueryObserver(client, { queryKey: ["a"], queryFn: readA }).subscribe(() => undefined);
    const stopB = new QueryObserver(client, { queryKey: ["b"], queryFn: readB }).subscribe(() => undefined);
    resolvers.a?.[0]?.("a0");
    resolvers.b?.[0]?.("b0");
    await vi.waitFor(() => expect(client.getQueryData(["b"])).toBe("b0"));

    // Refresh 1 starts the fetches of a and b. Refresh 2 cancels them and starts replacements.
    const original = refetchQueryTargetsFresh(client, [["a"], ["b"]], "all");
    await vi.waitFor(() => expect(readA).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(readB).toHaveBeenCalledTimes(2));
    const replacement = refetchQueryTargetsFresh(client, [["a"]], "all");
    await vi.waitFor(() => expect(readA).toHaveBeenCalledTimes(3));
    // The replacement of a settles first, with new data. The original refresh still waits for b.
    resolvers.a?.[2]?.("a-replacement");
    expect(await replacement).toBe(true);
    resolvers.b?.[1]?.("b-from-original");

    expect(await original).toBe(false);
    expect(client.getQueryData(["a"])).toBe("a-replacement");
    stopA();
    stopB();
  });

  it("a target whose fetch another caller replaced through refetchQueries does not count as fresh (R5-M1)", async () => {
    const client = makeClient();
    const resolvers: Record<string, Array<(value: string) => void>> = { a: [], b: [] };
    const read = (name: "a" | "b") => vi.fn(() => new Promise<string>((resolve) => { resolvers[name]?.push(resolve); }));
    const readA = read("a");
    const readB = read("b");
    const stopA = new QueryObserver(client, { queryKey: ["a"], queryFn: readA }).subscribe(() => undefined);
    const stopB = new QueryObserver(client, { queryKey: ["b"], queryFn: readB }).subscribe(() => undefined);
    resolvers.a?.[0]?.("a0");
    resolvers.b?.[0]?.("b0");
    await vi.waitFor(() => expect(client.getQueryData(["b"])).toBe("b0"));

    const refreshed = refetchQueryTargetsFresh(client, [["a"], ["b"]], "all");
    await vi.waitFor(() => expect(readA).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(readB).toHaveBeenCalledTimes(2));
    // Another caller replaces the fetch of a. The promise of the refresh now follows that replacement.
    const other = client.refetchQueries({ queryKey: ["a"], exact: true });
    await vi.waitFor(() => expect(readA).toHaveBeenCalledTimes(3));
    resolvers.a?.[2]?.("a-from-other");
    await other;
    expect(client.getQueryData(["a"])).toBe("a-from-other");
    // b is still running. When it ends, a's data came from the other caller's fetch, not from this refresh.
    resolvers.b?.[1]?.("b-from-refresh");

    expect(await refreshed).toBe(false);
    stopA();
    stopB();
  });

  it("two refreshes that enter before any fetch starts: only the one that started the fetch counts (R5-M1)", async () => {
    const client = makeClient();
    const read = vi.fn(async () => "data");
    await client.query({ queryKey: ["a"], queryFn: read });
    read.mockClear();

    const [first, second] = await Promise.all([
      refetchQueryTargetsFresh(client, [["a"]], "all"),
      refetchQueryTargetsFresh(client, [["a"]], "all"),
    ]);

    // The second call attached to the fetch of the first: one request, and it is the first call's own.
    expect(read).toHaveBeenCalledTimes(1);
    expect([first, second]).toEqual([true, false]);
  });

  it("skips a target with a static staleTime like refetchQueries does, and reports not fresh (R5-L1)", async () => {
    const client = makeClient();
    const read = vi.fn(async () => "data");
    const live = vi.fn(async () => "live");
    const stop = new QueryObserver(client, { queryKey: ["static"], queryFn: read, staleTime: "static" }).subscribe(() => undefined);
    await vi.waitFor(() => expect(client.getQueryData(["static"])).toBe("data"));
    await client.query({ queryKey: ["live"], queryFn: live });
    read.mockClear();

    expect(await refetchQueryTargetsFresh(client, [["static"], ["live"]], "all")).toBe(false);
    expect(read).not.toHaveBeenCalled();
    expect(live).toHaveBeenCalledTimes(2);
    stop();
  });

  it("a paused refresh that a second refresh cancels raises no unhandled rejection (R3-M2)", async () => {
    const unhandled = vi.fn();
    process.on("unhandledRejection", unhandled);
    const client = makeClient();
    const read = vi.fn(async () => "data");
    // An active read without cached data, while the device is offline: both refreshes wait and the second cancels the first.
    onlineManager.setOnline(false);
    const stop = new QueryObserver(client, { queryKey: ["offline"], queryFn: read }).subscribe(() => undefined);

    const first = refetchQueryTargetsFresh(client, [["offline"]], "all");
    const second = refetchQueryTargetsFresh(client, [["offline"]], "all");
    await vi.waitFor(() => expect(client.getQueryState(["offline"])?.fetchStatus).toBe("paused"));
    onlineManager.setOnline(true);
    const results = await Promise.all([first, second]);
    await new Promise((resolve) => setTimeout(resolve, 20));
    // Leaving the screen cancels what is still pending: that must not raise one either.
    stop();
    await new Promise((resolve) => setTimeout(resolve, 20));
    process.off("unhandledRejection", unhandled);

    expect(unhandled).not.toHaveBeenCalled();
    expect(results).toHaveLength(2);
  });
});

afterEach(() => onlineManager.setOnline(true));
